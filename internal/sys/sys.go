// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package sys reúne lo que todos los escritorios necesitan del sistema: carpetas XDG, procesos y archivos de estado.
package sys

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/LostXXI/wlselector/internal/backend"
)

// ── Carpetas ────────────────────────────────────────────────────────────────

func xdg(env, fallback string) string {
	if v := os.Getenv(env); v != "" {
		return v
	}
	if h := os.Getenv("HOME"); h != "" {
		return filepath.Join(h, fallback)
	}
	return "."
}

// ConfigHome es ~/.config, CacheHome ~/.cache y DataHome ~/.local/share (o sus variables XDG).
func ConfigHome() string { return xdg("XDG_CONFIG_HOME", ".config") }
func CacheHome() string  { return xdg("XDG_CACHE_HOME", ".cache") }
func DataHome() string   { return xdg("XDG_DATA_HOME", ".local/share") }

// ── Versión portable ────────────────────────────────────────────────────────
// Si junto a los programas hay un archivo llamado «portable», lo propio de WLSelector (ajustes, biblioteca, cachés,
// SteamCMD) se guarda en la carpeta «datos» de al lado y no en la carpeta personal. Lo que es del escritorio (fondo,
// arranque, atajos) sigue donde lo busca el escritorio.

// PortableMark es el nombre del archivo que marca la versión portable.
const PortableMark = "portable"

var portableExe = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir, err := Canonical(filepath.Dir(exe))
	if err != nil || !IsFile(filepath.Join(dir, PortableMark)) {
		return ""
	}
	return dir
})

// Portable es la carpeta de la versión portable, o "" si WLSelector está instalado. WLSELECTOR_PORTABLE=<carpeta> la
// simula (pruebas).
func Portable() string {
	if p := os.Getenv("WLSELECTOR_PORTABLE"); p != "" {
		if c, err := Canonical(p); err == nil {
			return c
		}
		return p
	}
	return portableExe()
}

// Name es el nombre de las carpetas, los programas y los identificadores de WLSelector.
const Name = "wlselector"

// ownBase es la carpeta XDG home (o datos/<sub> en la versión portable) donde va la de WLSelector.
func ownBase(home func() string, sub string) string {
	if p := Portable(); p != "" {
		return filepath.Join(p, "datos", sub)
	}
	return home()
}

// own es la carpeta de WLSelector dentro de la carpeta XDG home (o de datos/<sub> en la versión portable). La de NekoWall
// la muda MoveLegacy al arrancar cada programa (no aquí: las pruebas usan estas carpetas y no deben mover las reales).
func own(home func() string, sub string) string {
	return filepath.Join(ownBase(home, sub), Name)
}

// ConfigDir son los ajustes de WLSelector (~/.config/wlselector), DataDir sus datos (~/.local/share/wlselector: biblioteca,
// SteamCMD…) y CacheDir su caché (~/.cache/wlselector). En la versión portable, dentro de su carpeta «datos».
func ConfigDir() string { return own(ConfigHome, "config") }
func DataDir() string   { return own(DataHome, "share") }
func CacheDir() string  { return own(CacheHome, "cache") }

// QtSettingsHome es la carpeta base de los ajustes de la ventana (Qt los guarda en <base>/wlselector/wlselector.conf), o
// "" para la de siempre (~/.config).
func QtSettingsHome() string {
	if p := Portable(); p != "" {
		return filepath.Join(p, "datos", "config")
	}
	return ""
}

// ownEnv son las variables de entorno que WLSelector se pone a sí mismo (Qt, cachés de la versión portable): los
// programas del usuario que abre (gestor de archivos, navegador…) no las heredan.
var ownEnv []string

// SetOwnEnv pone una variable de entorno solo para WLSelector y sus procesos (no para los programas que abre).
func SetOwnEnv(key, value string) {
	os.Setenv(key, value)
	ownEnv = append(ownEnv, key)
}

// ExternalEnv es el entorno para un programa del usuario: el de WLSelector sin lo que puso SetOwnEnv.
func ExternalEnv() []string {
	return slices.DeleteFunc(os.Environ(), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return slices.Contains(ownEnv, k)
	})
}

// PortableCaches: en la versión portable, las cachés de Qt (QML compilado) y de la gráfica (sombreadores) van a su
// carpeta, no a ~/.cache. Se llama antes de arrancar Qt.
func PortableCaches() {
	if Portable() == "" {
		return
	}
	SetOwnEnv("QML_DISK_CACHE_PATH", filepath.Join(CacheDir(), "qmlcache"))
	SetOwnEnv("MESA_SHADER_CACHE_DIR", filepath.Join(CacheDir(), "sombreadores"))
	SetOwnEnv("__GL_SHADER_DISK_CACHE_PATH", filepath.Join(CacheDir(), "sombreadores"))
}

// RuntimeDir es la carpeta de sockets y pids de WLSelector ($XDG_RUNTIME_DIR/wlselector).
func RuntimeDir() string {
	d := os.Getenv("XDG_RUNTIME_DIR")
	if d == "" {
		d = os.TempDir()
	}
	return filepath.Join(d, Name)
}

// CurrentDesktopIs dice si XDG_CURRENT_DESKTOP (lista separada por «:») contiene ese nombre.
func CurrentDesktopIs(name string) bool {
	for _, p := range strings.Split(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
		if strings.EqualFold(p, name) {
			return true
		}
	}
	return false
}

// ── Archivos ────────────────────────────────────────────────────────────────

func IsFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

func IsDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func Exists(p string) bool { _, err := os.Stat(p); return err == nil }

// NotEmpty dice si es un archivo con algo dentro (los programas que fallan a veces dejan uno vacío).
func NotEmpty(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Size() > 0
}

// Canonical resuelve la ruta real (absoluta y sin enlaces simbólicos). Falla si no existe.
func Canonical(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// Fresh dice si out existe, no está vacío y es al menos tan reciente como src.
func Fresh(out, src string) bool {
	a, err1 := os.Stat(out)
	b, err2 := os.Stat(src)
	return err1 == nil && err2 == nil && a.Size() > 0 && !a.ModTime().Before(b.ModTime())
}

// ReadText devuelve el contenido, o "" si no se puede leer.
func ReadText(p string) string { b, _ := os.ReadFile(p); return string(b) }

// WriteIfChanged escribe solo si el contenido es distinto (los escritorios recargan al ver un cambio).
func WriteIfChanged(p, text string) error {
	if b, err := os.ReadFile(p); err == nil && string(b) == text {
		return nil
	}
	return os.WriteFile(p, []byte(text), 0o644)
}

// WriteAtomic escribe en un temporal y lo renombra: quien lo lea a la vez nunca lo ve a medias.
func WriteAtomic(p, text string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Lines separa en líneas (sin una vacía al final, y quitando el \r de Windows).
func Lines(s string) []string {
	if s == "" {
		return nil
	}
	ls := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i := range ls {
		ls[i] = strings.TrimSuffix(ls[i], "\r")
	}
	return ls
}

// LastLine es la última línea con texto de una salida (donde ffmpeg y curl dicen el motivo del fallo).
func LastLine(s, fallback string) string {
	ls := Lines(strings.TrimSpace(s))
	if len(ls) == 0 {
		return fallback
	}
	return ls[len(ls)-1]
}

// Reason es el motivo de un error de archivo sin repetir la operación ni la ruta («permission denied»).
func Reason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// ── Programas ───────────────────────────────────────────────────────────────

// Has dice si hay un programa con ese nombre en el PATH.
func Has(cmd string) bool {
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if IsFile(filepath.Join(d, cmd)) {
			return true
		}
	}
	return false
}

// AddUserBin añade ~/.local/bin al final del PATH si no está. Ahí quedan los programas instalados para el usuario (en
// Debian, matugen, que no está en sus repositorios), y la sesión gráfica no siempre la incluye: el ~/.profile de Debian
// solo la añade si la carpeta ya existía al iniciar sesión.
func AddUserBin() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	bin := filepath.Join(home, ".local", "bin")
	path := os.Getenv("PATH")
	if slices.Contains(filepath.SplitList(path), bin) {
		return
	}
	if path != "" {
		bin = path + string(os.PathListSeparator) + bin
	}
	os.Setenv("PATH", bin)
}

// Run ejecuta y devuelve la salida; si falla, un error con lo que dijo el programa.
func Run(cmd string, args ...string) (string, error) {
	out, errb, err := Exec(cmd, args...)
	if ExitedWithError(err) {
		return "", backend.ErrCommand(strings.Join(append([]string{cmd}, args...), " "), strings.TrimSpace(errb))
	}
	if err != nil {
		return "", backend.ErrCommand(cmd, err.Error())
	}
	return out, nil
}

// Runner ejecuta un programa; en las pruebas se sustituye para no necesitar el escritorio de verdad.
type Runner func(cmd string, args ...string) (stdout, stderr string, err error)

// Exec es el Runner de verdad.
func Exec(cmd string, args ...string) (string, string, error) {
	var out, errb bytes.Buffer
	c := exec.Command(cmd, args...)
	c.Stdout, c.Stderr = &out, &errb
	err := c.Run()
	return out.String(), errb.String(), err
}

// ExitedWithError dice si el programa se ejecutó pero terminó mal (y no que falte o no se pueda lanzar).
func ExitedWithError(err error) bool {
	var ee *exec.ExitError
	return errors.As(err, &ee)
}

// Output es la salida de un programa, acabe como acabe ("" si no está).
func Output(cmd string, args ...string) string {
	b, _ := exec.Command(cmd, args...).Output()
	return string(b)
}

// OK ejecuta sin mirar la salida y dice si terminó bien.
func OK(cmd string, args ...string) bool { return exec.Command(cmd, args...).Run() == nil }

// Detach lanza un programa que sigue vivo aunque se cierre WLSelector, y devuelve su pid.
func Detach(c *exec.Cmd) (int, error) {
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := c.Start(); err != nil {
		return 0, backend.ErrCommand(filepath.Base(c.Path), err.Error())
	}
	pid := c.Process.Pid
	go c.Wait() // si WLSelector sigue en marcha, no deja un proceso zombi
	return pid, nil
}

// RunBounded ejecuta como mucho durante limit; si no acaba, lo mata. Dice si terminó bien a tiempo.
func RunBounded(c *exec.Cmd, limit time.Duration) bool {
	if c.Start() != nil {
		return false
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		return err == nil
	case <-time.After(limit):
		c.Process.Kill()
		<-done
		return false
	}
}

// WaitFor comprueba cada step, como mucho tries veces, hasta que ok sea cierto.
func WaitFor(tries int, step time.Duration, ok func() bool) bool {
	for i := 0; i < tries; i++ {
		if ok() {
			return true
		}
		time.Sleep(step)
	}
	return false
}

// ── Procesos (/proc) ────────────────────────────────────────────────────────

// Pids son los procesos en marcha.
func Pids() []int {
	ents, _ := os.ReadDir("/proc")
	var out []int
	for _, e := range ents {
		if pid, err := strconv.Atoi(e.Name()); err == nil {
			out = append(out, pid)
		}
	}
	return out
}

// Cmdline son los argumentos de un proceso (vacío si ya no existe).
func Cmdline(pid int) []string {
	b, _ := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	s := strings.TrimRight(string(b), "\x00")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\x00")
}

// IsProgram dice si el proceso sigue vivo y su programa es name.
func IsProgram(pid int, name string) bool {
	a := Cmdline(pid)
	return len(a) > 0 && filepath.Base(a[0]) == name
}

// PidsOf son los procesos cuyo programa es name.
func PidsOf(name string) []int {
	var out []int
	for _, p := range Pids() {
		if IsProgram(p, name) {
			out = append(out, p)
		}
	}
	return out
}

// FirstRunning es el primero de esos programas que está en marcha, o "". Recorre los procesos una sola vez: se usa en
// cada orden para saber el escritorio.
func FirstRunning(names ...string) string {
	best := len(names)
	for _, p := range Pids() {
		if a := Cmdline(p); len(a) > 0 {
			if i := slices.Index(names[:best], filepath.Base(a[0])); i >= 0 {
				best = i
			}
		}
	}
	if best == len(names) {
		return ""
	}
	return names[best]
}

// ProcessNamed dice si hay un proceso con ese nombre (el de `pgrep -x`).
func ProcessNamed(name string) bool {
	for _, p := range Pids() {
		if strings.TrimSpace(ReadText("/proc/"+strconv.Itoa(p)+"/comm")) == name {
			return true
		}
	}
	return false
}

// Subcommand dice si el proceso es un WLSelector interno: su PRIMER argumento es exactamente sub (no basta con
// mencionarlo, como haría un `pgrep -f` en una terminal).
func Subcommand(pid int, sub string) bool {
	a := Cmdline(pid)
	return len(a) > 1 && a[1] == sub
}

// OtherRunning dice si hay otro proceso (no este) con ese subcomando.
func OtherRunning(sub string) bool {
	for _, p := range Pids() {
		if p != os.Getpid() && Subcommand(p, sub) {
			return true
		}
	}
	return false
}

func Term(pid int) { syscall.Kill(pid, syscall.SIGTERM) }

func Alive(pid int) bool { return Exists("/proc/" + strconv.Itoa(pid)) }

// ── Estado «clave=valor» ────────────────────────────────────────────────────

// State es un archivo de estado de ~/.config/wlselector (niri.conf, wlr.conf).
type State map[string]string

// ReadState lee el archivo; vacío si no existe.
func ReadState(path string) State {
	st := State{}
	for _, l := range Lines(ReadText(path)) {
		if k, v, ok := strings.Cut(l, "="); ok {
			st[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return st
}

// Keys devuelve, ordenadas, las claves que empiezan por prefix, sin él.
func (s State) Keys(prefix string) []string {
	var out []string
	for k := range s {
		if rest, ok := strings.CutPrefix(k, prefix); ok {
			out = append(out, rest)
		}
	}
	sort.Strings(out)
	return out
}

func (s State) Write(path string) error {
	var b strings.Builder
	for _, k := range s.Keys("") {
		b.WriteString(k + "=" + s[k] + "\n")
	}
	return WriteAtomic(path, b.String())
}
