// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package niri

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/pause"
)

func TestParsesNiriOutputs(t *testing.T) {
	got := parseOutputs(`{
	  "HDMI-A-1": {"name":"HDMI-A-1","modes":[{"width":2560,"height":1440}],"current_mode":0,
	               "logical":{"x":1920,"y":0,"width":2560,"height":1440,"scale":1.0,"transform":"Normal"}},
	  "eDP-1": {"name":"eDP-1","modes":[{"width":1280,"height":800},{"width":1920,"height":1080}],"current_mode":1,
	            "logical":{"x":0,"y":0,"width":1536,"height":864,"scale":1.25,"transform":"Normal"}},
	  "DP-2": {"name":"DP-2","modes":[{"width":1920,"height":1080}],"current_mode":null,"logical":null},
	  "DP-3": {"name":"DP-3","modes":[{"width":1920,"height":1080}],"current_mode":0,
	           "logical":{"x":4480,"y":0,"width":1080,"height":1920,"scale":1.0,"transform":"90"}}
	}`)
	want := []backend.Monitor{
		{Name: "eDP-1", Width: 1920, Height: 1080, Primary: true},
		{Name: "HDMI-A-1", X: 1920, Width: 2560, Height: 1440},
		{Name: "DP-3", X: 4480, Width: 1080, Height: 1920},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	if parseOutputs("{}") != nil || parseOutputs("basura") != nil {
		t.Fatal("sin pantallas")
	}
}

func TestPausesLikeKdeAndMate(t *testing.T) {
	big := win{1408, 821, false} // maximizada en 1440×900 (márgenes + barra)
	half := win{700, 821, true}  // media pantalla, enfocada
	tiny := win{300, 300, false}
	for _, c := range []struct {
		mode int
		wins []win
		want bool
	}{
		{pause.WhenBig, []win{big}, true}, {pause.WhenBig, []win{half}, false}, {pause.WhenBig, nil, false},
		{pause.WhenActive, []win{half}, true}, {pause.WhenActive, []win{big}, false},
		{pause.WhenVisible, []win{tiny}, true}, {pause.WhenVisible, nil, false},
		{pause.Never, []win{big}, false},
	} {
		if got := shouldPause(c.mode, c.wins, 1440, 900); got != c.want {
			t.Errorf("modo %d con %v: %v", c.mode, c.wins, got)
		}
	}
}

func TestWritesNiriConfigOnce(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	main := filepath.Join(d, "niri/config.kdl")
	os.MkdirAll(filepath.Dir(main), 0o755)
	os.WriteFile(main, []byte("input {}\n"), 0o644)
	var file string
	for range 2 {
		var err error
		if file, err = writeConfig("/usr/bin/wlselector", "/usr/bin/wlselector-gui"); err != nil {
			t.Fatal(err)
		}
	}
	text, _ := os.ReadFile(main)
	if strings.Count(string(text), includeLine) != 1 {
		t.Fatal(string(text))
	}
	kdl, _ := os.ReadFile(file)
	for _, want := range []string{`spawn-at-startup "/usr/bin/wlselector" "_niri-restore"`, "Mod+Alt+W", "open-maximized true"} {
		if !strings.Contains(string(kdl), want) {
			t.Errorf("falta %s", want)
		}
	}
}

// Quitar el bloque (desinstalar, mudarse desde NekoWall) deja la línea en blanco de antes: al volver a ponerlo no se
// acumulan.
func TestNiriConfigKeepsOneBlankLine(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	main := filepath.Join(d, "niri/config.kdl")
	os.MkdirAll(filepath.Dir(main), 0o755)
	want := "input {}\n\n// WLSelector (fondos y atajo Meta+Alt+W)\n" + includeLine + "\n"
	for _, before := range []string{"input {}", "input {}\n", "input {}\n\n\n"} {
		os.WriteFile(main, []byte(before), 0o644)
		if _, err := writeConfig("/usr/bin/wlselector", ""); err != nil {
			t.Fatal(err)
		}
		if text, _ := os.ReadFile(main); string(text) != want {
			t.Errorf("%q → %q", before, text)
		}
	}
	os.WriteFile(main, nil, 0o644)
	writeConfig("/usr/bin/wlselector", "")
	if text, _ := os.ReadFile(main); !strings.HasPrefix(string(text), "// WLSelector") {
		t.Errorf("archivo vacío → %q", text)
	}
}
