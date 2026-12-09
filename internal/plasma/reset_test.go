// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package plasma

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultImage(t *testing.T) {
	home, share := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_DATA_DIRS", share)
	old := systemDataDirs
	systemDataDirs = nil
	t.Cleanup(func() { systemDataDirs = old })
	os.MkdirAll(filepath.Join(share, "wallpapers/Next"), 0o755)
	if got := defaultImage(); got != filepath.Join(share, "wallpapers/Next") {
		t.Fatal("sin tema: Next", got)
	}
	// Un tema global que trae otro fondo (como Debian).
	os.MkdirAll(filepath.Join(home, "config"), 0o755)
	os.WriteFile(filepath.Join(home, "config/kdeglobals"), []byte("[KDE]\nLookAndFeelPackage=org.debian.desktop\n"), 0o644)
	lf := filepath.Join(share, "plasma/look-and-feel/org.debian.desktop/contents")
	os.MkdirAll(lf, 0o755)
	os.WriteFile(filepath.Join(lf, "defaults"), []byte("[kdeglobals][General]\nImage=Nada\n[Wallpaper]\nImage=Ceratopsian\n"), 0o644)
	os.MkdirAll(filepath.Join(share, "wallpapers/Ceratopsian"), 0o755)
	if got := defaultImage(); got != filepath.Join(share, "wallpapers/Ceratopsian") {
		t.Fatal(got)
	}
}
