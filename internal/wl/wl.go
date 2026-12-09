// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package wl es un cliente Wayland mínimo (el protocolo por el socket, sin libwayland) para saber dónde está el ratón
// sobre el escritorio: Wayland no deja leer la posición del cursor desde fuera, así que se pone en una pantalla una
// capa de fondo (wlr-layer-shell) transparente que recibe el movimiento del ratón cuando pasa por el escritorio (no
// encima de las ventanas). Es lo mismo que hace el complemento de Plasma con su ventana de escritorio.
package wl

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
)

// Capas de wlr-layer-shell.
const (
	LayerBackground = 0
	LayerBottom     = 1
)

// Pointer es la posición del ratón sobre una pantalla.
type Pointer struct {
	conn  *net.UnixConn
	next  uint32
	kinds map[uint32]string // objeto → interfaz
	mu    sync.Mutex        // escritura en el socket

	output  string // pantalla pedida
	layer   uint32
	globals []global
	outputs map[uint32]string // objeto wl_output → nombre

	compositor, shm, seat, shell, surface, layerSurface, pointer, pool, buffer uint32
	poolFile                                                                   *os.File
	width, height                                                              int32
	synced                                                                     map[uint32]bool

	x, y    atomic.Uint64 // float64 (0–1)
	over    atomic.Bool
	down    atomic.Bool   // botón izquierdo
	presses atomic.Uint32 // pulsaciones del izquierdo
	err     error
	done    chan struct{}
}

type global struct {
	name    uint32
	iface   string
	version uint32
}

// Watch pone la capa del ratón en la pantalla con ese nombre (la de wlr-randr / niri), en esa capa (la misma que el
// fondo). Sigue en marcha hasta Close.
func Watch(output string, layer uint32) (*Pointer, error) {
	disp := os.Getenv("WAYLAND_DISPLAY")
	if disp == "" {
		return nil, errors.New("no hay WAYLAND_DISPLAY")
	}
	if !filepath.IsAbs(disp) {
		disp = filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), disp)
	}
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: disp, Net: "unix"})
	if err != nil {
		return nil, err
	}
	p := &Pointer{conn: c, next: 2, kinds: map[uint32]string{1: "wl_display"}, output: output, layer: layer,
		outputs: map[uint32]string{}, synced: map[uint32]bool{}, done: make(chan struct{})}
	reg := p.newID("wl_registry")
	p.send(1, 1, u32(reg)) // wl_display.get_registry
	if err := p.roundtrip(); err != nil {
		c.Close()
		return nil, err
	}
	// Las interfaces que hacen falta.
	for _, g := range p.globals {
		switch g.iface {
		case "wl_compositor":
			p.compositor = p.bind(reg, g, 4)
		case "wl_shm":
			p.shm = p.bind(reg, g, 1)
		case "wl_seat":
			if p.seat == 0 {
				p.seat = p.bind(reg, g, 5)
			}
		case "zwlr_layer_shell_v1":
			p.shell = p.bind(reg, g, 1)
		case "wl_output":
			p.outputs[p.bind(reg, g, 4)] = ""
		}
	}
	if p.compositor == 0 || p.shm == 0 || p.seat == 0 || p.shell == 0 {
		c.Close()
		return nil, errors.New("el compositor no tiene capas de fondo (wlr-layer-shell) o ratón")
	}
	if err := p.roundtrip(); err != nil { // nombres de las pantallas y capacidades del asiento
		c.Close()
		return nil, err
	}
	var out uint32 // 0 = la que elija el compositor
	for id, name := range p.outputs {
		if name == output || len(p.outputs) == 1 {
			out = id
		}
	}
	if out == 0 && output != "" && len(p.outputs) > 1 {
		c.Close()
		return nil, fmt.Errorf("no encuentro la pantalla %s", output)
	}
	p.surface = p.newID("wl_surface")
	p.send(p.compositor, 0, u32(p.surface)) // create_surface
	p.layerSurface = p.newID("zwlr_layer_surface_v1")
	p.send(p.shell, 0, u32(p.layerSurface), u32(p.surface), u32(out), u32(layer), str("wlselector-raton")) // get_layer_surface
	p.send(p.layerSurface, 1, u32(15))                                                                     // set_anchor: los cuatro bordes
	p.send(p.layerSurface, 2, u32(math.MaxUint32))                                                         // set_exclusive_zone -1: también bajo los paneles
	p.send(p.layerSurface, 4, u32(0))                                                                      // set_keyboard_interactivity: ninguna
	p.send(p.surface, 6)                                                                                   // commit
	go p.loop()
	return p, nil
}

// At es la última posición del ratón (0–1, 0 arriba a la izquierda) y si está sobre el escritorio.
func (p *Pointer) At() (x, y float64, over bool) {
	if p == nil {
		return 0, 0, false
	}
	return math.Float64frombits(p.x.Load()), math.Float64frombits(p.y.Load()), p.over.Load()
}

// Button dice si el botón izquierdo está pulsado sobre el escritorio y cuántas veces se ha pulsado.
func (p *Pointer) Button() (down bool, presses uint32) {
	if p == nil {
		return false, 0
	}
	return p.down.Load(), p.presses.Load()
}

// btnLeft es BTN_LEFT de linux/input-event-codes.h.
const btnLeft = 0x110

// Close quita la capa.
func (p *Pointer) Close() {
	if p == nil {
		return
	}
	p.conn.Close()
	<-p.done
	if p.poolFile != nil {
		p.poolFile.Close()
	}
}

// Err es por qué se cortó (nil mientras sigue).
func (p *Pointer) Err() error {
	select {
	case <-p.done:
		return p.err
	default:
		return nil
	}
}

// ── Protocolo ───────────────────────────────────────────────────────────────

func u32(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

func str(s string) []byte {
	b := u32(uint32(len(s) + 1))
	b = append(append(b, s...), 0)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func (p *Pointer) newID(iface string) uint32 {
	id := p.next
	p.next++
	p.kinds[id] = iface
	return id
}

// send manda una petición (con un descriptor de archivo si fd >= 0, ver sendFD).
func (p *Pointer) send(obj uint32, op uint16, args ...[]byte) { p.sendFD(-1, obj, op, args...) }

func (p *Pointer) sendFD(fd int, obj uint32, op uint16, args ...[]byte) {
	size := 8
	for _, a := range args {
		size += len(a)
	}
	b := make([]byte, 0, size)
	b = binary.LittleEndian.AppendUint32(b, obj)
	b = binary.LittleEndian.AppendUint32(b, uint32(size)<<16|uint32(op))
	for _, a := range args {
		b = append(b, a...)
	}
	var oob []byte
	if fd >= 0 {
		oob = syscall.UnixRights(fd)
	}
	p.mu.Lock()
	p.conn.WriteMsgUnix(b, oob, nil)
	p.mu.Unlock()
}

// bind pide una interfaz global (como mucho esa versión).
func (p *Pointer) bind(reg uint32, g global, version uint32) uint32 {
	id := p.newID(g.iface)
	p.send(reg, 0, u32(g.name), str(g.iface), u32(min(version, g.version)), u32(id))
	return id
}

// roundtrip espera a que el compositor haya contestado todo lo pedido.
func (p *Pointer) roundtrip() error {
	cb := p.newID("wl_callback")
	p.send(1, 0, u32(cb)) // wl_display.sync
	var buf []byte
	for !p.synced[cb] {
		var err error
		if buf, err = p.read(buf); err != nil {
			return err
		}
		if p.err != nil {
			return p.err
		}
	}
	return nil
}

// loop atiende al compositor hasta que se cierre la conexión.
func (p *Pointer) loop() {
	defer close(p.done)
	var buf []byte
	for {
		var err error
		if buf, err = p.read(buf); err != nil {
			if p.err == nil {
				p.err = err
			}
			return
		}
	}
}

// read lee del socket y atiende los mensajes completos; devuelve lo que sobró.
func (p *Pointer) read(buf []byte) ([]byte, error) {
	chunk := make([]byte, 4096)
	oob := make([]byte, 256)
	n, oobn, _, _, err := p.conn.ReadMsgUnix(chunk, oob)
	if err != nil {
		return buf, err
	}
	if oobn > 0 { // descriptores que no se usan: se cierran
		if msgs, err := syscall.ParseSocketControlMessage(oob[:oobn]); err == nil {
			for _, m := range msgs {
				if fds, err := syscall.ParseUnixRights(&m); err == nil {
					for _, fd := range fds {
						syscall.Close(fd)
					}
				}
			}
		}
	}
	buf = append(buf, chunk[:n]...)
	for len(buf) >= 8 {
		obj := binary.LittleEndian.Uint32(buf)
		w := binary.LittleEndian.Uint32(buf[4:])
		size, op := int(w>>16), uint16(w)
		if size < 8 {
			return nil, errors.New("mensaje de Wayland roto")
		}
		if len(buf) < size {
			break
		}
		p.event(obj, op, buf[8:size])
		buf = buf[size:]
	}
	return append([]byte(nil), buf...), nil
}

func arg32(a []byte, i int) uint32 {
	if len(a) < i*4+4 {
		return 0
	}
	return binary.LittleEndian.Uint32(a[i*4:])
}

// argStr lee un texto que empieza en el byte off.
func argStr(a []byte, off int) string {
	if len(a) < off+4 {
		return ""
	}
	n := int(binary.LittleEndian.Uint32(a[off:]))
	if n == 0 || len(a) < off+4+n {
		return ""
	}
	return string(a[off+4 : off+4+n-1])
}

func fixed(v uint32) float64 { return float64(int32(v)) / 256 }

// event atiende un mensaje del compositor.
func (p *Pointer) event(obj uint32, op uint16, a []byte) {
	switch p.kinds[obj] {
	case "wl_display":
		if op == 0 { // error
			p.err = fmt.Errorf("Wayland: %s", argStr(a, 8))
		}
	case "wl_registry":
		if op == 0 { // global
			name := arg32(a, 0)
			iface := argStr(a, 4)
			n := int(arg32(a, 1))
			off := 8 + (n+3)/4*4
			p.globals = append(p.globals, global{name, iface, arg32(a[off:], 0)})
		}
	case "wl_callback":
		p.synced[obj] = true
	case "wl_output":
		if op == 4 { // name
			p.outputs[obj] = argStr(a, 0)
		}
	case "wl_seat":
		if op == 0 && arg32(a, 0)&1 != 0 && p.pointer == 0 { // capabilities: hay ratón
			p.pointer = p.newID("wl_pointer")
			p.send(p.seat, 0, u32(p.pointer)) // get_pointer
		}
	case "wl_pointer":
		switch op {
		case 0: // enter: serie, superficie, x, y
			if arg32(a, 1) == p.surface {
				p.move(fixed(arg32(a, 2)), fixed(arg32(a, 3)))
				p.over.Store(true)
			}
		case 1: // leave
			p.over.Store(false)
			p.down.Store(false)
		case 2: // motion: tiempo, x, y
			if p.over.Load() {
				p.move(fixed(arg32(a, 1)), fixed(arg32(a, 2)))
			}
		case 3: // button: serie, tiempo, botón, estado (1 = pulsado)
			if arg32(a, 2) == btnLeft {
				pressed := arg32(a, 3) == 1
				if pressed && !p.down.Load() {
					p.presses.Add(1)
				}
				p.down.Store(pressed)
			}
		}
	case "zwlr_layer_surface_v1":
		switch op {
		case 0: // configure: serie, ancho, alto
			p.send(p.layerSurface, 6, u32(arg32(a, 0))) // ack_configure
			p.attach(int32(arg32(a, 1)), int32(arg32(a, 2)))
		case 1: // closed
			p.err = errors.New("el compositor quitó la capa")
			p.conn.Close()
		}
	}
}

func (p *Pointer) move(x, y float64) {
	if p.width > 0 && p.height > 0 {
		p.x.Store(math.Float64bits(x / float64(p.width)))
		p.y.Store(math.Float64bits(y / float64(p.height)))
	}
}

// attach le da a la capa una imagen transparente de su tamaño (sin imagen no se muestra ni recibe el ratón). El
// archivo está vacío: no ocupa memoria hasta que alguien escribe en él, y nadie lo hace.
func (p *Pointer) attach(w, h int32) {
	if w <= 0 || h <= 0 {
		return
	}
	if w != p.width || h != p.height || p.buffer == 0 {
		if p.buffer != 0 {
			p.send(p.buffer, 0) // wl_buffer.destroy
			p.send(p.pool, 1)   // wl_shm_pool.destroy
			p.poolFile.Close()
		}
		f, err := os.CreateTemp(os.Getenv("XDG_RUNTIME_DIR"), "wlselector-raton-*")
		if err != nil {
			p.err = err
			return
		}
		os.Remove(f.Name())
		size := int64(w) * int64(h) * 4
		if err := f.Truncate(size); err != nil {
			f.Close()
			p.err = err
			return
		}
		p.poolFile = f
		p.pool = p.newID("wl_shm_pool")
		p.sendFD(int(f.Fd()), p.shm, 0, u32(p.pool), u32(uint32(size))) // create_pool
		p.buffer = p.newID("wl_buffer")
		p.send(p.pool, 0, u32(p.buffer), u32(0), u32(uint32(w)), u32(uint32(h)), u32(uint32(w*4)), u32(0)) // ARGB8888
		p.width, p.height = w, h
	}
	p.send(p.surface, 1, u32(p.buffer), u32(0), u32(0))                  // attach
	p.send(p.surface, 9, u32(0), u32(0), u32(uint32(w)), u32(uint32(h))) // damage_buffer
	p.send(p.surface, 6)                                                 // commit
}
