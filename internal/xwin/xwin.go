// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package xwin habla directamente con el servidor X11: propiedades, orden de las ventanas y fondo de la pantalla.
package xwin

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

func init() { xgb.Logger.SetOutput(io.Discard) } // sus avisos de conexión no son para el usuario

func Atom(c *xgb.Conn, name string) xproto.Atom {
	if r, err := xproto.InternAtom(c, false, uint16(len(name)), name).Reply(); err == nil {
		return r.Atom
	}
	return 0
}

func Property(c *xgb.Conn, w xproto.Window, a xproto.Atom) []byte {
	if r, err := xproto.GetProperty(c, false, w, a, xproto.GetPropertyTypeAny, 0, 1<<20).Reply(); err == nil {
		return r.Value
	}
	return nil
}

// Numbers es una propiedad con una lista de números (ventanas, átomos…).
func Numbers(c *xgb.Conn, w xproto.Window, a xproto.Atom) (out []uint32) {
	for b := Property(c, w, a); len(b) >= 4; b = b[4:] {
		out = append(out, xgb.Get32(b))
	}
	return
}

// Desktops mira qué ventanas dibujan el escritorio.
type Desktops struct {
	c                              *xgb.Conn
	root                           xproto.Window
	stacking, kind, desktop, class xproto.Atom
}

func NewDesktops(c *xgb.Conn) *Desktops {
	return &Desktops{c, xproto.Setup(c).DefaultScreen(c).Root, Atom(c, "_NET_CLIENT_LIST_STACKING"), Atom(c, "_NET_WM_WINDOW_TYPE"),
		Atom(c, "_NET_WM_WINDOW_TYPE_DESKTOP"), Atom(c, "WM_CLASS")}
}

// Above dice si hay alguna ventana de tipo «escritorio» encima de la más baja de estas. other dice cuáles cuentan, según su
// WM_CLASS (nil = todas).
func (d *Desktops) Above(own []uint32, other func(class []byte) bool) bool {
	windows := Numbers(d.c, d.root, d.stacking) // de abajo a arriba
	i := slices.IndexFunc(windows, func(w uint32) bool { return slices.Contains(own, w) })
	return i >= 0 && slices.ContainsFunc(windows[i+1:], func(w uint32) bool { return !slices.Contains(own, w) && d.drawn(w, other) })
}

// Any dice si algún programa dibuja el escritorio. other, como en Above.
func (d *Desktops) Any(other func(class []byte) bool) bool {
	return slices.ContainsFunc(Numbers(d.c, d.root, d.stacking), func(w uint32) bool { return d.drawn(w, other) })
}

func (d *Desktops) drawn(w uint32, other func([]byte) bool) bool {
	return slices.Contains(Numbers(d.c, xproto.Window(w), d.kind), uint32(d.desktop)) &&
		(other == nil || other(Property(d.c, xproto.Window(w), d.class)))
}

// Foreign son los escritorios de otros programas: ni el vídeo (xwinwrap no pone WM_CLASS) ni los iconos de WLSelector.
func Foreign(class []byte) bool {
	return len(class) > 0 && !bytes.Contains(class, []byte("wlselector"))
}

// KeepAbove mantiene esas ventanas encima de las demás de tipo «escritorio» (el vídeo de fondo). Se llama al cambiar las
// ventanas: la lista nueva sustituye a la anterior.
func KeepAbove(own ...uint32) {
	select {
	case <-keep: // la lista que aún no se había leído
	default:
	}
	keep <- own
	if started {
		return
	}
	started = true
	c, err := xgb.NewConn()
	if err != nil {
		return
	}
	d := NewDesktops(c)
	xproto.ChangeWindowAttributes(c, d.root, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})
	changed := make(chan struct{}, 1)
	go func() {
		for {
			e, err := c.WaitForEvent()
			if e == nil && err == nil { // se cerró la sesión
				close(changed)
				return
			}
			if p, ok := e.(xproto.PropertyNotifyEvent); ok && p.Atom == d.stacking {
				select {
				case changed <- struct{}{}:
				default:
				}
			}
		}
	}()
	go func() {
		var own []uint32
		for {
			if d.Above(own, nil) {
				for _, w := range own {
					xproto.ConfigureWindow(c, xproto.Window(w), xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
				}
			}
			select {
			case own = <-keep:
			case _, ok := <-changed:
				if !ok {
					return
				}
				time.Sleep(60 * time.Millisecond) // los cambios vienen en grupos
			case <-time.After(3 * time.Second): // por si se pierde algún aviso
			}
		}
	}()
}

var (
	keep    = make(chan []uint32, 1)
	started bool
)

// Composited dice si hay un compositor: sin él, una ventana transparente se ve negra.
func Composited() bool {
	c, err := xgb.NewConn()
	if err != nil {
		return false
	}
	defer c.Close()
	r, err := xproto.GetSelectionOwner(c, Atom(c, "_NET_WM_CM_S0")).Reply()
	return err == nil && r.Owner != 0
}

// DesktopDrawn dice si algún programa dibuja el escritorio (que no sea WLSelector).
func DesktopDrawn() bool {
	c, err := xgb.NewConn()
	if err != nil {
		return false
	}
	defer c.Close()
	return NewDesktops(c).Any(Foreign)
}

// Covered dice si el escritorio de otro programa tapa alguna de estas ventanas.
func Covered(own []uint32) bool {
	c, err := xgb.NewConn()
	if err != nil {
		return false
	}
	defer c.Close()
	return NewDesktops(c).Above(own, Foreign)
}

// ── Fondo de la pantalla ────────────────────────────────────────────────────

// Los programas transparentes (terminales, paneles, picom) leen de aquí el fondo.
const rootProperty = "_XROOTPMAP_ID"

// Background es el fondo puesto ahora (0 si no hay).
func Background() uint32 {
	c, err := xgb.NewConn()
	if err != nil {
		return 0
	}
	defer c.Close()
	if v := Numbers(c, xproto.Setup(c).DefaultScreen(c).Root, Atom(c, rootProperty)); len(v) > 0 {
		return v[0]
	}
	return 0
}

// Size es el tamaño de todas las pantallas juntas.
func Size() (w, h int) {
	c, err := xgb.NewConn()
	if err != nil {
		return 0, 0
	}
	defer c.Close()
	r, err := xproto.GetGeometry(c, xproto.Drawable(xproto.Setup(c).DefaultScreen(c).Root)).Reply()
	if err != nil {
		return 0, 0
	}
	return int(r.Width), int(r.Height)
}

// SetBackground pone una imagen (BGRX, w×h) como fondo de la ventana raíz, como feh o hsetroot. Devuelve su número.
func SetBackground(pixels []byte, w, h int) (uint32, error) {
	c, err := xgb.NewConn()
	if err != nil {
		return 0, err
	}
	defer c.Close()
	setup := xproto.Setup(c)
	screen := setup.DefaultScreen(c)
	if len(pixels) < w*h*4 || setup.ImageByteOrder != xproto.ImageOrderLSBFirst ||
		!slices.ContainsFunc(setup.PixmapFormats, func(f xproto.Format) bool { return f.Depth == screen.RootDepth && f.BitsPerPixel == 32 }) {
		return 0, errors.New("la pantalla no es de 24 bits de color")
	}
	pix, err := xproto.NewPixmapId(c)
	if err != nil {
		return 0, err
	}
	if err := xproto.CreatePixmapChecked(c, screen.RootDepth, pix, xproto.Drawable(screen.Root), uint16(w), uint16(h)).Check(); err != nil {
		return 0, err
	}
	gc, err := xproto.NewGcontextId(c)
	if err != nil {
		return 0, err
	}
	xproto.CreateGC(c, gc, xproto.Drawable(pix), 0, nil)
	// En franjas: una petición no puede pasar de 256 KB.
	rows := max(1, (int(setup.MaximumRequestLength)*4-64)/(w*4))
	for y := 0; y < h; y += rows {
		n := min(rows, h-y)
		if err := xproto.PutImageChecked(c, xproto.ImageFormatZPixmap, xproto.Drawable(pix), gc, uint16(w), uint16(n), 0, int16(y), 0,
			screen.RootDepth, pixels[y*w*4:(y+n)*w*4]).Check(); err != nil {
			return 0, err
		}
	}
	// El fondo anterior, si lo dejó otro programa para siempre (esta es la forma acordada de soltarlo).
	esetroot, root := Atom(c, "ESETROOT_PMAP_ID"), Atom(c, rootProperty)
	old, same := Numbers(c, screen.Root, root), Numbers(c, screen.Root, esetroot)
	id := make([]byte, 4)
	xgb.Put32(id, uint32(pix))
	for _, a := range []xproto.Atom{root, esetroot} {
		xproto.ChangeProperty(c, xproto.PropModeReplace, screen.Root, a, xproto.AtomPixmap, 32, 1, id)
	}
	xproto.ChangeWindowAttributes(c, screen.Root, xproto.CwBackPixmap, []uint32{uint32(pix)})
	xproto.ClearArea(c, false, screen.Root, 0, 0, 0, 0)
	if len(old) > 0 && len(same) > 0 && old[0] != 0 && old[0] == same[0] {
		xproto.KillClient(c, old[0])
	}
	// La imagen sigue en el servidor al cerrar la conexión.
	if err := xproto.SetCloseDownModeChecked(c, xproto.CloseDownRetainPermanent).Check(); err != nil {
		return 0, err
	}
	return uint32(pix), nil
}

// ── Ratón ───────────────────────────────────────────────────────────────────

// Pointer lee la posición del ratón en la pantalla (para las escenas en vivo, que se consultan cada fotograma: mantiene
// la conexión abierta). Nil si no hay X11.
type Pointer struct {
	c            *xgb.Conn
	root         xproto.Window
	typ, typDesk xproto.Atom
	desk         map[xproto.Window]bool // ventanas ya miradas: ¿son el escritorio?
}

func NewPointer() *Pointer {
	c, err := xgb.NewConn()
	if err != nil {
		return nil
	}
	p := &Pointer{c: c, root: xproto.Setup(c).DefaultScreen(c).Root, desk: map[xproto.Window]bool{}}
	p.typ, p.typDesk = atom(c, "_NET_WM_WINDOW_TYPE"), atom(c, "_NET_WM_WINDOW_TYPE_DESKTOP")
	return p
}

func atom(c *xgb.Conn, name string) xproto.Atom {
	r, err := xproto.InternAtom(c, false, uint16(len(name)), name).Reply()
	if err != nil {
		return 0
	}
	return r.Atom
}

// PointerState es el ratón: dónde está, si el botón izquierdo está pulsado y si está sobre el escritorio (la raíz o
// una ventana de tipo escritorio, como la de los iconos de Caja, PCManFM o xfdesktop) y no sobre una ventana.
type PointerState struct {
	X, Y          int
	Down, Desktop bool
}

// State lee el ratón.
func (p *Pointer) State() (PointerState, bool) {
	if p == nil {
		return PointerState{}, false
	}
	r, err := xproto.QueryPointer(p.c, p.root).Reply()
	if err != nil || !r.SameScreen {
		return PointerState{}, false
	}
	return PointerState{X: int(r.RootX), Y: int(r.RootY), Down: r.Mask&xproto.KeyButMaskButton1 != 0,
		Desktop: r.Child == 0 || p.isDesktop(r.Child)}, true
}

// isDesktop dice si la ventana de primer nivel w es el escritorio: ella o, si es el marco del gestor de ventanas,
// lo que lleva dentro (hasta dos niveles).
func (p *Pointer) isDesktop(w xproto.Window) bool {
	if v, ok := p.desk[w]; ok {
		return v
	}
	var look func(w xproto.Window, depth int) bool
	look = func(w xproto.Window, depth int) bool {
		if r, err := xproto.GetProperty(p.c, false, w, p.typ, xproto.AtomAtom, 0, 16).Reply(); err == nil {
			for i := 0; i+4 <= len(r.Value); i += 4 {
				if xproto.Atom(xgb.Get32(r.Value[i:])) == p.typDesk {
					return true
				}
			}
			if r.ValueLen > 0 {
				return false // tiene tipo y no es escritorio
			}
		}
		if depth >= 2 {
			return false
		}
		t, err := xproto.QueryTree(p.c, w).Reply()
		if err != nil {
			return false
		}
		for _, c := range t.Children {
			if look(c, depth+1) {
				return true
			}
		}
		return false
	}
	if len(p.desk) > 256 {
		clear(p.desk)
	}
	v := look(w, 0)
	p.desk[w] = v
	return v
}

func (p *Pointer) Close() {
	if p != nil {
		p.c.Close()
	}
}
