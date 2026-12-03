// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package apps

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LostXXI/nekowall/internal/sys"
)

func TestFoldersOpenWithTheUsersFileManager(t *testing.T) {
	home := t.TempDir()
	write := func(path, text string) {
		p := filepath.Join(home, path)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home+"/.config")
	t.Setenv("XDG_DATA_HOME", home+"/.local/share")
	t.Setenv("XDG_DATA_DIRS", home+"/sistema")
	t.Setenv("XDG_CONFIG_DIRS", home+"/etc")
	t.Setenv("XDG_CURRENT_DESKTOP", "LXQt") // como arranca NekoWall los iconos cuando sustituye a pcmanfm-qt
	for _, fm := range []string{"dolphin", "pcmanfm-qt"} {
		write("bin/"+fm, "#!/bin/sh\necho "+fm+" \"$@\" > "+home+"/abierto\n")
		write("sistema/applications/"+fm+".desktop", "[Desktop Entry]\nType=Application\nName=X\nExec="+home+"/bin/"+fm+" %U\n")
	}
	write("sistema/applications/lxqt-mimeapps.list", "[Default Applications]\ninode/directory=pcmanfm-qt.desktop\n")
	if d := Default("inode/directory"); d != "pcmanfm-qt.desktop" {
		t.Error("sin elección del usuario:", d)
	}
	// El usuario elige Dolphin (antes había uno que ya no está instalado).
	write(".config/mimeapps.list", "[Added Associations]\ninode/directory=pcmanfm-qt.desktop;\n\n[Default Applications]\ninode/directory=borrado.desktop;dolphin.desktop;\n")
	if !OpenFolder("/una carpeta") {
		t.Fatal("no abrió")
	}
	got := ""
	for end := time.Now().Add(3 * time.Second); got == "" && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		got = sys.ReadText(home + "/abierto")
	}
	if got != "dolphin /una carpeta\n" {
		t.Errorf("abrió «%s»", got)
	}
}
