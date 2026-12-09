// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package appimage

import (
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestNotAppImage(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string][]byte{"vacio": nil, "texto": []byte("hola"), "elf-corto": []byte("\x7fELF\x02\x01\x01")} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, data, 0o644)
		if _, _, err := Icon(p); err == nil {
			t.Error(name, "debe dar error")
		}
	}
}

// TestRealAppImages lee el icono de los AppImage de una carpeta y prueba que un AppImage estropeado no tumba el
// programa. Solo con WLSELECTOR_APPIMAGES=<carpeta>.
func TestRealAppImages(t *testing.T) {
	dir := os.Getenv("WLSELECTOR_APPIMAGES")
	if dir == "" {
		t.Skip("sin WLSELECTOR_APPIMAGES")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.AppImage"))
	if len(files) == 0 {
		t.Skip("no hay AppImage")
	}
	for _, f := range files {
		data, kind, err := Icon(f)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
			continue
		}
		t.Logf("%s: %s, %d bytes", filepath.Base(f), kind, len(data))
		if out := os.Getenv("WLSELECTOR_APPIMAGES_OUT"); out != "" {
			os.WriteFile(filepath.Join(out, filepath.Base(f)+"."+kind), data, 0o644)
		}
	}
	// Estropeado: bytes al azar en el squashfs.
	small := files[0] // el más pequeño, para que la prueba sea rápida
	for _, f := range files {
		if a, b := stat(f), stat(small); a < b {
			small = f
		}
	}
	b, _ := os.ReadFile(small)
	r := rand.New(rand.NewSource(1))
	for range 300 {
		c := append([]byte(nil), b...)
		for range 50 {
			c[944632+r.Intn(min(len(c)-944632, 1<<16))] = byte(r.Intn(256))
		}
		p := filepath.Join(t.TempDir(), "roto.AppImage")
		os.WriteFile(p, c, 0o644)
		Icon(p) // no debe colgarse ni romper
	}
}

func stat(f string) int64 { st, _ := os.Stat(f); return st.Size() }
