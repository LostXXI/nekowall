// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package x11

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LostXXI/wlselector/internal/rcfile"
	"github.com/LostXXI/wlselector/internal/sys"
)

func userHome(t *testing.T) string {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("XDG_CONFIG_HOME", h+"/.config")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "disabled:") // nada de hablar con la sesión de verdad
	return h
}

// Cada gestor: se pone el arranque y el atajo, repetirlo no lo duplica y al quitarlo queda el archivo del usuario.
func TestManagersLeaveNoTrace(t *testing.T) {
	const cli, hud = "/opt/mi app/wlselector", "/opt/mi app/wlselector-gui"
	own := map[string]string{ // los archivos que tenía el usuario, con el sitio donde entra cada bloque
		".config/i3/config": "set $mod Mod4\n", ".config/openbox/autostart": "tint2 &\n", ".icewm/startup": "#!/bin/sh\nconky &\n",
		".config/openbox/rc.xml": "<openbox_config>\n  <keyboard>\n  </keyboard>\n</openbox_config>\n", ".icewm/keys": "key \"Alt+F1\" xterm\n",
		".jwmrc": "<?xml version=\"1.0\"?>\n<JWM>\n</JWM>\n", ".config/bspwm/bspwmrc": "#!/bin/sh\nbspc monitor -d 1 2\n",
		".config/sxhkd/sxhkdrc": "super + Return\n\txterm\n", ".fluxbox/startup": "#!/bin/sh\nconky &\nexec fluxbox\n", ".fluxbox/keys": "Mod1 F4 :Close\n",
	}
	h := userHome(t)
	for f, text := range own {
		os.MkdirAll(filepath.Dir(filepath.Join(h, f)), 0o755)
		os.WriteFile(filepath.Join(h, f), []byte(text), 0o644)
	}
	for _, m := range managers {
		for range 2 {
			all := ""
			for _, e := range m.Edits(rcfile.Quote(cli)+" "+restoreArg, rcfile.Quote(hud)+" --hud") {
				if err := e.Write(); err != nil {
					t.Fatal(m.Process, err)
				}
				all += sys.ReadText(e.File)
			}
			if strings.Count(all, restoreArg) != 1 || strings.Count(all, "wlselector-gui") != 1 {
				t.Errorf("%s:\n%s", m.Process, all)
			}
		}
	}
	// En Fluxbox lo que vaya después de «exec» no se ejecuta.
	if s := sys.ReadText(h + "/.fluxbox/startup"); strings.Index(s, restoreArg) > strings.Index(s, "exec fluxbox") {
		t.Error(s)
	}
	if err := rcfile.Remove(managers); err != nil {
		t.Fatal(err)
	}
	for f, want := range own {
		if got := sys.ReadText(filepath.Join(h, f)); got != want {
			t.Errorf("%s: %q", f, got)
		}
	}
}

func TestRemovesOnlyOurLxqtShortcuts(t *testing.T) {
	if sys.FirstRunning("lxqt-globalkeysd") != "" {
		t.Skip("con LXQt en marcha lo borra su programa")
	}
	h := userHome(t)
	const others = "[Control%2BAlt%2BT.1]\nComment=Terminal\nExec=qterminal\n\n"
	f := h + "/.config/lxqt/globalkeyshortcuts.conf"
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, []byte(others+"[Meta%2BAlt%2BW.42]\nComment=WLSelector\nExec=/usr/bin/wlselector-gui, --hud\n"), 0o644)
	lxqtRemove()
	if got := sys.ReadText(f); got != others {
		t.Errorf("%q", got)
	}
}

func TestXfceMonitorNames(t *testing.T) {
	m := xfceImage.FindStringSubmatch("/backdrop/screen0/monitorHDMI-A-1/workspace0/last-image")
	if m == nil || m[1] != "HDMI-A-1" || xfceImage.MatchString("/backdrop/screen0/monitorHDMI-A-1/workspace0/image-style") {
		t.Error(m)
	}
}
