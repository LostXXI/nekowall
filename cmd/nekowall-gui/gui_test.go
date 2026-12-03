// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package main

import (
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LostXXI/nekowall/internal/qml"
)

func TestTargetScreen(t *testing.T) {
	one := []qml.Screen{{Name: "eDP-1", Primary: true}}
	two := append(one, qml.Screen{Name: "HDMI-1"})
	for _, c := range []struct {
		name             string
		screens          []qml.Screen
		perMonitor       bool
		target, host     string
		chosen, resolved string
	}{
		{"una pantalla: se elige, pero se aplica a todas", one, true, "", "eDP-1", "eDP-1", ""},
		{"la de la ventana", two, true, "", "HDMI-1", "HDMI-1", "HDMI-1"},
		{"la elegida manda", two, true, "eDP-1", "HDMI-1", "eDP-1", "eDP-1"},
		{"todas", two, true, "*", "HDMI-1", "", ""},
		{"la elegida se desconectó", one, true, "HDMI-1", "HDMI-1", "eDP-1", ""},
		{"escritorio con un solo fondo", two, false, "eDP-1", "eDP-1", "", ""},
	} {
		b := &bridge{info: qml.Info{Screens: c.screens}, perMonitor: c.perMonitor, target: c.target, host: c.host}
		if got := b.chosenScreen(); got != c.chosen {
			t.Errorf("%s: elegida %q", c.name, got)
		}
		if got := b.resolvedScreen(); got != c.resolved {
			t.Errorf("%s: destino %q", c.name, got)
		}
	}
}

func TestUIFilesAreExtractedOnceAndOldOnesRemoved(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	old := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "nekowall/qml-viejo")
	os.MkdirAll(old, 0o755)
	a, err := uiDir()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := uiDir()
	if a != b {
		t.Fatal(a, b)
	}
	for _, f := range []string{"Hud.qml", "HudCard.qml", "Puente.qml"} {
		if _, err := os.Stat(filepath.Join(a, f)); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("queda la versión anterior")
	}
}

func TestFadeIsContinuous(t *testing.T) {
	for at, want := range map[float64]float64{0: 0, 0.35: 0.8 / 3, 0.7: 0.8, 1: 0.8} {
		if got := fadeAt(at); math.Abs(got-want) > 1e-9 {
			t.Errorf("%v → %v", at, got)
		}
	}
}

// Cada pulsación es un proceso nuevo: abre un selector o pide al que hay que se cierre.
func TestRepeatedPressesToggle(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	for _, gap := range []time.Duration{0, 10 * time.Millisecond, 50 * time.Millisecond, 79 * time.Millisecond, 85 * time.Millisecond, 120 * time.Millisecond} {
		for presses := 1; presses <= 7; presses++ {
			var open atomic.Int32
			var last *session
			for range presses {
				if s := openSession(); s != nil {
					open.Add(1)
					s.post = func(f func()) { f() }
					s.onToggle = func() { open.Add(-1) }
					last = s
				}
				time.Sleep(gap)
			}
			time.Sleep(150 * time.Millisecond)
			if got := int(open.Load()); got != presses%2 {
				t.Errorf("%d pulsaciones cada %v: quedan %d selectores", presses, gap, got)
			}
			last.close()
		}
	}
}
