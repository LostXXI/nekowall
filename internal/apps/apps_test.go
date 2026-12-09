// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package apps

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LostXXI/wlselector/internal/sys"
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
	t.Setenv("XDG_CURRENT_DESKTOP", "LXQt") // como arranca WLSelector los iconos cuando sustituye a pcmanfm-qt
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

func TestFileManagers(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(data, "user"))
	t.Setenv("XDG_DATA_DIRS", filepath.Join(data, "sys"))
	write := func(dir, name, body string) {
		os.MkdirAll(filepath.Join(data, dir, "applications"), 0o755)
		os.WriteFile(filepath.Join(data, dir, "applications", name), []byte("[Desktop Entry]\n"+body), 0o644)
	}
	write("sys", "org.kde.dolphin.desktop", "Name=Dolphin\nExec=dolphin %u\nIcon=system-file-manager\nMimeType=inode/directory;\nCategories=Qt;KDE;System;FileTools;FileManager;\n")
	write("sys", "thunar.desktop", "Name=Thunar File Manager\nName[es]=Gestor de archivos Thunar\nExec=thunar %F\nMimeType=inode/directory;\nCategories=System;FileManager;\n")
	write("sys", "code.desktop", "Name=VS Code\nExec=code %F\nMimeType=inode/directory;text/plain;\nCategories=Development;\n") // abre carpetas, pero no es un gestor
	write("sys", "caja-folder-handler.desktop", "Name=Caja\nExec=caja %U\nNoDisplay=true\nMimeType=inode/directory;\nCategories=FileManager;\n")
	write("user", "thunar.desktop", "Name=Thunar\nHidden=true\n") // el usuario lo ocultó
	t.Setenv("LANG", "es_CL.UTF-8")
	got := FileManagers()
	if len(got) != 1 || got[0].ID != "org.kde.dolphin.desktop" || got[0].Name != "Dolphin" {
		t.Fatalf("%+v", got)
	}
}
