// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package wlr

import (
	"github.com/LostXXI/wlselector/internal/paper"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Reset cierra los vídeos y los swaybg que abrió WLSelector y, si se sabe, vuelve a poner la imagen original (si no, el
// fondo queda vacío hasta que otro programa ponga uno; el de antes vuelve al iniciar sesión si WLSelector lo desactivó).
func (b Backend) Reset(original string) error {
	st := stopAll()
	switch {
	case original != "" && sys.IsFile(original):
		var names []string
		for _, m := range b.Monitors() {
			names = append(names, m.Name)
		}
		if err := setImage(original, names, true, st); err != nil {
			return err
		}
		return st.Write(statePath())
	case PcmanfmDesktop():
		return PcmanfmNoWallpaper()
	case sys.Has("awww"):
		_, err := sys.Run("awww", "clear", "000000")
		return err
	}
	return nil
}

// PcmanfmNoWallpaper deja el escritorio de pcmanfm-qt sin imagen de fondo (su color).
func PcmanfmNoWallpaper() error {
	_, err := sys.Run("pcmanfm-qt", "--wallpaper-mode", "none")
	return err
}

// stopAll cierra los vídeos y los swaybg de WLSelector y olvida sus fondos (sin poner otro). Devuelve el estado.
func stopAll() sys.State {
	st := sys.ReadState(statePath())
	for _, m := range st.Keys("pid.") {
		paper.StopVideo(m, st)
	}
	for _, m := range st.Keys("bg.") {
		paper.Kill(st, "bg."+m, "swaybg")
	}
	for _, k := range st.Keys("mon.") {
		delete(st, "mon."+k)
	}
	st.Write(statePath())
	return st
}
