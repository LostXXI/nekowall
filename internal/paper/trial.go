// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package paper

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/sys"
)

// ownAwww apunta el awww-daemon que arrancó WLSelector (si el usuario ya tenía uno, no se toca).
func ownAwww() string { return filepath.Join(sys.RuntimeDir(), "awww-daemon.pid") }

// StopOwnAwww cierra el awww-daemon que arrancó WLSelector, si sigue en marcha.
func StopOwnAwww() {
	if pid, err := strconv.Atoi(strings.TrimSpace(sys.ReadText(ownAwww()))); err == nil && sys.IsProgram(pid, "awww-daemon") {
		sys.Term(pid)
	}
	os.Remove(ownAwww())
}

// awwwLine: «eDP-1: 1920x1080, scale: 1, currently displaying: image: /ruta.png» (o «color: 000000»).
var awwwLine = regexp.MustCompile(`^\s*([^:\s]+):.*currently displaying: (image|color): (.+?)\s*$`)

// AwwwRestoreScript (modo prueba): si el usuario ya tenía awww, las órdenes que le devuelven sus imágenes. "" si no.
func AwwwRestoreScript() string {
	out, err := sys.Run("awww", "query")
	if err != nil || !sys.Has("awww") {
		return ""
	}
	var cmds []string
	for _, l := range sys.Lines(out) {
		m := awwwLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		if m[2] == "image" {
			cmds = append(cmds, "  awww img -o "+sys.ShellQuote(m[1])+" "+sys.ShellQuote(m[3]))
		} else {
			cmds = append(cmds, "  awww clear -o "+sys.ShellQuote(m[1])+" "+sys.ShellQuote(strings.TrimPrefix(m[3], "#")))
		}
	}
	if len(cmds) == 0 {
		return ""
	}
	return "# awww: la imagen de cada pantalla\n" +
		"i=0; while [ $i -lt 30 ] && ! awww query >/dev/null 2>&1; do i=$((i+1)); sleep 1; done\n" +
		"if awww query >/dev/null 2>&1; then\n" + strings.Join(cmds, "\n") + "\nfi"
}
