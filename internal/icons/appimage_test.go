// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package icons

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppImageThumb(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("WLSELECTOR_PORTABLE", "")
	if !isAppImage("", "Programa-x86_64.AppImage") || !isAppImage("application/vnd.appimage", "x") || isAppImage("image/png", "a.png") {
		t.Error("isAppImage")
	}
	// Un «AppImage» que no lo es: sin icono, y no se vuelve a leer.
	bad := filepath.Join(t.TempDir(), "falso.AppImage")
	os.WriteFile(bad, []byte("no soy un AppImage"), 0o755)
	it := &item{path: bad, file: "falso.AppImage", size: 18, mtime: 1}
	if appImageThumb(it) != "" {
		t.Error("sin icono")
	}
	if m, _ := filepath.Glob(filepath.Join(os.Getenv("XDG_CACHE_HOME"), "wlselector/iconos-appimage/*.no")); len(m) != 1 {
		t.Error("debe recordar que no tiene icono", m)
	}
	// Uno de verdad (solo con WLSELECTOR_APPIMAGES).
	dir := os.Getenv("WLSELECTOR_APPIMAGES")
	files, _ := filepath.Glob(filepath.Join(dir, "*.AppImage"))
	if len(files) == 0 {
		return
	}
	st, _ := os.Stat(files[0])
	it = &item{path: files[0], file: filepath.Base(files[0]), size: st.Size(), mtime: st.ModTime().Unix()}
	u := appImageThumb(it)
	if !strings.HasPrefix(u, "file://") || !strings.Contains(u, "iconos-appimage") {
		t.Fatal(u)
	}
	os.Chmod(files[0], 0) // la segunda vez sale de la caché, sin abrir el AppImage
	defer os.Chmod(files[0], st.Mode())
	if appImageThumb(it) != u {
		t.Error("caché")
	}
}
