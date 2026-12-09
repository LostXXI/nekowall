// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Modo prueba de la versión portable (ver sys.Trial): antes del primer fondo se guarda cómo estaba el escritorio en un
// script que lo deja igual. Lo ejecuta un arranque de un solo uso al iniciar la próxima sesión, o EndTrial al cerrar
// WLSelector con «Quitar el fondo». El script se borra a sí mismo y a su arranque.

const trialLoginKey = "wlselector_prueba"

// undoTag precede en el script a la orden que quita el arranque de un solo uso del compositor.
const undoTag = "# quitar el arranque de un solo uso del compositor:"

// TrialActive dice si hay un fondo de prueba puesto (y su script esperando).
func TrialActive() bool { return activeTrialScript() != "" }

// activeTrialScript es el script de la prueba en marcha: el que se ejecuta al iniciar sesión o el de solo esta sesión.
func activeTrialScript() string {
	oldScript, oldSession := sys.LegacyTrialScripts() // los de una portable de cuando se llamaba NekoWall
	for _, f := range []string{sys.TrialScript(), oldScript} {
		if sys.IsFile(f) {
			return f
		}
	}
	f := sys.TrialSessionScript()
	if !sys.IsFile(f) {
		if f = oldSession; !sys.IsFile(f) {
			return ""
		}
	}
	// La carpeta de la sesión solo se vacía cuando el usuario no tiene ninguna abierta (una por SSH la mantiene): si el
	// script es de otra sesión gráfica, esa prueba ya terminó.
	for _, l := range sys.Lines(sys.ReadText(f)) {
		if id, ok := strings.CutPrefix(l, sessionTag); ok && id != os.Getenv("XDG_SESSION_ID") && os.Getenv("XDG_SESSION_ID") != "" {
			os.Remove(f)
			return ""
		}
	}
	return f
}

// sessionTag apunta en el script de solo esta sesión de qué sesión es.
const sessionTag = "# sesión: "

// trialMark (en la carpeta de la portable) dice que WLSelector apuntó fondos de prueba en su estado. Si está y el script
// ya no, el escritorio volvió a como estaba (al iniciar sesión, quizá sin el pendrive): ese estado sobra.
func trialMark() string { return filepath.Join(sys.ConfigDir(), "prueba-puesta") }

// settleTrial olvida los fondos de una prueba que ya terminó, para no mostrarlos como puestos.
func (s *Service) settleTrial() {
	if sys.Portable() == "" || !sys.IsFile(trialMark()) || TrialActive() {
		return
	}
	if st, ok := s.Backend.(backend.Stopper); ok {
		st.StopAll()
	}
	os.Remove(trialMark())
}

// prepareTrial guarda cómo está el escritorio antes del primer fondo de prueba. Si ya hay un script, se deja: guarda el
// escritorio de antes de la prueba, no el fondo de prueba anterior.
func (s *Service) prepareTrial() error {
	s.settleTrial()
	if !sys.Trial() || TrialActive() {
		return nil
	}
	body := ""
	if sn, ok := s.Backend.(backend.Snapshotter); ok {
		var err error
		if body, err = sn.RestoreScript(); err != nil {
			return err
		}
	}
	if err := writeTrialScript(body, s.Backend); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(trialMark()), 0o755); err != nil {
		return err
	}
	return os.WriteFile(trialMark(), []byte(sys.TrialScript()+"\n"), 0o644)
}

// writeTrialScript escribe el script y su arranque de un solo uso.
func writeTrialScript(body string, b backend.Backend) error {
	if strings.TrimSpace(body) == "" {
		// Nada que restaurar al iniciar sesión: ni arranque ni orden de inicio; el script solo marca la prueba.
		script := sys.TrialSessionScript()
		if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
			return err
		}
		text := "#!/bin/sh\n# WLSelector (versión portable): fondo de prueba de esta sesión; al cerrarla desaparece solo.\n"
		if id := os.Getenv("XDG_SESSION_ID"); id != "" {
			text += sessionTag + id + "\n"
		}
		return os.WriteFile(script, []byte(text+"rm -f "+sys.ShellQuote(script)+"\n"), 0o755)
	}
	dir, script, auto := sys.TrialDir(), sys.TrialScript(), sys.TrialAutostart()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	undo := ""
	if lr, ok := b.(backend.LoginRunner); ok {
		var err error
		if undo, err = lr.AddLoginCommand(trialLoginKey, "sh "+sys.ShellQuote(script)); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(auto), 0o755); err != nil {
		return err
	}
	desktop := "[Desktop Entry]\nType=Application\nName=WLSelector (deja el fondo como estaba)\n" +
		"Comment=Lo creó la versión portable de WLSelector al probar un fondo; se borra solo\n" +
		"Exec=sh " + desktopExecQuote(script) + "\nNoDisplay=true\nX-GNOME-Autostart-enabled=true\n"
	if err := os.WriteFile(auto, []byte(desktop), 0o644); err != nil {
		return err
	}
	text := "#!/bin/sh\n" +
		"# WLSelector (versión portable): deja el fondo del escritorio como estaba antes de probar WLSelector.\n" +
		"# Se ejecuta una vez (al iniciar sesión o al quitar el fondo de prueba) y se borra.\n" +
		"rm -f " + sys.ShellQuote(auto) + "\n"
	if undo != "" {
		text += undoTag + "\n" + undo + "\n"
	}
	if body != "" {
		text += body + "\n"
	}
	text += "rm -rf " + sys.ShellQuote(dir) + "\n"
	return os.WriteFile(script, []byte(text), 0o755)
}

// desktopExecQuote entrecomilla un argumento de la línea Exec de un .desktop.
func desktopExecQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(s) + `"`
}

// EndTrial quita el fondo de prueba ahora: cierra los vídeos de WLSelector y deja el escritorio como estaba.
func (s *Service) EndTrial() error {
	if st, ok := s.Backend.(backend.Stopper); ok {
		st.StopAll()
	}
	os.Remove(trialMark())
	if !TrialActive() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	script := activeTrialScript()
	out, err := exec.CommandContext(ctx, "sh", script).CombinedOutput()
	// Las partes del script siguen aunque una falle (se borra igual); la que falla lo dice con «no dejó el fondo».
	if err != nil || strings.Contains(string(out), "no dejó el fondo como estaba") {
		return backend.ErrCommand("sh "+script, strings.TrimSpace(string(out)))
	}
	return nil
}

// CancelTrial olvida el fondo de prueba sin tocar el escritorio (al activar «Mantener el fondo al iniciar sesión»):
// quita el script y su arranque.
func CancelTrial() {
	text := sys.ReadText(sys.TrialScript())
	os.Remove(sys.TrialAutostart())
	// La orden que quita el arranque del compositor (Wayfire, niri) va en la línea que sigue a undoTag.
	lines := sys.Lines(text)
	for i, l := range lines {
		if l == undoTag && i+1 < len(lines) {
			exec.Command("sh", "-c", lines[i+1]).Run()
		}
	}
	os.RemoveAll(sys.TrialDir())
	os.Remove(sys.TrialSessionScript())
	os.Remove(trialMark())
}

// OtherManagers son los otros programas de fondos en marcha (se pelean con WLSelector por el fondo): sus nombres.
func OtherManagers() []string {
	known := []struct{ name, exe string }{
		{"Waywallen", "waywallen"}, {"swww", "swww-daemon"}, {"wpaperd", "wpaperd"}, {"hyprpaper", "hyprpaper"},
		{"linux-wallpaperengine", "linux-wallpaperengine"}, {"Variety", "variety"}, {"Komorebi", "komorebi"},
	}
	var out []string
	seen := map[string]bool{}
	own := sys.RuntimeDir()
	for _, pid := range sys.Pids() {
		args := sys.Cmdline(pid)
		if len(args) == 0 {
			continue
		}
		base := strings.ToLower(filepath.Base(args[0]))
		line := strings.ToLower(strings.Join(args, " "))
		for _, k := range known {
			// Waywallen suele ser una AppImage (Waywallen-x86_64.AppImage): se busca en toda la línea.
			if (base == k.exe || k.exe == "waywallen" && strings.Contains(line, k.exe)) && !seen[k.name] {
				seen[k.name] = true
				out = append(out, k.name)
			}
		}
		// Un mpvpaper que no abrió WLSelector (los suyos llevan su socket).
		if base == "mpvpaper" && !strings.Contains(line, own) && !strings.Contains(line, sys.Name) &&
			!strings.Contains(line, sys.LegacyName) && !seen["mpvpaper"] {
			seen["mpvpaper"] = true
			out = append(out, "mpvpaper")
		}
	}
	return out
}

// TrialStatus es lo que la ventana necesita saber del modo prueba.
type TrialStatus struct {
	Portable bool     `json:"portable"`
	Trial    bool     `json:"trial"`  // los fondos que se pongan son de prueba
	Keep     bool     `json:"keep"`   // «Mantener el fondo al iniciar sesión»
	Active   bool     `json:"active"` // hay un fondo de prueba puesto
	Others   []string `json:"others"` // otros programas de fondos en marcha
}

func TrialInfo() TrialStatus {
	p := sys.Portable() != ""
	others := OtherManagers()
	if others == nil {
		others = []string{}
	}
	return TrialStatus{Portable: p, Trial: sys.Trial(), Keep: p && !sys.Trial(), Active: TrialActive(), Others: others}
}

// SetTrialKeep activa o desactiva «Mantener el fondo al iniciar sesión». Al activarlo, el fondo de prueba se queda: se
// olvida el script y se vuelve a poner el fondo actual para que el escritorio apunte el arranque.
func (s *Service) SetTrialKeep(on bool) error {
	file := sys.TrialKeepFile()
	if !on {
		if forget, ok := s.Backend.(interface{ ForgetSession() }); ok {
			forget.ForgetSession()
		}
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(file, []byte("WLSelector portable: los fondos se quedan al iniciar sesión\n"), 0o644); err != nil {
		return err
	}
	if !TrialActive() {
		return nil
	}
	CancelTrial()
	st, err := s.Status()
	if err != nil {
		return err
	}
	if len(st.Monitors) == 0 && st.Current != nil {
		return s.Backend.Apply(st.Current, "")
	}
	for _, m := range st.Monitors {
		if m.Current != nil && sys.IsFile(m.Current.Path) {
			if err := s.Backend.Apply(m.Current, m.Name); err != nil {
				return err
			}
		}
	}
	return nil
}

// originalKey: el fondo original es de cada equipo (la portable se usa en varios).
func originalKey() string {
	if sys.Portable() != "" {
		if id := sys.MachineID(); id != "" {
			return keyOriginal + "#" + id
		}
	}
	return keyOriginal
}
