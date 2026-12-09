// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"errors"
	"fmt"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/plasma"
)

// migrateCommand es la orden interna con la que install.sh termina la mudanza desde NekoWall (el nombre de antes).
const migrateCommand = "_mudanza"

// cmdMigrate vuelve a poner con WLSelector el fondo que se ve en cada pantalla. install.sh la llama al instalar sobre
// NekoWall, después de cerrar sus programas y quitar sus arranques y atajos; las carpetas ya se mudaron al arrancar
// (sys.MoveLegacy). Solo se vuelven a poner los fondos de la biblioteca que dependían del programa viejo: en KDE, las
// escenas (las imágenes y los vídeos los conserva Plasma), también las de las pantallas desconectadas; en los demás
// escritorios, todos (los vídeos los movían los procesos de NekoWall). --pin: en KDE, el lanzador de NekoWall fijado en
// la barra de tareas pasa a ser el de WLSelector.
func (a *app) cmdMigrate(o options) error {
	st, err := a.Status()
	if err != nil {
		return err
	}
	type target struct {
		monitor string
		w       *backend.Wallpaper
	}
	var list []target
	if st.Capabilities.PerMonitor {
		for _, m := range st.Monitors {
			list = append(list, target{m.Name, m.Current})
		}
	}
	if len(list) == 0 {
		list = []target{{"", st.Current}}
	}
	p, isPlasma := a.Backend.(*plasma.Backend)
	n := 0
	var errs []error
	for _, t := range list {
		if t.w == nil || isPlasma && t.w.Kind != backend.Scene {
			continue
		}
		e, err := a.Library.GetByPath(t.w.Path)
		if err != nil || e == nil {
			continue // no es de la biblioteca: no lo puso NekoWall
		}
		if err := a.Apply(&e.Wallpaper, t.monitor); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", e.Path, err))
			continue
		}
		n++
	}
	if isPlasma {
		// Los escritorios que siguen con la escena de NekoWall: los de las pantallas que ahora no están conectadas.
		if m, err := p.MigrateLegacyScenes(); err != nil {
			errs = append(errs, fmt.Errorf("las escenas de las pantallas desconectadas: %w", err))
		} else {
			n += m
		}
		if o.has("--pin") {
			if err := p.RenamePin(); err != nil {
				errs = append(errs, fmt.Errorf("el lanzador de la barra de tareas: %w", err))
			}
		}
		p.DropLegacy()
	}
	fmt.Println("Fondos puestos de nuevo con WLSelector:", n)
	return errors.Join(errs...)
}
