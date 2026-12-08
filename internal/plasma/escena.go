// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package plasma

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/LostXXI/nekowall/internal/sys"
)

// El fondo de escenas en vivo («NekoWall · Escena») lo instala install.sh. La versión portable lo trae compilado a su
// lado (plasma/org.nekowall.escena) y, como Plasma solo carga fondos de sus carpetas, lo copia a la del usuario la
// primera vez que pone una escena, con una marca: así el modo prueba y el desinstalador de la portable saben que
// pueden quitarlo (el que instaló install.sh no se toca).

// copiedMark es el archivo que señala, dentro del fondo de escenas copiado, que lo puso una versión portable (también
// lo busca desinstalar.sh).
const copiedMark = ".nekowall-portable"

// sceneLib es el módulo compilado dentro del paquete del fondo de escenas.
var sceneLib = filepath.Join("contents", "ui", "escena", "libnekowallescena.so")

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
// del modo prueba: se ejecuta sin NekoWall, quizá sin el pendrive).
func removePortableScenePlugin() string {
	dst := sys.ShellQuote(userScenePlugin())
	return "# el fondo de escenas que copió la versión portable\n" +
		"[ -f " + sys.ShellQuote(filepath.Join(userScenePlugin(), copiedMark)) + " ] && rm -rf " + dst + "\n" +
		"dbus-send --session --dest=org.kde.KWin /Scripting org.kde.kwin.Scripting.unloadScript string:nekowall-raton " +
		"2>/dev/null || true"
}
