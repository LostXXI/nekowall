// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Ventana «Ajustar escena»: las opciones de una escena de Wallpaper Engine con su vista previa (fotogramas que dibuja
// `wlselector scene frame`).

// scenePreview es la vista previa en curso: una cada vez; si mientras tanto cambian las opciones, se dibuja después la
// última.
type scenePreview struct {
	running bool
	pending *previewJob
	n       int
}

type previewJob struct {
	path   string
	values map[string]any
	w, h   int
}

func (b *bridge) connectScenes() {
	b.Do("openScene", func(a qml.Args) { b.openScene(a.Str(0), a.Str(1), a.Str(2)) })
	b.Do("scenePreview", func(a qml.Args) {
		b.requestPreview(previewJob{a.Str(0), a.At(1).Map(), max(a.Int(2), 160), max(a.Int(3), 90)})
	})
	b.Do("saveScene", func(a qml.Args) { b.saveScene(a.Str(0), a.Str(1), a.At(2).Map(), a.Bool(3)) })
	b.Do("loadSceneSettings", func(qml.Args) { b.sceneSettings() })
	b.Do("setSceneSettings", func(a qml.Args) {
		live := "off"
		if a.Bool(0) {
			live = "on"
		}
		sound := "on"
		if !a.Bool(3) {
			sound = "off"
		}
		music := "on"
		if !a.Bool(4) {
			music = "off"
		}
		camera := "off"
		if a.Bool(5) {
			camera = "on"
		}
		zoom := a.Int(6)
		if zoom < 105 || zoom > 130 {
			zoom = 110
		}
		b.sceneSettings("--live", live, "--fps", strconv.Itoa(max(5, a.Int(1))), "--quality", strconv.FormatFloat(a.Num(2), 'f', 2, 64),
			"--sound", sound, "--media", music, "--camera", camera, "--camera-zoom", strconv.Itoa(zoom))
	})
	b.sceneSettings()
}

// sceneSettings lee (y, con opciones, cambia) los ajustes generales de las escenas.
func (b *bridge) sceneSettings(set ...string) {
	b.run(func(r result) {
		if r.err != nil {
			b.problem("Ajustes de las escenas: %v", r.err)
			return
		}
		b.Set(map[string]any{"sceneSettings": r.json().Any})
	}, append([]string{"scene", "settings", "--json"}, set...)...)
}

// openScene lee las opciones de la escena y abre la ventana.
func (b *bridge) openScene(id, path, name string) {
	b.run(func(r result) {
		if r.err != nil {
			b.problem("No se pudieron leer las opciones de «%s»: %v", name, r.err)
			return
		}
		o := r.json().Map()
		o["id"], o["path"], o["name"] = id, path, name
		b.Emit("sceneReady", o)
	}, "scene", "props", path, "--json")
}

// setArgs son las opciones como «--set nombre=valor» (o, sin prefijo, «nombre=valor»).
func setArgs(values map[string]any, prefix string) []string {
	var out []string
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		v := values[k]
		s := ""
		switch x := v.(type) {
		case string:
			s = x
		case bool:
			s = strconv.FormatBool(x)
		case float64:
			s = strconv.FormatFloat(x, 'f', -1, 64)
		default:
			s = jsonv.Text(v)
		}
		if prefix != "" {
			out = append(out, prefix)
		}
		out = append(out, k+"="+s)
	}
	return out
}

func (b *bridge) requestPreview(j previewJob) {
	if b.preview.running {
		b.preview.pending = &j
		return
	}
	b.preview.running = true
	b.preview.n++
	dir := filepath.Join(sys.CacheDir(), "vista-escena")
	os.MkdirAll(dir, 0o755)
	out := filepath.Join(dir, fmt.Sprintf("vista-%d.png", b.preview.n))
	args := append([]string{"scene", "frame", j.path, "--out", out, "--size", fmt.Sprintf("%dx%d", j.w&^1, j.h&^1)},
		setArgs(j.values, "--set")...)
	b.run(func(r result) {
		b.preview.running = false
		if r.err != nil {
			b.Emit("scenePreviewFailed", r.err.Error())
		} else {
			b.Emit("scenePreviewReady", j.path, out)
			old, _ := filepath.Glob(filepath.Join(dir, "vista-*.png"))
			for _, f := range old { // las anteriores ya no se ven
				if f != out {
					os.Remove(f)
				}
			}
		}
		if p := b.preview.pending; p != nil {
			b.preview.pending = nil
			b.requestPreview(*p)
		}
	}, args...)
}

// saveScene guarda las opciones que cambió el usuario (las demás quedan como las dejó el autor) y, si se pide, la pone.
func (b *bridge) saveScene(id, path string, changed map[string]any, applyNow bool) {
	args := []string{"scene", "reset", path}
	if len(changed) > 0 {
		args = append([]string{"scene", "set", path, "--replace"}, setArgs(changed, "")...)
	}
	b.run(func(r result) {
		if r.err != nil {
			b.problem("No se pudieron guardar las opciones: %v", r.err)
			return
		}
		if applyNow {
			b.apply(id)
		} else {
			b.notice("Opciones guardadas: se usan la próxima vez que pongas la escena")
		}
	}, args...)
}
