// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Modo en vivo: la escena se dibuja instante a instante (sin bucle) y cada fotograma se deja en memoria compartida
// para quien la muestra (el complemento de fondo de Plasma, la ventana de fondo de X11 o de Wayland). Sin copias por
// vídeo: el lector sube los píxeles tal cual a la gráfica.

// Live dibuja la escena en vivo.
type Live struct {
	s   *Scene
	ctx *glContext
	r   *renderer
	W   int
	H   int
}

// NewLive prepara el dibujado en vivo a ese tamaño. Hay que usarlo desde el mismo hilo (queda fijo).
func (s *Scene) NewLive(w, h, fps int) (*Live, error) {
	o := Options{Width: w, Height: h, FPS: fps}.normalized()
	ctx, err := newContext()
	if err != nil {
		return nil, err
	}
	r, err := newRenderer(s, o.Width, o.Height, float64(o.FPS))
	if err != nil {
		ctx.close()
		return nil, err
	}
	r.live = true
	return &Live{s: s, ctx: ctx, r: r, W: o.Width, H: o.Height}, nil
}

// Draw dibuja el segundo t y deja los píxeles (BGRA, fila 0 arriba) en pix. BGRA es como Qt guarda las imágenes
// (Format_RGB32) y como las suben las gráficas: así el fondo de Plasma no tiene que convertir cada fotograma.
func (l *Live) Draw(t float64, pix []byte) {
	l.r.render(t)
	l.r.frame.readAs(pix, glBGRA)
}

// Pointer es el ratón visto desde una pantalla.
type Pointer struct {
	X, Y float64 // 0–1, 0 arriba a la izquierda
	In   bool    // está sobre esta pantalla (la posición vale)
	Free bool    // y sobre el escritorio, no sobre una ventana: solo así cuentan los clics y los eventos de las capas
	Down bool    // botón izquierdo pulsado
	// Presses cuenta las pulsaciones del botón izquierdo (0 si quien lo lee no las cuenta): así un clic más rápido
	// que un fotograma no se pierde.
	Presses uint32
}

// SetPointer pone el ratón para los efectos, los scripts y el paralaje. Fuera de la pantalla, la posición se queda
// donde estaba.
func (l *Live) SetPointer(p Pointer) {
	if p.In && p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1 {
		l.r.cursor = [2]float64{p.X, p.Y}
		l.r.mouseLive = true
	} else {
		p.In, p.Free = false, false
	}
	l.r.ptr = p
}

// Close libera la gráfica.
func (l *Live) Close() {
	l.r.free()
	l.ctx.close()
}

// ── Memoria compartida ──────────────────────────────────────────────────────
//
// Un archivo (en $XDG_RUNTIME_DIR) con una cabecera de 4096 bytes y dos fotogramas BGRA de ancho×alto (se escribe en
// uno mientras el lector lee el otro). Cabecera, en little endian:
//
//	 0  «NKE1»
//	 4  ancho (u32)            8  alto (u32)
//	12  fotograma listo (u32: 0 o 1)
//	16  número de fotogramas publicados (u64)   — lo último que se escribe
//	24  pid del que dibuja (u32)
//	28  ratón x (f32, 0–1)    32  ratón y (f32, 0–1, 0 arriba)   — lo escribe el lector
//	36  estado del lector (u32): bit 0 = en pausa, bit 1 = el ratón está sobre el escritorio, bit 2 = botón
//	    izquierdo pulsado, bit 3 = el ratón está en esta pantalla pero encima de una ventana (la posición vale
//	    para el paralaje y los efectos que lo siguen, no para los clics)
//	56  pulsaciones del botón izquierdo (u32)
//	40  latido del lector (u64): si deja de cambiar, el lector ya no está
//	48  estado del que dibuja (u32): 0 arrancando, 1 dibujando, 2 error
//	52  fps (u32)
//	64  mensaje de error (texto, hasta 1024 bytes)

const (
	ShmHeader  = 4096
	shmMagic   = "NKE1"
	offReady   = 12
	offSeq     = 16
	offPid     = 24
	offMouseX  = 28
	offMouseY  = 32
	offFlags   = 36
	offBeat    = 40
	offStatus  = 48
	offFPS     = 52
	offPresses = 56
	offMessage = 64
)

// Shm es la memoria compartida de un fondo en vivo.
type Shm struct {
	mem  []byte
	path string
	W, H int
}

// CreateShm crea (o vacía) el archivo y lo deja listo para w×h.
func CreateShm(path string, w, h int) (*Shm, error) {
	size := ShmHeader + 2*w*h*4
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := f.Truncate(int64(size)); err != nil {
		return nil, err
	}
	mem, err := syscall.Mmap(int(f.Fd()), 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		return nil, err
	}
	s := &Shm{mem: mem, path: path, W: w, H: h}
	copy(mem, shmMagic)
	binary.LittleEndian.PutUint32(mem[4:], uint32(w))
	binary.LittleEndian.PutUint32(mem[8:], uint32(h))
	binary.LittleEndian.PutUint32(mem[offPid:], uint32(os.Getpid()))
	return s, nil
}

func (s *Shm) u32(off int) *uint32 { return (*uint32)(unsafe.Pointer(&s.mem[off])) }
func (s *Shm) u64(off int) *uint64 { return (*uint64)(unsafe.Pointer(&s.mem[off])) }

// Back es el fotograma en el que se puede escribir ahora.
func (s *Shm) Back() []byte {
	i := 1 - int(atomic.LoadUint32(s.u32(offReady)))
	n := s.W * s.H * 4
	return s.mem[ShmHeader+i*n : ShmHeader+(i+1)*n]
}

// Publish deja como listo el fotograma recién escrito.
func (s *Shm) Publish() {
	atomic.StoreUint32(s.u32(offReady), 1-atomic.LoadUint32(s.u32(offReady)))
	atomic.AddUint64(s.u64(offSeq), 1)
}

// Pointer es el ratón que escribe el fondo de Plasma: posición (0–1), si está sobre el escritorio (bit 2 de las
// marcas), el botón izquierdo (bit 4) y las pulsaciones (offPresses; los módulos antiguos no lo escriben: 0).
func (s *Shm) Pointer() Pointer {
	fx := math.Float32frombits(atomic.LoadUint32(s.u32(offMouseX)))
	fy := math.Float32frombits(atomic.LoadUint32(s.u32(offMouseY)))
	flags := atomic.LoadUint32(s.u32(offFlags))
	free := flags&2 != 0
	return Pointer{X: float64(fx), Y: float64(fy), In: free || flags&8 != 0, Free: free, Down: flags&4 != 0,
		Presses: atomic.LoadUint32(s.u32(offPresses))}
}

// Paused dice si el lector pidió pausa (ventana maximizada, pantalla apagada…).
func (s *Shm) Paused() bool { return atomic.LoadUint32(s.u32(offFlags))&1 != 0 }

// Beat es el latido del lector.
func (s *Shm) Beat() uint64 { return atomic.LoadUint64(s.u64(offBeat)) }

// SetStatus cuenta cómo va (y el error, si lo hay).
func (s *Shm) SetStatus(status int, fps int, msg string) {
	m := s.mem[offMessage : offMessage+1024]
	clear(m)
	copy(m[:1023], msg)
	binary.LittleEndian.PutUint32(s.mem[offFPS:], uint32(fps))
	atomic.StoreUint32(s.u32(offStatus), uint32(status))
}

// Close suelta la memoria y borra el archivo.
func (s *Shm) Close() {
	syscall.Munmap(s.mem)
	os.Remove(s.path)
}

// RunLive dibuja la escena en la memoria compartida hasta que stop se cierre o el lector desaparezca (su latido no
// cambia en 20 s). El tiempo de la escena no avanza mientras está en pausa.
func (s *Scene) RunLive(shm *Shm, fps int, stop <-chan struct{}) error {
	if fps <= 0 {
		fps = 30
	}
	l, err := s.NewLive(shm.W, shm.H, fps)
	if err != nil {
		shm.SetStatus(2, fps, err.Error())
		return err
	}
	defer l.Close()
	shm.SetStatus(1, fps, "")
	frame := time.Second / time.Duration(fps)
	sceneTime := 2.0 // como en el bucle: empieza con las partículas ya en marcha
	last := time.Now()
	beat, beatAt := shm.Beat(), time.Now()
	for {
		select {
		case <-stop:
			return nil
		default:
		}
		now := time.Now()
		if b := shm.Beat(); b != beat {
			beat, beatAt = b, now
		} else if now.Sub(beatAt) > 20*time.Second {
			return errors.New("quien mostraba el fondo ya no está")
		}
		if shm.Paused() {
			last = now
			time.Sleep(100 * time.Millisecond)
			continue
		}
		sceneTime += min(now.Sub(last).Seconds(), 0.25) // tras un atasco, no salta de golpe
		last = now
		l.SetPointer(shm.Pointer())
		l.Draw(sceneTime, shm.Back())
		shm.Publish()
		if d := frame - time.Since(now); d > 0 {
			time.Sleep(d)
		}
	}
}

// String para los mensajes.
func (s *Shm) String() string { return fmt.Sprintf("%s (%d×%d)", s.path, s.W, s.H) }
