// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package audio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeMpv pone en el PATH un «mpv» que no suena: apunta sus argumentos y termina al rato.
func fakeMpv(t *testing.T, seconds string) string {
	dir := t.TempDir()
	log := filepath.Join(dir, "llamadas")
	script := "#!/bin/sh\necho \"$@\" >> " + log + "\nsleep " + seconds + "\n"
	if err := os.WriteFile(filepath.Join(dir, "mpv"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin") // el suyo, antes que el de verdad
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	return log
}

func waitFor(t *testing.T, what string, ok func() bool) {
	for end := time.Now().Add(3 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("no pasó: %s", what)
		}
	}
}

func calls(log string) []string {
	b, _ := os.ReadFile(log)
	return strings.Fields(strings.TrimSpace(strings.ReplaceAll(string(b), "\n", " | ")))
}

func TestPlayerSilentUntilSoundIsOn(t *testing.T) {
	log := fakeMpv(t, "0.3")
	p := NewPlayer()
	defer p.Close()
	if !p.Available() {
		t.Fatal("no encuentra el mpv falso")
	}
	data := func() ([]byte, error) { return []byte("ID3"), nil }
	tr := p.Play("sounds/lluvia.mp3", data, false, 0.5)
	p.Tick()
	time.Sleep(400 * time.Millisecond)
	if b, _ := os.ReadFile(log); len(b) > 0 || p.Ended(tr) {
		t.Fatalf("con el sonido apagado no debe arrancar nada ni terminar: %q", b)
	}
	p.SetLevel(true, 60)
	for range 20 { // la escena se está viendo
		p.Tick()
		time.Sleep(50 * time.Millisecond)
		if p.Ended(tr) {
			break
		}
	}
	waitFor(t, "que termine", func() bool { p.Tick(); return p.Ended(tr) })
	args := strings.Join(calls(log), " ")
	if !strings.Contains(args, "--volume=30") || strings.Contains(args, "--pause") || strings.Contains(args, "--loop-file") ||
		!strings.Contains(args, ".mp3") {
		t.Errorf("argumentos: %s", args)
	}
}

func TestPlayerLoopsAndStops(t *testing.T) {
	log := fakeMpv(t, "30")
	p := NewPlayer()
	p.SetLevel(true, 100)
	tr := p.Play("a.ogg", func() ([]byte, error) { return []byte("OggS"), nil }, true, 1)
	waitFor(t, "que arranque", func() bool { p.Tick(); return len(calls(log)) > 0 })
	if args := strings.Join(calls(log), " "); !strings.Contains(args, "--loop-file=inf") || !strings.Contains(args, "--volume=100") {
		t.Errorf("argumentos: %s", args)
	}
	p.Stop(tr)
	waitFor(t, "que lo pare", func() bool { p.mu.Lock(); defer p.mu.Unlock(); return len(p.tracks) == 0 })
	p.Close()
	waitFor(t, "que borre lo sacado del paquete", func() bool { _, err := os.Stat(p.dir); return os.IsNotExist(err) })
}
