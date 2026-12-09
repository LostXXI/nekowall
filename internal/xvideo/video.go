// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package xvideo

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/livefeed"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Vídeo de fondo en X11.
//
// Lo reproduce mpv dentro de una ventana creada por xwinwrap, debajo de las ventanas normales pero ENCIMA del
// escritorio (Caja, xfdesktop, pcmanfm-qt…), y sin recibir clics (-ni): los clics llegan al escritorio, así que su menú
// y sus iconos siguen funcionando aunque no se vean. Esos escritorios no pueden ser transparentes, por eso sus iconos
// quedan tapados: o se usan los de WLSelector, o `wlselector peek` (Meta+Alt+D) oculta y pausa el vídeo para verlos.
//
// Un proceso propio (el «vigilante») lleva un reproductor por cada pantalla que tiene un vídeo asignado: los crea,
// cambia o cierra cuando cambia ese archivo, y pausa cada vídeo según las ventanas de SU pantalla y la batería,
// hablando con cada mpv por su socket.

// Host es lo que cambia de un escritorio a otro.
type Host struct {
	Watcher string // subcomando interno del vigilante
	Conf    Conf
	// Window son las opciones de xwinwrap que deciden el tipo de ventana (-b: en la capa «debajo»).
	Window func() []string
	// KeepAbove vuelve a poner los vídeos (esas ventanas) encima del escritorio si quedaron debajo.
	KeepAbove func(own []string)
	// Restacked se llama en cuanto cambia el orden de las ventanas.
	Restacked func(own []string)
	// Render pone la imagen de debajo; se llama al cambiar las pantallas.
	Render func(mons []backend.Monitor)
}

func trim(s string) string { return strings.TrimSpace(s) }

// runtimeFile es un archivo de la carpeta de sockets de WLSelector.
func runtimeFile(name string) string { return filepath.Join(sys.RuntimeDir(), name) }

func (h *Host) pidFile() string { return runtimeFile(strings.TrimPrefix(h.Watcher, "_") + ".pid") }
func peekFile() string          { return runtimeFile("peek") }

var notSafe = regexp.MustCompile(`[^A-Za-z0-9-]`)

// mpvSocket es el socket IPC del mpv de una pantalla.
func mpvSocket(monitor string) string {
	return runtimeFile("mpv-" + notSafe.ReplaceAllString(monitor, "_") + ".sock")
}

// runningPid es el vigilante en marcha, o 0.
func (h *Host) runningPid() int {
	pid, err := strconv.Atoi(trim(sys.ReadText(h.pidFile())))
	if err != nil || !sys.Subcommand(pid, h.Watcher) {
		return 0
	}
	return pid
}

// Running dice si el vigilante de los vídeos está en marcha.
func (h *Host) Running() bool { return h.runningPid() != 0 }

// TogglePeek alterna «mostrar escritorio»: devuelve true si ahora se ven los iconos (vídeo oculto y en pausa).
func (h *Host) TogglePeek() (bool, error) {
	if !h.Running() {
		return false, errors.New("no hay ningún fondo de vídeo en marcha")
	}
	if sys.Exists(peekFile()) {
		return false, os.Remove(peekFile())
	}
	return true, os.WriteFile(peekFile(), []byte("1"), 0o644)
}

// children son los hijos directos de cada proceso.
func children() map[int][]int {
	out := map[int][]int{}
	for _, pid := range sys.Pids() {
		stat := sys.ReadText("/proc/" + strconv.Itoa(pid) + "/stat")
		// «pid (comm) estado ppid …»: el nombre puede llevar espacios, se corta tras el último ')'.
		if f := strings.Fields(stat[strings.LastIndexByte(stat, ')')+1:]); len(f) > 1 {
			if ppid, err := strconv.Atoi(f[1]); err == nil {
				out[ppid] = append(out[ppid], pid)
			}
		}
	}
	return out
}

func mine(pid int) bool {
	st, err := os.Stat("/proc/" + strconv.Itoa(pid))
	if err != nil {
		return false
	}
	s, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(s.Uid) == os.Getuid()
}

// Stop detiene la reproducción: cualquier vigilante y todos sus descendientes (xwinwrap, mpv, xprop), aunque no sea
// líder de su grupo (p. ej. si lo lanzó el inicio de sesión).
func (h *Host) Stop() {
	var targets []int
	for _, p := range sys.Pids() {
		if p != os.Getpid() && sys.Subcommand(p, h.Watcher) && mine(p) {
			targets = append(targets, p)
		}
	}
	kids := children()
	for i := 0; i < len(targets); i++ {
		for _, c := range kids[targets[i]] {
			if !slices.Contains(targets, c) {
				targets = append(targets, c)
			}
		}
	}
	for _, p := range targets {
		sys.Term(p)
	}
	sys.WaitFor(20, 50*time.Millisecond, func() bool { return !slices.ContainsFunc(targets, sys.Alive) })
	os.Remove(h.pidFile())
	socks, _ := filepath.Glob(runtimeFile("mpv*.sock"))
	for _, s := range socks {
		os.Remove(s)
	}
	os.Remove(peekFile())
}

// Start lanza el vigilante (`<exe> <Watcher>`) en segundo plano, en su propia sesión, y espera a que esté en marcha. No hace
// nada si ya lo está.
func (h *Host) Start(exe string) error {
	if h.Running() {
		return nil
	}
	h.Stop() // restos de un vigilante anterior
	if err := os.MkdirAll(sys.RuntimeDir(), 0o755); err != nil {
		return err
	}
	c := exec.Command(exe, h.Watcher)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	if !sys.WaitFor(40, 50*time.Millisecond, h.Running) {
		return errors.New("el reproductor de vídeo no arrancó (¿están instalados mpv y xwinwrap?)")
	}
	return nil
}

// ── Pantallas y ventanas (xrandr, xprop, xdotool) ───────────────────────────

// « 0: +*eDP-1 1920/309x1080/174+0+0  eDP-1» → nombre (con marcas), ancho, alto, x, y.
var monitorLine = regexp.MustCompile(`^\s*\d+:\s+(\S+)\s+(\d+)(?:/\d+)?x(\d+)(?:/\d+)?([+-]\d+)([+-]\d+)`)

// parseListMonitors lee `xrandr --listmonitors`. Si ninguna está marcada como principal, lo es la primera.
func parseListMonitors(out string) []backend.Monitor {
	var mons []backend.Monitor
	for _, l := range sys.Lines(out) {
		f := monitorLine.FindStringSubmatch(l)
		if f == nil {
			continue
		}
		n := func(i int) int { v, _ := strconv.Atoi(f[i]); return v }
		m := backend.Monitor{Name: strings.TrimLeft(f[1], "+*"), Width: n(2), Height: n(3), X: n(4), Y: n(5),
			Primary: strings.Contains(f[1], "*")}
		if m.Name != "" && m.Width > 0 && m.Height > 0 {
			mons = append(mons, m)
		}
	}
	if len(mons) > 0 && backend.PrimaryName(mons) == "" {
		mons[0].Primary = true
	}
	return mons
}

// Xprop es la salida de `xprop`.
func Xprop(args ...string) string { return sys.Output("xprop", args...) }

// wholeScreen es una sola pantalla del tamaño del escritorio (sin xrandr).
func wholeScreen() []backend.Monitor {
	m := backend.Monitor{Name: "default", Width: 1920, Height: 1080, Primary: true}
	// «… = 1280, 800»
	if _, v, ok := strings.Cut(Xprop("-root", "_NET_DESKTOP_GEOMETRY"), "="); ok {
		var w, h int
		if n, _ := fmt.Sscanf(v, "%d, %d", &w, &h); n == 2 && w > 0 && h > 0 {
			m.Width, m.Height = w, h
		}
	}
	return []backend.Monitor{m}
}

// Screens son las pantallas según la salida de `xrandr --listmonitors`. Sin ella, una sola llamada «default».
func Screens(xrandr string) []backend.Monitor {
	if m := parseListMonitors(xrandr); len(m) > 0 {
		return m
	}
	return wholeScreen()
}

// Monitors son las pantallas.
func Monitors() []backend.Monitor { return Screens(sys.Output("xrandr", "--listmonitors")) }

// WindowIDs lee los ids de ventana de una propiedad de xprop («… # 0x1, 0x2»).
func WindowIDs(out string) []string {
	_, list, _ := strings.Cut(out, "#")
	var ids []string
	for _, s := range strings.Split(list, ",") {
		if s = trim(s); strings.HasPrefix(s, "0x") && s != "0x0" {
			ids = append(ids, s)
		}
	}
	return ids
}

// RootWindows son las ventanas de una propiedad de la raíz.
func RootWindows(prop string) []string { return WindowIDs(Xprop("-root", prop)) }

// win es el estado y tipo de una ventana.
type win struct {
	id                  string
	normal, hidden, big bool
	// Centro de la ventana (solo se calcula con varias pantallas).
	center *[2]int
}

func window(id string, withGeometry bool) win {
	w := win{id: id, normal: true}
	for _, l := range sys.Lines(Xprop("-id", id, "_NET_WM_STATE", "_NET_WM_WINDOW_TYPE")) {
		has := func(s string) bool { return strings.Contains(l, s) }
		if strings.HasPrefix(l, "_NET_WM_WINDOW_TYPE") && has("=") {
			// Sin tipo declarado = ventana normal (convención EWMH); escritorio, paneles y avisos no cuentan.
			w.normal = has("_NET_WM_WINDOW_TYPE_NORMAL") || has("_NET_WM_WINDOW_TYPE_DIALOG")
		} else if strings.HasPrefix(l, "_NET_WM_STATE") {
			w.hidden = has("_NET_WM_STATE_HIDDEN")
			w.big = has("_NET_WM_STATE_FULLSCREEN") || has("_NET_WM_STATE_MAXIMIZED_VERT") && has("_NET_WM_STATE_MAXIMIZED_HORZ")
		}
	}
	if withGeometry {
		w.center = windowCenter(id)
	}
	return w
}

// windowCenter usa `xdotool getwindowgeometry --shell` (nil si la ventana ya no está).
func windowCenter(id string) *[2]int {
	v := map[string]int{}
	for _, l := range sys.Lines(sys.Output("xdotool", "getwindowgeometry", "--shell", id)) {
		if k, s, ok := strings.Cut(l, "="); ok {
			if n, err := strconv.Atoi(trim(s)); err == nil {
				v[k] = n
			}
		}
	}
	if _, ok := v["WIDTH"]; !ok {
		return nil
	}
	return &[2]int{v["X"] + v["WIDTH"]/2, v["Y"] + v["HEIGHT"]/2}
}

func xdotool(args ...string) { sys.OK("xdotool", args...) }

// shouldPause decide si pausar el vídeo de la pantalla m. Solo cuentan las ventanas de esa pantalla (con una sola,
// todas). active es la ventana activa.
func shouldPause(mode int, wins []win, active string, m backend.Monitor, multi bool) bool {
	if mode == pause.Never {
		return false
	}
	for _, w := range wins {
		if c := w.center; multi && (c == nil || c[0] < m.X || c[0] >= m.X+m.Width || c[1] < m.Y || c[1] >= m.Y+m.Height) {
			continue
		}
		if !w.normal || w.hidden {
			continue
		}
		if mode == pause.WhenVisible || mode == pause.WhenActive && w.id == active || mode == pause.WhenBig && w.big {
			return true
		}
	}
	return false
}

// Raise sube esas ventanas al frente de su capa.
func Raise(own []string) {
	for _, id := range own {
		xdotool("windowraise", id)
	}
}

// spyStacking avisa cada vez que cambia el orden de las ventanas: `xprop -spy` imprime una línea por cambio, así se
// corrige al instante en lugar de esperar al siguiente sondeo. El canal se cierra al terminar la sesión.
func spyStacking() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	c := exec.Command("xprop", "-root", "-spy", "_NET_CLIENT_LIST_STACKING")
	out, err := c.StdoutPipe()
	if err != nil || c.Start() != nil {
		return ch, func() {}
	}
	go func() {
		for r := bufio.NewReader(out); ; {
			if _, err := r.ReadString('\n'); err != nil {
				break
			}
			select {
			case ch <- struct{}{}:
			default: // ya hay un aviso pendiente
			}
		}
		c.Wait()
		close(ch)
	}()
	return ch, func() { c.Process.Kill() }
}

// showVideoWindow vuelve a mostrar la ventana del vídeo (tras «mostrar escritorio»). Al ocultarla y mostrarla, Marco
// olvida su estado: sin esto aparecía en la barra de tareas y fuera de la capa «debajo».
func showVideoWindow(id string, below bool) {
	xdotool("windowmap", id)
	sys.OK("wmctrl", "-i", "-r", id, "-b", map[bool]string{true: "add,below,sticky", false: "add,sticky"}[below])
	sys.OK("wmctrl", "-i", "-r", id, "-b", "add,skip_taskbar,skip_pager")
}

// ── Reproductores ───────────────────────────────────────────────────────────

// player es un reproductor (xwinwrap + mpv) en una pantalla.
type player struct {
	cmd    *exec.Cmd
	exited chan struct{} // se cierra cuando termina xwinwrap
	video  string
	geom   backend.Monitor
	own    string // ventana de xwinwrap ("" si no se encontró)
	paused bool
}

func startPlayer(m backend.Monitor, video string, window []string, s pause.Settings) (*player, error) {
	sock := mpvSocket(m.Name)
	os.Remove(sock)
	// Una escena: mpv lee su tubería, en la que se dibuja en vivo.
	file, extra := video, []string(nil)
	if livefeed.Is(video) {
		fifo, err := livefeed.Start(video, m, "")
		if err != nil {
			return nil, err
		}
		file, extra = fifo, livefeed.MpvOptions()
	}
	// (Una posición negativa va como «+-1280»: «-1280» sería desde el borde derecho.)
	args := []string{"-g", fmt.Sprintf("%dx%d+%d+%d", m.Width, m.Height, m.X, m.Y), "-ni", "-un", "-s", "-st", "-sp", "-nf"}
	args = append(args, window...)
	// --no-config y --load-scripts=no: el fondo ignora la configuración personal de mpv. Sin esto, un script de
	// controles instalado en ~/.config/mpv/scripts dibujaba su barra de reproducción encima del fondo.
	args = append(args, "--", "mpv", "-wid", "WID", "--no-config", "--load-scripts=no", "--loop", "--no-osc",
		"--osd-level=0", "--no-osd-bar", "--no-input-default-bindings", "--no-input-cursor", "--cursor-autohide=always",
		"--panscan=1.0", "--really-quiet", "--no-terminal", "--input-ipc-server="+sock)
	for _, o := range append(append(s.AudioOptions(), pause.VideoOptions()...), extra...) {
		args = append(args, "--"+o)
	}
	args = append(args, file)
	p := &player{cmd: exec.Command("xwinwrap", args...), exited: make(chan struct{}), video: video, geom: m}
	if err := p.cmd.Start(); err != nil {
		if file != video {
			livefeed.Stop(m.Name)
		}
		return nil, err
	}
	go func() { p.cmd.Wait(); close(p.exited) }()
	// La ventana de xwinwrap es la que le pasa a mpv («-wid 0x…»).
	sys.WaitFor(50, 100*time.Millisecond, func() bool {
		for _, k := range children()[p.cmd.Process.Pid] {
			if a := sys.Cmdline(k); len(a) > 2 && a[1] == "-wid" && strings.HasPrefix(a[2], "0x") {
				p.own = a[2]
			}
		}
		return p.own != "" || p.dead()
	})
	return p, nil
}

func (p *player) dead() bool {
	select {
	case <-p.exited:
		return true
	default:
		return false
	}
}

// stop cierra xwinwrap y su mpv.
func (p *player) stop() {
	for _, k := range children()[p.cmd.Process.Pid] {
		sys.Term(k)
	}
	p.cmd.Process.Signal(syscall.SIGTERM)
	<-p.exited
	os.Remove(mpvSocket(p.geom.Name))
	if livefeed.Is(p.video) {
		livefeed.Stop(p.geom.Name)
	}
}

// place la lleva a su pantalla: algunos gestores (Openbox) ponen la ventana donde quieren.
func (p *player) place() {
	m := p.geom
	if c := windowCenter(p.own); c != nil && *c != [2]int{m.X + m.Width/2, m.Y + m.Height/2} {
		xdotool("windowmove", p.own, strconv.Itoa(m.X), strconv.Itoa(m.Y))
	}
}

func (p *player) pause(on bool) {
	pause.Set(mpvSocket(p.geom.Name), on)
	p.paused = on
}

// load cambia el vídeo sin cerrar el reproductor (sin parpadeo).
func (p *player) load(video string) {
	if pause.Send(mpvSocket(p.geom.Name), jsonv.Text(map[string]any{"command": []string{"loadfile", video}})) {
		p.video = video
	}
}

// watcher es el estado del proceso vigilante.
type watcher struct {
	*Host
	window   []string // el tipo de ventana con que se crearon los reproductores
	screens  []backend.Monitor
	players  map[string]*player
	failed   map[string]failure
	settings pause.Settings
	peeking  bool
}

// failure es un reproductor que se cerró solo. Se reintenta un par de veces (al iniciar sesión puede pasar sin que el vídeo tenga
// nada malo); después, no hasta que cambie la asignación: el archivo está dañado.
type failure struct {
	video string
	times int
}

func (f failure) final() bool { return f.times >= 3 }

func (w *watcher) fail(monitor, video string) {
	w.failed[monitor] = failure{video, w.failed[monitor].times + 1}
}

// hopeless son los vídeos que ya no se reintentan.
func (w *watcher) hopeless() (n int) {
	for _, f := range w.failed {
		if f.final() {
			n++
		}
	}
	return
}

// own son las ventanas de los vídeos.
func (w *watcher) own() []string {
	var out []string
	for _, p := range w.players {
		if p.own != "" {
			out = append(out, p.own)
		}
	}
	return out
}

// sync crea, cambia o cierra reproductores según el estado guardado. Devuelve false si ya no hay ningún vídeo.
func (w *watcher) sync() bool {
	want := w.Conf.Videos()
	for m, f := range w.failed {
		if want[m] != f.video {
			delete(w.failed, m)
		}
	}
	// Quitar los que sobran (la imagen de debajo ya se cambió antes de escribir el estado).
	for m, p := range w.players {
		if want[m] == "" || !slices.Contains(w.screens, p.geom) {
			delete(w.players, m)
			p.stop()
		}
	}
	for _, m := range want.Names() {
		v, geom := want[m], backend.Find(w.screens, m)
		if p := w.players[m]; p != nil {
			switch {
			case p.video == v:
				continue
			case livefeed.Is(v) || livefeed.Is(p.video):
				// de o hacia una escena: otras opciones de mpv, se vuelve a crear el reproductor
				delete(w.players, m)
				p.stop()
			default:
				p.load(v)
				continue
			}
		}
		if geom == nil || w.failed[m].final() {
			continue
		}
		p, err := startPlayer(*geom, v, w.window, w.settings)
		if err != nil {
			w.fail(m, v)
			continue
		}
		w.players[m] = p
		if w.peeking {
			w.hide(p)
		}
	}
	if len(want) == 0 {
		return false
	}
	time.Sleep(300 * time.Millisecond)
	w.settle()
	return true
}

// settle deja cada vídeo en su pantalla y encima del escritorio.
func (w *watcher) settle() {
	for _, p := range w.players {
		p.place()
	}
	w.KeepAbove(w.own())
}

func (w *watcher) hide(p *player) {
	p.pause(true)
	if p.own != "" {
		xdotool("windowunmap", p.own)
	}
}

// peek oculta o muestra los vídeos de todas las pantallas a la vez («mostrar escritorio», Meta+Alt+D).
func (w *watcher) peek(on bool) {
	w.peeking = on
	for _, p := range w.players {
		if on {
			w.hide(p)
		} else if p.own != "" {
			showVideoWindow(p.own, slices.Contains(w.window, "-b"))
		}
	}
	if !on {
		time.Sleep(300 * time.Millisecond)
		w.settle()
	}
}

// updatePause pausa o reanuda cada vídeo. resend: mandar el estado aunque no haya cambiado.
func (w *watcher) updatePause(resend bool) {
	low, multi := w.settings.LowBattery(), len(w.screens) > 1
	var wins []win
	active := ""
	if !low && w.settings.Mode != pause.Never {
		own := w.own()
		for _, id := range RootWindows("_NET_CLIENT_LIST") {
			if !slices.Contains(own, id) {
				wins = append(wins, window(id, multi))
			}
		}
		if a := RootWindows("_NET_ACTIVE_WINDOW"); len(a) > 0 {
			active = a[0]
		}
	}
	for _, p := range w.players {
		if want := low || shouldPause(w.settings.Mode, wins, active, p.geom, multi); want != p.paused || resend {
			p.pause(want)
		}
	}
}

func modTime(path string) time.Time {
	st, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return st.ModTime()
}

// Run es el proceso vigilante: mantiene un reproductor por cada pantalla con vídeo y los pausa o reanuda.
// Termina cuando ninguna pantalla tiene vídeo, o con SIGTERM. legacy: ruta que pasaban las versiones de una sola
// pantalla (autostart antiguo), o "".
func (h *Host) Run(legacy string) error {
	if err := os.MkdirAll(sys.RuntimeDir(), 0o755); err != nil {
		return err
	}
	if old := h.runningPid(); old != 0 && old != os.Getpid() {
		return errors.New("ya hay un fondo de vídeo en marcha")
	}
	w := &watcher{Host: h, window: h.Window(), screens: Monitors(), players: map[string]*player{}, failed: map[string]failure{}, settings: h.Conf.Settings()}
	if legacy != "" && len(w.Conf.Assignments()) == 0 {
		a := Assignments{}
		for _, m := range w.screens {
			a[m.Name] = legacy
		}
		if err := w.Conf.SaveAssignments(a); err != nil {
			return err
		}
	}
	if err := os.WriteFile(h.pidFile(), []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		return err
	}
	os.Remove(peekFile())
	restacked, stopSpy := spyStacking()
	defer func() {
		for _, p := range w.players {
			p.stop()
		}
		stopSpy()
		os.Remove(peekFile())
		os.Remove(h.pidFile())
	}()

	var seen time.Time
	for tick := 0; ; tick++ { // una vuelta cada 200 ms
		every5s := tick%25 == 0 && tick > 0
		// 1) Pantallas o asignaciones cambiadas.
		changed := false
		if every5s {
			changed = len(w.failed) > w.hopeless() // reintentar los que se cerraron
			if now := Monitors(); !slices.Equal(now, w.screens) {
				w.screens, changed = now, true
				w.Render(now) // la imagen depende de la disposición de las pantallas
			}
			if now := h.Window(); !slices.Equal(now, w.window) { // ha aparecido o se ha ido el escritorio
				w.window, changed = now, true
				for m, p := range w.players {
					delete(w.players, m)
					p.stop()
				}
			}
		}
		if t := modTime(w.Conf.Path); changed || tick == 0 || !t.Equal(seen) {
			seen = t
			if !w.sync() {
				return nil
			}
		}
		// 2) Reproductores que terminaron solos (archivo inválido…).
		for m, p := range w.players {
			if p.dead() {
				delete(w.players, m)
				w.fail(m, p.video)
			}
		}
		if len(w.players) == 0 && w.hopeless() >= len(w.Conf.Videos()) {
			return nil
		}
		// 3) «Mostrar escritorio».
		if on := sys.Exists(peekFile()); on != w.peeking {
			w.peek(on)
			tick = 0 // reaplica ya el estado de pausa
		}
		// 4) Pausa: cada segundo. Cada 5 s se reenvía aunque no haya cambiado: si el vídeo quedó en pausa (o en marcha)
		// por otra causa, se corrige solo.
		if !w.peeking && tick%5 == 0 {
			if tick%50 == 0 {
				was := w.settings
				w.settings = h.Conf.Settings() // recoge cambios hechos desde la interfaz
				if was.Sound != w.settings.Sound || was.Volume != w.settings.Volume {
					for _, p := range w.players {
						pause.SetSound(mpvSocket(p.geom.Name), w.settings)
					}
				}
			}
			w.updatePause(tick%25 == 0)
		}
		if !w.peeking && every5s {
			w.settle()
		}
		// Espera 200 ms, o menos si cambió el orden de las ventanas.
		select {
		case _, ok := <-restacked:
			if !ok { // se cerró la pantalla: la sesión siguiente arranca su propio vigilante
				return nil
			}
			if !w.peeking {
				w.Restacked(w.own())
			}
		case <-time.After(200 * time.Millisecond):
		}
	}
}
