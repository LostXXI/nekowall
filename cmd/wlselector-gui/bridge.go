// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/steam"
	"github.com/LostXXI/wlselector/internal/sys"
)

// bridge es el estado de las ventanas («Bridge» en QML, app/qml/Puente.qml). Solo se toca desde el hilo principal.
type bridge struct {
	*qml.Object
	cli, exe       string
	info           qml.Info
	wayland, glass bool

	// Biblioteca
	wallpapers      []any
	loaded, busy    bool
	thumbsRequested bool
	thumbVersion    int
	sync            syncState

	// Escritorio
	backend           string
	video, perMonitor bool
	currentID         string
	currentByScreen   map[string]string
	target            string // "" = la pantalla de la ventana, "*" = todas, o el nombre de una
	host              string // pantalla en la que está la ventana

	// Conversiones
	largePolicy string // vídeos grandes al importar: ask | 30 | 60 | keep
	codecPolicy string // formato de las conversiones: auto o un códec (h264, hevc, vp9, mpeg2video)
	tasks       taskQueue
	preview     scenePreview // vista previa de «Ajustar escena»

	login *steam.Login // inicio de sesión en Steam en curso

	firstList chan result
}

// result es lo que respondió la CLI.
type result struct {
	out string
	err error
}

// json es la respuesta interpretada.
func (r result) json() jsonv.V { v, _ := jsonv.Parse([]byte(r.out)); return v }

func newBridge() *bridge {
	b := &bridge{cli: findCLI(), currentByScreen: map[string]string{}}
	b.exe, _ = os.Executable()
	return b
}

// findCLI: $WLSELECTOR_CLI → junto al ejecutable → PATH.
func findCLI() string {
	if p := os.Getenv("WLSELECTOR_CLI"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), "wlselector"); sys.IsFile(p) {
			return p
		}
	}
	return "wlselector"
}

// cliError es el mensaje para el usuario cuando la CLI termina mal.
func (b *bridge) cliError(err error, stderr string) error {
	switch {
	case err == nil:
		return nil
	case sys.ExitedWithError(err):
		if msg := strings.TrimPrefix(strings.TrimSpace(stderr), "error: "); msg != "" {
			return errors.New(msg)
		}
		return errors.New("error desconocido")
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
		return fmt.Errorf("no se encontró la CLI «%s»", b.cli)
	}
	return err
}

func (b *bridge) call(args ...string) result {
	stdout, stderr, err := sys.Exec(b.cli, args...)
	return result{stdout, b.cliError(err, stderr)}
}

// run llama a la CLI en segundo plano; done recibe la respuesta en el hilo principal.
func (b *bridge) run(done func(result), args ...string) {
	go func() {
		r := b.call(args...)
		qml.Post(func() { done(r) })
	}()
}

func (b *bridge) notice(format string, a ...any)  { b.Emit("notice", fmt.Sprintf(format, a...), false) }
func (b *bridge) problem(format string, a ...any) { b.Emit("notice", fmt.Sprintf(format, a...), true) }

// prefetch empieza a leer la lista antes de que Qt esté listo: cuando la ventana existe, ya suele haber llegado.
func (b *bridge) prefetch() {
	b.firstList = make(chan result, 1)
	go func() { b.firstList <- b.call("list", "--json") }()
}

// connect crea Bridge y le da sus valores iniciales. Qt ya tiene que estar en marcha. Después de registrar el resto de
// funciones hay que llamar a Expose.
func (b *bridge) connect() bool {
	if b.Object = qml.NewObject("Puente.qml"); b.Object == nil {
		return false
	}
	b.readScreens()
	b.wayland = strings.HasPrefix(b.info.Platform, "wayland")
	b.glass = b.info.Blur
	if v, ok := os.LookupEnv("WLSELECTOR_GLASS"); ok { // forzar para pruebas: 0/1
		b.glass = v != "0" && v != ""
	}
	b.Set(map[string]any{"wayland": b.wayland, "glass": b.glass, "reducedMotion": reducedMotion()})

	b.Handle("cursorScreenIndex", func(qml.Args) any { return qml.CursorScreen() })
	b.Do("setHostScreen", func(a qml.Args) { b.host = a.Str(0); b.showTarget() })
	b.Do("setTarget", func(a qml.Args) { b.target = a.Str(0); b.showTarget() })
	b.Do("cycleTarget", func(qml.Args) { b.cycleTarget() })
	b.Do("apply", func(a qml.Args) { b.apply(a.Str(0)) })
	b.Do("setFavorite", func(a qml.Args) { b.setFavorite(a.Str(0), a.Bool(1)) })
	b.Do("refresh", func(qml.Args) { b.refresh() })
	qml.On("screens", func() { b.readScreens(); b.showTarget() })
	b.connectMascot()

	first := b.firstList
	select {
	case r := <-first:
		b.gotList(r)
	default:
		go func() { r := <-first; qml.Post(func() { b.gotList(r) }) }()
	}
	b.loadStatus()
	return true
}

// refresh vuelve a leerlo todo.
func (b *bridge) refresh() {
	b.loadList()
	b.loadStatus()
	b.loadVideoSettings()
	b.syncFolders() // la lista se muestra ya; si hay fondos nuevos en las carpetas, se recarga
}

// reducedMotion: KDE guarda «Velocidad de animación» en kdeglobals; 0 = animaciones desactivadas.
func reducedMotion() bool {
	if v, ok := os.LookupEnv("WLSELECTOR_REDUCED_MOTION"); ok {
		return v != "0" && v != ""
	}
	section := ""
	for _, l := range sys.Lines(sys.ReadText(filepath.Join(sys.ConfigHome(), "kdeglobals"))) {
		if strings.HasPrefix(l, "[") {
			section = l
		} else if v, ok := strings.CutPrefix(l, "AnimationDurationFactor="); ok && section == "[KDE]" {
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			return err == nil && f <= 0
		}
	}
	return false
}

// ── Lista y estado ──────────────────────────────────────────────────────────

func (b *bridge) loadList() { b.run(b.gotList, "list", "--json") }

func (b *bridge) gotList(r result) {
	if r.err != nil {
		b.Emit("error", r.err.Error())
		return
	}
	v := r.json()
	fresh, _ := v.Any.([]any)
	// Sin cambios no se redibuja nada: así no parpadea al aplicar un fondo, que también escribe en la biblioteca.
	if !b.loaded || !reflect.DeepEqual(fresh, b.wallpapers) {
		b.wallpapers, b.loaded = fresh, true
		b.thumbsRequested = false // lo nuevo puede necesitar miniatura (si falla, la lista ya no cambia y no se reintenta)
		b.Emit("wallpapersAboutToChange")
		b.Set(map[string]any{"loaded": true})
		b.Set(map[string]any{"wallpapers": append([]any{}, fresh...)})
	}
	// Si falta alguna miniatura, se generan en segundo plano y se recarga.
	missing := slices.ContainsFunc(v.List(), func(w jsonv.V) bool {
		return !w.Get("missing").BoolOr(false) && w.Get("thumb").StrOr("") == ""
	})
	if missing && !b.thumbsRequested {
		b.thumbsRequested = true
		b.run(func(result) { b.loadList() }, "thumbs")
	}
}

// pathOf es la ruta de un fondo de la lista, o "".
func (b *bridge) pathOf(id string) string { return b.entry(id).Get("path").StrOr("") }

// entry es un fondo de la lista (vacío si no está).
func (b *bridge) entry(id string) jsonv.V {
	for _, w := range (jsonv.V{Any: b.wallpapers}).List() {
		if w.Get("id").StrOr("") == id {
			return w
		}
	}
	return jsonv.V{}
}

func (b *bridge) loadStatus() {
	b.run(func(r result) {
		if r.err != nil {
			b.Emit("error", r.err.Error())
			return
		}
		o := r.json()
		backend := o.Get("backend").StrOr("")
		changed := backend != b.backend
		b.backend = backend
		b.video = o.Get("capabilities", "video").BoolOr(false)
		b.perMonitor = o.Get("capabilities", "per_monitor").BoolOr(false)
		b.currentID = o.Get("current", "id").StrOr("")
		b.currentByScreen = map[string]string{}
		for _, m := range o.Get("monitors").List() {
			b.currentByScreen[m.Get("name").StrOr("")] = m.Get("current", "id").StrOr("")
		}
		b.Set(map[string]any{"backend": backend, "dbPath": o.Get("db").StrOr(""), "thumbsDir": o.Get("thumbs_dir").StrOr("")})
		b.showTarget()
		if changed {
			b.loadDesktopIcons()
		}
		b.loadTrial()
	}, "status", "--json")
}

func (b *bridge) setBusy(on bool) {
	b.busy = on
	b.Set(map[string]any{"busy": on})
}

// applyArgs son los argumentos para aplicar algo en la pantalla de destino.
func (b *bridge) applyArgs(what string) (args []string, screen string) {
	args, screen = []string{"apply", what}, b.resolvedScreen()
	if screen != "" {
		args = append(args, "--monitor", screen)
	}
	return args, screen
}

func (b *bridge) apply(id string) {
	if b.busy || id == "" {
		return
	}
	b.setBusy(true)
	args, screen := b.applyArgs(id)
	done := func(r result) {
		b.setBusy(false)
		if r.err != nil {
			b.Emit("applied", false, id, r.err.Error())
			return
		}
		if screen == "" {
			b.currentID = id
			clear(b.currentByScreen) // todas las pantallas con el mismo
		} else {
			b.currentByScreen[screen] = id
		}
		b.showTarget()
		b.loadTrial() // el primer fondo de prueba deja el script que lo quita
		b.Emit("applied", true, id, "")
	}
	// Una escena se dibuja con sus opciones la primera vez (tarda): con su barra de avance abajo.
	if w := b.entry(id); w.Get("kind").StrOr("") == "scene" && !b.tasks.running {
		b.Set(map[string]any{"taskActive": true, "taskProgress": 0,
			"taskText": "Preparando la escena «" + w.Get("name").StrOr("") + "» con tus opciones"})
		b.runTask(func(r result) {
			b.Set(map[string]any{"taskActive": b.tasks.running, "taskText": ""})
			done(r)
		}, append(args, "--progress")...)
		return
	}
	b.run(done, args...)
}

// applyFile aplica un archivo por su ruta (lo añade a la biblioteca si no estaba).
func (b *bridge) applyFile(path string) {
	if b.busy || path == "" {
		return
	}
	b.setBusy(true)
	args, _ := b.applyArgs(path)
	b.run(func(r result) {
		b.setBusy(false)
		if r.err != nil {
			b.problem("No se pudo aplicar %s: %v", filepath.Base(path), r.err)
			return
		}
		b.notice("Fondo aplicado: %s", filepath.Base(path))
		b.loadStatus() // el id lo calcula la CLI
	}, args...)
}

func (b *bridge) setFavorite(id string, on bool) {
	args := []string{"favorite", id}
	if !on {
		args = append(args, "--off")
	}
	b.run(func(r result) {
		if r.err != nil {
			b.Emit("error", r.err.Error())
		}
		b.loadList()
	}, args...)
}

// ── Pantalla de destino ─────────────────────────────────────────────────────

func (b *bridge) readScreens() {
	b.info = qml.GetInfo()
	main, fit := b.primaryScreen(), b.fitScreen()
	screens := []any{}
	for i, s := range b.info.Screens {
		screens = append(screens, map[string]any{"name": s.Name, "label": screenLabel(i, s), "primary": s.Primary})
	}
	b.Set(map[string]any{"screens": screens, "screenWidth": main.Width, "screenHeight": main.Height, "fitW": fit.Width, "fitH": fit.Height})
}

func screenLabel(i int, s qml.Screen) string { return fmt.Sprintf("Pantalla %d · %s", i+1, s.Name) }

// primaryScreen es la pantalla principal; decide qué vídeos son «más grandes que la pantalla».
func (b *bridge) primaryScreen() qml.Screen {
	for _, s := range b.info.Screens {
		if s.Primary {
			return s
		}
	}
	return qml.Screen{Width: 1920, Height: 1080}
}

// fitScreen es la pantalla más grande: a ella se ajustan las imágenes.
func (b *bridge) fitScreen() qml.Screen {
	best := b.primaryScreen()
	for _, s := range b.info.Screens {
		if s.Width*s.Height > best.Width*best.Height {
			best = s
		}
	}
	return best
}

func (b *bridge) screenNames() []string {
	var out []string
	for _, s := range b.info.Screens {
		out = append(out, s.Name)
	}
	return out
}

// chosenScreen es la pantalla elegida, aunque haya una sola; "" = todas.
func (b *bridge) chosenScreen() string {
	names := b.screenNames()
	switch {
	case !b.perMonitor || b.target == "*":
		return ""
	case slices.Contains(names, b.target):
		return b.target
	case slices.Contains(names, b.host):
		return b.host
	}
	return b.primaryScreen().Name
}

// resolvedScreen es la pantalla en la que se aplicará. Con una sola se aplica «a todas»: el resultado es el mismo.
func (b *bridge) resolvedScreen() string {
	if len(b.info.Screens) < 2 {
		return ""
	}
	return b.chosenScreen()
}

// showTarget actualiza en la ventana lo que depende de la pantalla de destino.
func (b *bridge) showTarget() {
	current, label := b.currentID, ""
	if id, ok := b.currentByScreen[b.resolvedScreen()]; ok {
		current = id
	}
	if b.perMonitor {
		label = "Todas las pantallas"
		if i := slices.Index(b.screenNames(), b.chosenScreen()); i >= 0 {
			label = screenLabel(i, b.info.Screens[i])
		}
	}
	b.Set(map[string]any{"currentId": current, "targetLabel": label, "screenPicker": b.perMonitor, "videoSupported": b.video})
	b.Emit("statusChanged")
}

// cycleTarget pasa al siguiente destino: cada pantalla y luego «todas» (tecla P del selector).
func (b *bridge) cycleTarget() {
	if !b.perMonitor {
		return
	}
	order := append(b.screenNames(), "*")
	now := b.chosenScreen()
	if now == "" {
		now = "*"
	}
	b.Set(map[string]any{"target": order[(slices.Index(order, now)+1)%len(order)]})
}
