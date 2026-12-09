// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package wlr

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/LostXXI/wlselector/internal/paper"
	"github.com/LostXXI/wlselector/internal/rcfile"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Modo prueba de la versión portable (ver sys.Trial).

// RestoreScript: lo que guarda el fondo fuera de WLSelector (el escritorio de pcmanfm-qt y awww). Los vídeos y los swaybg
// son procesos: se acaban con la sesión.
func (Backend) RestoreScript() (string, error) {
	var parts []string
	for _, p := range []string{PcmanfmRestoreScript(), paper.AwwwRestoreScript()} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "\n"), nil
}

// StopAll cierra los vídeos, los swaybg y el awww que abrió WLSelector.
func (Backend) StopAll() {
	stopAll()
	paper.StopOwnAwww()
}

// AddLoginCommand: Wayfire no lee ~/.config/autostart; se añade a su [autostart] y se devuelve cómo quitarlo.
func (Backend) AddLoginCommand(key, cmd string) (string, error) {
	ini := wayfireIni()
	if compositor() != "wayfire" && !sys.IsFile(ini) {
		return "", nil
	}
	if err := sys.WriteIfChanged(ini, rcfile.IniSet(sys.ReadText(ini), "autostart", key, cmd)); err != nil {
		return "", err
	}
	return "sed -i " + sys.ShellQuote("/^"+key+" *=/d") + " " + sys.ShellQuote(ini), nil
}

// ForgetSession quita el arranque de los fondos (al desactivar «Mantener el fondo al iniciar sesión»). El atajo se
// queda: se registra aparte.
func (Backend) ForgetSession() {
	os.Remove(filepath.Join(sys.ConfigHome(), "autostart", "wlselector-fondo.desktop"))
	if ini := wayfireIni(); sys.IsFile(ini) {
		sys.WriteIfChanged(ini, rcfile.IniRemove(sys.ReadText(ini), "autostart", "wlselector"))
	}
	if m := current(); m != nil {
		for _, e := range m.Edits("x", "") { // sin atajo: solo el arranque
			e.Remove()
		}
	}
}
