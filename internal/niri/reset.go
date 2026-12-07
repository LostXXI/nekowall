// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package niri

import (
	"github.com/LostXXI/nekowall/internal/paper"
	"github.com/LostXXI/nekowall/internal/sys"
)

// Reset cierra los vídeos y vuelve a la imagen original; si no se sabe, awww queda en negro (con Noctalia, su fondo se
// queda: es de Noctalia).
func (b Backend) Reset(original string) error {
	st := sys.ReadState(statePath())
	for _, m := range st.Keys("pid.") {
		paper.StopVideo(m, st)
	}
	for _, k := range st.Keys("mon.") {
		delete(st, "mon."+k)
	}
	st.Write(statePath())
	switch {
	case original != "" && sys.IsFile(original):
		return setImage(original, nil)
	case !noctalia() && sys.Has("awww"):
		_, err := sys.Run("awww", "clear", "000000")
		return err
	}
	return nil
}
