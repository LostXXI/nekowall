// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package audio escucha lo que suena en la salida por defecto (la «fuente monitor») y lo convierte en las bandas de
// frecuencia que usan las escenas de Wallpaper Engine: 16, 32 y 64, de graves a agudos, escaladas a lo fuerte que
// sonó hace poco (lo fuerte ≈ 1, en silencio 0).
//
// Captura con `pw-record` (PipeWire) o `parec` (PulseAudio, también con pipewire-pulse): solo mientras alguien pide
// el espectro (si la escena se pausa, a los pocos segundos se cierra). No se graba ni se guarda nada: se analizan las
// últimas ~40 ms y se descartan.
package audio

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

const (
	rate   = 48000
	window = 2048 // muestras por análisis (~43 ms; ~23 Hz por franja de la FFT)
	lowHz  = 50.0
	highHz = 16000.0
	idle   = 3 * time.Second // sin pedir el espectro este tiempo, se deja de escuchar
)

// Resolutions son las bandas que piden las escenas (engine.AUDIO_RESOLUTION_16/32/64).
var Resolutions = [3]int{16, 32, 64}

// Levels es el espectro en un momento: Left[i] y Right[i] tienen Resolutions[i] bandas.
type Levels struct {
	Left, Right [3][]float32
}

// Band dice qué índice de Levels corresponde a n bandas (16 → 0, 32 → 1, 64 → 2; otro valor, el más cercano).
func Band(n int) int {
	switch {
	case n <= 16:
		return 0
	case n <= 32:
		return 1
	}
	return 2
}

// Analyzer escucha y analiza. Levels lo usa un solo hilo (el que dibuja); la captura va en otro.
type Analyzer struct {
	mu      sync.Mutex
	ring    [2][]float32 // últimas muestras de cada canal
	pos     int          // dónde va la siguiente
	fresh   time.Time    // cuándo llegaron las últimas
	cmd     *exec.Cmd
	used    time.Time // última vez que se pidió el espectro
	tool    int       // qué programa probar (índice en tools)
	retry   time.Time // si fallaron todos, no se reintenta hasta entonces
	closed  bool
	watcher bool

	// análisis (solo el hilo que llama a Levels)
	last   time.Time
	win    []float64
	re, im []float64
	power  [2][]float64
	edges  [3][]float64 // límites de las bandas, en franjas de la FFT
	smooth [3][2][]float64
	peak   [3]float64
	out    Levels
}

// New prepara el analizador; no escucha nada hasta la primera llamada a Levels.
func New() *Analyzer {
	a := &Analyzer{win: make([]float64, window), re: make([]float64, window), im: make([]float64, window)}
	for c := range 2 {
		a.ring[c] = make([]float32, window)
		a.power[c] = make([]float64, window/2+1)
	}
	for i := range a.win {
		a.win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(window)) // Hann
	}
	for r, n := range Resolutions {
		e := make([]float64, n+1)
		for b := range e {
			f := lowHz * math.Pow(highHz/lowHz, float64(b)/float64(n))
			e[b] = f * window / rate
		}
		a.edges[r] = e
		for c := range 2 {
			a.smooth[r][c] = make([]float64, n)
		}
		a.out.Left[r], a.out.Right[r] = make([]float32, n), make([]float32, n)
		a.peak[r] = minPeak
	}
	return a
}

// Close deja de escuchar.
func (a *Analyzer) Close() {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	a.stopLocked()
}

// Levels da el espectro de ahora (empieza a escuchar si hacía falta). El resultado se reutiliza en cada llamada.
func (a *Analyzer) Levels() *Levels {
	now := time.Now()
	dt := now.Sub(a.last).Seconds()
	if a.last.IsZero() || dt > 0.5 {
		dt = 1.0 / 30
	}
	a.last = now

	a.mu.Lock()
	a.used = now
	if a.cmd == nil && !a.closed && now.After(a.retry) {
		a.startLocked()
	}
	live := now.Sub(a.fresh) < 300*time.Millisecond
	if live {
		for c := range 2 {
			ring := a.ring[c]
			for i := range window {
				a.re[i] = float64(ring[(a.pos+i)%window]) * a.win[i]
				a.im[i] = 0
			}
			fft(a.re, a.im)
			for k := range a.power[c] {
				a.power[c][k] = a.re[k]*a.re[k] + a.im[k]*a.im[k]
			}
		}
	}
	a.mu.Unlock()

	// amplitud de cada banda: la energía de sus franjas (las anchas suman más; así la música, que tiene menos agudos,
	// sale pareja de graves a agudos, como en los visualizadores)
	norm := 2 / (0.5 * window) // de la FFT con ventana de Hann a la amplitud de una onda
	for r := range Resolutions {
		e := a.edges[r]
		loudest := 0.0
		var amp [2][64]float64
		for c := range 2 {
			if !live {
				break
			}
			for b := range len(e) - 1 {
				v := math.Sqrt(bandPower(a.power[c], e[b], e[b+1])) * norm
				amp[c][b] = v
				loudest = math.Max(loudest, v)
			}
		}
		// lo fuerte que sonó hace poco: sube en ~1/4 s y baja en unos segundos (los golpes pasan un poco de 1)
		if loudest > a.peak[r] {
			a.peak[r] += (loudest - a.peak[r]) * math.Min(1, dt*4)
		} else {
			a.peak[r] = math.Max(minPeak, a.peak[r]*math.Exp(-dt/4))
		}
		for c := range 2 {
			out := a.out.Left[r]
			if c == 1 {
				out = a.out.Right[r]
			}
			s := a.smooth[r][c]
			for b := range s {
				v := math.Min(amp[c][b]/a.peak[r], 1.5)
				if v > s[b] { // sube casi en el acto y baja más despacio (si no, parpadea)
					s[b] += (v - s[b]) * math.Min(1, dt*30)
				} else {
					s[b] += (v - s[b]) * math.Min(1, dt*8)
				}
				if s[b] < 1e-4 {
					s[b] = 0
				}
				out[b] = float32(s[b])
			}
		}
	}
	return &a.out
}

// minPeak: por debajo de esta amplitud no se amplifica (si no, el ruido de fondo de un vídeo en silencio llenaría las
// barras).
const minPeak = 0.004

// bandPower suma la energía entre las franjas k0 y k1 (fraccionarias; cada franja k ocupa [k-½, k+½]). Las bandas
// más estrechas que una franja toman el valor interpolado en su centro, por su anchura.
func bandPower(p []float64, k0, k1 float64) float64 {
	if k1-k0 < 1 {
		c := (k0 + k1) / 2
		i := int(c)
		if i+1 >= len(p) {
			return 0
		}
		f := c - float64(i)
		return (p[i]*(1-f) + p[i+1]*f) * (k1 - k0)
	}
	sum := 0.0
	for k := int(math.Floor(k0 + 0.5)); k <= int(math.Floor(k1+0.5)) && k < len(p); k++ {
		lo, hi := math.Max(float64(k)-0.5, k0), math.Min(float64(k)+0.5, k1)
		if hi > lo {
			sum += p[k] * (hi - lo)
		}
	}
	return sum
}

// fft transforma en el sitio (radix 2; len potencia de 2).
func fft(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		step := -2 * math.Pi / float64(size)
		wr, wi := math.Cos(step), math.Sin(step)
		for start := 0; start < n; start += size {
			cr, ci := 1.0, 0.0
			for k := range size / 2 {
				a, b := start+k, start+k+size/2
				tr := re[b]*cr - im[b]*ci
				ti := re[b]*ci + im[b]*cr
				re[b], im[b] = re[a]-tr, im[a]-ti
				re[a] += tr
				im[a] += ti
				cr, ci = cr*wr-ci*wi, cr*wi+ci*wr
			}
		}
	}
}

// ── Captura ─────────────────────────────────────────────────────────────────

// tools son los programas que saben leer lo que suena, en orden: estéreo, float de 32 bits, 48 kHz, por la salida
// estándar.
var tools = []func() *exec.Cmd{
	func() *exec.Cmd {
		p, err := exec.LookPath("pw-record")
		if err != nil {
			return nil
		}
		return exec.Command(p, "-P", `{ stream.capture.sink=true node.description="WLSelector (escena)" }`, "--raw",
			"--format", "f32", "--rate", "48000", "--channels", "2", "--latency", "20ms", "-")
	},
	func() *exec.Cmd {
		p, err := exec.LookPath("parec")
		if err != nil {
			return nil
		}
		return exec.Command(p, "-d", "@DEFAULT_MONITOR@", "--raw", "--format=float32le", "--rate=48000",
			"--channels=2", "--latency-msec=20", "--client-name=WLSelector", "--stream-name=escena")
	},
}

// ErrNoTool: no hay pw-record ni parec.
var ErrNoTool = errors.New("no está pw-record (PipeWire) ni parec (PulseAudio): las escenas no reaccionan al sonido")

func (a *Analyzer) startLocked() {
	for range tools {
		cmd := tools[a.tool%len(tools)]()
		if cmd == nil {
			a.tool++
			continue
		}
		cmd.Stderr = nil
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM} // si WLSelector muere, también él
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err != nil {
			a.tool++
			continue
		}
		a.cmd = cmd
		started := time.Now()
		go a.read(cmd, out, started)
		if !a.watcher {
			a.watcher = true
			go a.watch()
		}
		return
	}
	a.retry = time.Now().Add(time.Minute)
	if !warned {
		warned = true
		os.Stderr.WriteString("wlselector: " + ErrNoTool.Error() + "\n")
	}
}

var warned bool

// read guarda las muestras que llegan. Si el programa acaba enseguida sin dar nada (p. ej. pw-record sin PipeWire
// en marcha), la próxima vez se prueba el siguiente.
func (a *Analyzer) read(cmd *exec.Cmd, out io.Reader, started time.Time) {
	buf := make([]byte, 8*512) // ~10 ms
	have, got := 0, 0
	for {
		n, err := out.Read(buf[have:])
		have += n
		frames := have / 8
		if frames > 0 {
			a.mu.Lock()
			for f := range frames {
				b := buf[f*8:]
				a.ring[0][a.pos] = math.Float32frombits(binary.LittleEndian.Uint32(b[0:4]))
				a.ring[1][a.pos] = math.Float32frombits(binary.LittleEndian.Uint32(b[4:8]))
				a.pos = (a.pos + 1) % window
			}
			a.fresh = time.Now()
			a.mu.Unlock()
			got += frames
			have = copy(buf, buf[frames*8:have])
		}
		if err != nil {
			break
		}
	}
	cmd.Wait()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cmd == cmd {
		a.cmd = nil
		if got == 0 && time.Since(started) < 3*time.Second {
			a.tool++ // este no sirve aquí
			if a.tool%len(tools) == 0 {
				a.retry = time.Now().Add(time.Minute)
			}
		} else {
			a.retry = time.Now().Add(2 * time.Second)
		}
	}
}

// watch cierra la captura cuando nadie pide el espectro (escena en pausa o sin sonido que mostrar).
func (a *Analyzer) watch() {
	for {
		time.Sleep(time.Second)
		a.mu.Lock()
		if a.closed {
			a.mu.Unlock()
			return
		}
		if a.cmd != nil && time.Since(a.used) > idle {
			a.stopLocked()
		}
		a.mu.Unlock()
	}
}

func (a *Analyzer) stopLocked() {
	if a.cmd != nil && a.cmd.Process != nil {
		a.cmd.Process.Signal(syscall.SIGTERM)
	}
	a.cmd = nil
	for c := range 2 {
		clear(a.ring[c])
	}
}
