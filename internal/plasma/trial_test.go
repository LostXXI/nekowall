// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package plasma

import (
	"os/exec"
	"strings"
	"testing"
)

func TestGvariantString(t *testing.T) {
	got := gvariantString("var a = 'x\\\"y';\nprint(a)")
	if want := `'var a = \'x\\"y\';\nprint(a)'`; got != want {
		t.Errorf("gvariantString = %s, quería %s", got, want)
	}
}

// El script con JSON escapado (VideoUrls lleva \") tiene que llegar entero: gdbus lo lee como texto de GVariant.
func TestRestoreScriptSurvivesGvariant(t *testing.T) {
	snap := []desktopSnapshot{{ID: 3, Plugin: imagePlugin, Groups: map[string]map[string]string{
		imagePlugin: {"Image": "file:///home/x/Imágenes/a b ) 'c'.jpg"},
		VideoPlugin: {"VideoUrls": `[{"filename":"file:///v.mp4"}]`},
	}}}
	js := restoreJS(snap)
	if !strings.Contains(js, `d.wallpaperPlugin = s.plugin`) || strings.Index(js, "for (var p in s.groups)") > strings.Index(js, "d.wallpaperPlugin") {
		t.Errorf("los grupos inactivos van antes de cambiar el plugin:\n%s", js)
	}
	// gvariant-parse no está en todas partes; con python3 y GLib se comprueba de verdad, si no, se salta.
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("sin python3")
	}
	out, err := exec.Command("python3", "-c", "import sys\nfrom gi.repository import GLib\nprint(GLib.Variant.parse(GLib.VariantType('s'), sys.argv[1]).get_string(), end='')", gvariantString(js)).Output()
	if err != nil {
		t.Skip("sin GLib para python")
	}
	if string(out) != js {
		t.Errorf("GVariant cambió el script:\n%s\n---\n%s", out, js)
	}
}
