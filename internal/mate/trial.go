// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package mate

import (
	"strings"

	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/xvideo"
)

// Claves del fondo de MATE que cambia WLSelector (la imagen, cómo se ajusta y los colores de debajo).
var trialKeys = []string{"picture-filename", "picture-options", "primary-color", "secondary-color", "color-shading-type"}

// RestoreScript (modo prueba): las órdenes de gsettings que dejan el fondo de MATE como está ahora.
func (b *Backend) RestoreScript() (string, error) {
	lines := []string{"# MATE: el fondo de Caja"}
	for _, k := range trialKeys {
		v, err := b.gsettings("get", schema, k)
		if err != nil {
			continue
		}
		lines = append(lines, "gsettings set "+schema+" "+k+" "+sys.ShellQuote(strings.TrimSpace(v)))
	}
	if len(lines) == 1 {
		return "", nil
	}
	return strings.Join(lines, "\n"), nil
}

// StopAll cierra los vídeos de WLSelector y olvida sus fondos.
func (b *Backend) StopAll() {
	host().Stop()
	removeAutostart()
	b.conf.SaveAssignments(xvideo.Assignments{})
}

// ForgetSession quita el arranque de los vídeos (al desactivar «Mantener el fondo al iniciar sesión»).
func (b *Backend) ForgetSession() { removeAutostart() }
