// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package audio

import (
	"fmt"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/LostXXI/wlselector/internal/sys"
)

// Player hace sonar los sonidos que traen las escenas (música, lluvia, truenos…) con mpv: uno por sonido que suena,
// manejado por su socket. Con el sonido apagado (el ajuste de los vídeos) no arranca nada, pero los sonidos siguen
// «sonando» para los scripts: un reproductor hecho con scripts no salta de canción en canción.
//
// Los sonidos se pausan solos si la escena deja de dibujarse (ventana maximizada, pantalla apagada…): quien la dibuja
// llama a Tick en cada fotograma.
type Player struct {
	mu      sync.Mutex
	mpv     string // "" = no hay mpv: nunca suena
	dir     string // donde se sacan los sonidos del paquete de la escena (se borra al cerrar)
	files   map[string]string
	tracks  map[*Track]bool
	on      bool
	volume  int // 0-100
	shownAt time.Time
	hidden  bool
	closed  bool
	n       int
}

// Track es un sonido que suena (o que sonaría con el sonido encendido).
type Track struct {
	name   string
	load   func() ([]byte, error)
	loop   bool
	volume float64 // 0-1, el de la capa
	paused bool    // lo pausó la escena
	ended  bool    // terminó de verdad (solo sin bucle)
	gone   bool    // lo paró la escena o se cerró el reproductor

	cmd     *exec.Cmd
	sock    string
	exited  chan struct{}
	sent    string // la última pausa y volumen que mpv confirmó tener («p 30»)
	killing bool
	fails   int
}

// NewPlayer prepara el reproductor, en silencio hasta SetLevel. Hay que cerrarlo con Close.
func NewPlayer() *Player {
	p := &Player{files: map[string]string{}, tracks: map[*Track]bool{}, shownAt: time.Now()}
	p.mpv, _ = exec.LookPath("mpv")
	go p.run()
	return p
}

// Available dice si hay con qué hacerlo sonar.
func (p *Player) Available() bool { return p.mpv != "" }

// SetLevel enciende o apaga el sonido y elige el volumen (0-100).
func (p *Player) SetLevel(on bool, volume int) {
	p.mu.Lock()
	p.on, p.volume = on, min(max(volume, 0), 100)
	p.mu.Unlock()
}

// Tick avisa de que la escena se está viendo.
func (p *Player) Tick() {
	p.mu.Lock()
	p.shownAt = time.Now()
	p.mu.Unlock()
}

// Play empieza a sonar name (load da su contenido la primera vez que hace falta). volume va de 0 a 1.
func (p *Player) Play(name string, load func() ([]byte, error), loop bool, volume float64) *Track {
	t := &Track{name: name, load: load, loop: loop, volume: volume}
	p.mu.Lock()
	if p.closed {
		t.gone = true
	} else {
		p.tracks[t] = true
	}
	p.mu.Unlock()
	return t
}

// Stop lo para para siempre.
func (p *Player) Stop(t *Track) {
	p.mu.Lock()
	t.gone = true
	p.mu.Unlock()
}

// Pause lo pausa o lo reanuda.
func (p *Player) Pause(t *Track, paused bool) {
	p.mu.Lock()
	t.paused = paused
	p.mu.Unlock()
}

// SetVolume cambia su volumen (0-1).
func (p *Player) SetVolume(t *Track, v float64) {
	p.mu.Lock()
	t.volume = v
	p.mu.Unlock()
}

// Ended dice si terminó (sin bucle, y solo si sonaba de verdad: con el sonido apagado nunca termina).
func (p *Player) Ended(t *Track) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return t.ended
}

// Close lo para todo y borra los sonidos sacados del paquete.
func (p *Player) Close() {
	p.mu.Lock()
	p.closed = true
	for t := range p.tracks {
		t.gone = true
	}
	p.mu.Unlock()
	p.sync()
	p.mu.Lock()
	dir := p.dir
	p.mu.Unlock()
	if dir != "" {
		os.RemoveAll(dir)
	}
}

func (p *Player) run() {
	for {
		time.Sleep(150 * time.Millisecond)
		if !p.sync() {
			return
		}
	}
}

// sync pone cada mpv como debe estar: arrancado o no, en pausa o no, con su volumen. Devuelve false si el
// reproductor está cerrado y ya no queda nada sonando.
func (p *Player) sync() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	// sin fotogramas durante medio segundo: la escena no se ve
	p.hidden = time.Since(p.shownAt) > 500*time.Millisecond
	for t := range p.tracks {
		select {
		case <-t.exited:
			if code := t.cmd.ProcessState.ExitCode(); !t.killing && code == 0 && !t.loop {
				t.ended = true
			} else if !t.killing {
				t.fails++ // no se pudo reproducir: lo deja estar tras unos intentos
			}
			os.Remove(t.sock) // (si se le mató, mpv no lo borra)
			t.cmd, t.exited, t.killing, t.sent = nil, nil, false, ""
		default:
		}
		want := p.on && p.mpv != "" && !t.gone && !t.ended && t.fails < 3
		switch {
		case t.cmd == nil && want:
			p.start(t)
		case t.cmd != nil && !want && !t.killing:
			t.killing = true
			t.cmd.Process.Kill()
		case t.cmd != nil && want:
			state := fmt.Sprintf("%t %d", t.paused || p.hidden, p.level(t))
			if state != t.sent && send(t.sock, fmt.Sprintf(`{"command":["set_property","pause",%t]}`, t.paused || p.hidden)) &&
				send(t.sock, fmt.Sprintf(`{"command":["set_property","volume",%d]}`, p.level(t))) {
				t.sent = state
			}
		}
		if t.cmd == nil && (t.gone || t.ended) {
			delete(p.tracks, t)
		}
	}
	return !p.closed || len(p.tracks) > 0
}

// level es el volumen de mpv para ese sonido: el de la capa por el elegido en Ajustes.
func (p *Player) level(t *Track) int {
	return int(math.Round(min(max(t.volume, 0), 1) * float64(p.volume)))
}

func (p *Player) start(t *Track) {
	file, err := p.file(t)
	if err != nil {
		t.fails = 3
		return
	}
	p.n++
	t.sock = filepath.Join(p.dir, "mpv-"+strconv.Itoa(p.n)+".sock")
	args := []string{"--no-config", "--load-scripts=no", "--no-video", "--audio-display=no", "--no-terminal",
		"--really-quiet", "--audio-client-name=WLSelector", "--input-ipc-server=" + t.sock,
		"--volume=" + strconv.Itoa(p.level(t))}
	if t.paused || p.hidden {
		args = append(args, "--pause") // (mpv 0.42 no acepta «--pause=false»)
	}
	if t.loop {
		args = append(args, "--loop-file=inf")
	}
	cmd := exec.Command(p.mpv, append(args, "--", file)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM} // si WLSelector muere, también él
	if err := cmd.Start(); err != nil {
		t.fails = 3
		return
	}
	t.cmd, t.exited = cmd, make(chan struct{})
	t.sent = fmt.Sprintf("%t %d", t.paused || p.hidden, p.level(t))
	go func(done chan struct{}) { cmd.Wait(); close(done) }(t.exited)
}

// file da la ruta del sonido en disco: se saca del paquete de la escena una sola vez, a una carpeta temporal (en
// memoria, la de la sesión).
func (p *Player) file(t *Track) (string, error) {
	if f, ok := p.files[t.name]; ok {
		return f, nil
	}
	if p.dir == "" {
		base := sys.RuntimeDir()
		if err := os.MkdirAll(base, 0o700); err != nil {
			return "", err
		}
		// las de escenas que se cerraron de golpe (SIGTERM con la tubería en pausa) se borran ahora
		old, _ := filepath.Glob(filepath.Join(base, "sonidos-*"))
		for _, d := range old {
			pid, _, _ := strings.Cut(strings.TrimPrefix(filepath.Base(d), "sonidos-"), "-")
			if _, err := os.Stat("/proc/" + pid); pid != "" && os.IsNotExist(err) {
				os.RemoveAll(d)
			}
		}
		d, err := os.MkdirTemp(base, "sonidos-"+strconv.Itoa(os.Getpid())+"-")
		if err != nil {
			return "", err
		}
		p.dir = d
	}
	b, err := t.load()
	if err != nil {
		return "", err
	}
	f := filepath.Join(p.dir, strconv.Itoa(len(p.files))+filepath.Ext(t.name))
	if err := os.WriteFile(f, b, 0o600); err != nil {
		return "", err
	}
	p.files[t.name] = f
	return f, nil
}

func send(sock, command string) bool {
	c, err := net.DialTimeout("unix", sock, 100*time.Millisecond)
	if err != nil {
		return false
	}
	defer c.Close()
	c.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
	_, err = c.Write([]byte(command + "\n"))
	return err == nil
}
