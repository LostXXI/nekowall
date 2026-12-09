// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package x11 pone los fondos en los escritorios X11 que no son KDE ni MATE: XFCE, LXQt y los gestores de ventanas (i3,
// Openbox, IceWM, JWM, bspwm, Fluxbox…).
//
//   - Imágenes: se le pide al programa que dibuja el escritorio (xfdesktop, pcmanfm-qt o pcmanfm). Si no hay ninguno, se
//     ponen en la ventana raíz, recortadas a cada pantalla.
//   - Vídeos: los de internal/xvideo (xwinwrap + mpv), encima del escritorio o, si no hay, debajo de todo.
//   - Al iniciar sesión, `wlselector _x11-restore` vuelve a poner lo que no se recuerda solo (ver session.go).
package x11

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/wlr"
	"github.com/LostXXI/wlselector/internal/xvideo"
	"github.com/LostXXI/wlselector/internal/xwin"
)

// Watcher es el subcomando interno del vigilante de los vídeos.
const Watcher = "_x11-video"

// Backend es uno de esos escritorios: «xfce», «lxqt» o «x11» (los demás).
type Backend struct{ name string }

// IsCurrentDesktop: una sesión X11 que no es de un escritorio con su propia forma de poner el fondo.
func IsCurrentDesktop() bool {
	return os.Getenv("DISPLAY") != "" && os.Getenv("WAYLAND_DISPLAY") == "" &&
		!slices.ContainsFunc([]string{"KDE", "MATE", "GNOME", "X-Cinnamon", "Cinnamon", "Unity", "Budgie", "Deepin"}, sys.CurrentDesktopIs)
}

// New es el escritorio actual, o ese si name no es "".
func New(name string) Backend {
	switch {
	case name != "":
	case sys.CurrentDesktopIs("XFCE"):
		name = "xfce"
	case sys.CurrentDesktopIs("LXQt"):
		name = "lxqt"
	default:
		name = "x11"
	}
	return Backend{name}
}

func conf() xvideo.Conf { return xvideo.UserConf("x11.conf") }

func LoadSettings() pause.Settings        { return conf().Settings() }
func SaveSettings(s pause.Settings) error { return conf().SaveSettings(s) }

func (b Backend) Name() string { return b.name }

// VideoAvailable dice si están mpv y xwinwrap.
func (Backend) VideoAvailable() bool { return sys.Has("mpv") && sys.Has("xwinwrap") }

// LiveScenes: las escenas se ven en vivo con el mismo mpv que los vídeos (ver internal/livefeed).
func (b Backend) LiveScenes() bool { return b.VideoAvailable() }

func (b Backend) Capabilities() backend.Capabilities {
	v := b.VideoAvailable()
	return backend.Capabilities{Static: true, Video: v, PerMonitor: true, PauseVideo: v}
}

func (Backend) Monitors() []backend.Monitor { return xvideo.Monitors() }

func (b Backend) host() *xvideo.Host {
	above := func(own []string) {
		if xwin.Covered(numbers(own)) {
			xvideo.Raise(own)
		}
	}
	return &xvideo.Host{
		Watcher: Watcher,
		Conf:    conf(),
		Window: func() []string {
			// Encima del escritorio (siendo también de ese tipo, «Mostrar escritorio» no lo oculta) o, si nadie lo dibuja, una
			// ventana que el gestor no ve, debajo de todas: los de mosaico (i3, bspwm) la tratarían como una más.
			// (Encima del escritorio sin -b: con él quedaría también encima de los iconos de WLSelector.)
			if b.name != "x11" || xwin.DesktopDrawn() {
				return []string{"-fdt"}
			}
			return []string{"-b", "-ov"}
		},
		KeepAbove: above,
		Restacked: above,
		Render:    func(mons []backend.Monitor) { b.render(b.assignments(mons), mons) },
	}
}

func numbers(ids []string) (out []uint32) {
	for _, id := range ids {
		if n, err := strconv.ParseUint(id, 0, 32); err == nil {
			out = append(out, uint32(n))
		}
	}
	return
}

// RunWatcher es `wlselector _x11-video`.
func RunWatcher() error { return New("").host().Run("") }

// TogglePeek alterna «mostrar escritorio».
func TogglePeek() (bool, error) { return New("").host().TogglePeek() }

// assignments es el fondo de cada pantalla; las que aún no tienen, el que muestra el escritorio.
func (b Backend) assignments(mons []backend.Monitor) xvideo.Assignments {
	a := conf().Assignments()
	if a.Missing(mons) {
		now := ""
		if b.name == "xfce" {
			now = xfceCurrent()
		}
		a.Fill(mons, now)
	}
	return a
}

// render pone la imagen de cada pantalla (un fotograma donde vaya vídeo).
func (b Backend) render(a xvideo.Assignments, mons []backend.Monitor) error {
	stills := xvideo.Stills(a, mons)
	if len(stills) == 0 {
		return nil
	}
	switch drawer() {
	case "xfdesktop":
		return xfceSet(stills)
	case "pcmanfm-qt", "pcmanfm":
		file := stills[0].Path
		// Un solo fondo para todas las pantallas: se compone uno del tamaño de todas juntas.
		if len(mons) > 1 {
			if file = xvideo.Compose(stills, mons); file == "" {
				return backend.ErrCommand("ffmpeg (componer el fondo de varias pantallas)", "no se pudo crear la imagen; ¿está instalado ffmpeg?")
			}
		}
		if drawer() == "pcmanfm" {
			_, err := sys.Run("pcmanfm", "--set-wallpaper="+file, "--wallpaper-mode="+map[bool]string{true: "crop", false: "stretch"}[len(mons) == 1])
			return err
		}
		return wlr.PcmanfmSetWallpaper(file, map[bool]string{true: "zoom", false: "stretch"}[len(mons) == 1])
	}
	w, h := xwin.Size()
	if w == 0 {
		return backend.ErrUnavailable("no se pudo hablar con la pantalla (X11)")
	}
	pixels, err := xvideo.Pixels(stills, w, h)
	if err == nil {
		_, err = xwin.SetBackground(pixels, w, h)
	}
	return err
}

// drawer es el programa que dibuja el escritorio: xfdesktop, pcmanfm-qt, pcmanfm o "".
func drawer() string {
	if sys.ProcessNamed("xfdesktop") {
		return "xfdesktop"
	}
	if wlr.PcmanfmDesktop() {
		return "pcmanfm-qt"
	}
	for _, p := range sys.PidsOf("pcmanfm") {
		if slices.Contains(sys.Cmdline(p), "--desktop") {
			return "pcmanfm"
		}
	}
	return ""
}

func (b Backend) Apply(w *backend.Wallpaper, monitor string) error {
	if (w.Kind == backend.Video || w.Kind == backend.Scene) && !b.VideoAvailable() {
		return backend.ErrUnsupported("para fondos de vídeo instala `mpv` y `xwinwrap` (xbps-install mpv xwinwrap)")
	}
	if !sys.IsFile(w.Path) {
		return backend.ErrNotFound(w.Path)
	}
	mons := b.Monitors()
	targets, err := backend.Targets(monitor, mons)
	if err != nil {
		return err
	}
	a := b.assignments(mons)
	for _, t := range targets {
		a[t] = w.Path
	}
	// Primero la imagen (si en algún instante se ve, ya es la nueva) y luego el estado, que mueve al vigilante.
	if err := b.render(a, mons); err != nil {
		return err
	}
	if err := conf().SaveAssignments(a); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if a.HasVideo(mons) {
		if err := b.host().Start(exe); err != nil {
			return err
		}
	} else {
		b.host().Stop()
	}
	if sys.Trial() { // modo prueba de la portable: solo esta sesión
		return nil
	}
	return b.startup(exe)
}

func (b Backend) Current(monitor string) (*backend.Wallpaper, error) {
	mons := b.Monitors()
	if monitor == "" {
		monitor = backend.PrimaryName(mons)
	}
	return backend.FromPath(b.assignments(mons)[monitor]), nil
}

// Restore es `wlselector _x11-restore`, al iniciar sesión: la imagen (si no la recuerda el escritorio), los vídeos y los
// iconos de WLSelector.
func Restore() error {
	if !IsCurrentDesktop() {
		return nil
	}
	// Algunas sesiones lo lanzan dos veces (su archivo de inicio y el autostart): de una en una.
	if f, err := os.OpenFile(filepath.Join(sys.RuntimeDir(), "x11-restore.lock"), os.O_CREATE|os.O_RDWR, 0o600); err == nil {
		defer f.Close()
		syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	}
	b := New("")
	mons := b.Monitors()
	a := conf().Assignments()
	if len(a) > 0 {
		a.Fill(mons, "")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	// (Con los de LXQt lo hace su autostart: sustituyen al escritorio de pcmanfm-qt.)
	if DesktopIconsEnabled() && !wlr.DesktopIconsEnabled() && len(ourIcons()) == 0 {
		if gui, _ := conf().Get("gui"); gui != "" {
			sys.Detach(exec.Command(gui, "--desktop"))
		}
	}
	// XFCE y LXQt recuerdan su imagen (salvo que WLSelector haya sustituido al escritorio).
	root := b.name == "x11" || b.name == "lxqt" && DesktopIconsEnabled()
	if root {
		if err := b.render(a, mons); err != nil {
			return err
		}
	}
	if a.HasVideo(mons) && b.VideoAvailable() {
		for range 2 { // dos veces: el de la sesión anterior puede estar aún cerrándose
			if err := b.host().Start(exe); err != nil {
				return err
			}
			time.Sleep(2 * time.Second)
		}
	}
	// IceWM y JWM pintan su propio fondo al arrancar, a veces después: se vuelve a poner.
	if root && drawer() == "" && len(a) > 0 {
		for ours, i := xwin.Background(), 0; i < 16; i++ {
			time.Sleep(500 * time.Millisecond)
			if xwin.Background() != ours && drawer() == "" {
				b.render(a, mons)
				ours = xwin.Background()
			}
		}
	}
	return nil
}

// ── XFCE ────────────────────────────────────────────────────────────────────

const xfceChannel = "xfce4-desktop"

func xfconf(args ...string) string { return strings.TrimSpace(sys.Output("xfconf-query", args...)) }

var xfceImage = regexp.MustCompile(`^/backdrop/screen\d+/monitor(.+)/workspace\d+/last-image$`)

// xfceCurrent es una imagen puesta en XFCE, o "".
func xfceCurrent() string {
	for _, p := range sys.Lines(xfconf("-c", xfceChannel, "-l")) {
		if xfceImage.MatchString(p) {
			if f := xfconf("-c", xfceChannel, "-p", p); sys.IsFile(f) && !strings.HasPrefix(f, sys.CacheDir()+"/") {
				return f
			}
		}
	}
	return ""
}

// xfceSet pone la imagen de cada pantalla en todos los espacios de trabajo.
func xfceSet(stills []xvideo.Still) error {
	n, _ := strconv.Atoi(xfconf("-c", "xfwm4", "-p", "/general/workspace_count"))
	for _, s := range stills {
		for i := range max(n, 1) {
			p := "/backdrop/screen0/monitor" + s.Monitor.Name + "/workspace" + strconv.Itoa(i)
			// 5 = ampliada hasta llenar la pantalla.
			if _, err := sys.Run("xfconf-query", "-c", xfceChannel, "-p", p+"/image-style", "-n", "-t", "int", "-s", "5"); err != nil {
				return err
			}
			if _, err := sys.Run("xfconf-query", "-c", xfceChannel, "-p", p+"/last-image", "-n", "-t", "string", "-s", s.Path); err != nil {
				return err
			}
		}
	}
	return nil
}
