// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LostXXI/wlselector/internal/qml"
)

func TestExecQuote(t *testing.T) {
	for in, want := range map[string]string{
		"/home/a/.local/bin/wlselector-gui": "/home/a/.local/bin/wlselector-gui",
		"/media/USB Lost/wlselector-gui":    `"/media/USB Lost/wlselector-gui"`,
		`/x/a"b$c/wlselector-gui`:           `"/x/a\"b\$c/wlselector-gui"`,
	} {
		if got := execQuote(in); got != want {
			t.Errorf("execQuote(%q) = %q, quería %q", in, got, want)
		}
	}
}

func TestWriteThumbnailer(t *testing.T) {
	home, system := t.TempDir(), t.TempDir()
	file := filepath.Join(home, "thumbnailers", thumbnailerFile)
	if !writeThumbnailer(home, []string{system}, "/opt/neko wall/wlselector-gui", false) {
		t.Error("la primera vez debería decir que lo escribió")
	}
	if writeThumbnailer(home, []string{system}, "/opt/neko wall/wlselector-gui", false) {
		t.Error("sin cambios no debería decir que lo escribió (reiniciaría pcmanfm-qt en cada arranque)")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[Thumbnailer Entry]\n", "TryExec=/opt/neko wall/wlselector-gui\n",
		`Exec="/opt/neko wall/wlselector-gui" --appimage-thumb %i %o %s` + "\n", "MimeType=application/vnd.appimage;\n"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("falta %q en:\n%s", want, b)
		}
	}
	if !thumbnailerHandles(file, appImageMime) {
		t.Error("el propio no dice que sirve para los AppImage")
	}
	// Se movió la carpeta portable: se actualiza.
	writeThumbnailer(home, []string{system}, "/otra/wlselector-gui", false)
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "TryExec=/otra/wlselector-gui\n") {
		t.Errorf("no se actualizó:\n%s", b)
	}
	// La portable (en un pendrive) no pisa el de un WLSelector que existe en el equipo…
	installed := filepath.Join(t.TempDir(), "wlselector-gui")
	os.WriteFile(installed, []byte("#!/bin/sh\n"), 0o755)
	writeThumbnailer(home, []string{system}, installed, false)
	writeThumbnailer(home, []string{system}, "/media/USB/wlselector-gui", true)
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "TryExec="+installed+"\n") {
		t.Errorf("la portable pisó el del WLSelector instalado:\n%s", b)
	}
	// …pero sí uno que apunta a un programa que ya no está.
	os.Remove(installed)
	writeThumbnailer(home, []string{system}, "/media/USB/wlselector-gui", true)
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "TryExec=/media/USB/wlselector-gui\n") {
		t.Errorf("la portable no sustituyó uno roto:\n%s", b)
	}
	// Otro miniaturizador (de otra aplicación) para los AppImage: el de WLSelector se quita.
	os.MkdirAll(filepath.Join(system, "thumbnailers"), 0o755)
	os.WriteFile(filepath.Join(system, "thumbnailers", "otro.thumbnailer"), []byte("[Thumbnailer Entry]\nExec=otro %i %o\nMimeType=image/png;application/vnd.appimage;\n"), 0o644)
	writeThumbnailer(home, []string{system}, "/otra/wlselector-gui", false)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Error("con otro miniaturizador, el de WLSelector debería quitarse")
	}
}

// TestRenderIcon dibuja con Qt (sin pantalla) los tres tipos de icono que traen los AppImage.
func TestRenderIcon(t *testing.T) {
	if gui.err != nil {
		t.Skip(gui.err)
	}
	var small bytes.Buffer
	png.Encode(&small, image.NewRGBA(image.Rect(0, 0, 64, 32)))
	var big bytes.Buffer
	png.Encode(&big, image.NewRGBA(image.Rect(0, 0, 512, 512)))
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><rect width="16" height="16" fill="#e0a"/></svg>`
	xpm := "/* XPM */\nstatic char *x[] = {\"2 2 1 1\", \". c #ff0000\", \"..\", \"..\"};\n"
	for _, c := range []struct {
		name, kind string
		data       []byte
		w, h       int
	}{
		{"png pequeño (no se agranda)", "png", small.Bytes(), 64, 32},
		{"png grande (se achica)", "png", big.Bytes(), 128, 128},
		{"svg (se dibuja al tamaño)", "svg", []byte(svg), 128, 128},
		{"xpm", "xpm", []byte(xpm), 2, 2},
	} {
		out := filepath.Join(t.TempDir(), "icono") // sin extensión, como los que pasan los gestores de archivos
		ok := make(chan bool)
		qml.Post(func() { ok <- qml.RenderIcon(c.data, c.kind, out, 128) })
		if !<-ok {
			t.Errorf("%s: no se dibujó", c.name)
			continue
		}
		f, err := os.Open(out)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width != c.w || cfg.Height != c.h {
			t.Errorf("%s: %dx%d (%v), quería %dx%d", c.name, cfg.Width, cfg.Height, err, c.w, c.h)
		}
	}
	ok := make(chan bool)
	qml.Post(func() { ok <- qml.RenderIcon([]byte("no es una imagen"), "png", filepath.Join(t.TempDir(), "x"), 128) })
	if <-ok {
		t.Error("algo que no es una imagen no debería dibujarse")
	}
}
