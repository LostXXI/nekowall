// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package mate

import "github.com/LostXXI/wlselector/internal/xvideo"

// Reset para los vídeos, olvida los fondos por pantalla y deja en MATE la imagen original o la predeterminada.
func (b *Backend) Reset(original string) error {
	host().Stop()
	removeAutostart()
	b.conf.SaveAssignments(xvideo.Assignments{})
	if original != "" {
		return b.set("picture-filename", gvariant(original))
	}
	_, err := b.gsettings("reset", schema, "picture-filename")
	return err
}
