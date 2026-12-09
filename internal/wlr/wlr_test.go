// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package wlr

import (
	"github.com/LostXXI/wlselector/internal/rcfile"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/sys"
)

func TestParsesWlrRandr(t *testing.T) {
	got := parseOutputs(`[
	  {"name":"HDMI-A-1","enabled":true,"modes":[{"width":2560,"height":1440,"refresh":60.0,"preferred":true,"current":true}],
	   "position":{"x":1920,"y":0},"transform":"normal","scale":1.0},
	  {"name":"eDP-1","enabled":true,"modes":[{"width":1280,"height":800,"current":false},{"width":1920,"height":1080,"current":true}],
	   "position":{"x":0,"y":0},"transform":"normal","scale":1.25},
	  {"name":"DP-2","enabled":false,"modes":[{"width":1920,"height":1080,"current":true}],"position":{"x":0,"y":0}},
	  {"name":"DP-3","enabled":true,"modes":[{"width":1920,"height":1080,"current":true}],"position":{"x":4480,"y":0},"transform":"90"}
	]`)
	want := []backend.Monitor{
		{Name: "eDP-1", Width: 1920, Height: 1080, Primary: true},
		{Name: "HDMI-A-1", X: 1920, Width: 2560, Height: 1440},
		{Name: "DP-3", X: 4480, Width: 1080, Height: 1920},
	}
	if !reflect.DeepEqual(got, want) || parseOutputs("basura") != nil {
		t.Fatalf("%+v", got)
	}
}

func TestEditsWayfireIni(t *testing.T) {
	s := rcfile.IniSet("[core]\nplugins = autostart command\n\n[autostart]\nbg = swaybg -i x\n", "autostart", "wlselector", "/b/wlselector _wlr-restore")
	if !strings.Contains(s, "[autostart]\nbg = swaybg -i x\nwlselector = /b/wlselector _wlr-restore\n") {
		t.Fatal(s)
	}
	s = rcfile.IniSet(s, "autostart", "wlselector", "/c/wlselector _wlr-restore")
	if strings.Count(s, "wlselector =") != 1 || !strings.Contains(s, "/c/wlselector") {
		t.Fatal(s)
	}
	s = rcfile.IniSet(s, "command", "binding_wlselector", "<super> <alt> KEY_W")
	if !strings.HasSuffix(s, "\n\n[command]\nbinding_wlselector = <super> <alt> KEY_W\n") {
		t.Fatal(s)
	}
}

func TestSwapsPcmanfmDesktopInWayfireIni(t *testing.T) {
	text := "[autostart]\ndesktop = pcmanfm-qt --desktop\npanel = waybar\n\n[core]\nplugins = x\n"
	on := toggleWayfire(text, true)
	if !strings.Contains(on, "# wlselector (desactivado") || !strings.Contains(on, "\npanel = waybar") {
		t.Fatal(on)
	}
	on = rcfile.IniSet(on, "autostart", "wlselector_desktop", "/b/wlselector-gui --desktop")
	if off := rcfile.IniRemove(toggleWayfire(on, false), "autostart", "wlselector_desktop"); off != text {
		t.Fatal(off)
	}
}

func TestTogglesXDGAutostartAndRestoresIt(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f := filepath.Join(userAutostart(), "escritorio.desktop")
	const text = "[Desktop Entry]\nExec=env A=B pcmanfm-qt --desktop --profile=lxqt\n"
	os.MkdirAll(userAutostart(), 0o755)
	os.WriteFile(f, []byte(text), 0o644)
	for range 2 { // activarlo dos veces no lo marca dos veces
		if err := toggleXDG(true); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(f); string(b) != text+"Hidden=true\n"+xdgMark+"\n" {
		t.Fatal(string(b))
	}
	toggleXDG(false)
	if b, _ := os.ReadFile(f); string(b) != text {
		t.Fatal(string(b))
	}
}

func TestParsesPcmanfmLaunchLine(t *testing.T) {
	for cmd, want := range map[string]launch{
		"env XDG_CURRENT_DESKTOP=LXQt pcmanfm-qt --desktop --profile=lxqt": {[]string{"XDG_CURRENT_DESKTOP=LXQt"}, "lxqt"},
		"/usr/bin/pcmanfm-qt -d -p mio":                                    {nil, "mio"},
		"pcmanfm-qt --desktop":                                             {},
	} {
		if got := parseLaunch(cmd); !reflect.DeepEqual(got, want) {
			t.Errorf("%s → %+v", cmd, got)
		}
	}
	if !isDesktopCommand("env A=B pcmanfm-qt --desktop --profile=lxqt") || !isDesktopCommand("pcmanfm-qt -d") || isDesktopCommand("pcmanfm-qt --desktop-pref") {
		t.Fatal("isDesktopCommand")
	}
}

func TestPausesPerOutput(t *testing.T) {
	onA := toplevel{big: true, active: true, outputs: []string{"A"}}
	minimized := toplevel{big: true, minimized: true, outputs: []string{"A"}}
	unknown := toplevel{big: true}
	for _, c := range []struct {
		mode int
		win  toplevel
		m    string
		want bool
	}{
		{pause.WhenBig, onA, "A", true}, {pause.WhenBig, onA, "B", false}, {pause.WhenBig, minimized, "A", false},
		{pause.WhenBig, unknown, "B", true}, {pause.Never, onA, "A", false}, {pause.WhenActive, unknown, "A", false},
		{pause.WhenVisible, unknown, "A", true},
	} {
		if got := shouldPause(c.mode, []toplevel{c.win}, c.m); got != c.want {
			t.Errorf("modo %d, %+v en %s: %v", c.mode, c.win, c.m, got)
		}
	}
	w := parseToplevels(`{"toplevels":[{"title":"t","app-id":"foot","maximized":true,"activated":false,"minimized":false,"fullscreen":false}]}`)
	if len(w) != 1 || !w[0].big {
		t.Fatalf("%+v", w)
	}
}

func TestHyprlandLuaBlockAndCleanup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	file := filepath.Join(dir, "hypr", "hyprland.lua")
	os.MkdirAll(filepath.Dir(file), 0o755)
	user := "hl.bind(\"SUPER + Q\", hl.dsp.exec_cmd(\"kitty\"))\n"
	os.WriteFile(file, []byte(user), 0o644)
	var hypr *rcfile.Manager
	for i := range managers {
		if managers[i].Process == "hyprland" {
			hypr = &managers[i]
		}
	}
	if hypr == nil {
		t.Fatal("falta Hyprland en la lista")
	}
	if err := hypr.Ensure(`'/ruta con "comillas"/wlselector' _wlr-restore`, "/x/wlselector-gui --hud"); err != nil {
		t.Fatal(err)
	}
	got := sys.ReadText(file)
	for _, want := range []string{user,
		`hl.on("hyprland.start", function () hl.exec_cmd("'/ruta con \"comillas\"/wlselector' _wlr-restore") end)`,
		`hl.bind("SUPER + ALT + W", hl.dsp.exec_cmd("/x/wlselector-gui --hud"))`} {
		if !strings.Contains(got, want) {
			t.Fatalf("falta %q en:\n%s", want, got)
		}
	}
	if sys.IsFile(filepath.Join(dir, "hypr", "hyprland.conf")) {
		t.Fatal("no debe crear hyprland.conf si hay hyprland.lua")
	}
	if err := Unregister(); err != nil {
		t.Fatal(err)
	}
	if got := sys.ReadText(file); strings.TrimSpace(got) != strings.TrimSpace(user) {
		t.Fatalf("al quitarlo debe quedar como estaba:\n%s", got)
	}
}
