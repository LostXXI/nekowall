// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package x11

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/wlr"
	"github.com/LostXXI/wlselector/internal/xvideo"
)

// Modo prueba de la versión portable (ver sys.Trial).

// xfceTrialProp son las propiedades del fondo de XFCE que cambia WLSelector.
var xfceTrialProp = regexp.MustCompile(`^/backdrop/screen\d+/monitor[^/]+/workspace\d+/(last-image|image-style)$`)

// RestoreScript: el fondo que guarda el programa del escritorio (xfdesktop o pcmanfm-qt). Sin él, el fondo está en la
// ventana raíz y se acaba con la sesión.
func (b Backend) RestoreScript() (string, error) {
	switch drawer() {
	case "xfdesktop":
		return xfceRestoreScript(), nil
	case "pcmanfm-qt":
		return wlr.PcmanfmRestoreScript(), nil
	case "":
		return rootSetterScript(), nil
	}
	return "", nil
}

// rootSetterScript: sin programa de escritorio, el fondo de la ventana raíz lo pone el usuario con feh o nitrogen, que
// guardan cómo volver a ponerlo. "" si no usa ninguno (entonces el fondo de prueba se acaba con la sesión).
func rootSetterScript() string {
	home, _ := os.UserHomeDir()
	if fehbg := filepath.Join(home, ".fehbg"); sys.IsFile(fehbg) && sys.Has("feh") {
		return "# feh: el fondo de la ventana raíz\nsh " + sys.ShellQuote(fehbg)
	}
	if sys.IsFile(filepath.Join(sys.ConfigHome(), "nitrogen", "bg-saved.cfg")) && sys.Has("nitrogen") {
		return "# nitrogen: el fondo de la ventana raíz\nnitrogen --restore"
	}
	return ""
}

// xfceRestoreScript vuelve a poner esas propiedades como están y quita las que WLSelector cree después.
func xfceRestoreScript() string {
	var keep, set []string
	for _, p := range sys.Lines(xfconf("-c", xfceChannel, "-l")) {
		m := xfceTrialProp.FindStringSubmatch(p)
		if m == nil {
			continue
		}
		v := xfconf("-c", xfceChannel, "-p", p)
		kind := "string"
		if m[1] == "image-style" {
			kind = "int"
		}
		keep = append(keep, p)
		set = append(set, "xfconf-query -c "+xfceChannel+" -p "+sys.ShellQuote(p)+" -n -t "+kind+" -s "+sys.ShellQuote(v))
	}
	return "# XFCE: el fondo de cada pantalla y espacio de trabajo\n" +
		"i=0; while [ $i -lt 20 ] && ! xfconf-query -c " + xfceChannel + " -l >/dev/null 2>&1; do i=$((i+1)); sleep 1; done\n" +
		"KEEP=" + sys.ShellQuote(" "+strings.Join(keep, " ")+" ") + "\n" +
		"for p in $(xfconf-query -c " + xfceChannel + " -l 2>/dev/null | grep -E " +
		sys.ShellQuote(`^/backdrop/screen[0-9]+/monitor[^/]+/workspace[0-9]+/(last-image|image-style)$`) + "); do\n" +
		"  case \"$KEEP\" in *\" $p \"*) ;; *) xfconf-query -c " + xfceChannel + " -p \"$p\" -r ;; esac\ndone\n" +
		strings.Join(set, "\n")
}

// StopAll cierra los vídeos de WLSelector y olvida sus fondos.
func (b Backend) StopAll() {
	b.host().Stop()
	conf().SaveAssignments(xvideo.Assignments{})
}

// ForgetSession quita el arranque de los fondos (al desactivar «Mantener el fondo al iniciar sesión»).
func (b Backend) ForgetSession() {
	os.Remove(autostart())
	if m := b.current(); m != nil {
		for _, e := range m.Edits("x", "") {
			e.Remove()
		}
	}
}
