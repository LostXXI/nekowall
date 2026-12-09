// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package media

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestMessageRoundTrip(t *testing.T) {
	body := []any{
		"org.mpris.MediaPlayer2.Player",
		map[string]any{
			"PlaybackStatus": "Playing",
			"Rate":           1.5,
			"CanPlay":        true,
			"Metadata": map[string]any{
				"mpris:trackid": objectPath("/org/wlselector/1"),
				"xesam:artist":  []string{"Uno", "Dos"},
				"mpris:length":  int64(215_000_000),
			},
		},
		[]string{"Position"},
	}
	m := &message{typ: msgSignal, serial: 7, path: mprisPath, iface: propsIface, member: "PropertiesChanged",
		sig: "sa{sv}as", body: body}
	b, err := m.encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := readMessage(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if got.path != mprisPath || got.iface != propsIface || got.member != "PropertiesChanged" || got.sig != "sa{sv}as" || got.serial != 7 {
		t.Fatalf("cabecera: %+v", got)
	}
	want := []any{
		"org.mpris.MediaPlayer2.Player",
		map[string]any{
			"PlaybackStatus": "Playing",
			"Rate":           1.5,
			"CanPlay":        true,
			"Metadata": map[string]any{
				"mpris:trackid": "/org/wlselector/1",
				"xesam:artist":  []string{"Uno", "Dos"},
				"mpris:length":  int64(215_000_000),
			},
		},
		[]string{"Position"},
	}
	if !reflect.DeepEqual(got.body, want) {
		t.Fatalf("cuerpo:\n%#v\nquería\n%#v", got.body, want)
	}
	// un mensaje cortado no hace caer nada
	for n := range len(b) {
		readMessage(bytes.NewReader(b[:n]))
	}
}

func TestPalette(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := range 100 {
		for x := range 100 {
			c := color.RGBA{200, 20, 30, 255} // rojo en casi todo
			if x > 70 {
				c = color.RGBA{20, 40, 220, 255} // una franja azul
			}
			img.Set(x, y, c)
		}
	}
	p := paletteOf(img)
	if p.Primary[0] < 0.7 || p.Primary[2] > 0.2 || p.Secondary[2] < 0.7 {
		t.Fatalf("colores: %+v", p)
	}
	if p.Text != [3]float64{1, 1, 1} {
		t.Fatalf("sobre rojo oscuro se escribe en blanco: %+v", p.Text)
	}
	if paletteOf(nil) != noArt {
		t.Fatal("sin portada: grises")
	}
}

// TestWatcher hace de reproductor en un bus de sesión propio (dbus-daemon) y mira que el vigilante lo siga.
func TestWatcher(t *testing.T) {
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("sin dbus-daemon")
	}
	dir := t.TempDir()
	sock := filepath.Join(dir, "bus")
	cfg := filepath.Join(dir, "bus.conf")
	os.WriteFile(cfg, []byte(`<!DOCTYPE busconfig PUBLIC "-//freedesktop//DTD D-Bus Bus Configuration 1.0//EN"
 "http://www.freedesktop.org/standards/dbus/1.0/busconfig.dtd">
<busconfig>
  <type>session</type>
  <listen>unix:path=`+sock+`</listen>
  <auth>EXTERNAL</auth>
  <policy context="default">
    <allow send_destination="*" eavesdrop="true"/>
    <allow eavesdrop="true"/>
    <allow own="*"/>
  </policy>
</busconfig>`), 0o600)
	cmd := exec.Command(daemon, "--config-file="+cfg, "--nofork", "--nopidfile")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+sock)

	// la portada: un PNG rojo con una franja azul
	art := image.NewRGBA(image.Rect(0, 0, 600, 300))
	for y := range 300 {
		for x := range 600 {
			c := color.RGBA{200, 20, 30, 255}
			if x > 450 {
				c = color.RGBA{20, 40, 220, 255}
			}
			art.Set(x, y, c)
		}
	}
	artFile := filepath.Join(dir, "portada.png")
	f, _ := os.Create(artFile)
	png.Encode(f, art)
	f.Close()

	// el reproductor falso
	fake, err := dial(sessionAddress())
	if err != nil {
		t.Fatal(err)
	}
	const name = "org.mpris.MediaPlayer2.nekoprueba"
	if _, err := fake.call(busName, busPath, busName, "RequestName", "su", name, uint32(0)); err != nil {
		t.Fatal(err)
	}
	status := "Playing"
	props := func() map[string]any {
		return map[string]any{
			"PlaybackStatus": status,
			"Rate":           1.0,
			"Position":       int64(42_000_000),
			"Metadata": map[string]any{
				"mpris:trackid": objectPath("/org/wlselector/pista/1"),
				"xesam:title":   "Canción de prueba",
				"xesam:artist":  []string{"Neko", "Wall"},
				"xesam:album":   "Disco",
				"mpris:length":  int64(180_000_000),
				"mpris:artUrl":  "file://" + artFile,
			},
		}
	}
	serve := make(chan struct{})
	go func() {
		for {
			select {
			case <-serve:
				return
			case <-fake.done:
				return
			case <-fake.notify:
			}
			for _, m := range fake.take() {
				if m.typ != msgCall {
					continue
				}
				r := &message{typ: msgReturn, replyTo: m.serial, dest: m.sender}
				switch m.member {
				case "GetAll":
					r.sig, r.body = "a{sv}", []any{props()}
				case "Get":
					r.sig, r.body = "v", []any{int64(43_000_000)}
				default:
					r = &message{typ: msgError, replyTo: m.serial, dest: m.sender, errName: "org.freedesktop.DBus.Error.UnknownMethod"}
				}
				fake.send(r)
			}
		}
	}()

	w := Watch(true)
	defer w.Close()
	wait := func(what string, ok func(State) bool) State {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if s := w.Media(); ok(s) {
				return s
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("%s: %+v", what, w.Media())
		return State{}
	}
	s := wait("lo que suena", func(s State) bool { return s.Title != "" && s.Thumb != nil })
	if !s.Enabled || s.Playback != Playing || s.Artist != "Neko, Wall" || s.Album != "Disco" || s.Duration != 180 ||
		s.Player != name {
		t.Fatalf("estado: %+v", s)
	}
	if p := s.Position(); p < 41.9 || p > 50 {
		t.Fatalf("posición %.1f", p)
	}
	if b := s.Thumb.Bounds(); b.Dx() != 512 || b.Dy() != 256 {
		t.Fatalf("portada de %v (quería 512×256)", b)
	}
	if s.Colors.Primary[0] < 0.7 || s.Colors.Secondary[2] < 0.7 {
		t.Fatalf("colores de la portada: %+v", s.Colors)
	}

	// pausa (el reproductor lo avisa con PropertiesChanged)
	status = "Paused"
	fake.send(&message{typ: msgSignal, path: mprisPath, iface: propsIface, member: "PropertiesChanged", sig: "sa{sv}as",
		body: []any{playerIface, map[string]any{"PlaybackStatus": "Paused"}, []string{}}})
	wait("en pausa", func(s State) bool { return s.Playback == Paused })

	// se cierra el reproductor: no suena nada
	close(serve)
	fake.close()
	s = wait("sin reproductor", func(s State) bool { return s.Player == "" })
	if !s.Enabled || s.Playback != Stopped || s.Title != "" {
		t.Fatalf("sin reproductor: %+v", s)
	}
	wait("sin portada", func(s State) bool { return s.Thumb == nil && s.Previous != nil })
}
