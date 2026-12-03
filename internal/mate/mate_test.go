// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package mate

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/LostXXI/nekowall/internal/backend"
	"github.com/LostXXI/nekowall/internal/pause"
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
	return &Backend{run: f.run, conf: conf{filepath.Join(t.TempDir(), "mate.conf")}}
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

func TestConfKeepsOtherKeys(t *testing.T) {
	c := conf{filepath.Join(t.TempDir(), "x/mate.conf")}
	c.set("pause_mode", "2")
	c.set("video", "/viejo.mp4")
	c.saveAssignments(assignments{"HDMI-1": "/b=c.mp4", "eDP-1": "/a.png"})
	c.set("pause_mode", "1")
	b, _ := os.ReadFile(c.path)
	if string(b) != "mon.HDMI-1=/b=c.mp4\nmon.eDP-1=/a.png\npause_mode=1\n" {
		t.Fatal(string(b))
	}
	if v := c.videos(); !reflect.DeepEqual(v, assignments{"HDMI-1": "/b=c.mp4"}) {
		t.Fatal(v)
	}
}

func TestParsesXrandrMonitors(t *testing.T) {
	got := parseListMonitors("Monitors: 2\n 0: +*eDP-1 1920/309x1080/174+0+0  eDP-1\n 1: +HDMI-1 2560/597x1440/336+1920+0  HDMI-1\n")
	want := []backend.Monitor{{Name: "eDP-1", Width: 1920, Height: 1080, Primary: true}, {Name: "HDMI-1", X: 1920, Width: 2560, Height: 1440}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	// Monitores virtuales (xrandr --setmonitor) y posiciones negativas.
	got = parseListMonitors("Monitors: 1\n 0: IZQ 1280/0x1080/0-1280+0\n")
	if len(got) != 1 || got[0] != (backend.Monitor{Name: "IZQ", X: -1280, Width: 1280, Height: 1080, Primary: true}) {
		t.Fatalf("%+v", got)
	}
}

func TestParsesWindowLists(t *testing.T) {
	if got := windowIDs("_NET_CLIENT_LIST(WINDOW): window id # 0x2000003, 0x1600001\n"); !slices.Equal(got, []string{"0x2000003", "0x1600001"}) {
		t.Fatal(got)
	}
	if windowIDs("_NET_ACTIVE_WINDOW(WINDOW): window id # 0x0") != nil || windowIDs("_NET_CLIENT_LIST:  not found.") != nil {
		t.Fatal("sin ventanas")
	}
}

func TestPausesPerMonitor(t *testing.T) {
	left, right := backend.Monitor{Width: 1920, Height: 1080}, backend.Monitor{X: 1920, Width: 1920, Height: 1080}
	onLeft := win{id: "1", normal: true, big: true, center: &[2]int{900, 500}}
	for _, c := range []struct {
		mode  int
		w     win
		m     backend.Monitor
		multi bool
		want  bool
	}{
		{pause.WhenBig, onLeft, left, true, true}, {pause.WhenBig, onLeft, right, true, false}, {pause.WhenBig, onLeft, right, false, true},
		{pause.WhenActive, onLeft, left, true, true}, {pause.Never, onLeft, left, true, false},
		{pause.WhenVisible, win{id: "2", normal: true, hidden: true}, left, false, false},
		{pause.WhenVisible, win{id: "2"}, left, false, false}, // un panel
	} {
		if got := shouldPause(c.mode, []win{c.w}, "1", c.m, c.multi); got != c.want {
			t.Errorf("modo %d, %+v: %v", c.mode, c.w, got)
		}
	}
}

func TestAutostartQuotesPath(t *testing.T) {
	f := filepath.Join(t.TempDir(), "a/x.desktop")
	if err := writeAutostart(f, "N", `/mis "cosas"/nekowall`, Watcher, "3"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); !strings.Contains(string(b), `Exec="/mis \"cosas\"/nekowall" _mate-video`+"\n") {
		t.Fatal(string(b))
	}
}
