// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package wlselector solo guarda la versión de WLSelector, que se escribe en un único sitio: el archivo VERSION.
package wlselector

import (
	_ "embed"
	"runtime/debug"
	"strings"
)

//go:embed VERSION
var number string

// Version es el número del archivo VERSION («0.1.0») si el programa se compiló con el código exacto de esa versión
// publicada (la etiqueta v0.1.0 de git, o el código descargado de una versión). Si no, lleva detrás el commit:
// «0.1.0+3a1b2c4», y «.modificado» si además había cambios sin commit. Go apunta esos datos solo al compilar.
func Version() string {
	main, rev, modified := "", "", false
	if bi, ok := debug.ReadBuildInfo(); ok {
		main = bi.Main.Version
		for _, s := range bi.Settings {
			switch s.Key {
			case "vcs.revision":
				rev = s.Value
			case "vcs.modified":
				modified = s.Value == "true"
			}
		}
	}
	return compose(strings.TrimSpace(number), main, rev, modified)
}

func compose(number, main, rev string, modified bool) string {
	if rev == "" || main == "v"+number && !modified {
		return number
	}
	v := number + "+" + rev[:min(7, len(rev))]
	if modified {
		v += ".modificado"
	}
	return v
}
