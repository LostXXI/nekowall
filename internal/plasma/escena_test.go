// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package plasma

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LostXXI/nekowall/internal/sys"
)

// El fondo de escenas que trae la portable se copia con su marca si no hay ninguno; si lo instaló install.sh (sin
// marca) no se toca; si lo puso otra portable y es distinto, se cambia.
func TestCopyScenePlugin(t *testing.T) {
	tmp := t.TempDir()
	write := func(dir, lib string) {
		for f, text := range map[string]string{sceneLib: lib, "metadata.json": "{}", "contents/ui/main.qml": "Item {}"} {
			os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755)
			os.WriteFile(filepath.Join(dir, f), []byte(text), 0o644)
		}
	}
	src, walls := filepath.Join(tmp, "pendrive", "plasma", ScenePlugin), filepath.Join(tmp, "wallpapers")
	dst := filepath.Join(walls, ScenePlugin)
	write(src, "v2")
	b := &Backend{pluginDirs: []string{walls}}

	if err := b.copyScenePlugin(src, dst); err != nil {
		t.Fatal(err)
	}
	if sys.ReadText(filepath.Join(dst, sceneLib)) != "v2" || !sys.IsFile(filepath.Join(dst, copiedMark)) || !b.ScenePluginInstalled() {
		t.Fatal("no se copió con su marca")
	}
	if st, _ := os.Stat(filepath.Join(dst, sceneLib)); st.Mode().Perm() != 0o755 {
		t.Fatalf("el módulo quedó con permisos %v", st.Mode().Perm())
	}

	write(src, "v3") // otra versión de la portable: se cambia
	if err := b.copyScenePlugin(src, dst); err != nil || sys.ReadText(filepath.Join(dst, sceneLib)) != "v3" {
		t.Fatal("no se cambió por la versión nueva", err)
	}

	os.Remove(filepath.Join(dst, copiedMark)) // como si lo hubiera instalado install.sh: no se toca
	write(dst, "instalado")
	if err := b.copyScenePlugin(src, dst); err != nil || sys.ReadText(filepath.Join(dst, sceneLib)) != "instalado" {
		t.Fatal("se pisó el instalado", err)
	}
	if err := b.copyScenePlugin("", dst); err != nil {
		t.Fatal(err)
	}

	// El script del modo prueba lo quita solo si tiene la marca.
	if s := removePortableScenePlugin(); !strings.Contains(s, copiedMark) || !strings.Contains(s, "unloadScript") {
		t.Fatalf("script: %s", s)
	}
}
