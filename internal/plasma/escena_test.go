// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package plasma

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/sys"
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

// Con el fondo de escenas de cuando se llamaba NekoWall, el fondo actual también es la escena; si Plasma guarda la
// configuración de los dos, cuenta la del activo.
func TestCurrentLegacyScene(t *testing.T) {
	groups := "\n[Containments][1][Wallpaper][" + ScenePlugin + "][General]\nScene=/nueva/project.json\n" +
		"\n[Containments][1][Wallpaper][" + LegacyScenePlugin + "][General]\nScene=/vieja/project.json\n"
	for plugin, want := range map[string]string{LegacyScenePlugin: "/vieja/project.json", ScenePlugin: "/nueva/project.json"} {
		text := strings.Replace(real, "wallpaperplugin=luisbocanegra.smart.video.wallpaper.reborn", "wallpaperplugin="+plugin, 1) + groups
		if w := parseCurrent(text, -1); w == nil || w.Kind != backend.Scene || w.Path != want {
			t.Fatalf("%s: %+v", plugin, w)
		}
	}
}

// El fondo de escenas viejo se quita al poner un fondo, pero solo cuando Plasma dice que ya no lo usa nadie.
func TestDropsTheLegacyScenePlugin(t *testing.T) {
	f := &fake{stdout: "legacy=1"}
	b := newBackend(t, f, false)
	old := filepath.Join(b.pluginDirs[0], LegacyScenePlugin)
	os.MkdirAll(old, 0o755)
	if err := b.Apply(file(t, "a.png"), ""); err != nil {
		t.Fatal(err)
	}
	if !sys.IsDir(old) || !strings.Contains(f.lastScript(), LegacyScenePlugin) {
		t.Fatal("lo quitó estando en uso, o no lo preguntó")
	}
	f.stdout = "legacy=0"
	b.Apply(file(t, "a.png"), "")
	if sys.IsDir(old) {
		t.Fatal("no lo quitó")
	}
	n := len(f.calls)
	b.Apply(file(t, "a.png"), "")
	if len(f.calls) != n+1 {
		t.Fatal("sin el viejo no hace falta preguntar")
	}
}

// Al mudarse desde NekoWall, los escritorios con su escena (también los de pantallas desconectadas) pasan al fondo de
// escenas de ahora, dibujados por este programa.
func TestMigratesLegacyScenes(t *testing.T) {
	f := &fake{stdout: "('migradas=2',)\n"}
	b := newBackend(t, f, false)
	if _, err := b.MigrateLegacyScenes(); !isKind(err, backend.Unsupported) || len(f.calls) != 0 {
		t.Fatal("sin el fondo de escenas no se puede:", err)
	}
	lib := filepath.Join(b.pluginDirs[0], ScenePlugin, sceneLib)
	os.MkdirAll(filepath.Dir(lib), 0o755)
	os.WriteFile(lib, nil, 0o755)
	SceneSettings.CLI = "/bin/wlselector"
	defer func() { SceneSettings.CLI = "" }()
	n, err := b.MigrateLegacyScenes()
	js := f.lastScript()
	if err != nil || n != 2 || !strings.Contains(js, `!= "`+LegacyScenePlugin+`"`) ||
		!strings.Contains(js, `d.wallpaperPlugin = "`+ScenePlugin+`"`) || !strings.Contains(js, `d.writeConfig("Cli", "/bin/wlselector")`) {
		t.Fatal(n, err, js)
	}
	f.stdout = "('',)"
	if _, err := b.MigrateLegacyScenes(); err == nil {
		t.Fatal("sin respuesta de Plasma no sabe cuántas pasó")
	}
}
