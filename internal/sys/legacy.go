// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package sys

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// WLSelector se llamaba NekoWall. Sus carpetas (~/.config/nekowall, ~/.local/share/nekowall, ~/.cache/nekowall y, en
// la portable, datos/*/nekowall) se mudan solas a las de ahora la primera vez que arranca WLSelector: se mueven (no se
// copian), así que es instantáneo aunque SteamCMD ocupe gigas, y la sesión de Steam sigue abierta.

// LegacyName es el nombre de antes en carpetas, programas e identificadores.
const LegacyName = "nekowall"

// legacyFiles son los archivos de la carpeta de datos que guardan su propia ruta: se corrige al mudarla.
var legacyFiles = []string{
	"steamcmd/home/Steam/steamapps/libraryfolders.vdf",
	"steamcmd/home/Steam/config/libraryfolders.vdf",
}

var legacyOnce sync.Once

// MoveLegacy muda las carpetas de NekoWall a las de WLSelector. Va lo primero en main, en los dos programas (antes que
// Qt, que crearía la carpeta de ajustes vacía), y solo ahí: dentro de las pruebas no hace nada, para no mover las
// carpetas de verdad de quien las ejecuta. Si algo no se puede mover, se avisa y se queda.
func MoveLegacy() {
	if testing.Testing() {
		return
	}
	legacyOnce.Do(func() {
		for _, d := range []struct {
			home func() string
			sub  string
		}{{ConfigHome, "config"}, {DataHome, "share"}, {CacheHome, "cache"}} {
			base := ownBase(d.home, d.sub)
			if err := moveLegacyDir(filepath.Join(base, LegacyName), filepath.Join(base, Name), d.sub == "cache"); err != nil {
				fmt.Fprintln(os.Stderr, "aviso: no se pudo mudar lo de NekoWall a WLSelector:", err)
			}
		}
	})
}

// moveLegacyDir mueve old a dir. Si dir ya existe (otro proceso arrancó a la vez, o Qt la creó), se mueve lo de dentro
// que dir aún no tenga; lo que tengan los dos se queda en old. old desaparece si queda vacía. cache: es la caché.
func moveLegacyDir(old, dir string, cache bool) error {
	if !IsDir(old) {
		return nil
	}
	if !Exists(dir) {
		if err := os.Rename(old, dir); err != nil && !Exists(dir) {
			return err
		}
		if !Exists(old) {
			fixLegacyDir(old, dir, cache)
			return nil
		}
	}
	entries, err := os.ReadDir(old)
	if err != nil {
		return err
	}
	var errs []string
	for _, e := range entries {
		from, to := filepath.Join(old, e.Name()), filepath.Join(dir, e.Name())
		if Exists(to) {
			continue
		}
		if err := os.Rename(from, to); err != nil {
			errs = append(errs, err.Error())
		}
	}
	fixLegacyDir(old, dir, cache)
	os.Remove(old) // solo si quedó vacía
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// fixLegacyDir corrige lo de dentro que llevaba el nombre o la ruta de antes.
func fixLegacyDir(old, dir string, cache bool) {
	// Los ajustes de la ventana (Qt): <config>/nekowall.conf → <config>/wlselector.conf.
	if conf := filepath.Join(dir, LegacyName+".conf"); IsFile(conf) && !Exists(filepath.Join(dir, Name+".conf")) {
		os.Rename(conf, filepath.Join(dir, Name+".conf"))
	}
	// La caché de Qt (QML compilado): se regenera sola.
	if sub := filepath.Join(dir, LegacyName); cache && IsDir(sub) {
		os.RemoveAll(sub)
	}
	for _, f := range legacyFiles {
		p := filepath.Join(dir, f)
		if text := ReadText(p); strings.Contains(text, old+"/") {
			WriteIfChanged(p, strings.ReplaceAll(text, old+"/", dir+"/"))
		}
	}
}

// LegacyPath traduce una ruta de una carpeta de NekoWall (ajustes, datos o caché) a la de WLSelector; ok es false si
// no era de ninguna (lo que guardó el escritorio, p. ej. el bucle de una escena, puede seguir con la ruta vieja).
func LegacyPath(p string) (string, bool) {
	for _, d := range []struct {
		home func() string
		sub  string
	}{{ConfigHome, "config"}, {DataHome, "share"}, {CacheHome, "cache"}} {
		base := ownBase(d.home, d.sub)
		if rest, ok := strings.CutPrefix(p, filepath.Join(base, LegacyName)+"/"); ok {
			return filepath.Join(base, Name, rest), true
		}
	}
	return p, false
}
