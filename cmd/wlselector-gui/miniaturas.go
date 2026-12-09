// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/LostXXI/wlselector/internal/appimage"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Iconos de los AppImage en el gestor de archivos (pcmanfm-qt, Caja, Thunar…): WLSelector deja un «miniaturizador»
// (especificación de miniaturas de freedesktop) que les da el icono propio de cada AppImage, el mismo que enseñan los
// iconos de escritorio de WLSelector. Dolphin no usa este sistema.

const (
	thumbnailerFile = "wlselector-appimage.thumbnailer"
	appImageMime    = "application/vnd.appimage" // los de tipo 1 (ISO 9660) no se saben leer
)

// runAppImageThumb es `wlselector-gui --appimage-thumb <AppImage> <salida.png> [tamaño]`: lo llama el gestor de archivos.
// Lee el icono sin ejecutar el AppImage y lo dibuja con Qt sin abrir ninguna ventana.
func runAppImageThumb(args []string) int {
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: wlselector-gui --appimage-thumb <AppImage> <salida.png> [tamaño]")
		return 2
	}
	size := 256
	if len(args) > 2 {
		if n, err := strconv.Atoi(args[2]); err == nil && n > 0 && n <= 1024 {
			size = n
		}
	}
	data, kind, err := appimage.Icon(args[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	os.Setenv("QT_QPA_PLATFORM", "offscreen")
	qml.Init(false)
	if !qml.RenderIcon(data, kind, args[1], size) {
		fmt.Fprintln(os.Stderr, "error: no se pudo dibujar el icono")
		return 1
	}
	return 0
}

// dataHome es ~/.local/share (o $XDG_DATA_HOME): donde los gestores de archivos buscan los miniaturizadores del usuario.
// También en la versión portable (no sirve su carpeta «datos»).
func dataHome() string {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share")
}

// thumbnailerEntry es el contenido del archivo del miniaturizador para el programa exe.
func thumbnailerEntry(exe string) string {
	return "[Thumbnailer Entry]\n" +
		"# WLSelector: el icono propio de cada AppImage en el gestor de archivos (lo quita wlselector-desinstalar)\n" +
		"TryExec=" + exe + "\n" +
		"Exec=" + execQuote(exe) + " --appimage-thumb %i %o %s\n" +
		"MimeType=" + appImageMime + ";\n"
}

// execQuote entrecomilla un programa para la línea Exec si hace falta (especificación de los .desktop).
func execQuote(s string) string {
	if !strings.ContainsAny(s, " \t\n\"'\\><~|&;$*?#()`") {
		return s
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`)
	return `"` + r.Replace(s) + `"`
}

// otherAppImageThumbnailer dice si en esas carpetas hay otro miniaturizador (no el de WLSelector) para los AppImage.
func otherAppImageThumbnailer(dirs []string) bool {
	for _, d := range dirs {
		files, _ := filepath.Glob(filepath.Join(d, "thumbnailers", "*.thumbnailer"))
		for _, f := range files {
			if filepath.Base(f) != thumbnailerFile && thumbnailerHandles(f, appImageMime) {
				return true
			}
		}
	}
	return false
}

// thumbnailerTryExec es el programa de la línea TryExec de un miniaturizador.
func thumbnailerTryExec(b []byte) string {
	for _, l := range strings.Split(string(b), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "TryExec="); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func isExecutable(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0
}

func thumbnailerHandles(file, mime string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "MimeType="); ok {
			for _, m := range strings.Split(v, ";") {
				if strings.TrimSpace(m) == mime {
					return true
				}
			}
		}
	}
	return false
}

// ensureThumbnailer deja el miniaturizador apuntando a este programa (si se movió la carpeta portable, se actualiza). Si
// ya hay otro para los AppImage, no se pone (y se quita el de WLSelector, para que no compitan).
func ensureThumbnailer() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if e, err := filepath.EvalSymlinks(exe); err == nil {
		exe = e
	}
	if strings.Contains(exe, string(filepath.Separator)+"go-build") { // `go run` o pruebas: un programa temporal
		return
	}
	if writeThumbnailer(dataHome(), systemDataDirs(), exe, sys.Portable() != "") {
		restartPcmanfmDesktop()
	}
}

// restartPcmanfmDesktop reinicia el escritorio de pcmanfm-qt (`pcmanfm-qt --desktop`) si está en marcha: solo lee los
// miniaturizadores al arrancar, y sin esto los AppImage del escritorio seguirían con el icono genérico hasta volver a
// entrar en la sesión. Se arranca igual que estaba (mismos argumentos y entorno). Solo pasa cuando cambia el
// miniaturizador (al instalar o al mover la carpeta portable).
func restartPcmanfmDesktop() {
	for _, pid := range sys.PidsOf("pcmanfm-qt") {
		args := sys.Cmdline(pid)
		if !slices.Contains(args, "--desktop") || !ownProcess(pid) {
			continue
		}
		exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
		if err != nil {
			continue
		}
		b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
		env := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
		cwd, _ := os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid))
		sys.Term(pid)
		if !sys.WaitFor(30, 100*time.Millisecond, func() bool { return !sys.Alive(pid) }) {
			continue // no se cerró: se deja como está
		}
		c := exec.Command(exe, args[1:]...)
		c.Env, c.Dir = env, cwd
		sys.Detach(c)
	}
}

// ownProcess dice si el proceso es de este usuario.
func ownProcess(pid int) bool {
	st, err := os.Stat(fmt.Sprintf("/proc/%d", pid))
	if err != nil {
		return false
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(s.Uid) == os.Getuid()
}

func systemDataDirs() []string {
	d := os.Getenv("XDG_DATA_DIRS")
	if d == "" {
		d = "/usr/local/share:/usr/share"
	}
	return filepath.SplitList(d)
}

// writeThumbnailer hace el trabajo de ensureThumbnailer con las carpetas dadas (para las pruebas). La versión portable
// no quita el de otro WLSelector que siga en el equipo (el instalado): al desconectar el pendrive, los iconos se perderían.
// Dice si dejó el archivo nuevo o cambiado.
func writeThumbnailer(home string, system []string, exe string, portable bool) bool {
	file := filepath.Join(home, "thumbnailers", thumbnailerFile)
	if otherAppImageThumbnailer(append([]string{home}, system...)) {
		os.Remove(file)
		return false
	}
	want := thumbnailerEntry(exe)
	b, err := os.ReadFile(file)
	if err == nil && string(b) == want {
		return false
	}
	if portable && err == nil {
		if prev := thumbnailerTryExec(b); prev != "" && prev != exe && isExecutable(prev) {
			return false
		}
	}
	if os.MkdirAll(filepath.Dir(file), 0o755) != nil || os.WriteFile(file+".tmp", []byte(want), 0o644) != nil {
		return false
	}
	return os.Rename(file+".tmp", file) == nil
}
