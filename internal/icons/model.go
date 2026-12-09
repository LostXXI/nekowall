// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package icons son los iconos del escritorio de WLSelector, que se ven encima del fondo animado. Imitan al escritorio que
// sustituyen: a pcmanfm-qt en Wayland (pcmanfm.go) o a Caja en MATE (caja.go), con sus mismos archivos de ajustes y
// posiciones, para poder cambiar de uno a otro sin perder nada.
//
// Model es lo común a los dos (selección, teclado, abrir, copiar, papelera…) y la ventana (app/qml/Escritorio.qml, «dm») la
// dibuja. Todo ocurre en el hilo principal.
package icons

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/LostXXI/wlselector/internal/apps"
	"github.com/LostXXI/wlselector/internal/caja"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
)

// item es un icono.
type item struct {
	name, file, path string // nombre visible, nombre del archivo (la clave) y ruta
	icon, thumb      string // icono del tema (varios separados por «|») y miniatura
	exec, url, mime  string
	dir, launcher    bool
	hidden, terminal bool
	special          bool // Equipo, Carpeta personal, Papelera… de Caja: no son archivos
	selected, cut    bool
	size, mtime      int64
	pos              image.Point // esquina de su celda (pcmanfm-qt) o de su recuadro (Caja)
	caja             cajaGeometry
}

// cajaGeometry: en Caja cada icono tiene su propio tamaño. Los recuadros van en píxeles; icon y text, relativos a box.
type cajaGeometry struct {
	box, icon, text image.Rectangle
	editableHeight  int
	captions        string // «pies de icono» (tamaño, fecha…)
	label           caja.Label
	placed          bool
	x, y            float64 // posición en el lienzo de Caja
}

// settings son los ajustes que usan los dos modos.
type settings struct {
	iconSize                    int
	singleClick, showHidden     bool
	confirmTrash, confirmDelete bool
	useTrash, hideItems         bool
	terminal                    string
}

// flavor es el escritorio al que se imita.
type flavor interface {
	name() string
	// connect atiende las funciones propias de ese escritorio.
	connect()
	// load lee los ajustes y devuelve los de la ventana.
	load() (settings, map[string]any, qml.Font)
	// scan lista los iconos, ya en orden.
	scan() []*item
	// place da su sitio a cada icono.
	place()
	// move mueve los seleccionados (arrastre).
	move(dx, dy float64)
	// touches dice si un punto cae en el icono, y visible es la parte que cuenta para el recuadro de selección.
	touches(it *item, p image.Point) bool
	visible(it *item) image.Rectangle
	// dropCell es dónde quedaría algo soltado en ese punto, y next la siguiente posición si está ocupada.
	dropCell(x, y float64) image.Point
	next(p image.Point) image.Point
	// renamed y forget mantienen las posiciones al cambiar o desaparecer un archivo (nuevo nombre "" = borrado).
	renamed(old, new string)
	saved()
	// sticky dice si el icono está fijo en su sitio.
	sticky(it *item) bool
	// watched son más archivos cuyos cambios obligan a recargar.
	watched() []string
	trashChanged()
}

// Model es el escritorio de una pantalla.
type Model struct {
	ui   *qml.Object
	rows *qml.Model
	f    flavor
	settings

	folder          string
	view            image.Point // tamaño de la ventana
	items           []*item
	current, anchor int
	rubberBase      []bool
	pending         map[string]image.Point // archivos que van a aparecer en una posición (soltar o pegar)
	reload          func()                 // recargar dentro de un momento
}

var roles = []string{"name", "fileName", "path", "icon", "thumb", "isDir", "isLauncher", "posX", "posY", "selected", "sticky", "cut",
	"isTrash", "hiddenFile", "boxX", "boxY", "boxW", "boxH", "iconX", "iconY", "iconPx", "textX", "textY", "textW", "textH",
	"editableH", "additional", "special"}

const trashCan = "trash-can.desktop"

// newModel crea el escritorio y su objeto QML. Después: m.f = …, y start.
func newModel() *Model {
	m := &Model{ui: qml.NewObject("Escritorio.qml"), current: -1, anchor: -1, pending: map[string]image.Point{}, folder: desktopDir()}
	if m.ui == nil {
		return nil
	}
	m.rows = m.ui.Model("icons", roles...)
	return m
}

// Object es el objeto QML que necesita la ventana.
func (m *Model) Object() *qml.Object { return m.ui }

// start lee todo y empieza a vigilar los cambios.
func (m *Model) start() {
	os.MkdirAll(m.folder, 0o755)
	pickIconTheme()
	m.reload = debounce(150*time.Millisecond, m.rescan)
	m.connect()
	m.f.connect()
	m.ui.Set(map[string]any{"flavor": m.f.name()})
	m.loadSettings()
	m.rescan()
	m.watch()
	m.ui.Ready()
}

// debounce espera a que pase ese tiempo sin más avisos y llama a f en el hilo principal.
func debounce(d time.Duration, f func()) func() {
	t := time.AfterFunc(time.Hour, func() { qml.Post(f) })
	t.Stop()
	return func() { t.Reset(d) }
}

func (m *Model) loadSettings() {
	s, props, font := m.f.load()
	m.settings = s
	for k, v := range map[string]any{"iconSize": s.iconSize, "singleClick": s.singleClick, "showHidden": s.showHidden, "hideItems": s.hideItems,
		"confirmTrash": s.confirmTrash, "confirmDelete": s.confirmDelete, "useTrash": s.useTrash} {
		props[k] = v
	}
	m.ui.Set(props)
	m.ui.SetFont("font", font)
}

// settingsChanged vuelve a leer los ajustes y la carpeta.
func (m *Model) settingsChanged() {
	m.loadSettings()
	m.rescan()
}

// rescan vuelve a leer la carpeta conservando la selección.
func (m *Model) rescan() {
	old := map[string]*item{}
	for _, it := range m.items {
		old[it.file] = it
	}
	current := ""
	if m.valid(m.current) {
		current = m.items[m.current].file
	}
	m.items = m.f.scan()
	m.current = -1
	for i, it := range m.items {
		if o := old[it.file]; o != nil {
			it.selected, it.cut = o.selected, o.cut
			if !it.caja.placed && o.caja.placed { // colocado en esta sesión, aunque Caja no lo haya guardado
				it.caja.placed, it.caja.x, it.caja.y = true, o.caja.x, o.caja.y
			}
		}
		if it.file == current {
			m.current = i
		}
	}
	m.relayout()
}

// Relayout recoloca los iconos (cambió la pantalla o un panel).
func (m *Model) Relayout() { m.relayout() }

// relayout recoloca los iconos y los dibuja. Hasta que la ventana dice su tamaño no se puede.
func (m *Model) relayout() {
	if m.view.X > 0 && m.view.Y > 0 {
		m.f.place()
	}
	m.show()
}

// show lleva el estado a la ventana.
func (m *Model) show() {
	rows := make([]map[string]any, len(m.items))
	for i, it := range m.items {
		g := it.caja
		rows[i] = map[string]any{"name": it.name, "fileName": it.file, "path": it.path, "icon": it.icon, "thumb": it.thumb, "isDir": it.dir,
			"isLauncher": it.launcher, "posX": it.pos.X, "posY": it.pos.Y, "selected": it.selected, "sticky": m.f.sticky(it), "cut": it.cut,
			"isTrash": it.file == trashCan, "hiddenFile": it.hidden, "boxX": g.box.Min.X, "boxY": g.box.Min.Y, "boxW": g.box.Dx(), "boxH": g.box.Dy(),
			"iconX": g.icon.Min.X, "iconY": g.icon.Min.Y, "iconPx": g.icon.Dx(), "textX": g.text.Min.X, "textY": g.text.Min.Y,
			"textW": g.text.Dx(), "textH": g.text.Dy(), "editableH": g.editableHeight, "additional": g.captions, "special": it.special}
	}
	m.rows.Reset(rows)
	m.ui.Set(map[string]any{"count": len(m.items), "selectedCount": len(m.selected()), "current": m.current})
}

func (m *Model) message(text string) { m.ui.Emit("message", text) }

func (m *Model) valid(row int) bool { return row >= 0 && row < len(m.items) }

// ── Vigilancia ──────────────────────────────────────────────────────────────

func trashDir() string { return filepath.Join(sys.DataHome(), "Trash") }

func (m *Model) watch() {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return
	}
	trash := filepath.Join(trashDir(), "files")
	os.MkdirAll(trash, 0o755)
	w.Add(m.folder)
	w.Add(trash)
	extra := m.f.watched()
	for _, f := range extra {
		os.MkdirAll(filepath.Dir(f), 0o755)
		w.Add(filepath.Dir(f)) // la carpeta: los programas guardan reemplazando el archivo
	}
	settings := debounce(200*time.Millisecond, m.settingsChanged)
	trashed := debounce(100*time.Millisecond, m.f.trashChanged)
	go func() {
		for e := range w.Events {
			switch dir := filepath.Dir(e.Name); {
			case dir == trash:
				trashed()
			case dir == m.folder:
				// Escribir dentro de un archivo no cambia el escritorio (y una descarga larga no pararía de avisar), salvo en un
				// lanzador, que puede cambiar de nombre o de icono.
				if e.Op != fsnotify.Write || strings.HasSuffix(e.Name, ".desktop") {
					m.reload()
				}
			default:
				for _, f := range extra {
					if e.Name == f && e.Op != fsnotify.Chmod {
						settings()
					}
				}
			}
		}
	}()
	go func() {
		for range w.Errors {
		}
	}()
}

// ── Selección ───────────────────────────────────────────────────────────────

// selected son los iconos seleccionados.
func (m *Model) selected() []*item {
	var out []*item
	for _, it := range m.items {
		if it.selected {
			out = append(out, it)
		}
	}
	return out
}

// Modos de select.
const (
	only   = 0 // solo este
	toggle = 1 // Ctrl
	extend = 2 // Mayús: desde el último elegido hasta este
)

func (m *Model) selectRow(row, mode int) {
	if !m.valid(row) {
		return
	}
	switch {
	case mode == toggle:
		m.items[row].selected = !m.items[row].selected
		m.anchor = row
	case mode == extend && m.valid(m.anchor):
		a, b := min(m.anchor, row), max(m.anchor, row)
		for i, it := range m.items {
			it.selected = i >= a && i <= b
		}
	default:
		for i, it := range m.items {
			it.selected = i == row
		}
		m.anchor = row
	}
	m.current = row
	m.show()
}

func (m *Model) selectEach(f func(it *item) bool) {
	for _, it := range m.items {
		it.selected = f(it)
	}
	m.show()
}

// beginRubberBand empieza un recuadro de selección. additive (Ctrl): se suma a lo ya seleccionado.
func (m *Model) beginRubberBand(additive bool) {
	m.rubberBase = nil
	for _, it := range m.items {
		m.rubberBase = append(m.rubberBase, additive && it.selected)
	}
}

func (m *Model) rubberBand(x, y, w, h float64) {
	r := image.Rect(int(x), int(y), ceil(x+w), ceil(y+h))
	changed := false
	for i, it := range m.items {
		sel := i < len(m.rubberBase) && m.rubberBase[i] || r.Overlaps(m.f.visible(it))
		changed = changed || sel != it.selected
		it.selected = sel
	}
	if changed {
		m.show()
	}
}

func ceil(f float64) int {
	if i := int(f); float64(i) == f {
		return i
	}
	return int(f) + 1
}

// rowAt es el icono bajo un punto, o −1.
func (m *Model) rowAt(x, y float64) int {
	if m.hideItems {
		return -1
	}
	for i := len(m.items) - 1; i >= 0; i-- { // el último se dibuja encima
		if m.f.touches(m.items[i], image.Pt(int(x), int(y))) {
			return i
		}
	}
	return -1
}

// Teclas de Qt.
const (
	keyHome     = 0x01000010
	keyEnd      = 0x01000011
	keyLeft     = 0x01000012
	keyUp       = 0x01000013
	keyRight    = 0x01000014
	keyDown     = 0x01000015
	keyPageUp   = 0x01000016
	keyPageDown = 0x01000017
)

// navigate va al icono más cercano en la dirección de la flecha. extend (Mayús): sumándolo a la selección.
func (m *Model) navigate(key int, extending bool) {
	if len(m.items) == 0 || m.hideItems {
		return
	}
	target := m.neighbor(key)
	if target < 0 {
		return
	}
	if extending {
		m.items[target].selected = true
		m.current = target
		m.show()
	} else {
		m.selectRow(target, only)
	}
}

func abs(n int) int { return max(n, -n) }

func (m *Model) neighbor(key int) int {
	if !m.valid(m.current) { // el primero a la vista: arriba a la izquierda
		best := 0
		for i, it := range m.items {
			if b := m.items[best].pos; it.pos.X < b.X || it.pos.X == b.X && it.pos.Y < b.Y {
				best = i
			}
		}
		return best
	}
	var dir image.Point
	switch key {
	case keyHome:
		return 0
	case keyEnd:
		return len(m.items) - 1
	case keyLeft:
		dir.X = -1
	case keyRight:
		dir.X = 1
	case keyUp, keyPageUp:
		dir.Y = -1
	case keyDown, keyPageDown:
		dir.Y = 1
	default:
		return -1
	}
	from := m.items[m.current].pos
	best, bestScore := -1, 0
	for i, it := range m.items {
		d := it.pos.Sub(from)
		along, across := d.X*dir.X+d.Y*dir.Y, abs(d.X*dir.Y)+abs(d.Y*dir.X)
		if score := along + 4*across; along > 0 && (best < 0 || score < bestScore) {
			best, bestScore = i, score
		}
	}
	if best >= 0 && (key == keyPageUp || key == keyPageDown) { // hasta el extremo de la columna
		for i, it := range m.items {
			if b := m.items[best].pos; it.pos.X == b.X && (it.pos.Y-b.Y)*dir.Y > 0 {
				best = i
			}
		}
	}
	return best
}

// ── Lo que llama la ventana ─────────────────────────────────────────────────

func (m *Model) connect() {
	u := m.ui
	do := func(name string, f func()) { u.Do(name, func(qml.Args) { f() }) }
	row := func(a qml.Args, i int) int { return int(a.At(i).NumOr(-1)) }

	u.Do("setViewSize", func(a qml.Args) {
		if v := image.Pt(a.Int(0), a.Int(1)); v != m.view && v.X > 0 && v.Y > 0 {
			m.view = v
			m.relayout()
		}
	})
	u.Do("select", func(a qml.Args) { m.selectRow(row(a, 0), a.Int(1)) })
	do("clearSelection", func() { m.selectEach(func(*item) bool { return false }) })
	do("selectAll", func() { m.selectEach(func(*item) bool { return true }) })
	do("invertSelection", func() { m.selectEach(func(it *item) bool { return !it.selected }) })
	u.Do("beginRubberBand", func(a qml.Args) { m.beginRubberBand(a.Bool(0)) })
	u.Do("rubberBand", func(a qml.Args) { m.rubberBand(a.Num(0), a.Num(1), a.Num(2), a.Num(3)) })
	u.Do("navigate", func(a qml.Args) { m.navigate(a.Int(0), a.Bool(1)) })
	u.Handle("rowAt", func(a qml.Args) any { return m.rowAt(a.Num(0), a.Num(1)) })
	u.Handle("cellFor", func(a qml.Args) any { p := m.f.dropCell(a.Num(0), a.Num(1)); return []int{p.X, p.Y} })
	u.Do("moveSelection", func(a qml.Args) { m.f.move(a.Num(0), a.Num(1)); m.relayout() })

	u.Do("open", func(a qml.Args) { m.open(row(a, 0)) })
	do("openSelected", func() {
		for i, it := range m.items {
			if it.selected {
				m.open(i)
			}
		}
	})
	u.Handle("appsFor", func(a qml.Args) any { return m.appsFor(row(a, 0)) })
	u.Do("openWith", func(a qml.Args) { m.openWith(row(a, 0), a.Str(1)) })
	do("openFolder", m.openFolder)
	do("openTerminal", m.openTerminal)
	do("openWLSelector", func() {
		if exe, err := os.Executable(); err == nil {
			apps.Start(m.folder, exe)
		}
	})

	do("trashSelected", m.trashSelected)
	do("deleteSelected", m.deleteSelected)
	u.Handle("renameItem", func(a qml.Args) any { return m.rename(row(a, 0), a.Str(1)) })
	u.Handle("createFolder", func(qml.Args) any {
		return m.create("Carpeta nueva", "No se pudo crear la carpeta", func(p string) error { return os.Mkdir(p, 0o755) })
	})
	u.Handle("createFile", func(qml.Args) any {
		return m.create("Archivo nuevo", "No se pudo crear el archivo", func(p string) error { return os.WriteFile(p, nil, 0o644) })
	})
	u.Handle("createLauncher", func(a qml.Args) any { return m.createLauncher(a.Str(0), a.Str(1), a.Str(2), a.Bool(3)) })
	u.Do("copySelected", func(a qml.Args) { m.copySelected(a.Bool(0)) })
	do("copyPaths", func() { qml.CopyText(strings.Join(m.selectedPaths(), "\n")) })
	u.Handle("canPaste", func(qml.Args) any { files, _ := qml.CopiedFiles(); return len(files) > 0 })
	u.Do("paste", func(a qml.Args) { m.paste(row(a, 0)) })
	u.Do("dropUrls", func(a qml.Args) { m.dropUrls(a.Strs(0), a.Num(1), a.Num(2), a.Bool(3)) })
	u.Do("dropSelectionOn", func(a qml.Args) { m.dropSelectionOn(row(a, 0)) })
	u.Handle("isDropTarget", func(a qml.Args) any { return m.isDropTarget(row(a, 0)) })
	u.Handle("properties", func(a qml.Args) any { return m.properties(row(a, 0)) })
	u.Handle("trashCount", func(qml.Args) any { return trashCount() })
	do("emptyTrash", m.emptyTrash)
	u.Handle("cajaText", func(a qml.Args) any { return a.Str(0) }) // Caja lo sustituye por sus traducciones
	u.Handle("fontFamilies", func(qml.Args) any { return qml.FontFamilies() })
}
