// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package plasma

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/sys"
)

// El fondo de escenas en vivo («WLSelector · Escena») lo instala install.sh. La versión portable lo trae compilado a su
// lado (plasma/org.wlselector.escena) y, como Plasma solo carga fondos de sus carpetas, lo copia a la del usuario la
// primera vez que pone una escena, con una marca: así el modo prueba y el desinstalador de la portable saben que
// pueden quitarlo (el que instaló install.sh no se toca).

// copiedMark es el archivo que señala, dentro del fondo de escenas copiado, que lo puso una versión portable (también
// lo busca desinstalar.sh).
const copiedMark = ".wlselector-portable"

// sceneLib es el módulo compilado dentro del paquete del fondo de escenas.
var sceneLib = filepath.Join("contents", "ui", "escena", "libwlselectorescena.so")

// userScenePlugin es donde se copia el fondo de escenas para el usuario.
func userScenePlugin() string {
	return filepath.Join(sys.DataHome(), "plasma", "wallpapers", ScenePlugin)
}

// bundledScenePlugin es el fondo de escenas que traen los programas a su lado (la portable, o la precompilada sin
// instalar: bin/../plasma), o "" si no lo traen.
func bundledScenePlugin() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	dir := filepath.Dir(exe)
	for _, d := range []string{filepath.Join(dir, "plasma", ScenePlugin), filepath.Join(dir, "..", "plasma", ScenePlugin)} {
		if sys.IsFile(filepath.Join(d, sceneLib)) {
			return filepath.Clean(d)
		}
	}
	return ""
}

// ensureScenePlugin copia el fondo de escenas que traen los programas si no hay ninguno instalado, o si el que hay lo
// puso una portable y es otra versión (Plasma usará el nuevo al reiniciarse; el de antes sigue funcionando).
func (b *Backend) ensureScenePlugin() error {
	return b.copyScenePlugin(bundledScenePlugin(), userScenePlugin())
}

// copyScenePlugin copia el fondo de escenas src (si no es "") a dst, con la marca, si hace falta.
func (b *Backend) copyScenePlugin(src, dst string) error {
	if src == "" {
		return nil
	}
	if b.ScenePluginInstalled() {
		if !sys.IsFile(filepath.Join(dst, copiedMark)) || samePackage(src, dst) {
			return nil
		}
	}
	tmp := dst + ".nuevo"
	os.RemoveAll(tmp)
	if err := copyTree(src, tmp); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, copiedMark), []byte(src+"\n"), 0o644); err != nil {
		os.RemoveAll(tmp)
		return err
	}
	os.RemoveAll(dst)
	return os.Rename(tmp, dst)
}

// samePackage dice si dos copias del fondo de escenas son iguales (su módulo y su interfaz).
func samePackage(a, b string) bool {
	for _, f := range []string{sceneLib, "metadata.json", filepath.Join("contents", "ui", "main.qml")} {
		x, err1 := os.ReadFile(filepath.Join(a, f))
		y, err2 := os.ReadFile(filepath.Join(b, f))
		if err1 != nil || err2 != nil || !bytes.Equal(x, y) {
			return false
		}
	}
	return true
}

// copyTree copia una carpeta con sus subcarpetas (solo carpetas y archivos normales).
func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		out := filepath.Join(to, rel)
		switch {
		case e.IsDir():
			return os.MkdirAll(out, 0o755)
		case e.Type().IsRegular():
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if filepath.Ext(p) == ".so" {
				mode = 0o755
			}
			return os.WriteFile(out, data, mode)
		}
		return nil
	})
}

// removePortableScenePlugin son las órdenes que quitan el fondo de escenas si lo copió una portable (para el script
// del modo prueba: se ejecuta sin WLSelector, quizá sin el pendrive).
func removePortableScenePlugin() string {
	dst := sys.ShellQuote(userScenePlugin())
	return "# el fondo de escenas que copió la versión portable\n" +
		"[ -f " + sys.ShellQuote(filepath.Join(userScenePlugin(), copiedMark)) + " ] && rm -rf " + dst + "\n" +
		"dbus-send --session --dest=org.kde.KWin /Scripting org.kde.kwin.Scripting.unloadScript string:wlselector-raton " +
		"2>/dev/null || true"
}

// DropLegacy quita lo de cuando se llamaba NekoWall que ya no se usa (el fondo de escenas viejo).
func (b *Backend) DropLegacy() { b.dropLegacyScenePlugin() }

// MigrateLegacyScenes pasa al fondo de escenas de WLSelector los escritorios que siguen con el de NekoWall: la misma
// escena con los mismos ajustes, ya dibujada por este programa. Sirve también para los escritorios de las pantallas
// que ahora no están conectadas (Plasma los guarda y los vuelve a usar al conectarlas), que no se pueden volver a
// poner pantalla por pantalla. Devuelve cuántos cambió.
func (b *Backend) MigrateLegacyScenes() (int, error) {
	if err := b.ensureScenePlugin(); err != nil {
		return 0, err
	}
	if !b.ScenePluginInstalled() {
		return 0, backend.ErrUnsupported("falta el fondo «WLSelector · Escena» (%s)", ScenePlugin)
	}
	out, err := b.evaluate(migrateLegacyJS(sceneCLI()))
	if err != nil {
		return 0, err
	}
	_, rest, ok := strings.Cut(out, "migradas=")
	n, err := strconv.Atoi(strings.TrimRightFunc(rest, func(r rune) bool { return r < '0' || r > '9' }))
	if !ok || err != nil {
		return 0, fmt.Errorf("Plasma no contestó cuántas escenas pasó: %s", strings.TrimSpace(out))
	}
	return n, nil
}

// migrateLegacyJS copia, en cada escritorio con el fondo de escenas de NekoWall, todas sus claves al de WLSelector
// (Cli pasa a ser cli) y lo activa. (Saltos de línea de verdad: gdbus estropea los «\n».)
func migrateLegacyJS(cli string) string {
	return `var n = 0;
var ds = desktops();
for (var i = 0; i < ds.length; i++) {
  var d = ds[i];
  if (d.wallpaperPlugin != "` + LegacyScenePlugin + `") continue;
  d.currentConfigGroup = ["Wallpaper", "` + LegacyScenePlugin + `", "General"];
  var claves = d.configKeys, v = {};
  for (var j = 0; j < claves.length; j++) v[claves[j]] = d.readConfig(claves[j]);
  ` + activate(ScenePlugin) + `
  for (var k in v) d.writeConfig(k, v[k]);
  d.writeConfig("Cli", ` + jsonv.Text(cli) + `);
  n++;
}
print("migradas=" + n);`
}

// dropLegacyScenePlugin quita el fondo de escenas de cuando se llamaba NekoWall (org.nekowall.escena, en la carpeta
// del usuario) en cuanto ya no lo usa ningún escritorio: lo pregunta a Plasma, porque su archivo de configuración se
// escribe con retraso. Si sigue en uso, se queda hasta el próximo fondo.
func (b *Backend) dropLegacyScenePlugin() {
	if len(b.pluginDirs) == 0 {
		return
	}
	dir := filepath.Join(b.pluginDirs[len(b.pluginDirs)-1], LegacyScenePlugin) // la del usuario va la última
	if !sys.IsDir(dir) {
		return
	}
	out, err := b.evaluate(`print("legacy=" + desktops().filter(function (d) { return d.wallpaperPlugin == "` +
		LegacyScenePlugin + `"; }).length);`)
	if err != nil || !strings.Contains(out, "legacy=0") {
		return
	}
	os.RemoveAll(dir)
}
