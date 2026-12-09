// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package qml abre las ventanas QML de WLSelector y las conecta con Go.
//
// Cada Object es un archivo QML que deriva de Conexion.qml: sus propiedades se cambian desde Go con Set, sus señales se
// emiten con Emit, y sus funciones llaman a las de Go registradas con Handle. Todo lo de la interfaz ocurre en el hilo
// principal; el resto de goroutines entra en él con Post.
package qml

/*
#cgo CXXFLAGS: -std=c++17 -O2 -fPIC
#cgo pkg-config: Qt6Quick Qt6QuickControls2 Qt6Widgets Qt6Network
#include <stdlib.h>
#include "puente.h"
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/cgo"
	"sync"
	"unsafe"

	"github.com/LostXXI/wlselector/internal/jsonv"
)

// Qt exige que su interfaz viva siempre en el hilo principal del proceso.
func init() { runtime.LockOSThread() }

// cs convierte textos para C; hay que llamar a free al terminar.
func cs(s string) (*C.char, func()) {
	c := C.CString(s)
	return c, func() { C.free(unsafe.Pointer(c)) }
}

// with llama a f con esos textos convertidos.
func with(f func(...*C.char), texts ...string) {
	var list []*C.char
	for _, t := range texts {
		c, free := cs(t)
		defer free()
		list = append(list, c)
	}
	f(list...)
}

func take(c *C.char) string {
	defer C.free(unsafe.Pointer(c))
	return C.GoString(c)
}

// ── Programa ────────────────────────────────────────────────────────────────

// Init arranca Qt. Antes de esto no se puede usar nada más del paquete, salvo Post y On. widgets: si la ventana usa controles
// (Qt Quick Controls) y su estilo; sin ellos arranca antes.
// SettingsHome cambia la carpeta donde Qt guarda los ajustes de las ventanas (<dir>/wlselector/wlselector.conf). Antes de
// Init.
func SettingsHome(dir string) {
	with(func(c ...*C.char) { C.nk_settings_home(c[0]) }, dir)
}

func Init(widgets bool) {
	argv := C.malloc(C.size_t(len(os.Args)+1) * C.size_t(unsafe.Sizeof(uintptr(0)))) // Qt la usa hasta el final
	list := unsafe.Slice((**C.char)(argv), len(os.Args)+1)
	for i, a := range os.Args {
		list[i] = C.CString(a)
	}
	list[len(os.Args)] = nil
	w := C.int(0)
	if widgets {
		w = 1
	}
	C.nk_init(C.int(len(os.Args)), (**C.char)(argv), w)
}

var events = map[string]func(){}

// On avisa de algo que pasó en Qt: «frame» (primer fotograma visible de una ventana) o «screens» (se conectó o desconectó
// una pantalla).
func On(event string, f func()) { events[event] = f }

// Exec atiende la interfaz hasta que se cierra y devuelve el código de salida.
func Exec() int {
	posts.Lock()
	posts.ready = true
	for _, f := range posts.waiting {
		post(f)
	}
	posts.waiting = nil
	posts.Unlock()
	return int(C.nk_exec())
}

// posts guarda lo que llega antes de que la interfaz esté en marcha: Qt no puede recibirlo aún.
var posts struct {
	sync.Mutex
	ready   bool
	waiting []func()
}

// Post ejecuta f en el hilo principal en cuanto pueda. Se puede llamar desde cualquier goroutine, también antes de Exec.
func Post(f func()) {
	posts.Lock()
	defer posts.Unlock()
	if posts.ready {
		post(f)
	} else {
		posts.waiting = append(posts.waiting, f)
	}
}

func post(f func()) { C.nk_post(C.uintptr_t(cgo.NewHandle(f))) }

//export nkRun
func nkRun(id C.uintptr_t) {
	h := cgo.Handle(id)
	f := h.Value().(func())
	h.Delete()
	f()
}

//export nkEvent
func nkEvent(name *C.char) {
	if f := events[C.GoString(name)]; f != nil {
		f()
	}
}

// ── Lo que solo sabe Qt ─────────────────────────────────────────────────────

// Screen es una pantalla según Qt, en píxeles reales.
type Screen struct {
	Name          string
	Primary       bool
	Width, Height int
}

// Info es lo que solo sabe Qt del entorno.
type Info struct {
	Platform    string // wayland, xcb, offscreen…
	Blur        bool   // el compositor puede desenfocar detrás de la ventana (KWin)
	LightAsked  bool   // el sistema pide modo claro
	DarkPalette bool   // el sistema ya da colores oscuros
	Dpi         float64
	All         [4]int // x, y, ancho y alto de todas las pantallas juntas
	Available   [4]int // lo mismo, sin los paneles
	Screens     []Screen
}

func GetInfo() Info {
	var i Info
	json.Unmarshal([]byte(take(C.nk_info())), &i)
	return i
}

// CursorScreen es el índice de la pantalla donde está el ratón (-1 si no se sabe).
func CursorScreen() int { return int(C.nk_cursor_screen()) }

// Clipboard es el texto copiado.
func Clipboard() string { return take(C.nk_clipboard()) }

// Trash manda un archivo a la papelera. false si no se puede (p. ej. un archivo del sistema).
func Trash(path string) (ok bool) {
	with(func(c ...*C.char) { ok = C.nk_trash(c[0]) != 0 }, path)
	return
}

// RenderIcon dibuja una imagen (png, svg o xpm) en un PNG que cabe en size×size. Los SVG se dibujan a ese tamaño; las
// imágenes más pequeñas no se agrandan. Necesita Init (vale QT_QPA_PLATFORM=offscreen).
func RenderIcon(data []byte, format, out string, size int) (ok bool) {
	if len(data) == 0 {
		return false
	}
	p := C.CBytes(data)
	defer C.free(p)
	with(func(c ...*C.char) { ok = C.nk_render_icon(p, C.int64_t(len(data)), c[0], c[1], C.int(size)) != 0 }, format, out)
	return
}

// Setting lee un ajuste de la interfaz; def si no está guardado.
func Setting(key, def string) string {
	var out string
	with(func(c ...*C.char) { out = take(C.nk_setting(c[0])) }, key)
	v, _ := jsonv.Parse([]byte(out))
	if a := v.Get("value").Any; a != nil {
		return fmt.Sprint(a) // Qt guarda los números y booleanos como texto
	}
	return def
}

func SetSetting(key string, value any) {
	with(func(c ...*C.char) { C.nk_set_setting(c[0], c[1]) }, key, jsonv.Text([]any{value}))
}

// ── Archivos, letras y portapapeles ─────────────────────────────────────────

// parse interpreta el JSON que devuelve el puente.
func parse(c *C.char) jsonv.V { v, _ := jsonv.Parse([]byte(take(c))); return v }

// FileType es el tipo de un archivo y sus iconos.
type FileType struct {
	Mime, Icon, Generic string
	Image               bool // Qt sabe leerlo como imagen
}

// FileTypes mira el tipo de cada archivo.
func FileTypes(paths []string) (out []FileType) {
	if len(paths) > 0 {
		with(func(c ...*C.char) { json.Unmarshal([]byte(take(C.nk_files(c[0]))), &out) }, jsonv.Text(paths))
	}
	return
}

// MimeInfo es el nombre para el usuario de un tipo y los tipos de los que deriva.
func MimeInfo(name string) (comment string, ancestors []string) {
	with(func(c ...*C.char) {
		v := parse(C.nk_mime(c[0]))
		comment = v.Get("comment").StrOr("")
		ancestors = Args{jsonv.V{Any: []any{v.Get("ancestors").Any}}}.Strs(0)
	}, name)
	return
}

// Ranks es el puesto de cada texto en orden alfabético natural («a2» antes que «a10», sin distinguir mayúsculas). Los
// iguales comparten puesto.
func Ranks(texts []string) (out []int) {
	if len(texts) > 0 {
		with(func(c ...*C.char) { json.Unmarshal([]byte(take(C.nk_ranks(c[0]))), &out) }, jsonv.Text(texts))
	}
	return
}

// Describe escribe un tamaño y dos fechas en el idioma del usuario.
func Describe(size, modified, accessed int64) (s, m, a string) {
	v := parse(C.nk_describe(C.int64_t(size), C.int64_t(modified), C.int64_t(accessed)))
	return v.Get("size").StrOr(""), v.Get("modified").StrOr(""), v.Get("accessed").StrOr("")
}

// Font es una letra de Qt. Text es como la guarda QSettings.
type Font struct {
	Text, Family  string
	Size          int // en puntos; −1 si se definió en píxeles
	Average, Line int // ancho medio de un carácter y alto de línea
}

// GetFont lee una letra («» = la del sistema) y, si se dan, cambia su familia y tamaño.
func GetFont(text, family string, size int) (f Font) {
	with(func(c ...*C.char) { json.Unmarshal([]byte(take(C.nk_font(c[0], c[1], C.int(size)))), &f) }, text, family)
	return
}

// FontFamilies son las letras instaladas.
func FontFamilies() (out []string) { json.Unmarshal([]byte(take(C.nk_fonts())), &out); return }

// Ini es un archivo de ajustes de QSettings. Los tamaños, puntos y listas llegan como listas; lo demás, como texto.
type Ini struct {
	Groups []string
	Values map[string]any
}

func ReadIni(file string) (i Ini) {
	with(func(c ...*C.char) { json.Unmarshal([]byte(take(C.nk_ini(c[0]))), &i) }, file)
	return
}

func (i Ini) Get(key string) jsonv.V { return jsonv.V{Any: i.Values[key]} }

func (i Ini) Str(key, def string) string { return i.Get(key).StrOr(def) }

func (i Ini) Bool(key string, def bool) bool {
	if s, ok := i.Get(key).Str(); ok {
		return s != "" && s != "false" && s != "0"
	}
	return def
}

// IniValue es un valor que guardar. Type: "" (tal cual), "int", "size", "point" o "texts".
type IniValue struct {
	Key, Type string
	Value     any
}

// WriteIni guarda valores en un archivo de QSettings, con su mismo formato. clear: quitar antes todo lo que haya.
func WriteIni(file string, clear bool, values ...IniValue) {
	l := []any{}
	for _, v := range values {
		l = append(l, []any{v.Key, v.Type, v.Value})
	}
	n := C.int(0)
	if clear {
		n = 1
	}
	with(func(c ...*C.char) { C.nk_ini_write(c[0], n, c[1]) }, file, jsonv.Text(l))
}

func CopyText(s string) { with(func(c ...*C.char) { C.nk_copy_text(c[0]) }, s) }
func ClearClipboard()   { C.nk_clear_clipboard() }

// CopyFiles copia o corta archivos, como los gestores de archivos de KDE y GNOME.
func CopyFiles(paths []string, cut bool) {
	n := C.int(0)
	if cut {
		n = 1
	}
	with(func(c ...*C.char) { C.nk_copy_files(c[0], n) }, jsonv.Text(paths))
}

// CopiedFiles son los archivos que hay en el portapapeles.
func CopiedFiles() (paths []string, cut bool) {
	v := parse(C.nk_copied_files())
	return Args{jsonv.V{Any: []any{v.Get("files").Any}}}.Strs(0), v.Get("cut").BoolOr(false)
}

// ── Iconos e imágenes ───────────────────────────────────────────────────────

// HasIcon dice si el tema de iconos tiene ese icono.
func HasIcon(name string) (ok bool) {
	with(func(c ...*C.char) { ok = C.nk_has_icon(c[0]) != 0 }, name)
	return
}

func SetIconTheme(name string) { with(func(c ...*C.char) { C.nk_icon_theme(c[0]) }, name) }

// IconPaths son las carpetas donde hay temas de iconos.
func IconPaths() (out []string) { json.Unmarshal([]byte(take(C.nk_icon_paths())), &out); return }

// Bitmap es una imagen en ARGB de 32 bits premultiplicado (el formato de cairo).
type Bitmap struct {
	Pix           []byte
	Width, Height int
}

var draw func(id string) *Bitmap

// Images da a QML «image://icono/<nombre>» (iconos del tema) e «image://dibujo/<id>» (lo que dibuje f, que puede ser nil).
// QML puede llamar a f desde otro hilo.
func Images(f func(id string) *Bitmap) { draw = f; C.nk_images() }

//export nkImage
func nkImage(id *C.char, width, height *C.int) *C.uchar {
	if draw == nil {
		return nil
	}
	b := draw(C.GoString(id))
	if b == nil || len(b.Pix) == 0 {
		return nil
	}
	*width, *height = C.int(b.Width), C.int(b.Height)
	return (*C.uchar)(C.CBytes(b.Pix))
}

// ── Aspecto ─────────────────────────────────────────────────────────────────

// Style elige el estilo de los controles. Antes de abrir ninguna ventana.
func Style(name string) { with(func(c ...*C.char) { C.nk_style(c[0]) }, name) }

// Color es un color de la paleta: grupo y papel según los números de QPalette.
type Color struct {
	Group, Role int
	Value       string
}

// Palette cambia los colores de los controles.
func Palette(colors []Color) {
	var l []any
	for _, c := range colors {
		l = append(l, []any{c.Group, c.Role, c.Value})
	}
	with(func(c ...*C.char) { C.nk_palette(c[0]) }, jsonv.Text(l))
}

// HasModule dice si está instalado un módulo de QML («org/kde/layershell»).
func HasModule(path string) (ok bool) {
	with(func(c ...*C.char) { ok = C.nk_has_module(c[0]) != 0 }, path)
	return
}

// ── Objetos ─────────────────────────────────────────────────────────────────

// Dir es la carpeta con los archivos QML.
var Dir string

// NetworkCache guarda en dir las imágenes que QML pide por https, hasta ese tamaño.
func NetworkCache(dir string, bytes int64) {
	with(func(c ...*C.char) { C.nk_network_cache(c[0], C.int64_t(bytes)) }, dir)
}

// Context da un valor a todas las ventanas con ese nombre.
func Context(name string, value any) {
	with(func(c ...*C.char) { C.nk_context(c[0], c[1]) }, name, jsonv.Text([]any{value}))
}

// Args son los argumentos de una llamada desde QML.
type Args struct{ jsonv.V }

func (a Args) Str(i int) string  { return a.At(i).StrOr("") }
func (a Args) Bool(i int) bool   { return a.At(i).BoolOr(false) }
func (a Args) Num(i int) float64 { return a.At(i).NumOr(0) }
func (a Args) Int(i int) int     { return a.At(i).Int() }

// Strs es una lista de textos.
func (a Args) Strs(i int) []string {
	var out []string
	for _, v := range a.At(i).List() {
		if s, ok := v.Str(); ok {
			out = append(out, s)
		}
	}
	return out
}

// Object es un objeto de QML manejado desde Go.
type Object struct {
	ptr      unsafe.Pointer
	handle   int
	handlers map[string]func(Args) any
}

var objects []*Object

// NewObject crea el objeto de un archivo QML (nil si tiene errores, que salen por la salida de errores).
func NewObject(file string) *Object {
	o := &Object{handle: len(objects), handlers: map[string]func(Args) any{}}
	objects = append(objects, o)
	with(func(c ...*C.char) { o.ptr = C.nk_object(c[0]) }, filepath.Join(Dir, file))
	if o.ptr == nil {
		return nil
	}
	return o
}

// Ready: a partir de aquí sus funciones llaman a Go. Antes hay que haberlas registrado con Handle.
func (o *Object) Ready() { o.Set(map[string]any{"handle": o.handle}) }

// Expose lo da a todas las ventanas con ese nombre, ya listo.
func (o *Object) Expose(name string) {
	o.Ready()
	with(func(c ...*C.char) { C.nk_expose(o.ptr, c[0]) }, name)
}

// Handle atiende la función name del objeto. Lo que devuelva f es lo que recibe QML.
func (o *Object) Handle(name string, f func(Args) any) { o.handlers[name] = f }

// Do es Handle para funciones que no devuelven nada.
func (o *Object) Do(name string, f func(Args)) { o.Handle(name, func(a Args) any { f(a); return nil }) }

func (o *Object) send(v any) { with(func(c ...*C.char) { C.nk_send(o.ptr, c[0]) }, jsonv.Text(v)) }

// Set cambia propiedades del objeto.
func (o *Object) Set(props map[string]any) { o.send(map[string]any{"set": props}) }

// Emit emite una señal del objeto.
func (o *Object) Emit(signal string, args ...any) {
	o.send(map[string]any{"emit": signal, "args": append([]any{}, args...)})
}

// SetFont pone una letra en una propiedad del objeto.
func (o *Object) SetFont(property string, f Font) {
	with(func(c ...*C.char) { C.nk_set_font(o.ptr, c[0], c[1]) }, property, f.Text)
}

// nkCall atiende una llamada de QML: [objeto, "función", [argumentos]] → resultado en JSON.
//
//export nkCall
func nkCall(text *C.char) *C.char {
	v, _ := jsonv.Parse([]byte(C.GoString(text)))
	name := v.At(1).StrOr("")
	if i := v.At(0).Int(); i < len(objects) {
		if f := objects[i].handlers[name]; f != nil {
			return C.CString(jsonv.Text(f(Args{v.At(2)})))
		}
	}
	fmt.Fprintf(os.Stderr, "QML llama a «%s», que no existe\n", name)
	return C.CString("null")
}

// ── Listas ──────────────────────────────────────────────────────────────────

// Model es una lista para las vistas de QML.
type Model struct{ ptr unsafe.Pointer }

// Model crea una lista con esas columnas y la pone en una propiedad del objeto.
func (o *Object) Model(property string, roles ...string) *Model {
	m := &Model{}
	with(func(c ...*C.char) {
		m.ptr = C.nk_model(c[1])
		C.nk_attach_model(o.ptr, c[0], m.ptr)
	}, property, jsonv.Text(roles))
	return m
}

// Reset cambia las filas. Las que siguen igual no se redibujan.
func (m *Model) Reset(rows []map[string]any) {
	with(func(c ...*C.char) { C.nk_model_reset(m.ptr, c[0]) }, jsonv.Text(append([]map[string]any{}, rows...)))
}

// Append añade filas al final: la vista se queda donde estaba.
func (m *Model) Append(rows []map[string]any) {
	with(func(c ...*C.char) { C.nk_model_append(m.ptr, c[0]) }, jsonv.Text(append([]map[string]any{}, rows...)))
}

// ── Ventanas ────────────────────────────────────────────────────────────────

// Window es una ventana abierta.
type Window struct{ ptr unsafe.Pointer }

// Open abre la ventana de ese archivo (nil si tiene errores, que salen por la salida de errores).
func Open(file string) *Window {
	w := &Window{}
	with(func(c ...*C.char) { w.ptr = C.nk_window(c[0]) }, filepath.Join(Dir, file))
	if w.ptr == nil {
		return nil
	}
	return w
}

// OpenDesktop abre una ventana de iconos del escritorio con ese modelo («dm»), en esa pantalla (en X11, sin los paneles). Con
// screen "" (X11) ocupa todas.
func OpenDesktop(file string, dm *Object, screen string) *Window {
	w := &Window{}
	with(func(c ...*C.char) { w.ptr = C.nk_desktop_window(c[0], dm.ptr, c[1]) }, filepath.Join(Dir, file), screen)
	if w.ptr == nil {
		return nil
	}
	return w
}

// ID es el número de la ventana en X11.
func (w *Window) ID() uint32 { return uint32(C.nk_window_id(w.ptr)) }

// Cover la ajusta otra vez a su pantalla sin los paneles, o a todas las pantallas (X11).
func (w *Window) Cover(all bool) {
	n := C.int(0)
	if all {
		n = 1
	}
	C.nk_window_cover(w.ptr, n)
}

func (w *Window) Close() { C.nk_window_close(w.ptr) }

// Call llama a una función (sin argumentos) de la ventana.
func (w *Window) Call(method string) {
	with(func(c ...*C.char) { C.nk_window_call(w.ptr, c[0]) }, method)
}

// BlurBehind pide al compositor que desenfoque lo que hay detrás de la ventana.
func (w *Window) BlurBehind() { C.nk_blur_behind(w.ptr) }
