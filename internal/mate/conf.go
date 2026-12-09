// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package mate

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/xvideo"
)

func defaultConf() xvideo.Conf { return xvideo.UserConf("mate.conf") }

func LoadSettings() pause.Settings { return defaultConf().Settings() }

func SaveSettings(s pause.Settings) error { return defaultConf().SaveSettings(s) }

// ── Autostart XDG ───────────────────────────────────────────────────────────

func autostartFile(name string) string { return filepath.Join(sys.ConfigHome(), "autostart", name) }

// writeAutostart crea un autostart solo para MATE. delay: segundos de espera al iniciar sesión.
func writeAutostart(file, name, exe, arg, delay string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(exe) + `"`
	return os.WriteFile(file, []byte("[Desktop Entry]\nType=Application\nName="+name+"\nExec="+quoted+" "+arg+
		"\nOnlyShowIn=MATE;\nNoDisplay=true\nX-MATE-Autostart-Delay="+delay+"\n"), 0o644)
}

const videoAutostart = "wlselector-video.desktop"

// setAutostart arranca los vídeos al iniciar sesión (se leen de mate.conf).
func setAutostart(exe string) error {
	return writeAutostart(autostartFile(videoAutostart), "WLSelector (fondo de vídeo)", exe, Watcher, "3")
}

func removeAutostart() error {
	if err := os.Remove(autostartFile(videoAutostart)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
