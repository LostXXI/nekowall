// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package caja

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/ebitengine/purego"

	"github.com/LostXXI/wlselector/internal/sys"
)

// ── Nombres ─────────────────────────────────────────────────────────────────

// Font mide y dibuja los nombres con Pango, como Caja: mismos cortes, «…» y suavizado.
type Font struct {
	ctx, desc ptr
	width     int32 // ancho máximo
	limit     int32 // líneas como mucho (0: todas)
}

// Valores de Pango y cairo.
const (
	pangoScale    = 1024
	alignCenter   = 1
	wrapWordChar  = 2
	ellipsizeEnd  = 3
	wholeText     = math.MinInt32 // alto de un texto sin límite de líneas
	formatARGB32  = 0
	antialiasNone = 1
)

// NewFont prepara una letra («Sans 10»). scale es el tamaño del icono / 48.
func NewFont(font string, s Settings, limit int, scale float64) *Font {
	pick := func(name string, options map[string]int32, other int32) int32 {
		if v, ok := options[name]; ok {
			return v
		}
		return other
	}
	options := optionsNew()
	defer optionsFree(options)
	optionsAntialias(options, pick(s.Antialias, map[string]int32{"none": antialiasNone, "grayscale": 2}, 3)) // si no, subpíxel
	optionsHint(options, pick(s.Hinting, map[string]int32{"none": 1, "slight": 2, "medium": 3}, 4))          // si no, completo
	optionsOrder(options, pick(s.Order, map[string]int32{"bgr": 2, "vrgb": 3, "vbgr": 4}, 1))                // si no, RGB
	ctx := fontMapContext(fontMapDefault())
	contextOptions(ctx, options)
	contextDpi(ctx, s.Dpi)
	// + 1e-9: 135 × 32/48 debe dar 90, como en Caja, no 89,999… (lo decide un píxel al cortar el nombre).
	return &Font{ctx: ctx, desc: fontDescription(font), width: int32(math.Floor(maxTextWidth*scale + 1e-9)), limit: int32(limit)}
}

func (f *Font) Free() {
	gObjectUnref(f.ctx)
	fontDescFree(f.desc)
}

// layout es create_label_layout de Caja. height: el alto, o las líneas como mucho en negativo.
func (f *Font) layout(text string, height int32) ptr {
	l := layoutNew(f.ctx)
	layoutText(l, text, -1)
	layoutAutoDir(l, 0)
	layoutAlignment(l, alignCenter)
	layoutSpacing(l, 0)
	layoutWrap(l, wrapWordChar)
	attrs := attrListNew()
	attrListInsert(attrs, attrInsertHyphens(0))
	layoutAttributes(l, attrs)
	attrListUnref(attrs)
	layoutFont(l, f.desc)
	layoutWidth(l, f.width*pangoScale)
	layoutEllipsize(l, ellipsizeEnd)
	layoutHeight(l, height)
	return l
}

// height es el alto con el que se dibuja.
func (f *Font) height() int32 {
	if f.limit > 0 {
		return -f.limit
	}
	return wholeText
}

// breakable pone un espacio de ancho cero tras «_», «-» y «.» para poder cortar ahí (salvo en números como 1.2.3).
func breakable(s string) string {
	var b strings.Builder
	digit := func(i int) bool { return i < len(s) && s[i] >= '0' && s[i] <= '9' }
	for i := 0; i < len(s); i++ {
		b.WriteByte(s[i])
		if s[i] == '_' || s[i] == '-' || s[i] == '.' && (!digit(i+1) || digit(i+2) && digit(i+3)) {
			b.WriteString("​")
		}
	}
	return b.String()
}

// size son las medidas de un texto: lo que se dibuja (recortado) y los altos enteros.
type size struct{ width, height, entire, layout int }

func pixels(n int32) int { return int(n+pangoScale/2) / pangoScale }

func (f *Font) size(text string) (s size) {
	var r rect
	l := f.layout(breakable(text), wholeText)
	defer gObjectUnref(l)
	layoutExtents(l, nil, &r)
	s.entire = pixels(r.height)
	s.layout = s.entire
	if f.limit > 0 && layoutLineCount(l) > f.limit {
		s.layout = 0
		it := layoutIter(l)
		for range f.limit {
			iterLineExtents(it, nil, &r)
			s.layout += pixels(r.height)
			if iterNextLine(it) == 0 {
				break
			}
		}
		iterFree(it)
	}
	layoutHeight(l, f.height())
	layoutExtents(l, nil, &r)
	s.width, s.height = pixels(r.width), pixels(r.height)
	return
}

// Measure mide un nombre con sus pies de icono (measure_label_text).
func (f *Font) Measure(name, captions string) Label {
	n := f.size(name)
	var c size
	if captions != "" {
		c = f.size(captions)
	}
	below := c.height + 2*TextPaddingUp
	return Label{Width: max(n.width, c.width) + 2*TextPadding, Height: n.height + below, Editable: n.height + 2*TextPaddingUp,
		forLayout: n.layout + below, entire: n.entire + below}
}

// Draw dibuja el nombre en blanco (ARGB32 premultiplicado), con sombra salvo si está seleccionado.
func (f *Font) Draw(name, captions string, l Label, shadow bool) (pix []byte, width, height int) {
	width, height = max(1, l.Width), max(1, l.Height+1)
	pix = make([]byte, width*height*4)
	var pin runtime.Pinner // cairo se queda con la dirección hasta que se destruye su superficie
	pin.Pin(&pix[0])
	defer pin.Unpin()
	surface := surfaceForData(ptr(&pix[0]), formatARGB32, int32(width), int32(height), int32(width*4))
	defer surfaceFree(surface)
	cr := cairoNew(surface)
	defer cairoFree(cr)
	draw := func(text string, y int) { // draw_label_text
		l := f.layout(breakable(text), f.height())
		defer gObjectUnref(l)
		x := float64((width - int(f.width)) / 2)
		if shadow { // caja-desktop.css: «text-shadow: 1px 1px alpha(#000000, 0.8)»
			cairoColor(cr, 0, 0, 0, .8)
			cairoMoveTo(cr, x+1, float64(y)+1)
			showLayout(cr, l)
		}
		cairoColor(cr, 1, 1, 1, 1)
		cairoMoveTo(cr, x, float64(y))
		showLayout(cr, l)
	}
	draw(name, TextPaddingUp)
	if captions != "" {
		draw(captions, l.Editable)
	}
	return
}

// ── Ajustes ─────────────────────────────────────────────────────────────────

// Settings son los ajustes de MATE que cambian cómo se ve el escritorio.
type Settings struct {
	Font, InterfaceFont        string // la del escritorio y la del sistema, con la que Caja coloca al arrancar
	Antialias, Hinting, Order  string
	Dpi                        float64
	Limit, PlaceLimit          int // líneas del nombre: en el escritorio y al colocar
	IconTheme                  string
	IconSize                   int
	Computer, Home             bool
	Trash, Network             bool
	DirectoriesFirst           bool
	SingleClick, ShowHidden    bool
	ConfirmTrash               bool
	Thumbnails, IconText       bool
	Captions                   []string
	IsoDates, IecUnits         bool
	KeepAligned, LockPositions bool
}

func schemaOf(name string) ptr {
	if source := schemaSource(); source != nil {
		return schemaLookup(source, name, 1)
	}
	return nil
}

// setting es un ajuste como texto; las listas, separadas por saltos de línea. Pedir a GSettings uno que no existe cierra el programa.
func setting(name, key, def string) string {
	name = "org.mate." + name
	schema := schemaOf(name)
	if schema == nil {
		return def
	}
	defer schemaUnref(schema)
	if schemaHasKey(schema, key) == 0 {
		return def
	}
	s := settingsNew(name)
	defer gObjectUnref(s)
	v := settingsValue(s, key)
	defer gVariantUnref(v)
	switch {
	case gVariantIsType(v, "s") != 0:
		return gVariantString(v, nil)
	case gVariantIsType(v, "as") != 0:
		list := gVariantStrings(v, nil)
		defer gFree(list) // solo la lista: los textos son del ajuste
		return strings.Join(texts(list), "\n")
	}
	return take(gVariantPrint(v, 0))
}

// Load lee los ajustes; si falta alguno, vale el predeterminado de MATE.
func Load() Settings {
	on := func(schema, key string, def bool) bool {
		return setting(schema, key, strconv.FormatBool(def)) == "true"
	}
	const desktop, view, prefs, font = "caja.desktop", "caja.icon-view", "caja.preferences", "font-rendering"
	s := Settings{
		Font: setting(desktop, "font", ""), InterfaceFont: setting("interface", "font-name", "Sans 10"),
		Antialias: setting(font, "antialiasing", "rgba"), Hinting: setting(font, "hinting", "slight"), Order: setting(font, "rgba-order", "rgb"),
		IconTheme: setting("interface", "icon-theme", ""), IconSize: 48,
		Computer: on(desktop, "computer-icon-visible", true), Home: on(desktop, "home-icon-visible", true),
		Trash: on(desktop, "trash-icon-visible", true), Network: on(desktop, "network-icon-visible", false),
		DirectoriesFirst: on(prefs, "sort-directories-first", true), SingleClick: setting(prefs, "click-policy", "double") == "single",
		ShowHidden: on(prefs, "show-hidden-files", false), ConfirmTrash: on(prefs, "confirm-trash", true),
		Thumbnails: setting(prefs, "show-image-thumbnails", "") != "never", IconText: setting(prefs, "show-icon-text", "") != "never",
		Captions: strings.Split(setting(view, "captions", "none\nsize\ndate_modified"), "\n"),
		IsoDates: setting(prefs, "date-format", "locale") == "iso", IecUnits: on(prefs, "use-iec-units", false),
		KeepAligned: Flag("keep-aligned", true), LockPositions: Flag("lock-icons-position", false),
	}
	if s.Font == "" {
		s.Font = "Sans 10"
	}
	if s.Limit, _ = strconv.Atoi(setting(desktop, "text-ellipsis-limit", "3")); s.Limit < 0 {
		s.Limit = 0
	}
	for zoom, size := range map[string]int{"smallest": 16, "smaller": 24, "small": 32, "large": 72, "larger": 96, "largest": 192} {
		if setting(view, "default-zoom-level", "standard") == zoom {
			s.IconSize = size
		}
	}
	// ["3"] o ["2", "small:1", …]: al colocar usa el del zoom estándar (get_text_ellipsis_limit_for_zoom).
	s.PlaceLimit = 3
	limits := strings.Split(setting(view, "text-ellipsis-limit", "3"), "\n")
	for _, prefix := range []string{"", "standard:"} {
		for _, l := range limits {
			if v, ok := strings.CutPrefix(l, prefix); ok {
				if n, err := strconv.Atoi(v); err == nil {
					s.PlaceLimit = n
				}
			}
		}
	}
	if s.Dpi = xsettingsDpi(); s.Dpi <= 0 {
		s.Dpi, _ = strconv.ParseFloat(setting(font, "dpi", "0"), 64)
	}
	return s
}

// CaptionCount es cuántos pies de icono se muestran con ese tamaño (pieces_by_level de fm-icon-container.c).
func CaptionCount(iconSize int) int {
	switch {
	case iconSize <= 32:
		return 0
	case iconSize <= 48:
		return 1
	case iconSize <= 96:
		return 2
	}
	return 3
}

// Watch llama a f, en el hilo principal, cuando cambia algún ajuste de MATE.
func Watch(f func()) {
	changed := purego.NewCallback(func(_, _, _ ptr) { f() })
	for _, name := range []string{"caja.desktop", "caja.icon-view", "caja.preferences", "interface", "font-rendering"} {
		name = "org.mate." + name
		schema := schemaOf(name)
		if schema == nil {
			continue
		}
		// GSettings solo avisa de las claves que ya se han leído con ese objeto, que vive mientras el proceso.
		s := settingsNew(name)
		gSignalConnect(s, "changed", changed, nil, nil, 0)
		keys := schemaKeys(schema)
		for _, key := range texts(keys) {
			gVariantUnref(settingsValue(s, key))
		}
		gStrfreev(keys)
		schemaUnref(schema)
	}
}

// ── Archivos ────────────────────────────────────────────────────────────────

// File es lo que GIO dice de un archivo, que es lo que muestra Caja.
type File struct {
	Name, Icons string // los nombres de icono, separados por «|», en el orden en que GTK los busca
	Captions    []string
	Position    *image.Point
}

const positionAttribute = "metadata::" + positionKey

// Query lee un archivo con esos pies de icono. nil si no se puede.
func Query(path string, dir bool, s Settings, captions []string) *File {
	file := fileForPath(path)
	info := fileQueryInfo(file, "standard::*,time::*,owner::*,unix::mode,"+positionAttribute, 0, nil, nil)
	gObjectUnref(file)
	if info == nil {
		return nil
	}
	defer gObjectUnref(info)
	f := &File{Name: infoDisplayName(info), Position: position(infoString(info, positionAttribute))}
	if icon := infoIcon(info); icon != nil && gTypeIs(icon, themedIconType()) != 0 {
		f.Icons = strings.Join(texts(themedIconNames(icon)), "|")
	}
	// Texto en los iconos (EMBEDDING_TEXT): los que usarían «text-x-generic» llevan la hoja en blanco de los temas.
	if !dir && s.IconText && strings.Contains("|"+f.Icons+"|", "|text-x-generic|") {
		if kind := infoContentType(info); kind != "" && contentTypeIsA(kind, "text/plain") != 0 {
			f.Icons = "text-x-preview|" + f.Icons
		}
	}
	for _, kind := range captions {
		if kind != "none" && kind != "" {
			f.Captions = append(f.Captions, caption(info, path, dir, kind, s))
		}
	}
	return f
}

// caption es caja_file_get_string_attribute.
func caption(info ptr, path string, dir bool, kind string, s Settings) string {
	switch kind {
	case "size":
		if dir {
			l, _ := os.ReadDir(path)
			return itemCount(len(l))
		}
		units := int32(0)
		if s.IecUnits {
			units = 2
		}
		return take(gFormatSize(uint64(infoSize(info)), units))
	case "type", "mime_type":
		t := infoContentType(info)
		if t == "" {
			return "--"
		}
		if kind == "type" {
			return take(contentTypeText(t))
		}
		return take(contentTypeMime(t))
	case "owner", "group":
		if v := infoString(info, "owner::"+map[string]string{"owner": "user", "group": "group"}[kind]); v != "" {
			return v
		}
		return "--"
	case "permissions", "octal_permissions":
		st, err := os.Stat(path)
		if err != nil {
			return "--"
		}
		if kind == "permissions" {
			return map[bool]string{true: "d", false: "-"}[dir] + st.Mode().Perm().String()[1:]
		}
		m := uint64(st.Mode().Perm())
		for bit, n := range map[os.FileMode]uint64{os.ModeSetuid: 0o4000, os.ModeSetgid: 0o2000, os.ModeSticky: 0o1000} {
			if st.Mode()&bit != 0 {
				m |= n
			}
		}
		return strconv.FormatUint(m, 8)
	case "where":
		return filepath.Dir(path)
	}
	if strings.HasPrefix(kind, "date_") {
		key, format := "time::modified", "%c"
		switch kind {
		case "date_accessed":
			key = "time::access"
		case "date_changed":
			key = "time::changed"
		}
		if s.IsoDates {
			format = "%Y-%m-%d %H:%M:%S"
		}
		d := gDateTimeNew(int64(infoUint64(info, key)))
		defer gDateTimeUnref(d)
		return take(gDateTimeFormat(d, format))
	}
	return "--"
}

func position(v string) *image.Point {
	a, b, _ := strings.Cut(v, ",")
	x, errX := strconv.Atoi(strings.TrimSpace(a))
	y, errY := strconv.Atoi(strings.TrimSpace(b))
	if errX != nil || errY != nil {
		return nil
	}
	return &image.Point{X: x, Y: y}
}

const positionKey = "caja-icon-position"

// MetadataFile guarda las posiciones de los iconos especiales y las opciones del escritorio.
func MetadataFile() string { return filepath.Join(sys.ConfigHome(), "caja/desktop-metadata") }

func metadata(group, key string) string {
	k := gKeyFileNew()
	defer gKeyFileFree(k)
	if gKeyFileLoad(k, MetadataFile(), 0, nil) == 0 {
		return ""
	}
	return take(gKeyFileGet(k, group, key, nil))
}

func setMetadata(group, key, value string) {
	os.MkdirAll(filepath.Dir(MetadataFile()), 0o755)
	k := gKeyFileNew()
	defer gKeyFileFree(k)
	gKeyFileLoad(k, MetadataFile(), 1, nil) // 1: conservar los comentarios
	gKeyFileSet(k, group, key, value)
	gKeyFileSave(k, MetadataFile(), nil)
}

// Flag es una opción del escritorio: «keep-aligned» o «lock-icons-position».
func Flag(name string, def bool) bool {
	if v := strings.TrimSpace(metadata("directory", "caja-icon-view-"+name)); v != "" {
		return v == "true"
	}
	return def
}

func SetFlag(name string, on bool) {
	setMetadata("directory", "caja-icon-view-"+name, strconv.FormatBool(on))
}

// SpecialPosition es la posición guardada de Equipo, Carpeta personal, Red o Papelera.
func SpecialPosition(key string) *image.Point { return position(metadata(key, positionKey)) }

func pos(x, y float64) string { return strconv.Itoa(int(x)) + "," + strconv.Itoa(int(y)) }

func SaveSpecial(key string, x, y float64) { setMetadata(key, positionKey, pos(x, y)) }

// Save guarda la posición de un archivo donde la guarda Caja (metadatos de GVfs).
func Save(path string, x, y float64) {
	f := fileForPath(path)
	defer gObjectUnref(f)
	fileSetString(f, positionAttribute, pos(x, y), 0, nil, nil)
}

func TrashFull() bool {
	const count = "trash::item-count"
	trash := fileForURI("trash:///")
	defer gObjectUnref(trash)
	info := fileQueryInfo(trash, count, 0, nil, nil)
	if info == nil {
		return false
	}
	defer gObjectUnref(info)
	return infoUint32(info, count) > 0
}

// ── Textos ──────────────────────────────────────────────────────────────────

// Translate da un texto en el idioma del usuario según las traducciones de ese programa («caja»).
func Translate(text, domain string) string {
	bindCodeset("caja", "UTF-8")
	return gDgettext(domain, text)
}

// itemCount es «N elementos» como lo escribe Caja.
func itemCount(n int) string {
	bindCodeset("caja", "UTF-8")
	return take(gPrintf(gDngettext("caja", "%'u item", "%'u items", uint(n)), uint32(n)))
}

// Collate es la clave para ordenar un nombre como Caja.
func Collate(name string) string { return take(gCollateKey(name, -1)) }

// ── Accesibilidad ───────────────────────────────────────────────────────────

// Icons pregunta a Caja (por accesibilidad) dónde tiene cada icono: nombre visible → esquina de su recuadro en la pantalla.
func Icons() map[string]image.Point {
	found := map[string]image.Point{}
	if openAccessibility() != nil || atspiInit() > 1 {
		return found
	}
	desk := atspiDesktop(0)
	defer gObjectUnref(desk)
	children(desk, func(app ptr) {
		if take(atspiName(app, nil)) == "caja" {
			walk(app, 0, found)
		}
	})
	return found
}

func children(o ptr, f func(ptr)) {
	for i := range min(atspiChildren(o, nil), 2000) {
		if child := atspiChild(o, i, nil); child != nil {
			f(child)
			gObjectUnref(child)
		}
	}
}

func walk(o ptr, depth int, found map[string]image.Point) {
	if depth > 8 {
		return
	}
	if name := take(atspiName(o, nil)); name != "" && take(atspiRole(o, nil)) == "icon" {
		if c := atspiComponent(o); c != nil {
			if r := (*rect)(atspiExtents(c, 0, nil)); r != nil {
				found[name] = image.Pt(int(r.x), int(r.y))
				gFree(ptr(r))
			}
			gObjectUnref(c)
		}
	}
	children(o, func(child ptr) { walk(child, depth+1, found) })
}
