// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package mate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/xvideo"
)

// fake simula gsettings (responde a `get` con un valor fijo) y xrandr.
type fake struct {
	reply string
	calls [][]string
}

func (f *fake) run(prog string, args ...string) (string, string, error) {
	if prog == "xrandr" {
		return "Monitors: 1\n 0: +*eDP-1 1920/309x1080/174+0+0  eDP-1\n", "", nil
	}
	f.calls = append(f.calls, args)
	if args[0] == "get" {
		return f.reply, "", nil
	}
	return "", "", nil
}

func newBackend(t *testing.T, f *fake) *Backend {
	return &Backend{run: f.run, conf: xvideo.Conf{Path: filepath.Join(t.TempDir(), "mate.conf")}}
}

func file(t *testing.T, name string) *backend.Wallpaper {
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return backend.FromPath(p)
}

func TestGVariantRoundTrip(t *testing.T) {
	for _, s := range []string{"/a/b.png", "/home/u/Mis fondos/l'été.jpg", `/raro\nombre.png`, `/dos\\barras.png`} {
		if got := parseGVariant(gvariant(s)); got != s {
			t.Errorf("%q → %q", s, got)
		}
	}
	if gvariant("/x/it's.png") != `'/x/it\'s.png'` || parseGVariant(`"/a/b.png"`) != "/a/b.png" || parseGVariant("@ms nothing") != "" {
		t.Fatal("formato")
	}
}

func TestAppliesImageViaGsettings(t *testing.T) {
	f, w := &fake{reply: "'zoom'"}, file(t, "fondo de prueba.png")
	b := newBackend(t, f)
	if err := b.Apply(w, ""); err != nil {
		t.Fatal(err)
	}
	last := f.calls[len(f.calls)-1]
	if !slices.Equal(last, []string{"set", schema, "picture-filename", gvariant(w.Path)}) {
		t.Fatal(last)
	}
	// Por pantalla.
	if err := b.Apply(w, "eDP-1"); err != nil {
		t.Fatal(err)
	}
	if cur, err := b.Current("eDP-1"); err != nil || cur == nil || cur.Path != w.Path {
		t.Fatal(cur, err)
	}
	// Con 'zoom' no se toca picture-options.
	for _, c := range f.calls {
		if c[0] == "set" && c[2] == "picture-options" {
			t.Fatal(c)
		}
	}
}

func TestForcesZoomWhenPictureOptionsIsNone(t *testing.T) {
	f := &fake{reply: "'none'"}
	newBackend(t, f).Apply(file(t, "a.png"), "")
	if !slices.ContainsFunc(f.calls, func(c []string) bool { return slices.Equal(c, []string{"set", schema, "picture-options", "zoom"}) }) {
		t.Fatal(f.calls)
	}
}

func TestRejectsVideoMissingFileAndMonitor(t *testing.T) {
	f := &fake{reply: "'zoom'"}
	b := newBackend(t, f)
	for name, err := range map[string]error{
		"vídeo sin mpv":          b.Apply(file(t, "v.mp4"), ""),
		"archivo que no existe":  b.Apply(backend.FromPath("/no/existe.png"), ""),
		"pantalla que no existe": b.Apply(file(t, "b.png"), "HDMI-1"),
	} {
		if err == nil {
			t.Error(name)
		}
	}
	for _, c := range f.calls {
		if c[0] != "get" {
			t.Fatal("no debe escribir nada:", c)
		}
	}
}

func TestCurrentReadsPictureFilename(t *testing.T) {
	w, err := newBackend(t, &fake{reply: "'/usr/share/backgrounds/moony-art3.png'"}).Current("")
	if err != nil || w == nil || w.Path != "/usr/share/backgrounds/moony-art3.png" || w.Kind != backend.Static {
		t.Fatal(w, err)
	}
	if w, _ := newBackend(t, &fake{reply: "''"}).Current(""); w != nil {
		t.Fatal(w)
	}
}

func TestAutostartQuotesPath(t *testing.T) {
	f := filepath.Join(t.TempDir(), "a/x.desktop")
	if err := writeAutostart(f, "N", `/mis "cosas"/wlselector`, Watcher, "3"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); !strings.Contains(string(b), `Exec="/mis \"cosas\"/wlselector" _mate-video`+"\n") {
		t.Fatal(string(b))
	}
}
