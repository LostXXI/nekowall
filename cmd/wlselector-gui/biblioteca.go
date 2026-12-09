// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/LostXXI/wlselector/internal/apps"
	"github.com/LostXXI/wlselector/internal/gpu"
	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Importar, quitar y vigilar las carpetas de la biblioteca.

func (b *bridge) connectLibrary() {
	b.Do("applyFile", func(a qml.Args) { b.applyFile(a.Str(0)) })
	b.Do("importPaths", func(a qml.Args) { b.importPaths(a.Strs(0)) })
	b.Do("importWithChoice", func(a qml.Args) { b.importWithChoice(a.Strs(0), a.At(1), a.Str(2), a.Str(3), a.Bool(4)) })
	b.Do("removeWallpaper", func(a qml.Args) { b.removeWallpaper(a.Str(0)) })
	b.Do("removeMany", func(a qml.Args) { b.removeMany(a.Strs(0), a.Bool(1)) })
	b.Do("regenerateThumbs", func(qml.Args) { b.regenerateThumbs() })
	b.Do("revealInFolder", func(a qml.Args) { apps.OpenFolder(filepath.Dir(a.Str(0))) })
	b.Do("openDefaultFolder", func(qml.Args) {
		if d := b.sync.defaultFolder; d != "" {
			os.MkdirAll(d, 0o755)
			apps.OpenFolder(d)
		}
	})
}

// openURL abre un archivo o un enlace con el programa del usuario.
func openURL(what string) bool {
	c := exec.Command("xdg-open", what)
	c.Env = sys.ExternalEnv()
	_, err := sys.Detach(c)
	return err == nil
}

// localPaths convierte direcciones «file://…» (diálogos, soltar archivos) en rutas; las rutas se quedan como están.
func localPaths(list []string) []string {
	var out []string
	for _, s := range list {
		if u, err := url.Parse(s); err == nil && u.Scheme == "file" {
			s = u.Path
		}
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// needsConversion: el vídeo (de `probe`) es más grande que la pantalla, demasiado para una gráfica antigua o está en un
// formato que la gráfica no decodifica (p. ej. AV1 en una Intel UHD 620).
func (b *bridge) needsConversion(v jsonv.V) bool {
	return b.isLarge(v) || !v.Get("suits").BoolOr(true)
}

// isLarge dice si un vídeo (de `probe`) es más grande que la pantalla o, con una gráfica antigua, demasiado para el procesador.
func (b *bridge) isLarge(v jsonv.V) bool {
	if gpu.Old() && (v.Get("height").Int() > gpu.MaxHeight || v.Get("fps").NumOr(0) > gpu.MaxFps+1 || v.Get("codec").StrOr("h264") != "h264") {
		return true
	}
	s := b.primaryScreen()
	return v.Get("width").Int() > s.Width || v.Get("height").Int() > s.Height
}

func (b *bridge) importPaths(paths []string) {
	local := localPaths(paths)
	if len(local) == 0 {
		return
	}
	b.setBusy(true)
	b.notice("Analizando…")
	b.run(func(r result) {
		b.setBusy(false)
		b.notice("") // quita «Analizando…»
		large := slices.DeleteFunc(r.json().List(), func(v jsonv.V) bool { return !b.needsConversion(v) })
		switch {
		case len(large) == 0 || b.largePolicy == "keep":
			b.doImport(local, nil, "", "")
		case b.largePolicy == "ask":
			b.Emit("largeVideosFound", raw(large), local) // la ventana responde con importWithChoice
		default:
			b.doImport(local, large, b.largePolicy, b.codecPolicy)
		}
	}, append([]string{"probe"}, local...)...)
}

// raw devuelve los valores tal como llegaron, para pasarlos a QML.
func raw(list []jsonv.V) []any {
	out := []any{}
	for _, v := range list {
		out = append(out, v.Any)
	}
	return out
}

func (b *bridge) importWithChoice(paths []string, videos jsonv.V, choice, codec string, remember bool) {
	if remember {
		b.setLargePolicy(choice)
		if choice != "keep" {
			b.setCodecPolicy(codec)
		}
	}
	var convert []jsonv.V
	if choice != "keep" {
		convert = videos.List()
	}
	b.doImport(localPaths(paths), convert, choice, codec)
}

func (b *bridge) setLargePolicy(p string) {
	if p == b.largePolicy {
		return
	}
	b.largePolicy = p
	qml.SetSetting("video/largePolicy", p)
	b.Set(map[string]any{"largeVideoPolicy": p})
}

// doImport añade a la biblioteca y, después, convierte esos vídeos.
func (b *bridge) doImport(paths []string, convert []jsonv.V, choice, codec string) {
	b.setBusy(true)
	b.notice("Importando…")
	b.run(func(r result) {
		b.setBusy(false)
		if r.err != nil {
			b.problem("No se pudo importar: %v", r.err)
			return
		}
		o := r.json()
		added, errs := o.Get("added").Int(), o.Get("errors")
		msg := fmt.Sprintf("Añadidos: %d", added)
		if n := o.Get("duplicates").Int(); n > 0 {
			msg += fmt.Sprintf(" · ya estaban: %d", n)
		}
		if n := o.Get("unsupported").Int(); n > 0 {
			msg += fmt.Sprintf(" · no soportados: %d", n)
		}
		if n := len(errs.List()); n > 0 {
			msg += fmt.Sprintf(" · errores: %d (%s)", n, errs.At(0).Get("error").StrOr(""))
		}
		b.Emit("notice", msg, len(errs.List()) > 0 && added == 0)
		b.thumbsRequested = false // los nuevos necesitan miniatura
		b.loadList()
		b.syncFolders() // empieza a vigilar la carpeta recién añadida
		if len(convert) > 0 {
			b.optimizeVideos(convert, choice, codec)
		}
	}, append([]string{"import", "--json"}, paths...)...)
}

func (b *bridge) removeWallpaper(id string) {
	path := b.pathOf(id)
	b.run(func(r result) {
		if r.err != nil {
			b.problem("No se pudo quitar: %v", r.err)
			return
		}
		b.Emit("removed", id, path)
		b.loadList()
	}, "remove", id)
}

// removeMany quita varios fondos. trashFiles: además manda los archivos a la papelera (los del sistema, que no se puede,
// solo se quitan de la biblioteca).
func (b *bridge) removeMany(ids []string, trashFiles bool) {
	if len(ids) == 0 {
		return
	}
	var trashed, kept []string // kept: solo se quitan de la biblioteca
	for _, id := range ids {
		if p := b.pathOf(id); trashFiles && sys.Exists(p) && qml.Trash(p) {
			trashed = append(trashed, id)
		} else {
			kept = append(kept, id)
		}
	}
	failed := func(r result) {
		if r.err != nil {
			b.problem("No se pudieron quitar algunos: %v", r.err)
		}
	}
	finish := func() {
		b.notice("%s", removedText(len(trashed), len(kept), trashFiles))
		b.loadList()
	}
	removeKept := func() {
		if len(kept) == 0 {
			finish()
			return
		}
		b.run(func(r result) { failed(r); finish() }, append([]string{"remove"}, kept...)...)
	}
	if len(trashed) == 0 {
		removeKept()
		return
	}
	b.run(func(r result) {
		failed(r)
		// Originales ocultos de copias ajustadas: también a la papelera (si no, quedarían sueltos en la carpeta).
		for _, o := range (qml.Args{V: r.json().Get("originals")}).List() {
			qml.Trash(o.StrOr(""))
		}
		removeKept()
	}, append([]string{"remove", "--forget", "--json"}, trashed...)...)
}

func removedText(trashed, kept int, trashFiles bool) string {
	const why = "no se pudieron mover a la papelera (p. ej. fondos del sistema)"
	switch {
	case trashed > 0 && kept > 0:
		return fmt.Sprintf("%d fondo(s) eliminados: los archivos están en la papelera · %d %s: solo se quitaron de la biblioteca", trashed, kept, why)
	case trashed > 0:
		return fmt.Sprintf("%d fondo(s) eliminados: los archivos están en la papelera", trashed)
	case trashFiles:
		return fmt.Sprintf("%d fondo(s) quitados de la biblioteca; %s", kept, why)
	}
	return fmt.Sprintf("%d fondo(s) quitados de la biblioteca (los archivos siguen en su carpeta)", kept)
}

func (b *bridge) regenerateThumbs() {
	if b.busy {
		return
	}
	b.setBusy(true)
	b.notice("Regenerando miniaturas…")
	b.run(func(r result) {
		b.setBusy(false)
		b.thumbVersion++ // hace que QML vuelva a cargar las imágenes
		b.Set(map[string]any{"thumbVersion": b.thumbVersion})
		if r.err != nil {
			b.problem("%v", r.err)
		} else {
			b.notice("%s", strings.TrimSpace(r.out))
		}
		b.loadList()
	}, "thumbs", "--force")
}

// ── Carpetas vigiladas ──────────────────────────────────────────────────────

// syncState: copiar fondos a una carpeta añadida los muestra solos, y cualquier cambio en la biblioteca (terminal, selector,
// descargas…) se ve al momento.
type syncState struct {
	running, again bool
	missing        int // archivos que faltaban en la última revisión; −1 = aún no se sabe
	defaultFolder  string
	watcher        *fsnotify.Watcher
}

// debounce espera a que pase ese tiempo sin novedades antes de avisar (en el hilo principal).
func debounce(d time.Duration, f func()) (touch func()) {
	t := time.AfterFunc(time.Hour, func() { qml.Post(f) })
	t.Stop()
	return func() { t.Reset(d) }
}

func dbFile() string {
	if p := os.Getenv("WLSELECTOR_DB"); p != "" {
		return p
	}
	return filepath.Join(sys.DataDir(), "library.db")
}

// watch empieza a vigilar. Las carpetas de fondos las añade syncFolders.
func (b *bridge) watch() {
	b.sync.missing = -1
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return // sin vigilancia: queda F5
	}
	b.sync.watcher = w
	db := dbFile()
	w.Add(filepath.Dir(db)) // la carpeta: así también se nota si el archivo se reemplaza
	libraryChanged := debounce(500*time.Millisecond, b.loadList)
	foldersChanged := debounce(1500*time.Millisecond, b.syncFolders) // copias de muchos archivos: espera a que acaben
	go func() {
		for {
			select {
			case e, ok := <-w.Events:
				switch {
				case !ok:
					return
				case e.Op == fsnotify.Chmod:
				case filepath.Dir(e.Name) == filepath.Dir(db):
					if strings.HasPrefix(e.Name, db) {
						libraryChanged()
					}
				default:
					foldersChanged()
				}
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			}
		}
	}()
}

// syncFolders pide a la CLI que busque fondos nuevos en las carpetas añadidas.
func (b *bridge) syncFolders() {
	s := &b.sync
	if s.running {
		s.again = true
		return
	}
	s.running = true
	b.run(func(r result) {
		s.running = false
		if r.err == nil {
			b.synced(r.json())
		}
		if s.again {
			s.again = false
			b.syncFolders()
		}
	}, "sync", "--json")
}

func (b *bridge) synced(o jsonv.V) {
	s := &b.sync
	added, missing := o.Get("added").Int(), o.Get("missing").Int()
	if added > 0 || o.Get("removed").Int() > 0 || s.missing >= 0 && missing != s.missing {
		b.thumbsRequested = false // los nuevos necesitan miniatura
		b.loadList()
	}
	s.missing = missing
	if added == 1 {
		b.notice("1 fondo nuevo en tus carpetas")
	} else if added > 1 {
		b.notice("%d fondos nuevos en tus carpetas", added)
	}
	b.loadFolders() // pudo cambiar (carpeta añadida o con fondos nuevos)
	if d := o.Get("default_dir").StrOr(""); d != s.defaultFolder {
		s.defaultFolder = d
		b.Set(map[string]any{"defaultFolder": d})
	}
	if s.watcher != nil {
		dirs := (qml.Args{V: jsonv.V{Any: []any{o.Get("dirs").Any}}}).Strs(0)
		dirs = append(dirs[:min(len(dirs), 2000)], filepath.Dir(dbFile())) // con un límite razonable
		for _, d := range s.watcher.WatchList() {
			if !slices.Contains(dirs, d) {
				s.watcher.Remove(d)
			}
		}
		for _, d := range dirs {
			s.watcher.Add(d) // no pasa nada si ya estaba
		}
	}
	// Archivos aún copiándose: otra revisión en unos segundos.
	if o.Get("recent").Int() > 0 {
		time.AfterFunc(3500*time.Millisecond, func() { qml.Post(b.syncFolders) })
	}
}
