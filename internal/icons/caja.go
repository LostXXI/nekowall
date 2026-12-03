// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package icons

import (
	"fmt"
	"image"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/LostXXI/nekowall/internal/apps"
	"github.com/LostXXI/nekowall/internal/caja"
	"github.com/LostXXI/nekowall/internal/qml"
	"github.com/LostXXI/nekowall/internal/sys"
)

// cajaDesktop imita al escritorio de Caja 1.28 (MATE): sus ajustes, archivos, orden, colocación, nombres y posiciones guardadas.
// Comprobado contra él por accesibilidad (AT-SPI).
type cajaDesktop struct {
	m           *Model
	s           caja.Settings
	first, live *caja.Layout // al arrancar Caja coloca con la letra del sistema y zoom estándar; después, con lo que se ve
	fonts       [2]*caja.Font
	scale       float64
	origin      image.Point // esquina del área útil (los paneles quedan fuera)
	started     bool        // ya colocó los que había al arrancar
	readOnly    bool        // no guardar las posiciones nuevas
}

// NewCaja crea el escritorio de MATE. nil si faltan sus bibliotecas.
func NewCaja() *Model { return newCaja(false) }

func newCaja(readOnly bool) *Model {
	if err := caja.Open(); err != nil {
		fmt.Fprintln(os.Stderr, "error: faltan bibliotecas de MATE:", err)
		return nil
	}
	m := newModel()
	if m == nil {
		return nil
	}
	m.f = &cajaDesktop{m: m, readOnly: readOnly}
	m.start()
	caja.Watch(debounce(100*time.Millisecond, m.settingsChanged))
	return m
}

// CaptureCaja guarda dónde tiene Caja ahora cada icono que no tenía la posición guardada, para que al sustituirlo el escritorio
// quede como se veía. Devuelve cuántos.
func CaptureCaja() int {
	m := newCaja(true)
	if m == nil {
		return 0
	}
	c := m.f.(*cajaDesktop)
	saved := map[string]bool{}
	for _, it := range m.items {
		saved[it.file] = it.caja.placed
	}
	all := qml.GetInfo().All
	m.view = image.Pt(all[2], all[3])
	m.relayout()
	found := caja.Icons()
	n := 0
	for _, it := range m.items {
		at, ok := found[it.name]
		if !ok || saved[it.file] {
			continue
		}
		// El recuadro empieza en el nombre si es más ancho que el icono.
		i := c.icon(it)
		c.live.Measure(i)
		unit := func(v int) float64 { return math.Floor(float64(v) / c.scale) }
		it.caja.x, it.caja.y = unit(at.X-c.origin.X)-float64(i.Left()), unit(at.Y-c.origin.Y)
		c.save(it)
		n++
	}
	return n
}

func (c *cajaDesktop) name() string { return "caja" }

func (c *cajaDesktop) watched() []string { return []string{caja.MetadataFile()} }

func (c *cajaDesktop) trashChanged() { c.m.reload() }

func (c *cajaDesktop) sticky(*item) bool { return false }

func (c *cajaDesktop) saved() {}

func (c *cajaDesktop) load() (settings, map[string]any, qml.Font) {
	c.s = caja.Load()
	if c.s.Dpi <= 0 {
		c.s.Dpi = qml.GetInfo().Dpi
	}
	if c.s.IconTheme != "" {
		qml.SetIconTheme(c.s.IconTheme)
	}
	for _, f := range c.fonts {
		if f != nil {
			f.Free()
		}
	}
	c.scale = float64(c.s.IconSize) / 48
	small, big := caja.NewFont(c.s.InterfaceFont, c.s, c.s.PlaceLimit, 1), caja.NewFont(c.s.Font, c.s, c.s.Limit, c.scale)
	c.fonts = [2]*caja.Font{small, big}
	c.first, c.live = &caja.Layout{Text: small.Measure, Scale: 1}, &caja.Layout{Text: big.Measure, Scale: c.scale}

	// La letra del editor al renombrar: «Sans Bold 10» → familia y tamaño.
	family, size := c.s.Font, 0.
	if i := strings.LastIndexByte(family, ' '); i > 0 {
		if n, err := strconv.ParseFloat(family[i+1:], 64); err == nil && n > 0 {
			family, size = family[:i], n
		}
	}
	return settings{iconSize: c.s.IconSize, singleClick: c.s.SingleClick, showHidden: c.s.ShowHidden, confirmTrash: c.s.ConfirmTrash,
			confirmDelete: true, useTrash: true},
		map[string]any{"fgColor": "#ffffff", "shadowColor": "#c8000000", "tooltips": false, "keepAligned": c.s.KeepAligned,
			"lockPositions": c.s.LockPositions}, qml.GetFont("", family, int(math.Round(size)))
}

func (c *cajaDesktop) scan() []*item {
	home := os.Getenv("HOME")
	var items []*item
	special := func(on bool, key, name, icon, uri string) {
		if on {
			it := &item{file: key, name: name, icon: icon, url: uri, special: true}
			it.at(caja.SpecialPosition(key))
			items = append(items, it)
		}
	}
	trash := "user-trash"
	if c.s.Trash && caja.TrashFull() {
		trash = "user-trash-full"
	}
	special(c.s.Computer, "computer", caja.Translate("Computer", "caja"), "computer", "computer:///")
	special(c.s.Home, "home", strings.Replace(caja.Translate("%s's Home", "caja"), "%s", os.Getenv("USER"), 1), "user-home",
		(&url.URL{Scheme: "file", Path: home}).String())
	special(c.s.Network, "network", caja.Translate("Network Servers", "caja"), "network-workgroup", "network:///")
	special(c.s.Trash, "trash", caja.Translate("Trash", "caja"), trash, "trash:///")

	count := caja.CaptionCount(c.s.IconSize)
	captions := c.s.Captions[:min(count, len(c.s.Captions))]
	var files []*item
	var paths []string
	entries, _ := os.ReadDir(c.m.folder)
	for _, e := range entries {
		file := e.Name()
		if !c.s.ShowHidden && (strings.HasPrefix(file, ".") || strings.HasSuffix(file, "~")) {
			continue
		}
		path := filepath.Join(c.m.folder, file)
		it := &item{file: file, name: file, path: path, icon: "text-x-generic", hidden: strings.HasPrefix(file, "."), dir: sys.IsDir(path)}
		if st, err := os.Stat(path); err == nil {
			it.size, it.mtime = st.Size(), st.ModTime().Unix()
		}
		desktop := !it.dir && strings.HasSuffix(file, ".desktop")
		with := captions
		if desktop { // los lanzadores no llevan pies de icono
			with = nil
		}
		if f := caja.Query(path, it.dir, c.s, with); f != nil {
			if f.Name != "" {
				it.name = f.Name
			}
			if f.Icons != "" {
				it.icon = f.Icons
			}
			it.caja.captions = strings.Join(f.Captions, "\n")
			it.at(f.Position)
		}
		if desktop {
			l, e := readLauncher(path), apps.Read(path)
			if e.Local("Name") != "" {
				it.name, it.launcher, it.exec, it.terminal, it.url = l.name, true, l.exec, l.terminal, l.url
			}
			if e["Icon"] != "" {
				it.icon = e["Icon"]
			}
		}
		files, paths, items = append(files, it), append(paths, path), append(items, it)
	}
	for i, t := range qml.FileTypes(paths) {
		it := files[i]
		it.mime = t.Mime
		if c.s.Thumbnails && !it.dir && t.Image && it.size < 40<<20 {
			it.thumb = (&url.URL{Scheme: "file", Path: it.path}).String()
		}
	}
	// Comprobado contra Caja 1.28: los especiales se ordenan por nombre junto con los archivos, con las carpetas primero.
	keys := map[*item]string{}
	for _, it := range items {
		keys[it] = "0" + caja.Collate(it.name)
		if strings.HasPrefix(it.name, ".") || strings.HasPrefix(it.name, "#") {
			keys[it] = "1" + keys[it][1:]
		}
		if c.s.DirectoriesFirst && !it.dir {
			keys[it] = "1" + keys[it]
		} else {
			keys[it] = "0" + keys[it]
		}
	}
	slices.SortStableFunc(items, func(a, b *item) int { return strings.Compare(keys[a], keys[b]) })
	return items
}

// at: su posición guardada, si tiene.
func (it *item) at(p *image.Point) {
	if p != nil {
		it.caja.placed, it.caja.x, it.caja.y = true, float64(p.X), float64(p.Y)
	}
}

func (c *cajaDesktop) save(it *item) {
	if it.special {
		caja.SaveSpecial(it.file, it.caja.x, it.caja.y)
	} else {
		caja.Save(it.path, it.caja.x, it.caja.y)
	}
}

// renamed: el sitio de un archivo renombrado pasa a su nombre nuevo.
func (c *cajaDesktop) renamed(old, name string) {
	for _, it := range c.m.items {
		if it.file == old && name != "" && it.caja.placed {
			caja.Save(filepath.Join(c.m.folder, name), it.caja.x, it.caja.y)
		}
	}
}

// icon es el icono como lo ve Caja con los ajustes del escritorio.
func (c *cajaDesktop) icon(it *item) *caja.Icon {
	return &caja.Icon{Name: it.name, Captions: it.caja.captions, Size: c.s.IconSize, Placed: it.caja.placed, X: it.caja.x, Y: it.caja.y}
}

// place coloca los que no tienen sitio y calcula los píxeles de todos.
func (c *cajaDesktop) place() {
	info := qml.GetInfo()
	all, free := info.All, info.Available
	c.origin = image.Pt(free[0]-all[0], free[1]-all[1])
	c.first.Width, c.first.Height = free[2], free[3]
	c.live.Width, c.live.Height = c.unit(free[2]), c.unit(free[3])

	// Los nuevos. Caja guarda la posición de los que coloca.
	if slices.ContainsFunc(c.m.items, func(it *item) bool { return !it.caja.placed }) {
		layout := c.live
		if !c.started {
			layout = c.first
		}
		var icons []*caja.Icon
		for _, it := range c.m.items {
			i := c.icon(it)
			if !c.started {
				i.Size, i.Captions = 48, ""
			}
			if p, ok := c.m.pending[it.file]; ok && !i.Placed {
				i.Start = &image.Point{X: c.unit(p.X - c.origin.X), Y: c.unit(p.Y - c.origin.Y)}
				delete(c.m.pending, it.file)
			}
			icons = append(icons, i)
		}
		layout.Place(icons)
		for k, it := range c.m.items {
			if !it.caja.placed {
				it.caja.placed, it.caja.x, it.caja.y = true, icons[k].X, icons[k].Y
				if !c.readOnly {
					c.save(it)
				}
			}
		}
	}
	c.started = true

	for _, it := range c.m.items {
		i := c.icon(it)
		c.live.Measure(i)
		c.live.SetPosition(i, i.X, i.Y) // con otro zoom, Caja vuelve a encajar cada icono en la pantalla
		it.caja.x, it.caja.y = i.X, i.Y
		size := c.s.IconSize
		at := c.origin.Add(image.Pt(int(math.Round(i.X*c.scale)), int(math.Round(i.Y*c.scale))))
		icon := image.Rectangle{Min: at, Max: at.Add(image.Pt(size, size))}
		x, y := at.X+size/2-i.Label.Width/2, at.Y+size // el nombre, debajo y centrado
		text := image.Rect(x, y, x+i.Label.Width, y+i.Label.Height+1)
		g := &it.caja
		g.box = icon.Union(text)
		g.icon, g.text, g.editableHeight, g.label = icon.Sub(g.box.Min), text.Sub(g.box.Min), i.Label.Editable, i.Label
		it.pos = g.box.Min
	}
}

// unit pasa píxeles a unidades del lienzo de Caja.
func (c *cajaDesktop) unit(v int) int { return int(float64(v) / c.scale) }

// touches: solo el icono o el nombre, no el hueco del recuadro.
func (c *cajaDesktop) touches(it *item, p image.Point) bool {
	p = p.Sub(it.caja.box.Min)
	return p.In(it.caja.icon) || p.In(it.caja.text)
}

func (c *cajaDesktop) visible(it *item) image.Rectangle { return it.caja.box }

func (c *cajaDesktop) dropCell(x, y float64) image.Point { return image.Pt(int(x), int(y)) }

// next: los choques los resuelve place, que busca el primer hueco libre.
func (c *cajaDesktop) next(p image.Point) image.Point { return p.Add(image.Pt(0, 1)) }

// move es caja_icon_container_move_icon: con «Mantener alineado» se ajusta a la rejilla.
func (c *cajaDesktop) move(dx, dy float64) {
	if c.s.LockPositions {
		return
	}
	for _, it := range c.m.selected() {
		i := c.icon(it)
		c.live.Measure(i)
		x, y := int(math.Round(i.X+dx/c.scale)), int(math.Round(i.Y+dy/c.scale))
		if c.s.KeepAligned {
			x, y = c.live.Snap(i, x, y)
		}
		c.live.SetPosition(i, float64(x), float64(y))
		it.caja.x, it.caja.y = i.X, i.Y
		c.save(it)
	}
}

func (c *cajaDesktop) connect() {
	u := c.m.ui
	u.Handle("cajaText", func(a qml.Args) any { return caja.Translate(a.Str(0), a.Str(1)) })
	// «Organizar el escritorio por nombre»: en columnas, y se quedan ahí.
	u.Do("organizeByName", func(qml.Args) {
		var icons []*caja.Icon
		for _, it := range c.m.items {
			icons = append(icons, c.icon(it))
		}
		c.live.Columns(icons)
		for k, it := range c.m.items {
			it.caja.placed, it.caja.x, it.caja.y = true, icons[k].X, icons[k].Y
			c.save(it)
		}
		c.m.relayout()
	})
	u.Do("setKeepAligned", func(a qml.Args) {
		c.s.KeepAligned = a.Bool(0)
		caja.SetFlag("keep-aligned", c.s.KeepAligned)
		c.m.ui.Set(map[string]any{"keepAligned": c.s.KeepAligned})
		if c.s.KeepAligned { // align_icons: cada uno al hueco libre más cercano de la rejilla
			var placed []*caja.Icon
			for _, it := range c.m.items {
				i := c.icon(it)
				c.live.Measure(i)
				x, y := c.live.FindEmpty(placed, i, int(i.X), int(i.Y))
				c.live.SetPosition(i, float64(x), float64(y))
				it.caja.x, it.caja.y = i.X, i.Y
				placed = append(placed, i)
				c.save(it)
			}
		}
		c.m.relayout()
	})
}

// Draw dibuja un nombre para «image://dibujo/<fila>/<seleccionado>/…».
func (m *Model) Draw(id string) *qml.Bitmap {
	if syscall.Gettid() != os.Getpid() { // Qt lo pide desde otro hilo
		out := make(chan *qml.Bitmap)
		qml.Post(func() { out <- m.Draw(id) })
		return <-out
	}
	p := strings.SplitN(id, "/", 3)
	row, err := strconv.Atoi(p[0])
	if err != nil || len(p) < 2 || !m.valid(row) {
		return nil
	}
	it := m.items[row]
	pix, w, h := m.f.(*cajaDesktop).fonts[1].Draw(it.name, it.caja.captions, it.caja.label, p[1] != "1")
	return &qml.Bitmap{Pix: pix, Width: w, Height: h}
}

// KeepAboveVideo mantiene la ventana de los iconos encima del vídeo de fondo.
func (m *Model) KeepAboveVideo(w *qml.Window) { caja.KeepAbove(w.ID()) }
