// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/hw"
	"github.com/LostXXI/wlselector/internal/library"
	"github.com/LostXXI/wlselector/internal/steam"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Órdenes que crean o transforman archivos: miniaturas, conversiones y descargas.

// makeThumb crea una miniatura con ffmpeg: JPEG de 640 px de ancho máximo. En vídeos, del segundo 1 y, si el vídeo es más
// corto, del primer fotograma.
func makeThumb(w backend.Wallpaper) error {
	out := thumbPath(w.ID)
	if w.Kind == backend.Scene { // de su vista previa (imagen o GIF)
		p, err := steam.ReadProject(filepath.Dir(w.Path))
		if err != nil || p.Preview == "" {
			return errors.New("la escena no trae vista previa")
		}
		w = backend.Wallpaper{ID: w.ID, Path: p.Preview, Kind: backend.Static}
	}
	tmp := strings.TrimSuffix(out, ".jpg") + ".tmp.jpg"
	run := func(seek ...string) error {
		args := append([]string{"-v", "error", "-y", "-nostdin"}, seek...)
		_, stderr, err := sys.Exec("ffmpeg", append(args, "-i", w.Path, "-frames:v", "1", "-vf", "scale='min(640,iw)':-2", "-q:v", "4", tmp)...)
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("no se pudo ejecutar ffmpeg: %w", err)
		}
		if err != nil || !sys.NotEmpty(tmp) {
			return errors.New(sys.LastLine(stderr, "falló ffmpeg"))
		}
		return nil
	}
	if w.Kind != backend.Video || run("-ss", "1") != nil {
		if err := run(); err != nil {
			return err
		}
	}
	return os.Rename(tmp, out)
}

func (a *app) cmdThumbs(o options) error {
	if err := os.MkdirAll(thumbsDir(), 0o755); err != nil {
		return err
	}
	all, err := a.Library.List(library.Filter{})
	if err != nil {
		return err
	}
	var todo []library.Entry
	for _, e := range all {
		if !e.Missing && (o.has("--force") || !sys.Fresh(thumbPath(e.ID), e.Path)) {
			todo = append(todo, e)
		}
	}
	jobs := make(chan library.Entry)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed []string
	for range min(runtime.NumCPU(), 4) {
		wg.Go(func() {
			for e := range jobs {
				if err := makeThumb(e.Wallpaper); err != nil {
					mu.Lock()
					failed = append(failed, e.Path+": "+err.Error())
					mu.Unlock()
				}
			}
		})
	}
	for _, e := range todo {
		jobs <- e
	}
	close(jobs)
	wg.Wait()
	fmt.Printf("Miniaturas: %d nuevas · %d ya estaban · %d errores\n", len(todo)-len(failed), len(all)-len(todo), len(failed))
	for _, f := range failed {
		fmt.Fprintln(os.Stderr, " ", f)
	}
	return nil
}

func (a *app) cmdProbe(o options) error {
	out := []any{}
	for _, p := range collectVideos(o.args()) {
		i, err := probe(p)
		if err != nil {
			out = append(out, map[string]any{"path": p, "error": err.Error()})
			continue
		}
		out = append(out, map[string]any{"path": p, "name": backend.Stem(p), "width": i.width, "height": i.height,
			"fps": round2(i.fps), "duration": i.duration, "codec": i.codec, "codecName": hw.Name(i.codec), "bits": i.bits,
			"suits": hardware().Suits(i.codec, i.bits)})
	}
	printJSON(out)
	return nil
}

func round2(x float64) float64 { return float64(int(x*100+0.5)) / 100 }

func (a *app) cmdFitSource(o options) error {
	p, err := o.first("la ruta")
	if err != nil {
		return err
	}
	c, err := sys.Canonical(p)
	if err != nil {
		return fmt.Errorf("%s: %s", p, sys.Reason(err))
	}
	src := a.fitSource(c)
	i, err := probe(src)
	if err != nil {
		return err
	}
	out := map[string]any{"source": src, "width": i.width, "height": i.height, "preview": src}
	if backend.KindOf(src) == backend.Video {
		if out["preview"], err = previewFrame(src); err != nil {
			return err
		}
		out["video"] = true
	}
	printJSON(out)
	return nil
}

// frameOption es el encuadre pedido para una imagen, o nil si no se pidió ninguno.
func frameOption(o options, sw, sh int) (*frame, error) {
	scale, e1 := o.number("--scale")
	sx, e2 := o.number("--scale-x")
	sy, e3 := o.number("--scale-y")
	x, e4 := o.number("--x")
	y, e5 := o.number("--y")
	for _, err := range []error{e1, e2, e3, e4, e5} {
		if err != nil {
			return nil, err
		}
	}
	// Ancho y alto por separado (imagen estirada); --scale vale para los dos.
	if sx == nil {
		sx = scale
	}
	if sy == nil {
		sy = scale
	}
	if sx == nil && sy == nil {
		return nil, nil
	}
	if sx == nil || sy == nil {
		return nil, errors.New("faltan --scale-x o --scale-y (o usa --scale para los dos)")
	}
	f := &frame{sw: sw, sh: sh, sx: *sx, sy: *sy}
	if x != nil {
		f.x = *x
	}
	if y != nil {
		f.y = *y
	}
	fill := o.or("--fill", "blur")
	f.black = fill == "black" || fill == "negro"
	return f, nil
}

// showing son las pantallas que muestran ese fondo ahora mismo ("" = todas, si el escritorio no las distingue).
func (a *app) showing(path string) []string {
	s, err := a.Status()
	if err != nil {
		return nil
	}
	if len(s.Monitors) == 0 {
		if s.Current != nil && s.Current.Path == path {
			return []string{""}
		}
		return nil
	}
	var out []string
	for _, m := range s.Monitors {
		if m.Current != nil && m.Current.Path == path {
			out = append(out, m.Name)
		}
	}
	return out
}

// cmdOptimize convierte un fondo y, si se pide, hace que la biblioteca use la copia en lugar del original. La última línea
// de la salida es JSON con el resultado (las anteriores son «progress N»).
func (a *app) cmdOptimize(o options) error {
	arg, err := o.first("el id o la ruta")
	if err != nil {
		return err
	}
	height, e1 := o.integer("--height", 1080)
	width, e2 := o.integer("--width", 1920)
	fps, e3 := o.integer("--fps", 30)
	for _, err := range []error{e1, e2, e3} {
		if err != nil {
			return err
		}
	}
	f, err := frameOption(o, width, height)
	if err != nil {
		return err
	}
	// target: el archivo que el usuario tiene en la biblioteca (puede ser una copia ya ajustada).
	var target string
	if sys.Exists(arg) {
		if target, err = sys.Canonical(arg); err != nil {
			return err
		}
	} else {
		e, err := a.Library.Get(arg)
		if err != nil {
			return err
		}
		if e == nil {
			return fmt.Errorf("id o ruta desconocida: %s", arg)
		}
		target = e.Path
	}

	isImage := backend.KindOf(target) == backend.Static
	fitted := isImage || f != nil // encuadrado: siempre desde el original, y se apunta cuál era
	source := target
	var c converted
	if !isImage && f != nil {
		// Un vídeo encuadrado: también desde el original (encuadrar una copia ya encuadrada perdería calidad).
		source = a.fitSource(target)
		if c, err = fitVideo(source, *f, fps, o.or("--codec", "auto"), defaultFolder(a.Library), wholeBar); err != nil {
			return err
		}
		if err := a.Library.SetState("fit_source@"+canonicalOr(c.out), source); err != nil {
			return err
		}
	} else if isImage {
		// Las imágenes se ajustan siempre desde el original: recortar una copia perdería calidad.
		source = a.fitSource(target)
		if c, err = fitImage(source, width, height, defaultFolder(a.Library), f); err != nil {
			return err
		}
		if err := a.Library.SetState("fit_source@"+canonicalOr(c.out), source); err != nil {
			return err
		}
	} else if c, err = convert(source, height, fps, false, o.or("--codec", "auto"), wholeBar); err != nil {
		return err
	}

	showing := a.showing(target) // al terminar se les pone la copia
	newID, reapplied := "", 0
	if o.has("--replace-in-library") {
		if newID, err = a.replace(target, c.out); err != nil {
			return err
		}
		for _, m := range showing {
			if _, err := a.ApplyTarget(newID, m); err == nil {
				reapplied++
			}
		}
		// «Guardar y aplicar»: ponerla de fondo (en --monitor o en todas) si no lo era ya.
		if o.has("--apply") && len(showing) == 0 {
			if _, err := a.ApplyTarget(newID, o.or("--monitor", "")); err != nil {
				return err
			}
			reapplied++
		}
		// La copia anterior (hecha por WLSelector, nunca el original) ya no hace falta.
		if fitted && target != source {
			os.Remove(target)
			os.Remove(thumbPath(backend.IDForPath(target)))
		}
	}
	printJSON(map[string]any{"ok": true, "source": source, "out": c.out, "id": newID, "encoder": c.encoder, "reused": c.reused, "reapplied": reapplied})
	return nil
}

func canonicalOr(p string) string {
	if c, err := sys.Canonical(p); err == nil {
		return c
	}
	return p
}

// replace hace que la biblioteca use copied en lugar de old (conservando si era favorito). Devuelve el id nuevo.
func (a *app) replace(old, copied string) (string, error) {
	before, err := a.Library.GetByPath(old)
	if err != nil {
		return "", err
	}
	if _, err := a.Library.Import(copied); err != nil {
		return "", err
	}
	e, err := a.Library.GetByPath(canonicalOr(copied))
	if err != nil {
		return "", err
	}
	if e == nil {
		return "", errors.New("la copia no quedó en la biblioteca")
	}
	if before != nil {
		if before.Favorite {
			if _, err := a.Library.SetFavorite(e.ID, true); err != nil {
				return "", err
			}
		}
		if _, err := a.Library.Remove(before.ID); err != nil {
			return "", err
		}
	}
	return e.ID, nil
}

// ── Enlaces ─────────────────────────────────────────────────────────────────

func (a *app) cmdLinkInfo(o options) error {
	url, err := o.first("el enlace")
	if err != nil {
		return err
	}
	v, err := linkInfo(url)
	if err == nil {
		printJSON(v)
	}
	return err
}

func (a *app) cmdLinkPreview(o options) error {
	url, err := o.first("el enlace")
	if err != nil {
		return err
	}
	out := filepath.Join(sys.CacheDir(), "vista-previa.mp4")
	if err = makePreview(url, out); err == nil {
		printJSON(map[string]any{"path": out})
	}
	return err
}

func (a *app) cmdLinkDownload(o options) error {
	url, err := o.first("el enlace")
	if err != nil {
		return err
	}
	d := download{url: url, format: o.or("--format", "directo"), title: o.or("--title", "fondo"), reencode: o.has("--reencode"),
		audio: o.has("--audio"),
		codec: o.or("--codec", "auto"), tmpDir: filepath.Join(sys.CacheDir(), "descargas")}
	if d.convertTo, err = o.integer("--convert", 0); err != nil {
		return err
	}
	if d.outDir = o.or("--out", ""); d.outDir == "" {
		if d.outDir = defaultFolder(a.Library); d.outDir == "" {
			return errors.New("no encuentro tu carpeta de fondos")
		}
	}
	p, err := d.run()
	if err == nil {
		printJSON(map[string]any{"path": p, "missing": d.missing})
	}
	return err
}
