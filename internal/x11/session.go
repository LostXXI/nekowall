// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package x11

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/rcfile"
	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/xwin"
)

// Inicio de sesión y atajo Meta+Alt+W. XFCE y LXQt tienen autostart y atajos propios; cada gestor de ventanas, sus archivos
// de texto: WLSelector añade un bloque con su nombre y no toca nada más.

const restoreArg = "_x11-restore"

// first es el primero que exista, o el primero.
func first(paths ...string) string {
	for _, p := range paths {
		if sys.Exists(p) {
			return p
		}
	}
	return paths[0]
}

const bspwmExamples = "/usr/share/doc/bspwm/examples/"

var managers = []rcfile.Manager{
	{Process: "i3", Edits: func(restore, hud string) []rcfile.Edit {
		return []rcfile.Edit{{File: first(filepath.Join(sys.ConfigHome(), "i3/config"), rcfile.Home(".i3/config")), System: "/etc/i3/config", Open: "#",
			Body: rcfile.Keys("exec --no-startup-id "+restore, hud, func(hud string) string { return "bindsym Mod4+Mod1+w exec --no-startup-id " + hud })}}
	}, Reload: []string{"i3-msg", "reload"}},
	{Process: "openbox", Edits: func(restore, hud string) []rcfile.Edit {
		dir := filepath.Join(sys.ConfigHome(), "openbox")
		out := []rcfile.Edit{{File: filepath.Join(dir, "autostart"), Open: "#", Body: restore + " &"}}
		if hud != "" {
			out = append(out, rcfile.Edit{File: filepath.Join(dir, "rc.xml"), System: "/etc/xdg/openbox/rc.xml", Before: "</keyboard>", Open: "<!--", Close: "-->",
				Body: `  <keybind key="W-A-w"><action name="Execute"><command>` + rcfile.XML(hud) + `</command></action></keybind>`})
		}
		return out
	}, Reload: []string{"openbox", "--reconfigure"}},
	{Process: "icewm", Edits: func(restore, hud string) []rcfile.Edit {
		dir := first(rcfile.Home(".icewm"), filepath.Join(sys.ConfigHome(), "icewm"))
		out := []rcfile.Edit{{File: filepath.Join(dir, "startup"), Start: "#!/bin/sh\n", Open: "#", Body: restore + " &", Script: true}}
		if hud != "" {
			out = append(out, rcfile.Edit{File: filepath.Join(dir, "keys"), System: first("/etc/icewm/keys", "/usr/share/icewm/keys"), Open: "#",
				Body: `key "Alt+Super+w" ` + hud})
		}
		return out
	}, Reload: []string{"icewm", "--restart"}},
	{Process: "jwm", Edits: func(restore, hud string) []rcfile.Edit {
		return []rcfile.Edit{{File: first(rcfile.Home(".jwmrc"), filepath.Join(sys.ConfigHome(), "jwm/jwmrc")), Before: "</JWM>", Open: "<!--", Close: "-->",
			Start: "<?xml version=\"1.0\"?>\n<JWM>\n    <Include>/etc/system.jwmrc</Include>\n</JWM>\n",
			Body: rcfile.Keys("    <StartupCommand>"+rcfile.XML(restore)+"</StartupCommand>", hud,
				func(hud string) string { return `    <Key mask="4A" key="w">exec:` + rcfile.XML(hud) + "</Key>" })}}
	}, Reload: []string{"jwm", "-restart"}},
	{Process: "bspwm", Edits: func(restore, hud string) []rcfile.Edit {
		out := []rcfile.Edit{{File: filepath.Join(sys.ConfigHome(), "bspwm/bspwmrc"), System: bspwmExamples + "bspwmrc", Start: "#!/bin/sh\n", Open: "#", Body: restore + " &", Script: true}}
		if hud != "" {
			out = append(out, rcfile.Edit{File: filepath.Join(sys.ConfigHome(), "sxhkd/sxhkdrc"), System: bspwmExamples + "sxhkdrc", Open: "#", Body: "super + alt + w\n\t" + hud})
		}
		return out
	}, Reload: []string{"pkill", "-USR1", "-x", "sxhkd"}},
	{Process: "fluxbox", Edits: func(restore, hud string) []rcfile.Edit {
		out := []rcfile.Edit{{File: rcfile.Home(".fluxbox/startup"), Start: "#!/bin/sh\nexec fluxbox\n", Before: "exec ", Open: "#", Body: restore + " &", Script: true}}
		if hud != "" {
			out = append(out, rcfile.Edit{File: rcfile.Home(".fluxbox/keys"), System: "/usr/share/fluxbox/keys", Open: "#", Body: "Mod4 Mod1 w :Exec " + hud})
		}
		return out
	}, Reload: []string{"pkill", "-USR2", "-x", "fluxbox"}},
}

// current es el gestor en marcha, o nil si no se conoce (o la sesión es de XFCE o LXQt).
func (b Backend) current() *rcfile.Manager {
	if b.name != "x11" {
		return nil
	}
	return rcfile.Running(managers)
}

func autostart() string { return filepath.Join(sys.ConfigHome(), "autostart/wlselector-x11.desktop") }

// startup hace que los fondos vuelvan al iniciar sesión.
func (b Backend) startup(cli string) error {
	m := b.current()
	if m == nil {
		if err := os.MkdirAll(filepath.Dir(autostart()), 0o755); err != nil {
			return err
		}
		// (Restore comprueba que la sesión sea la suya.)
		return sys.WriteIfChanged(autostart(), "[Desktop Entry]\nType=Application\nName=WLSelector (fondo de pantalla)\nExec=\""+cli+"\" "+restoreArg+
			"\nNotShowIn=KDE;MATE;GNOME;\nNoDisplay=true\n")
	}
	gui, _ := conf().Get("gui")
	hud := ""
	if gui != "" {
		hud = rcfile.Quote(gui) + " --hud"
	}
	return m.Ensure(rcfile.Quote(cli)+" "+restoreArg, hud)
}

// RegisterShortcut es `wlselector x11-shortcut`: el atajo Meta+Alt+W y el inicio de sesión.
func RegisterShortcut(cli, gui string) (string, error) {
	if !IsCurrentDesktop() {
		return "", errors.New("esta orden es para XFCE, LXQt y gestores de ventanas de X11")
	}
	b := New("")
	if err := conf().Set("gui", gui); err != nil {
		return "", err
	}
	hud := rcfile.Quote(gui) + " --hud"
	switch m := b.current(); {
	case b.name == "xfce":
		for key, command := range map[string]string{"<Super><Alt>w": hud, "<Super><Alt>d": rcfile.Quote(cli) + " peek"} {
			if _, err := sys.Run("xfconf-query", "-c", xfceKeys, "-p", "/commands/custom/"+key, "-n", "-t", "string", "-s", command); err != nil {
				return "", err
			}
		}
		return "Atajos registrados: Meta+Alt+W (selector) y Meta+Alt+D (mostrar escritorio)", b.startup(cli)
	case b.name == "lxqt":
		lxqtRemove()
		for _, k := range [][4]string{{"Meta+Alt+W", gui, "--hud", "WLSelector · Selector rápido"}, {"Meta+Alt+D", cli, "peek", "WLSelector · Mostrar escritorio"}} {
			if _, err := lxqtCall("addCommandAction", k[0], k[1], "['"+k[2]+"']", k[3]); err != nil {
				return "", fmt.Errorf("LXQt no aceptó el atajo (¿está en marcha lxqt-globalkeysd?): %w", err)
			}
		}
		return "Atajos registrados: Meta+Alt+W (selector) y Meta+Alt+D (mostrar escritorio)", b.startup(cli)
	case m != nil:
		before := xwin.Background()
		files, err := m.Register(rcfile.Quote(cli)+" "+restoreArg, hud)
		if err != nil {
			return "", err
		}
		time.Sleep(time.Second)
		if mons := b.Monitors(); xwin.Background() != before && drawer() == "" { // IceWM y JWM vuelven a pintar su fondo
			b.render(conf().Assignments(), mons)
		}
		msg := "Atajo Meta+Alt+W registrado en " + files
		switch {
		case m.Process == "icewm" && sys.FirstRunning("icewm-session") == "":
			msg += ". Para que el fondo vuelva al iniciar sesión, entra con «IceWM Session»: la sesión «IceWM» a secas no ejecuta su archivo de inicio"
		case m.Process == "bspwm" && sys.FirstRunning("sxhkd") == "":
			msg += ". Falta sxhkd en marcha: es quien atiende los atajos en bspwm"
		}
		return msg, nil
	}
	return "No conozco este gestor de ventanas: añade el atajo a mano (Meta+Alt+W → " + hud + ") y, si no lee ~/.config/autostart, «" +
		rcfile.Quote(cli) + " " + restoreArg + "» a su inicio", b.startup(cli)
}

// Unregister deshace todo lo anterior, en todos los gestores (al desinstalar).
func Unregister() error {
	errs := []error{rcfile.Remove(managers)}
	if err := os.Remove(autostart()); err != nil && !os.IsNotExist(err) {
		errs = append(errs, err)
	}
	if sys.Has("xfconf-query") {
		for _, key := range []string{"<Super><Alt>w", "<Super><Alt>d"} {
			if strings.Contains(xfconf("-c", xfceKeys, "-p", "/commands/custom/"+key), "wlselector") {
				sys.OK("xfconf-query", "-c", xfceKeys, "-p", "/commands/custom/"+key, "-r")
			}
		}
	}
	lxqtRemove()
	return errors.Join(errs...)
}

const xfceKeys = "xfce4-keyboard-shortcuts"

func lxqtCall(method string, args ...string) (string, error) {
	return sys.Run("gdbus", append([]string{"call", "--session", "--dest", "org.lxqt.global_key_shortcuts", "--object-path", "/daemon",
		"--method", "org.lxqt.global_key_shortcuts.daemon." + method}, args...)...)
}

// «[Meta%2BAlt%2BW.42]» → 42
var lxqtSection = regexp.MustCompile(`^\[.*\.(\d+)\]$`)

// lxqtRemove quita los atajos de WLSelector de LXQt: se lo pide a su programa o, si no está en marcha, los borra del archivo.
func lxqtRemove() {
	file := filepath.Join(sys.ConfigHome(), "lxqt/globalkeyshortcuts.conf")
	var kept, section []string
	flush := func() {
		ours := slices.ContainsFunc(section, func(l string) bool { return strings.HasPrefix(l, "Exec=") && strings.Contains(l, "wlselector") })
		if ours {
			if m := lxqtSection.FindStringSubmatch(section[0]); m != nil {
				lxqtCall("removeAction", m[1])
			}
		} else {
			kept = append(kept, section...)
		}
		section = nil
	}
	all := sys.Lines(sys.ReadText(file))
	for _, l := range all {
		if strings.HasPrefix(l, "[") {
			flush()
		}
		section = append(section, l)
	}
	flush()
	if len(kept) < len(all) && sys.FirstRunning("lxqt-globalkeysd") == "" {
		sys.WriteIfChanged(file, strings.Join(kept, "\n")+"\n")
	}
}
