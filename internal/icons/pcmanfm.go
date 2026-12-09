// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package icons

import (
	"fmt"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
)

// pcmanfm imita al escritorio de pcmanfm-qt 2.4/2.5 (libfm-qt): sus ajustes y posiciones (los mismos archivos de su perfil),
// la misma rejilla y el mismo orden. Comprobado contra él en muchas resoluciones, escalas y ajustes.
type pcmanfm struct {
	m      *Model
	screen string // pcmanfm-qt guarda aparte las posiciones de cada pantalla: por nombre en Wayland y por número en X11

	settingsFile, positionsFile string

	font                   qml.Font
	baseMargins            image.Point
	work                   [4]int // márgenes del escritorio: izquierda, arriba, derecha, abajo
	fg, shadow             string // shadow "" = sin sombra
	sortColumn             string
	ascending, folderFirst bool
	hiddenLast, allSticky  bool
	tooltips, thumbnails   bool
	backupAsHidden         bool
	shortcuts              []string

	margins, grid image.Point
	area          image.Rectangle
	positions     map[string]image.Point // iconos fijos (customPosStorage_)
	fileOrder     []string               // su orden en el archivo
}

// NewPcmanfm crea el escritorio de una pantalla: su nombre en Wayland, su número en X11. profile es el perfil de pcmanfm-qt ("" = el que haya).
func NewPcmanfm(screen, profile string) *Model {
	m := newModel()
	if m == nil {
		return nil
	}
	base := filepath.Join(sys.ConfigHome(), "pcmanfm-qt")
	for _, p := range []string{"default", "lxqt"} {
		if profile == "" && sys.Exists(filepath.Join(base, p, "settings.conf")) {
			profile = p
		}
	}
	dir := filepath.Join(base, profile)
	if profile == "" { // no usa pcmanfm-qt: uno propio con el mismo formato
		dir = filepath.Join(sys.ConfigDir(), "escritorio")
	}
	os.MkdirAll(dir, 0o755)
	p := &pcmanfm{m: m, screen: screen, settingsFile: filepath.Join(dir, "settings.conf"),
		positionsFile: filepath.Join(dir, "desktop-items-"+screen+".conf"), positions: map[string]image.Point{}}
	m.f = p
	p.loadPositions()
	m.start()
	return m
}

func (p *pcmanfm) name() string { return "pcmanfm" }

func (p *pcmanfm) watched() []string { return []string{p.settingsFile} }

// ── Ajustes ─────────────────────────────────────────────────────────────────

func clamp(n, lo, hi int) int { return min(max(n, lo), hi) }

// ints lee una lista de números; los textos que no lo son valen 0.
func ints(v jsonv.V) []int {
	var out []int
	for _, e := range v.List() {
		n := e.Int()
		if s, ok := e.Str(); ok {
			n, _ = strconv.Atoi(strings.TrimSpace(s))
		}
		out = append(out, n)
	}
	return out
}

func (p *pcmanfm) hideKey() string {
	if _, err := strconv.Atoi(p.screen); err == nil {
		return "Desktop/HideItems"
	}
	return "Desktop/HideItems-" + p.screen
}

func (p *pcmanfm) load() (settings, map[string]any, qml.Font) {
	s := qml.ReadIni(p.settingsFile)
	num := func(key string, def int) int {
		if n, err := strconv.Atoi(s.Str(key, "")); err == nil {
			return n
		}
		return def
	}
	p.font = qml.GetFont(s.Str("Desktop/Font", ""), "", 0)
	p.baseMargins = image.Pt(3, 1)
	if l := ints(s.Get("Desktop/DesktopCellMargins")); len(l) == 2 {
		p.baseMargins = image.Pt(clamp(l[0], 0, 48), clamp(l[1], 0, 48))
	}
	p.work = [4]int{12, 12, 12, 12}
	if l := ints(s.Get("Desktop/WorkAreaMargins")); len(l) >= 4 {
		for i := range p.work {
			p.work[i] = clamp(l[i], 0, 200)
		}
	}
	p.fg, p.shadow = s.Str("Desktop/FgColor", "#ffffff"), s.Str("Desktop/ShadowColor", "#000000")
	if p.fg == "" {
		p.fg = "#ffffff"
	}
	p.sortColumn = s.Str("Desktop/SortColumn", "name")
	p.ascending = s.Str("Desktop/SortOrder", "ascending") != "descending"
	p.folderFirst = s.Bool("Desktop/SortFolderFirst", true)
	p.hiddenLast = s.Bool("Desktop/SortHiddenLast", false)
	p.allSticky = s.Bool("Desktop/AllSticky", false)
	p.tooltips = !s.Bool("Desktop/NoItemTooltip", false)
	p.thumbnails = s.Bool("Thumbnail/ShowThumbnails", true)
	p.backupAsHidden = s.Bool("FolderView/BackupAsHidden", false)
	p.shortcuts = []string{}
	for _, v := range s.Get("Desktop/DesktopShortcuts").List() {
		p.shortcuts = append(p.shortcuts, v.StrOr(""))
	}
	if one := s.Str("Desktop/DesktopShortcuts", ""); one != "" && one != "@Invalid()" {
		p.shortcuts = []string{one}
	}
	out := settings{
		iconSize:      clamp(num("Desktop/DesktopIconSize", 48), 16, 256),
		singleClick:   s.Bool("Behavior/SingleClick", false),
		showHidden:    s.Bool("Desktop/ShowHidden", false),
		confirmTrash:  s.Bool("Behavior/ConfirmTrash", false),
		confirmDelete: s.Bool("Behavior/ConfirmDelete", true),
		useTrash:      s.Bool("Behavior/UseTrash", true),
		hideItems:     s.Bool(p.hideKey(), false),
		terminal:      s.Str("System/Terminal", ""),
	}
	p.m.settings = out
	p.ensureShortcuts()
	size := p.font.Size
	if size <= 0 {
		size = 9
	}
	shadow := p.shadow
	if shadow == "" {
		shadow = "#000000"
	}
	prefs := map[string]any{"iconSize": out.iconSize, "fontFamily": p.font.Family, "fontSize": size, "fgColor": p.fg, "shadowColor": shadow,
		"shadowOn": p.shadow != "", "singleClick": out.singleClick, "showHidden": out.showHidden, "marginW": p.baseMargins.X, "marginH": p.baseMargins.Y,
		"workLeft": p.work[0], "workTop": p.work[1], "workRight": p.work[2], "workBottom": p.work[3], "tooltips": p.tooltips, "allSticky": p.allSticky,
		"shortcuts": p.shortcuts, "folder": p.m.folder, "profile": filepath.Base(filepath.Dir(p.settingsFile))}
	return out, map[string]any{"prefs": prefs, "settingsFile": p.settingsFile, "fgColor": p.fg, "shadowColor": shadow, "tooltips": p.tooltips,
		"sortColumn": p.sortColumn, "sortAscending": p.ascending, "folderFirst": p.folderFirst, "hiddenLast": p.hiddenLast,
		"allSticky": p.allSticky}, p.font
}

func (p *pcmanfm) write(values ...qml.IniValue) {
	qml.WriteIni(p.settingsFile, false, values...)
	p.m.settingsChanged()
}

func (p *pcmanfm) connect() {
	u := p.m.ui
	setting := func(name, key string, value func(a qml.Args) any) {
		u.Do(name, func(a qml.Args) { p.write(qml.IniValue{Key: key, Value: value(a)}) })
	}
	on := func(a qml.Args) any { return a.Bool(0) }
	setting("setSort", "Desktop/SortColumn", func(a qml.Args) any { return a.Str(0) })
	setting("setSortAscending", "Desktop/SortOrder", func(a qml.Args) any {
		return map[bool]string{true: "ascending", false: "descending"}[a.Bool(0)]
	})
	setting("setFolderFirst", "Desktop/SortFolderFirst", on)
	setting("setHiddenLast", "Desktop/SortHiddenLast", on)
	setting("setShowHidden", "Desktop/ShowHidden", on)
	setting("setHideItems", p.hideKey(), on)
	u.Do("savePrefs", func(a qml.Args) { p.savePrefs(a.At(0)) })
	u.Do("setStickySelected", func(a qml.Args) {
		for _, it := range p.m.selected() {
			if a.Bool(0) {
				p.positions[it.file] = it.pos
			} else {
				delete(p.positions, it.file)
			}
		}
		p.saved()
		p.m.relayout()
	})
}

var shortcutFiles = map[string]string{"Home": "user-home.desktop", "Trash": trashCan, "Computer": "computer.desktop", "Network": "network.desktop"}

// savePrefs guarda la ventana de preferencias.
func (p *pcmanfm) savePrefs(v jsonv.V) {
	num := func(key string, def int) int { return int(v.Get(key).NumOr(float64(def))) }
	on := func(key string) bool { return v.Get(key).BoolOr(false) }
	font := qml.GetFont(p.font.Text, v.Get("fontFamily").StrOr(p.font.Family), clamp(num("fontSize", 9), 5, 72))
	shadow := ""
	if on("shadowOn") {
		shadow = v.Get("shadowColor").StrOr("#000000")
	}
	values := []qml.IniValue{
		{Key: "Desktop/DesktopIconSize", Type: "int", Value: num("iconSize", 48)}, {Key: "Desktop/Font", Value: font.Text},
		{Key: "Desktop/FgColor", Value: v.Get("fgColor").StrOr("#ffffff")}, {Key: "Desktop/ShadowColor", Value: shadow},
		{Key: "Behavior/SingleClick", Value: on("singleClick")}, {Key: "Desktop/ShowHidden", Value: on("showHidden")},
		{Key: "Desktop/DesktopCellMargins", Type: "size", Value: []int{num("marginW", 3), num("marginH", 1)}},
		{Key: "Desktop/WorkAreaMargins", Value: []int{num("workLeft", 12), num("workTop", 12), num("workRight", 12), num("workBottom", 12)}},
		{Key: "Desktop/NoItemTooltip", Value: !v.Get("tooltips").BoolOr(true)}, {Key: "Desktop/AllSticky", Value: on("allSticky")},
	}
	if l := v.Get("shortcuts"); l.IsList() {
		chosen := []string{}
		for _, s := range l.List() {
			chosen = append(chosen, s.StrOr(""))
		}
		for _, s := range p.shortcuts { // los que se quitan se borran del escritorio, como en pcmanfm-qt
			if f := shortcutFiles[s]; f != "" && !slices.Contains(chosen, s) {
				os.Remove(filepath.Join(p.m.folder, f))
			}
		}
		values = append(values, qml.IniValue{Key: "Desktop/DesktopShortcuts", Type: "texts", Value: chosen})
	}
	p.write(values...)
}

// ── Accesos de pcmanfm-qt (Inicio, Papelera, Equipo, Red) ───────────────────

func (p *pcmanfm) ensureShortcuts() {
	fm := "xdg-open"
	if sys.Has("pcmanfm-qt") {
		fm = "pcmanfm-qt"
	}
	for key, text := range map[string]string{
		"Home":     "Exec=" + fm + " " + os.Getenv("HOME") + "\nIcon=user-home\nName=" + os.Getenv("USER"),
		"Computer": "Exec=pcmanfm-qt computer:///\nIcon=computer\nName=Equipo",
		"Network":  "Exec=pcmanfm-qt network:///\nIcon=folder-network\nName=Red",
	} {
		if f := filepath.Join(p.m.folder, shortcutFiles[key]); slices.Contains(p.shortcuts, key) && !sys.Exists(f) {
			os.WriteFile(f, []byte("[Desktop Entry]\nType=Application\n"+text+"\n"), 0o644)
		}
	}
	p.trashChanged()
}

// trashChanged actualiza el acceso a la papelera: su nombre dice cuántos elementos hay.
func (p *pcmanfm) trashChanged() {
	if !slices.Contains(p.shortcuts, "Trash") || !p.m.useTrash {
		return
	}
	name, icon, fm := "Papelera (vacía)", "user-trash", "xdg-open"
	if n := trashCount(); n > 0 {
		name, icon = "Papelera ("+plural(n, "un elemento", "%d elementos")+")", "user-trash-full"
	}
	if sys.Has("pcmanfm-qt") {
		fm = "pcmanfm-qt"
	}
	sys.WriteIfChanged(filepath.Join(p.m.folder, trashCan),
		fmt.Sprintf("[Desktop Entry]\nType=Application\nExec=%s trash:///\nIcon=%s\nName=%s\n", fm, icon, name))
}

// ── Lista de archivos ───────────────────────────────────────────────────────

func (p *pcmanfm) scan() []*item {
	var items []*item
	var plain []*item // los que no son lanzadores
	var paths []string
	entries, _ := os.ReadDir(p.m.folder)
	for _, e := range entries {
		name, path := e.Name(), filepath.Join(p.m.folder, e.Name())
		dot, backup := strings.HasPrefix(name, "."), strings.HasSuffix(name, "~") && p.backupAsHidden
		if (dot || backup) && !p.m.showHidden {
			continue
		}
		st, err := os.Stat(path)
		if err != nil {
			if st, err = os.Lstat(path); err != nil { // enlace roto: se ve igual
				continue
			}
		}
		it := &item{name: name, file: name, path: path, dir: st.IsDir()}
		if strings.HasSuffix(name, ".desktop") && st.Mode().IsRegular() {
			it = readLauncher(path)
		} else {
			plain, paths = append(plain, it), append(paths, path)
		}
		it.hidden, it.size, it.mtime = dot || backup, st.Size(), st.ModTime().Unix()
		items = append(items, it)
	}
	for i, t := range qml.FileTypes(paths) {
		it := plain[i]
		it.mime, it.icon = t.Mime, t.Generic
		if it.dir {
			it.icon = "folder"
		} else if qml.HasIcon(t.Icon) {
			it.icon = t.Icon
		}
		if p.thumbnails && !it.dir && t.Image && it.size < 40<<20 {
			it.thumb = (&url.URL{Scheme: "file", Path: it.path}).String()
		} else if !it.dir && isAppImage(t.Mime, it.file) {
			it.thumb = appImageThumb(it)
		}
	}
	p.sort(items)
	p.settle()
	return items
}

// sort ordena como la lista de pcmanfm-qt.
func (p *pcmanfm) sort(items []*item) {
	rank := func(text func(*item) string) map[*item]int {
		var texts []string
		for _, it := range items {
			texts = append(texts, text(it))
		}
		out := map[*item]int{}
		for i, r := range qml.Ranks(texts) {
			out[items[i]] = r
		}
		return out
	}
	names := rank(func(it *item) string { return it.name })
	var types map[*item]int
	if p.sortColumn == "type" {
		comments := map[string]string{}
		types = rank(func(it *item) string {
			if _, ok := comments[it.mime]; !ok {
				comments[it.mime], _ = qml.MimeInfo(it.mime)
			}
			return comments[it.mime]
		})
	}
	first := func(a bool) int { // −1 si va antes
		if a {
			return -1
		}
		return 1
	}
	slices.SortStableFunc(items, func(a, b *item) int {
		if p.folderFirst && a.dir != b.dir {
			return first(a.dir)
		}
		if p.hiddenLast && a.hidden != b.hidden {
			return first(!a.hidden)
		}
		c := 0
		switch p.sortColumn {
		case "size":
			c = int(min(max(a.size-b.size, -1), 1))
		case "mtime", "crtime", "dtime":
			c = int(min(max(a.mtime-b.mtime, -1), 1))
		case "type":
			c = types[a] - types[b]
		}
		if c == 0 {
			c = names[a] - names[b]
		}
		if !p.ascending {
			c = -c
		}
		return c
	})
}

// ── Posiciones (desktop-items-<pantalla>.conf) ──────────────────────────────

func (p *pcmanfm) loadPositions() {
	s := qml.ReadIni(p.positionsFile)
	p.fileOrder = s.Groups
	for _, g := range s.Groups {
		if l := ints(s.Get(g + "/pos")); len(l) == 2 {
			p.positions[g] = image.Pt(l[0], l[1])
		} else {
			p.positions[g] = image.Point{}
		}
	}
}

func (p *pcmanfm) saved() {
	var names []string
	for n := range p.positions {
		names = append(names, n)
	}
	slices.Sort(names)
	var values []qml.IniValue
	for _, n := range names {
		values = append(values, qml.IniValue{Key: n + "/pos", Type: "point", Value: []int{p.positions[n].X, p.positions[n].Y}})
	}
	qml.WriteIni(p.positionsFile, true, values...)
}

func (p *pcmanfm) sticky(it *item) bool { _, ok := p.positions[it.file]; return ok }

func (p *pcmanfm) renamed(old, name string) {
	if at, ok := p.positions[old]; ok {
		delete(p.positions, old)
		if name != "" {
			p.positions[name] = at
		}
	}
}

// settle fija los archivos que han llegado donde se soltaron y olvida las posiciones de los que ya no existen.
func (p *pcmanfm) settle() {
	changed := false
	for name, at := range p.m.pending {
		if lexists(filepath.Join(p.m.folder, name)) {
			p.positions[name], changed = at, true
			delete(p.m.pending, name)
		}
	}
	for name := range p.positions {
		if !lexists(filepath.Join(p.m.folder, name)) {
			delete(p.positions, name)
			changed = true
		}
	}
	if changed {
		p.saved()
	}
}

// ── Rejilla ─────────────────────────────────────────────────────────────────

// computeGrid es FolderView::updateGridSize + DesktopWindow::removeBottomGap de libfm-qt y pcmanfm-qt: los márgenes verticales
// crecen para repartir el hueco que sobra abajo.
func (p *pcmanfm) computeGrid() {
	size := p.m.iconSize
	base := image.Pt(max(size, p.font.Average*13)+4, size+p.font.Line*3+4)
	m := p.baseMargins
	height := p.m.view.Y - p.work[1] - p.work[3]
	for i := 0; height > 0 && i < 6; i++ { // pcmanfm-qt lo repite en cada recolocación
		cell := base.Y + 2*m.Y
		n := height / cell
		if n <= 0 {
			break
		}
		gap := height % cell
		next := m
		if sub := ceil(float64(cell-gap) / float64(2*n+2)); sub > 0 && m.Y-sub >= p.baseMargins.Y {
			next.Y -= sub
		} else {
			next.Y += gap / n / 2
		}
		if next == m {
			break
		}
		m = next
	}
	p.margins = m
	p.grid = base.Add(m.Mul(2))
	p.area = image.Rectangle{Min: image.Pt(p.work[0], p.work[1]), Max: p.m.view.Sub(image.Pt(p.work[2], p.work[3]))}
	if os.Getenv("WLSELECTOR_DESKTOP_DEBUG") != "" {
		fmt.Fprintf(os.Stderr, "rejilla: vista=%dx%d letra=%s lineSpacing=%d avgChar=%d margen=%dx%d celda=%dx%d\n", p.m.view.X, p.m.view.Y,
			p.font.Text, p.font.Line, p.font.Average, m.X, m.Y, p.grid.X, p.grid.Y)
	}
}

// next es la celda de debajo o, si no cabe, la primera de la columna siguiente.
func (p *pcmanfm) next(at image.Point) image.Point {
	at.Y += p.grid.Y
	if at.Y+p.grid.Y > p.area.Max.Y {
		at = image.Pt(at.X+p.grid.X, p.area.Min.Y)
	}
	return at
}

func (p *pcmanfm) dropCell(x, y float64) image.Point {
	if p.grid.X == 0 || p.area.Empty() {
		return image.Point{}
	}
	c := clamp(int((x-float64(p.area.Min.X))/float64(p.grid.X)), 0, max(1, p.area.Dx()/p.grid.X)-1)
	r := clamp(int((y-float64(p.area.Min.Y))/float64(p.grid.Y)), 0, max(1, p.area.Dy()/p.grid.Y)-1)
	return p.area.Min.Add(image.Pt(c*p.grid.X, r*p.grid.Y))
}

// place es DesktopWindow::retrieveCustomPos + relayoutItems de pcmanfm-qt.
func (p *pcmanfm) place() {
	p.computeGrid()
	// Primero los fijos, en el mismo orden que el mapa de pcmanfm-qt (los nuevos de esta sesión, al final y por nombre).
	var order, extra []string
	for _, n := range p.fileOrder {
		if _, ok := p.positions[n]; ok {
			order = append(order, n)
		}
	}
	for n := range p.positions {
		if !slices.Contains(p.fileOrder, n) {
			extra = append(extra, n)
		}
	}
	slices.Sort(extra)
	fixed := map[string]image.Point{}
	var used []image.Point
	for _, name := range unorderedMapOrder(append(order, extra...)) {
		at := p.positions[name]
		if !lexists(filepath.Join(p.m.folder, name)) || at.X < p.area.Min.X || at.Y < p.area.Min.Y || at.Y+p.grid.Y > p.area.Max.Y {
			continue
		}
		at = p.area.Min.Add(image.Pt((at.X-p.area.Min.X)/p.grid.X*p.grid.X, (at.Y-p.area.Min.Y)/p.grid.Y*p.grid.Y))
		for slices.Contains(used, at) {
			at = p.next(at)
		}
		if at.X+p.grid.X <= p.area.Max.X {
			fixed[name] = at
			used = append(used, at)
		}
	}
	// Después los demás, en columnas, saltando los huecos ocupados.
	at, changed := p.area.Min, false
	for _, it := range p.m.items {
		if f, ok := fixed[it.file]; ok {
			it.pos = f
			continue
		}
		for n := 0; n < 100000 && slices.ContainsFunc(used, func(u image.Point) bool { return at.In(image.Rectangle{Min: u, Max: u.Add(p.grid)}) }); n++ {
			at = p.next(at)
		}
		it.pos = at
		if p.allSticky && at.X+p.grid.X <= p.area.Max.X {
			p.positions[it.file], changed = at, true
		}
		at = p.next(at)
	}
	if changed {
		p.saved()
	}
	p.m.ui.Set(map[string]any{"cellWidth": p.grid.X, "cellHeight": p.grid.Y, "marginWidth": p.margins.X, "marginHeight": p.margins.Y})
}

func (p *pcmanfm) touches(it *item, at image.Point) bool {
	return at.In(image.Rectangle{Min: it.pos.Add(p.margins), Max: it.pos.Add(p.grid).Sub(p.margins)})
}

// visible es la parte visible: el icono y su nombre, no la celda entera.
func (p *pcmanfm) visible(it *item) image.Rectangle {
	x, y := it.pos.X+(p.grid.X-p.m.iconSize)/2, it.pos.Y+p.margins.Y
	return image.Rect(x, y, x+p.m.iconSize, y+p.grid.Y-2*p.margins.Y)
}

// move: los iconos arrastrados quedan fijos donde se sueltan (stickToPosition).
func (p *pcmanfm) move(dx, dy float64) {
	sel := p.m.selected()
	slices.SortStableFunc(sel, func(a, b *item) int {
		if a.pos.X != b.pos.X {
			return a.pos.X - b.pos.X
		}
		return a.pos.Y - b.pos.Y
	})
	taken := map[image.Point]bool{}
	for _, it := range p.m.items {
		if !it.selected && p.sticky(it) {
			taken[it.pos] = true
		}
	}
	for _, it := range sel {
		at := p.dropCell(float64(it.pos.X)+dx+float64(p.grid.X)/2, float64(it.pos.Y)+dy+float64(p.grid.Y)/2)
		for taken[at] {
			if at = p.next(at); at.X+p.grid.X > p.area.Max.X { // no hay sitio: se queda donde estaba
				at = it.pos
				break
			}
		}
		taken[at] = true
		p.positions[it.file] = at
	}
	p.saved()
}

// ── El orden de los choques ─────────────────────────────────────────────────

// stdHash es el hash de std::string en libstdc++ (_Hash_bytes, MurmurHash de 64 bits).
func stdHash(s string) uint64 {
	const mul = 0xc6a4a7935bd1e995
	mix := func(v uint64) uint64 { return v ^ v>>47 }
	word := func(b string) (v uint64) {
		for i := len(b) - 1; i >= 0; i-- {
			v = v<<8 | uint64(b[i])
		}
		return
	}
	m := uint64(mul)
	h := 0xc70f6907 ^ uint64(len(s))*m
	for ; len(s) >= 8; s = s[8:] {
		h = (h ^ mix(word(s[:8])*m)*m) * m
	}
	if len(s) > 0 {
		h = (h ^ word(s)) * m
	}
	return mix(mix(h) * m)
}

// unorderedMapOrder: pcmanfm-qt guarda las posiciones en un std::unordered_map<std::string, QPoint> y resuelve los choques (dos
// iconos en la misma celda, p. ej. tras cambiar de resolución) en el orden en que lo recorre. Ese orden es siempre el mismo en
// libstdc++: hash de std::string y número de cubetas primo. Se reproduce aquí para colocar los iconos exactamente igual.
func unorderedMapOrder(inserted []string) []string {
	fast := []uint64{2, 2, 2, 3, 5, 5, 7, 7, 11, 11, 11, 11, 13, 13}
	primes := []uint64{13, 17, 19, 23, 29, 31, 37, 41, 43, 47, 53, 59, 61, 67, 71, 73, 79, 83, 89, 97, 103, 109, 113, 127, 137, 139, 149,
		157, 167, 179, 193, 199, 211, 227, 241, 257, 277, 293, 313, 337, 359, 383, 409, 439, 467, 503, 541, 577, 619, 661, 709, 761, 823,
		887, 953, 1031, 1109, 1193, 1289, 1381, 1493, 1613, 1741, 1879, 2029, 2179, 2357, 2549, 2753, 2971}
	type node struct {
		name string
		hash uint64
	}
	var list []node // en orden de recorrido
	buckets, resizeAt := uint64(1), uint64(0)
	// Cada nodo va delante del primero de su cubeta o, si está vacía, al principio de todo.
	insert := func(l []node, n node) []node {
		i := slices.IndexFunc(l, func(x node) bool { return x.hash%buckets == n.hash%buckets })
		return slices.Insert(l, max(i, 0), n)
	}
	for _, name := range inserted {
		if n := uint64(len(list)) + 1; n > resizeAt {
			least := n
			if resizeAt == 0 {
				least = max(n, 11)
			}
			if least >= buckets {
				want := max(least+1, buckets*2)
				buckets = want
				if want < uint64(len(fast)) {
					buckets = fast[want]
				} else if i := slices.IndexFunc(primes, func(p uint64) bool { return p >= want }); i >= 0 {
					buckets = primes[i]
				}
				old := list
				list = nil
				for _, x := range old {
					list = insert(list, x)
				}
			}
			resizeAt = buckets
		}
		list = insert(list, node{name, stdHash(name)})
	}
	var out []string
	for _, n := range list {
		out = append(out, n.name)
	}
	return out
}
