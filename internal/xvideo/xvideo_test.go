// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package xvideo

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/pause"
)

func TestConfKeepsOtherKeys(t *testing.T) {
	c := Conf{filepath.Join(t.TempDir(), "x/mate.conf")}
	c.Set("pause_mode", "2")
	c.Set("video", "/viejo.mp4")
	c.SaveAssignments(Assignments{"HDMI-1": "/b=c.mp4", "eDP-1": "/a.png"})
	c.Set("pause_mode", "1")
	b, _ := os.ReadFile(c.Path)
	if string(b) != "mon.HDMI-1=/b=c.mp4\nmon.eDP-1=/a.png\npause_mode=1\n" {
		t.Fatal(string(b))
	}
	if v := c.Videos(); !reflect.DeepEqual(v, Assignments{"HDMI-1": "/b=c.mp4"}) {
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
	if got := WindowIDs("_NET_CLIENT_LIST(WINDOW): window id # 0x2000003, 0x1600001\n"); !slices.Equal(got, []string{"0x2000003", "0x1600001"}) {
		t.Fatal(got)
	}
	if WindowIDs("_NET_ACTIVE_WINDOW(WINDOW): window id # 0x0") != nil || WindowIDs("_NET_CLIENT_LIST:  not found.") != nil {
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
