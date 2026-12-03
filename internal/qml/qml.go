// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

// Package qml abre las ventanas QML de NekoWall y las conecta con Go.
//
// En QML, «Bridge» es app/qml/Puente.qml: sus propiedades se cambian desde Go con Set, sus señales se emiten con Emit, y
// sus funciones llaman a las de Go registradas con Handle. Todo lo de la interfaz ocurre en el hilo principal; el resto
// de goroutines entra en él con Post.
package qml

/*
#cgo CXXFLAGS: -std=c++17 -O2 -fPIC
#cgo pkg-config: Qt6Quick Qt6QuickControls2 Qt6Widgets
#include <stdlib.h>
#include "puente.h"
*/
import "C"

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"runtime/cgo"
	"sync"
	"unsafe"

	"github.com/LostXXI/nekowall/internal/jsonv"
)

// Qt exige que su interfaz viva siempre en el hilo principal del proceso.
func init() { runtime.LockOSThread() }

// Args son los argumentos de una llamada desde QML.
type Args struct{ jsonv.V }

func (a Args) Str(i int) string  { return a.At(i).StrOr("") }
func (a Args) Bool(i int) bool   { return a.At(i).BoolOr(false) }
func (a Args) Num(i int) float64 { return a.At(i).NumOr(0) }

var (
	handlers = map[string]func(Args) any{}
	events   = map[string]func(){}
)

// Handle atiende la función name de Bridge. Lo que devuelva f es lo que recibe QML.
func Handle(name string, f func(Args) any) { handlers[name] = f }

// On avisa de algo que pasó en Qt: «bridge» (Bridge existe, la ventana aún no), «frame» (primer fotograma visible) o
// «screens» (se conectó o desconectó una pantalla).
func On(event string, f func()) { events[event] = f }

func str(s string) (*C.char, func()) {
	c := C.CString(s)
	return c, func() { C.free(unsafe.Pointer(c)) }
}

func take(c *C.char) string {
	defer C.free(unsafe.Pointer(c))
	return C.GoString(c)
}

// Init arranca Qt. Antes de esto no se puede usar nada más del paquete.
func Init() {
	argv := C.malloc(C.size_t(len(os.Args)+1) * C.size_t(unsafe.Sizeof(uintptr(0)))) // Qt la usa hasta el final
	list := unsafe.Slice((**C.char)(argv), len(os.Args)+1)
	for i, a := range os.Args {
		list[i] = C.CString(a)
	}
	list[len(os.Args)] = nil
	C.nk_init(C.int(len(os.Args)), (**C.char)(argv))
}

// Screen es una pantalla según Qt, en píxeles reales.
type Screen struct {
	Name          string
	Primary       bool
	Width, Height int
}

// Info es lo que solo sabe Qt del entorno.
type Info struct {
	Platform string // wayland, xcb, offscreen…
	Blur     bool   // el compositor puede desenfocar detrás de la ventana (KWin)
	Screens  []Screen
}

func GetInfo() Info {
	var i Info
	json.Unmarshal([]byte(take(C.nk_info())), &i)
	return i
}

// CursorScreen es el índice de la pantalla donde está el ratón (-1 si no se sabe).
func CursorScreen() int { return int(C.nk_cursor_screen()) }

// Setting lee un ajuste de la interfaz guardado por Qt; QSettings guarda los números y booleanos como texto.
func Setting(key, def string) string {
	k, free := str(key)
	defer free()
	v, _ := jsonv.Parse([]byte(take(C.nk_setting(k))))
	if a := v.At(0).Any; a != nil {
		return fmt.Sprint(a)
	}
	return def
}

func SetSetting(key string, value any) {
	k, free := str(key)
	defer free()
	v, free2 := str(jsonv.Text([]any{value}))
	defer free2()
	C.nk_set_setting(k, v)
}

// HasModule dice si está instalado un módulo de QML («org/kde/layershell»).
func HasModule(path string) bool {
	p, free := str(path)
	defer free()
	return C.nk_has_module(p) != 0
}

// Load abre la ventana de ese archivo. Los errores de QML salen por la salida de errores.
func Load(dir, file string) bool {
	d, free := str(dir)
	defer free()
	f, free2 := str(file)
	defer free2()
	return C.nk_load(d, f) != 0
}

func send(v any) {
	s, free := str(jsonv.Text(v))
	defer free()
	C.nk_send(s)
}

// Set cambia propiedades de Bridge.
func Set(props map[string]any) { send(map[string]any{"set": props}) }

// Emit emite una señal de Bridge.
func Emit(signal string, args ...any) {
	send(map[string]any{"emit": signal, "args": append([]any{}, args...)})
}

// Invoke llama a una función de la ventana.
func Invoke(method string) {
	m, free := str(method)
	defer free()
	C.nk_invoke(m)
}

// BlurBehind pide al compositor que desenfoque lo que hay detrás de la ventana.
func BlurBehind() { C.nk_blur_behind() }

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

// nkCall atiende una llamada de QML: ["función", [argumentos]] → resultado en JSON.
//
//export nkCall
func nkCall(text *C.char) *C.char {
	v, _ := jsonv.Parse([]byte(C.GoString(text)))
	name := v.At(0).StrOr("")
	f := handlers[name]
	if f == nil {
		fmt.Fprintf(os.Stderr, "QML llama a «%s», que no existe\n", name)
		return C.CString("null")
	}
	return C.CString(jsonv.Text(f(Args{v.At(1)})))
}
