// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package x11

import (
	"os"

	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/wlr"
	"github.com/LostXXI/wlselector/internal/xvideo"
)

// Reset para los vídeos, olvida los fondos de WLSelector y deja la imagen original o la del escritorio: en XFCE la suya,
// en pcmanfm sin imagen y, sin programa de escritorio, la ventana raíz en negro.
func (b Backend) Reset(original string) error {
	b.host().Stop()
	conf().SaveAssignments(xvideo.Assignments{})
	os.Remove(autostart())
	if original != "" && sys.IsFile(original) {
		a := xvideo.Assignments{}
		mons := b.Monitors()
		for _, m := range mons {
			a[m.Name] = original
		}
		return b.render(a, mons)
	}
	switch drawer() {
	case "xfdesktop":
		// Quita lo que puso WLSelector: xfdesktop vuelve a su fondo predeterminado.
		for _, p := range sys.Lines(xfconf("-c", xfceChannel, "-l")) {
			if xfceImage.MatchString(p) {
				sys.Run("xfconf-query", "-c", xfceChannel, "-p", p, "-r")
			}
		}
		return nil
	case "pcmanfm-qt":
		return wlr.PcmanfmNoWallpaper()
	case "pcmanfm":
		_, err := sys.Run("pcmanfm", "--wallpaper-mode=color")
		return err
	}
	if sys.Has("xsetroot") {
		_, err := sys.Run("xsetroot", "-solid", "black")
		return err
	}
	return nil
}
