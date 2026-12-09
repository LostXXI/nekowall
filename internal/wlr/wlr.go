// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package wlr pone los fondos en compositores wlroots (Wayfire, sway, labwc, Hyprland, river…).
//
//   - Pantallas: `wlr-randr --json`.
//   - Imágenes: si pcmanfm-qt está dibujando el escritorio (iconos), se le pone el fondo a él
//     (`pcmanfm-qt --set-wallpaper`): pinta su propio fondo opaco bajo los iconos, así que otro programa de fondos
//     quedaría tapado o taparía los iconos. Si no, awww (si está) o swaybg (uno por pantalla).
//   - Vídeos: un mpvpaper por pantalla, con un fotograma del vídeo debajo como imagen. Con pcmanfm-qt, su fondo
//     pasa a ser un SVG transparente en mosaico y el vídeo va en la capa «background», debajo: se ven SUS iconos y
//     el vídeo en movimiento. (Con un fondo de *color* transparente Wayfire deja de pedirle fotogramas al vídeo y
//     se congela; con el SVG en mosaico no.)
//   - Pausa: el vigilante `wlselector _wlr-video` mira las ventanas con lswt (protocolo foreign-toplevel).
//   - Estado: ~/.config/wlselector/wlr.conf. Al iniciar sesión, `wlselector _wlr-restore` vuelve a poner los fondos
//     (autostart XDG, y en Wayfire, sway y labwc sus propios archivos, con el atajo Meta+Alt+W).
package wlr

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/livefeed"
	"github.com/LostXXI/wlselector/internal/paper"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/rcfile"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Watcher es el subcomando interno del vigilante.
const Watcher = "_wlr-video"

func statePath() string { return filepath.Join(sys.ConfigDir(), "wlr.conf") }

// Backend es un compositor wlroots.
type Backend struct{}

// compositor es el compositor en uso (en minúsculas), o "".
func compositor() string {
	known := []string{"wayfire", "sway", "labwc", "hyprland", "river", "wlroots", "dwl", "cagebreak"}
	for _, p := range strings.Split(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")), ":") {
		if slices.Contains(known, p) {
			return p
		}
	}
	for _, v := range [][2]string{{"WAYFIRE_SOCKET", "wayfire"}, {"SWAYSOCK", "sway"},
		{"HYPRLAND_INSTANCE_SIGNATURE", "hyprland"}, {"LABWC_PID", "labwc"}} {
		if _, ok := os.LookupEnv(v[0]); ok {
			return v[1]
		}
	}
	// P. ej. abierto desde un escritorio lanzado con XDG_CURRENT_DESKTOP=LXQt: el compositor en marcha.
	return strings.ToLower(sys.FirstRunning("wayfire", "sway", "labwc", "Hyprland", "river", "dwl"))
}

func IsCurrentDesktop() bool {
	_, wayland := os.LookupEnv("WAYLAND_DISPLAY")
	return wayland && compositor() != ""
}

func (Backend) Name() string { return "wlroots" }

// LiveScenes: las escenas se ven en vivo con mpvpaper, como los vídeos (ver internal/livefeed).
func (Backend) LiveScenes() bool { return VideoAvailable() }

func (Backend) Capabilities() backend.Capabilities {
	// Con pcmanfm-qt hay un solo fondo para todas las pantallas.
	return backend.Capabilities{Static: true, Video: VideoAvailable(), PerMonitor: !PcmanfmDesktop(), PauseVideo: sys.Has("lswt")}
}

// VideoAvailable dice si está mpvpaper.
func VideoAvailable() bool { return sys.Has("mpvpaper") }

// parseOutputs lee `wlr-randr --json`. Solo pantallas encendidas; la primera (de izquierda a derecha) es la principal.
func parseOutputs(text string) []backend.Monitor {
	v, _ := jsonv.Parse([]byte(text))
	var mons []backend.Monitor
	for _, o := range v.List() {
		name, ok := o.Get("name").Str()
		if !ok || !o.Get("enabled").BoolOr(true) {
			continue
		}
		for _, m := range o.Get("modes").List() {
			if !m.Get("current").BoolOr(false) {
				continue
			}
			w, h := m.Get("width").Int(), m.Get("height").Int()
			if t := o.Get("transform").StrOr("normal"); strings.Contains(t, "90") || strings.Contains(t, "270") {
				w, h = h, w
			}
			pos := o.Get("position")
			mons = append(mons, backend.Monitor{Name: name, X: pos.Get("x").Int(), Y: pos.Get("y").Int(), Width: w, Height: h})
			break
		}
	}
	return backend.LeftToRight(mons)
}

func (Backend) Monitors() []backend.Monitor {
	out, _ := sys.Run("wlr-randr", "--json")
	return parseOutputs(out)
}

// setImage pone una imagen en targets; all = esas son todas las pantallas.
func setImage(path string, targets []string, all bool, st sys.State) error {
	if PcmanfmDesktop() {
		// pcmanfm-qt tiene un solo fondo para todas las pantallas (por línea de órdenes).
		return PcmanfmSetWallpaper(path, "zoom")
	}
	if sys.Has("awww") {
		if all {
			targets = nil
		}
		return paper.Awww(path, targets)
	}
	if !sys.Has("swaybg") {
		return backend.ErrUnavailable("falta swaybg (o awww) para poner imágenes de fondo")
	}
	for _, t := range targets {
		paper.Kill(st, "bg."+t, "swaybg")
		pid, err := sys.Detach(exec.Command("swaybg", "-o", t, "-m", "fill", "-i", path))
		if err != nil {
			return err
		}
		st["bg."+t] = strconv.Itoa(pid)
	}
	return nil
}

func startVideo(m backend.Monitor, video string, st sys.State) error {
	if !VideoAvailable() {
		return backend.ErrUnavailable("falta mpvpaper para los fondos de vídeo (en Arch/Artix está en AUR: yay -S mpvpaper)")
	}
	// Con pcmanfm-qt (iconos): su fondo se vuelve transparente y el vídeo va debajo, así se ven sus iconos.
	if PcmanfmDesktop() {
		svg, err := transparentSVG()
		if err != nil {
			return err
		}
		if err := PcmanfmSetWallpaper(svg, "tile"); err != nil {
			return err
		}
	}
	// labwc abre su menú con los clics sobre el escritorio: allí la escena va sin ratón.
	return paper.StartVideo("background", m, video, st, compositor() != "labwc")
}

// stillUnder pone un fotograma del vídeo como imagen debajo de él. Con pcmanfm-qt no: iría en SU fondo y taparía
// el vídeo.
func stillUnder(video string, targets []string, all bool, st sys.State) {
	if PcmanfmDesktop() {
		return
	}
	if f := pause.StillFrame(video); f != "" {
		setImage(f, targets, all, st)
	}
}

// Restore vuelve a poner los fondos guardados al iniciar sesión (swaybg y mpvpaper no se recuerdan solos) y dice
// cuántos.
func (b Backend) Restore() (int, error) {
	st, n := sys.ReadState(statePath()), 0
	var videos []string
	mons := b.Monitors()
	for _, s := range paper.SavedOn(st, mons) {
		one := []string{s.Monitor}
		var err error
		if livefeed.Moving(s.Path) {
			stillUnder(s.Path, one, false, st)
			if err = startVideo(paper.MonitorNamed(mons, s.Monitor), s.Path, st); err == nil {
				videos = append(videos, s.Monitor)
			}
		} else {
			err = setImage(s.Path, one, false, st)
		}
		if err == nil {
			n++
		}
	}
	if err := st.Write(statePath()); err != nil {
		return n, err
	}
	if len(videos) > 0 {
		raisePcmanfmDesktop(videos)
	}
	if len(st.Keys("pid.")) > 0 {
		spawnWatcher()
	}
	return n, nil
}

func (b Backend) Apply(w *backend.Wallpaper, monitor string) error {
	if !sys.IsFile(w.Path) {
		return backend.ErrNotFound(w.Path)
	}
	mons := b.Monitors()
	if len(mons) == 0 {
		return backend.ErrUnavailable("no puedo leer las pantallas (instala wlr-randr)")
	}
	if PcmanfmDesktop() {
		monitor = ""
	}
	targets, err := backend.Targets(monitor, mons)
	if err != nil {
		return err
	}
	all := monitor == ""
	st := sys.ReadState(statePath())
	if w.Kind == backend.Static {
		for _, t := range targets {
			paper.StopVideo(t, st)
		}
		if err := setImage(w.Path, targets, all, st); err != nil {
			return err
		}
	} else {
		stillUnder(w.Path, targets, all, st)
		for _, t := range targets {
			if err := startVideo(paper.MonitorNamed(mons, t), w.Path, st); err != nil {
				return err
			}
		}
		raisePcmanfmDesktop(targets)
	}
	for _, t := range targets {
		st["mon."+t] = w.Path
	}
	if err := st.Write(statePath()); err != nil {
		return err
	}
	if w.Kind == backend.Video || w.Kind == backend.Scene {
		spawnWatcher()
	}
	if exe, err := os.Executable(); err == nil && !sys.Trial() { // modo prueba de la portable: solo esta sesión
		writeAutostart(exe, st["gui"])
	}
	return nil
}

func (b Backend) Current(monitor string) (*backend.Wallpaper, error) {
	if monitor == "" {
		monitor = backend.PrimaryName(b.Monitors())
	}
	return backend.FromPath(sys.ReadState(statePath())["mon."+monitor]), nil
}

// ── Arranque y atajo ────────────────────────────────────────────────────────

// writeAutostart: arranque al iniciar sesión (XDG y, en Wayfire, `[autostart]`) y atajo Meta+Alt+W (en Wayfire).
func writeAutostart(cli, gui string) error {
	auto := filepath.Join(sys.ConfigHome(), "autostart")
	if err := os.MkdirAll(auto, 0o755); err != nil {
		return err
	}
	desktop := "[Desktop Entry]\nType=Application\nName=WLSelector (fondo de pantalla)\nExec=\"" + cli + "\" _wlr-restore\n" +
		"NoDisplay=true\nX-GNOME-Autostart-enabled=true\n"
	if err := sys.WriteIfChanged(filepath.Join(auto, "wlselector-fondo.desktop"), desktop); err != nil {
		return err
	}
	if m := current(); m != nil {
		hud := ""
		if gui != "" {
			hud = rcfile.Quote(gui) + " --hud"
		}
		return m.Ensure(rcfile.Quote(cli)+" _wlr-restore", hud)
	}
	// Wayfire no lee el autostart XDG: su propio wayfire.ini.
	ini := wayfireIni()
	if compositor() != "wayfire" && !sys.IsFile(ini) {
		return nil
	}
	text := rcfile.IniSet(sys.ReadText(ini), "autostart", "wlselector", cli+" _wlr-restore")
	if gui != "" {
		text = rcfile.IniSet(text, "command", "binding_wlselector", "<super> <alt> KEY_W")
		text = rcfile.IniSet(text, "command", "command_wlselector", gui+" --hud")
	}
	return sys.WriteIfChanged(ini, text)
}

// managers son los compositores que no leen el autostart XDG y tienen un archivo propio.
var managers = []rcfile.Manager{
	{Process: "sway", Reload: []string{"swaymsg", "reload"}, Edits: func(restore, hud string) []rcfile.Edit {
		return []rcfile.Edit{{File: filepath.Join(sys.ConfigHome(), "sway/config"), System: "/etc/sway/config", Open: "#",
			Body: rcfile.Keys("exec "+restore, hud, func(hud string) string { return "bindsym Mod4+Mod1+w exec " + hud })}}
	}},
	// Hyprland: si aún no tiene configuración se parte de su ejemplo (si no, el usuario se quedaría sin sus atajos: el
	// suyo solo se crea cuando el archivo no existe). Lo relee solo al cambiar; «hyprctl reload» por si acaso.
	{Process: "hyprland", Reload: []string{"hyprctl", "reload"}, Edits: hyprlandEdits},
	{Process: "labwc", Reload: []string{"pkill", "-HUP", "-x", "labwc"}, Edits: func(restore, hud string) []rcfile.Edit {
		dir := filepath.Join(sys.ConfigHome(), "labwc")
		out := []rcfile.Edit{{File: filepath.Join(dir, "autostart"), Open: "#", Body: restore + " &"}}
		if hud != "" {
			out = append(out, rcfile.Edit{File: filepath.Join(dir, "rc.xml"), Before: "</keyboard>", Open: "<!--", Close: "-->",
				Start: "<?xml version=\"1.0\"?>\n<labwc_config>\n  <keyboard>\n    <default />\n  </keyboard>\n</labwc_config>\n", // <default />: sus atajos de siempre
				Body:  `    <keybind key="W-A-w"><action name="Execute" command="` + rcfile.XML(hud) + `" /></keybind>`})
		}
		return out
	}},
}

// hyprlandEdits: en las versiones nuevas (0.57 en Arch, 2026) la configuración es Lua (hyprland.lua); antes,
// hyprland.conf (hyprlang).
func hyprlandEdits(restore, hud string) []rcfile.Edit {
	dir := filepath.Join(sys.ConfigHome(), "hypr")
	if sys.IsFile(filepath.Join(dir, "hyprland.lua")) || !sys.IsFile(filepath.Join(dir, "hyprland.conf")) && sys.IsFile("/usr/share/hypr/hyprland.lua") {
		lua := func(s string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"` }
		return []rcfile.Edit{{File: filepath.Join(dir, "hyprland.lua"), System: "/usr/share/hypr/hyprland.lua", Open: "--",
			Body: rcfile.Keys(`hl.on("hyprland.start", function () hl.exec_cmd(`+lua(restore)+`) end)`, hud,
				func(hud string) string { return `hl.bind("SUPER + ALT + W", hl.dsp.exec_cmd(` + lua(hud) + `))` })}}
	}
	return []rcfile.Edit{{File: filepath.Join(dir, "hyprland.conf"), System: "/usr/share/hypr/hyprland.conf", Open: "#",
		Body: rcfile.Keys("exec-once = "+restore, hud, func(hud string) string { return "bind = SUPER ALT, W, exec, " + hud })}}
}

// Unregister quita el arranque y el atajo de esos compositores (los demás archivos los limpia install.sh).
func Unregister() error { return rcfile.Remove(managers) }

// current es el compositor en uso, si está en esa lista.
func current() *rcfile.Manager {
	for i := range managers {
		if managers[i].Process == compositor() {
			return &managers[i]
		}
	}
	return nil
}

func wayfireIni() string { return filepath.Join(sys.ConfigHome(), "wayfire.ini") }

// RegisterShortcut guarda la ruta de wlselector-gui (para el atajo) y escribe el arranque y el atajo.
func RegisterShortcut(cli, gui string) (string, error) {
	st := sys.ReadState(statePath())
	st["gui"] = gui
	if err := st.Write(statePath()); err != nil {
		return "", err
	}
	if err := writeAutostart(cli, gui); err != nil {
		return "", err
	}
	if m := current(); m != nil {
		files, err := m.Register(rcfile.Quote(cli)+" _wlr-restore", rcfile.Quote(gui)+" --hud")
		return "Atajo Meta+Alt+W registrado en " + files, err
	}
	if c := compositor(); c != "wayfire" && c != "" {
		return fmt.Sprintf("En %s añade el atajo a mano: Meta+Alt+W → \"%s\" --hud (ver docs/DETALLES.md)", c, gui), nil
	}
	return "Atajo Meta+Alt+W registrado en ~/.config/wayfire.ini (Wayfire lo aplica al momento)", nil
}

// ── Pausa del vídeo (lswt) ──────────────────────────────────────────────────

func LoadSettings() pause.Settings        { return pause.LoadFile(statePath()) }
func SaveSettings(s pause.Settings) error { return pause.SaveFile(statePath(), s) }

// toplevel es una ventana según lswt.
type toplevel struct {
	big, active, minimized bool
	outputs                []string
}

// parseToplevels lee `lswt -j`. Acepta una lista o un objeto con `toplevels`.
func parseToplevels(text string) []toplevel {
	v, _ := jsonv.Parse([]byte(text))
	if t := v.Get("toplevels"); t.IsList() {
		v = t
	}
	var out []toplevel
	for _, t := range v.List() {
		is := func(k string) bool { return t.Get(k).BoolOr(false) }
		w := toplevel{big: is("maximized") || is("fullscreen"), active: is("activated"), minimized: is("minimized")}
		for _, o := range t.Get("outputs").List() {
			if s, ok := o.Str(); ok {
				w.outputs = append(w.outputs, s)
			}
		}
		out = append(out, w)
	}
	return out
}

// shouldPause decide si pausar el vídeo de la pantalla m. Las ventanas sin pantalla conocida cuentan en todas.
func shouldPause(mode int, wins []toplevel, m string) bool {
	if mode == pause.Never {
		return false
	}
	for _, w := range wins {
		if w.minimized || len(w.outputs) > 0 && !slices.Contains(w.outputs, m) {
			continue
		}
		if mode == pause.WhenVisible || mode == pause.WhenActive && w.active || mode == pause.WhenBig && w.big {
			return true
		}
	}
	return false
}

func spawnWatcher() {
	if sys.Has("lswt") {
		paper.SpawnWatcher(Watcher)
	}
}

// RunWatcher es `wlselector _wlr-video`: pausa y reanuda cada vídeo según las ventanas.
func RunWatcher() {
	paper.Watch(statePath(), func(monitors []string, s pause.Settings) map[string]bool {
		low := s.LowBattery()
		out, _ := sys.Run("lswt", "-j")
		wins := parseToplevels(out)
		want := map[string]bool{}
		for _, m := range monitors {
			want[m] = low || shouldPause(s.Mode, wins, m)
		}
		return want
	})
}
