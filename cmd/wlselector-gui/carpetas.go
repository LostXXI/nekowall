// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"github.com/LostXXI/wlselector/internal/apps"
	"github.com/LostXXI/wlselector/internal/qml"
)

// Ajustes → Biblioteca: las carpetas de la biblioteca y el gestor de archivos con que se abren.

const fileManagerKey = "files/manager"

// preferredFileManager es el gestor de archivos elegido en Ajustes ("" = el predeterminado del sistema). Lo usan la
// ventana y los iconos del escritorio (otro proceso: lo leen de los ajustes cada vez).
func preferredFileManager() string { return qml.Setting(fileManagerKey, "") }

func (b *bridge) connectFolders() {
	b.Do("loadFolders", func(qml.Args) { b.loadFolders() })
	b.Do("removeFolder", func(a qml.Args) { b.removeFolder(a.Str(0)) })
	b.Do("openFolder", func(a qml.Args) { apps.OpenFolder(a.Str(0)) })
	b.Do("loadFileManagers", func(qml.Args) { b.loadFileManagers() })
	b.Do("setFileManager", func(a qml.Args) {
		qml.SetSetting(fileManagerKey, a.Str(0))
		b.loadFileManagers()
	})
}

func (b *bridge) loadFolders() {
	b.run(func(r result) {
		if r.err == nil {
			b.Set(map[string]any{"libraryFolders": raw(r.json().List())})
		}
	}, "folders", "--json")
}

func (b *bridge) removeFolder(path string) {
	b.run(func(r result) {
		if r.err != nil {
			b.problem("No se pudo quitar la carpeta: %v", r.err)
			return
		}
		n := r.json().Get("removed").Int()
		if n == 1 {
			b.notice("Carpeta quitada de la biblioteca (1 fondo). Los archivos siguen en su sitio.")
		} else {
			b.notice("Carpeta quitada de la biblioteca (%d fondos). Los archivos siguen en su sitio.", n)
		}
		b.loadFolders()
		b.loadList()
	}, "folders", "--remove", path, "--json")
}

// loadFileManagers: los gestores instalados, el elegido y cuál es el predeterminado del sistema.
func (b *bridge) loadFileManagers() {
	list := []any{}
	for _, m := range apps.FileManagers() {
		list = append(list, map[string]any{"id": m.ID, "name": m.Name, "icon": m.Icon})
	}
	auto := ""
	if id := apps.Default("inode/directory"); id != "" {
		if auto = apps.Read(apps.Find(id)).Local("Name"); auto == "" {
			auto = id
		}
	}
	b.Set(map[string]any{"fileManagers": list, "fileManager": preferredFileManager(), "autoFileManager": auto})
}
