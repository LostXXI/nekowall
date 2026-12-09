// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/LostXXI/wlselector/internal/wepkg"
)

// assets busca los archivos de una escena: primero en su scene.pkg (o en su carpeta, si viene suelta), luego en la
// instalación de Wallpaper Engine (assets/, donde están los shaders base, las texturas util/… y los efectos que trae).
type assets struct {
	dir string         // carpeta de la escena
	pkg *wepkg.Package // nil si la escena viene en archivos sueltos
	we  string         // …/wallpaper_engine/assets
	// mediaArt: algún JSON de la escena usa la portada de lo que suena ($mediaThumbnail)
	mediaArt bool
}

func openAssets(dir, we string) (*assets, error) {
	a := &assets{dir: dir, we: we}
	p, err := wepkg.Open(filepath.Join(dir, "scene.pkg"))
	switch {
	case err == nil:
		a.pkg = p
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	return a, nil
}

func (a *assets) close() {
	if a.pkg != nil {
		a.pkg.Close()
	}
}

// safe dice si una ruta de dentro de la escena no se sale de su carpeta.
func safe(name string) (string, bool) {
	name = path.Clean(strings.ReplaceAll(name, "\\", "/"))
	return name, name != ".." && !strings.HasPrefix(name, "../") && !path.IsAbs(name)
}

// read lee un archivo. effect es la carpeta del efecto que lo pide («waterwaves»): los efectos de Wallpaper Engine
// traen sus materiales y shaders en assets/effects/<efecto>/.
func (a *assets) read(name, effect string) ([]byte, error) {
	name, ok := safe(name)
	if !ok {
		return nil, os.ErrNotExist
	}
	if a.pkg != nil {
		if b, err := a.pkg.Read(name); err == nil {
			return b, nil
		}
	} else if b, err := os.ReadFile(filepath.Join(a.dir, name)); err == nil {
		return b, nil
	}
	if a.we == "" {
		return nil, os.ErrNotExist
	}
	if b, err := os.ReadFile(filepath.Join(a.we, name)); err == nil {
		return b, nil
	}
	if effect != "" {
		if b, err := os.ReadFile(filepath.Join(a.we, "effects", effect, name)); err == nil {
			return b, nil
		}
	}
	return nil, os.ErrNotExist
}

// effectName saca «waterwaves» de «effects/waterwaves/effect.json» (y «blur» de «effects/workshop/123/blur/effect.json»).
func effectName(file string) string {
	dir := path.Dir(path.Clean(strings.ReplaceAll(file, "\\", "/")))
	if dir == "." || dir == "/" {
		return ""
	}
	return path.Base(dir)
}
