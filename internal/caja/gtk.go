//go:build caja

// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package caja

// #cgo pkg-config: pangocairo gio-2.0 atspi-2
// #cgo CFLAGS: -O2
// #include "gtk.h"
// #include <stdlib.h>
import "C"

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"

	"github.com/LostXXI/nekowall/internal/sys"
)

// take copia un texto de C y lo libera.
func take(s *C.char) string {
	defer C.free(unsafe.Pointer(s))
	return C.GoString(s)
}

// with llama a f con textos de C.
func with[T any](f func(c []*C.char) T, texts ...string) T {
	c := make([]*C.char, len(texts))
	for i, t := range texts {
		c[i] = C.CString(t)
		defer C.free(unsafe.Pointer(c[i]))
	}
	return f(c)
}

// ── Nombres ─────────────────────────────────────────────────────────────────

// Font mide y dibuja los nombres con Pango, como Caja: mismos cortes, «…» y suavizado.
type Font struct {
	ctx, desc unsafe.Pointer
	width     C.int // ancho máximo
	limit     C.int // líneas como mucho (0: todas)
}

// NewFont prepara una letra («Sans 10»). scale es el tamaño del icono / 48.
func NewFont(font string, s Settings, limit int, scale float64) *Font {
	// + 1e-9: 135 × 32/48 debe dar 90, como en Caja, no 89,999… (lo decide un píxel al cortar el nombre).
	f := &Font{width: C.int(math.Floor(maxTextWidth*scale + 1e-9)), limit: C.int(limit)}
	with(func(c []*C.char) int {
		C.cj_font(c[0], C.double(s.Dpi), c[1], c[2], c[3], &f.ctx, &f.desc)
		return 0
	}, font, s.Antialias, s.Hinting, s.Order)
	return f
}

func (f *Font) Free() { C.cj_font_free(f.ctx, f.desc) }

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

func (f *Font) size(text string) C.cj_size {
	return with(func(c []*C.char) C.cj_size { return C.cj_measure(f.ctx, f.desc, c[0], f.width, f.limit) }, breakable(text))
}

// Measure mide un nombre con sus pies de icono (measure_label_text).
func (f *Font) Measure(name, captions string) Label {
	n := f.size(name)
	var c C.cj_size
	if captions != "" {
		c = f.size(captions)
	}
	below := int(c.height) + 2*TextPaddingUp
	return Label{Width: int(max(n.width, c.width)) + 2*TextPadding, Height: int(n.height) + below, Editable: int(n.height) + 2*TextPaddingUp,
		forLayout: int(n.layout) + below, entire: int(n.entire) + below}
}

// Draw dibuja el nombre en blanco (ARGB32 premultiplicado), con sombra salvo si está seleccionado.
func (f *Font) Draw(name, captions string, l Label, shadow bool) (pix []byte, width, height int) {
	width, height = max(1, l.Width), max(1, l.Height+1)
	pix = make([]byte, width*height*4)
	alpha := 0.
	if shadow {
		alpha = .8
	}
	draw := func(text string, y int) {
		with(func(c []*C.char) int {
			C.cj_render(f.ctx, f.desc, c[0], f.width, f.limit, (*C.uchar)(&pix[0]), C.int(width), C.int(height), C.int(y), C.double(alpha))
			return 0
		}, breakable(text))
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

func setting(schema, key, def string) string {
	return with(func(c []*C.char) string {
		if v := C.cj_setting(c[0], c[1]); v != nil {
			return take(v)
		}
		return def
	}, "org.mate."+schema, key)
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

var onSettings func()

//export cjSettingsChanged
func cjSettingsChanged() { onSettings() }

// Watch llama a f, en el hilo principal, cuando cambia algún ajuste de MATE.
func Watch(f func()) {
	onSettings = f
	for _, s := range []string{"caja.desktop", "caja.icon-view", "caja.preferences", "interface", "font-rendering"} {
		with(func(c []*C.char) int { C.cj_settings_watch(c[0]); return 0 }, "org.mate."+s)
	}
}

// ── Archivos ────────────────────────────────────────────────────────────────

// File es lo que GIO dice de un archivo, que es lo que muestra Caja.
type File struct {
	Name, Icons string // los nombres de icono, separados por «|», en el orden en que GTK los busca
	Captions    []string
	Position    *image.Point
}

// Query lee un archivo con esos pies de icono. nil si no se puede.
func Query(path string, dir bool, s Settings, captions []string) *File {
	info := with(func(c []*C.char) unsafe.Pointer { return C.cj_file_info(c[0]) }, path)
	if info == nil {
		return nil
	}
	defer C.cj_file_free(info)
	f := &File{Name: take(C.cj_file_name(info)), Icons: take(C.cj_file_icons(info)), Position: position(take(C.cj_file_position(info)))}
	// Texto en los iconos (EMBEDDING_TEXT): los que usarían «text-x-generic» llevan la hoja en blanco de los temas.
	if !dir && s.IconText && C.cj_file_is_text(info) != 0 && strings.Contains("|"+f.Icons+"|", "|text-x-generic|") {
		f.Icons = "text-x-preview|" + f.Icons
	}
	for _, kind := range captions {
		if kind != "none" && kind != "" {
			f.Captions = append(f.Captions, caption(info, path, dir, kind, s))
		}
	}
	return f
}

func caption(info unsafe.Pointer, path string, dir bool, kind string, s Settings) string {
	switch kind {
	case "size":
		if dir {
			l, _ := os.ReadDir(path)
			return take(C.cj_item_count(C.uint(len(l))))
		}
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
	flag := func(b bool) C.int {
		if b {
			return 1
		}
		return 0
	}
	return with(func(c []*C.char) string {
		if t := C.cj_file_caption(info, c[0], flag(s.IsoDates), flag(s.IecUnits)); t != nil {
			return take(t)
		}
		return "--"
	}, kind)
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
	return with(func(c []*C.char) string { return take(C.cj_key_get(c[0], c[1], c[2])) }, MetadataFile(), group, key)
}

func setMetadata(group, key, value string) {
	os.MkdirAll(filepath.Dir(MetadataFile()), 0o755)
	with(func(c []*C.char) C.int { return C.cj_key_set(c[0], c[1], c[2], c[3]) }, MetadataFile(), group, key, value)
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
	with(func(c []*C.char) C.int { return C.cj_file_set_position(c[0], c[1]) }, path, pos(x, y))
}

func TrashFull() bool { return C.cj_trash_full() != 0 }

// Translate da un texto en el idioma del usuario según las traducciones de ese programa («caja»).
func Translate(text, domain string) string {
	return with(func(c []*C.char) string { return take(C.cj_translate(c[0], c[1])) }, domain, text)
}

// Collate es la clave para ordenar un nombre como Caja.
func Collate(name string) string {
	return with(func(c []*C.char) string { return take(C.cj_collate(c[0])) }, name)
}

var captured map[string]image.Point

//export cjIcon
func cjIcon(name *C.char, x, y C.int) { captured[C.GoString(name)] = image.Pt(int(x), int(y)) }

// Icons pregunta a Caja (por accesibilidad) dónde tiene cada icono: nombre visible → esquina de su recuadro en la pantalla.
func Icons() map[string]image.Point {
	captured = map[string]image.Point{}
	C.cj_caja_icons()
	return captured
}
