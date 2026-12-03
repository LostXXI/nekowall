// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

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

	"github.com/LostXXI/nekowall/internal/jsonv"
	"github.com/LostXXI/nekowall/internal/qml"
	"github.com/LostXXI/nekowall/internal/sys"
)

// bridge es el estado de la interfaz. Solo se toca desde el hilo principal.
type bridge struct {
	cli            string
	info           qml.Info
	wayland, glass bool

	wallpapers        []any
	loaded, busy      bool
	thumbsRequested   bool
	currentID         string
	currentByScreen   map[string]string
	video, perMonitor bool
	target            string // "" = la pantalla de la ventana, "*" = todas, o el nombre de una
	host              string // pantalla en la que está la ventana

	firstList chan result
}

// result es lo que respondió la CLI.
type result struct {
	out string
	err error
}

func newBridge() *bridge { return &bridge{cli: findCLI(), currentByScreen: map[string]string{}} }

// findCLI: $NEKOWALL_CLI → junto al ejecutable → PATH.
func findCLI() string {
	if p := os.Getenv("NEKOWALL_CLI"); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), "nekowall"); sys.IsFile(p) {
			return p
		}
	}
	return "nekowall"
}

func (b *bridge) call(args ...string) result {
	stdout, stderr, err := sys.Exec(b.cli, args...)
	if sys.ExitedWithError(err) {
		msg := strings.TrimPrefix(strings.TrimSpace(stderr), "error: ")
		if msg == "" {
			msg = "error desconocido"
		}
		return result{stdout, errors.New(msg)}
	}
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
		err = fmt.Errorf("no se encontró la CLI «%s»", b.cli)
	}
	return result{stdout, err}
}

// run llama a la CLI en segundo plano; done recibe la respuesta en el hilo principal.
func (b *bridge) run(done func(result), args ...string) {
	go func() {
		r := b.call(args...)
		qml.Post(func() { done(r) })
	}()
}

// prefetch empieza a leer la lista antes de que Qt esté listo: cuando la ventana existe, ya suele haber llegado.
func (b *bridge) prefetch() {
	b.firstList = make(chan result, 1)
	go func() { b.firstList <- b.call("list", "--json") }()
}

// connect registra las funciones de Bridge y da sus valores iniciales.
func (b *bridge) connect() {
	b.info = qml.GetInfo()
	b.wayland = strings.HasPrefix(b.info.Platform, "wayland")
	b.glass = b.info.Blur
	if v, ok := os.LookupEnv("NEKOWALL_GLASS"); ok { // forzar para pruebas: 0/1
		b.glass = v != "0" && v != ""
	}
	qml.Handle("cursorScreenIndex", func(qml.Args) any { return qml.CursorScreen() })
	qml.Handle("setHostScreen", func(a qml.Args) any { b.host = a.Str(0); b.showTarget(); return nil })
	qml.Handle("setTarget", func(a qml.Args) any { b.target = a.Str(0); b.showTarget(); return nil })
	qml.Handle("cycleTarget", func(qml.Args) any { b.cycleTarget(); return nil })
	qml.Handle("apply", func(a qml.Args) any { b.apply(a.Str(0)); return nil })
	qml.Handle("setFavorite", func(a qml.Args) any { b.setFavorite(a.Str(0), a.Bool(1)); return nil })
	qml.On("screens", func() { b.info = qml.GetInfo(); b.showTarget() })
	qml.On("bridge", func() {
		qml.Set(map[string]any{"wayland": b.wayland, "glass": b.glass, "reducedMotion": reducedMotion()})
		first := b.firstList
		select {
		case r := <-first:
			b.gotList(r)
		default:
			go func() { r := <-first; qml.Post(func() { b.gotList(r) }) }()
		}
		// La ilustración suele estar ya preparada; si hay que crearla, llega después sin retrasar la ventana.
		screens := b.info.Screens
		file, x, y := mascotSettings()
		go func() {
			if url := mascotURL(file, x, y, screens); url != "" {
				qml.Post(func() { qml.Set(map[string]any{"mascotUrl": url}) })
			}
		}()
		b.loadStatus()
	})
}

// reducedMotion: KDE guarda «Velocidad de animación» en kdeglobals; 0 = animaciones desactivadas.
func reducedMotion() bool {
	if v, ok := os.LookupEnv("NEKOWALL_REDUCED_MOTION"); ok {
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

// ── Biblioteca ──────────────────────────────────────────────────────────────

func (b *bridge) loadList() { b.run(b.gotList, "list", "--json") }

func (b *bridge) gotList(r result) {
	if r.err != nil {
		qml.Emit("error", r.err.Error())
		return
	}
	v, _ := jsonv.Parse([]byte(r.out))
	fresh, _ := v.Any.([]any)
	// Sin cambios no se redibuja nada: así el selector no parpadea al aplicar un fondo, que también escribe en la
	// biblioteca.
	if !b.loaded || !reflect.DeepEqual(fresh, b.wallpapers) {
		b.wallpapers, b.loaded = fresh, true
		b.thumbsRequested = false // lo nuevo puede necesitar miniatura
		qml.Emit("wallpapersAboutToChange")
		qml.Set(map[string]any{"loaded": true})
		qml.Set(map[string]any{"wallpapers": append([]any{}, fresh...)})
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

func (b *bridge) loadStatus() {
	b.run(func(r result) {
		if r.err != nil {
			qml.Emit("error", r.err.Error())
			return
		}
		o, _ := jsonv.Parse([]byte(r.out))
		b.video = o.Get("capabilities", "video").BoolOr(false)
		b.perMonitor = o.Get("capabilities", "per_monitor").BoolOr(false)
		b.currentID = o.Get("current", "id").StrOr("")
		b.currentByScreen = map[string]string{}
		for _, m := range o.Get("monitors").List() {
			b.currentByScreen[m.Get("name").StrOr("")] = m.Get("current", "id").StrOr("")
		}
		b.showTarget()
	}, "status", "--json")
}

func (b *bridge) setBusy(on bool) {
	b.busy = on
	qml.Set(map[string]any{"busy": on})
}

func (b *bridge) apply(id string) {
	if b.busy || id == "" {
		return
	}
	b.setBusy(true)
	screen := b.resolvedScreen()
	args := []string{"apply", id}
	if screen != "" {
		args = append(args, "--monitor", screen)
	}
	b.run(func(r result) {
		b.setBusy(false)
		if r.err != nil {
			qml.Emit("applied", false, id, r.err.Error())
			return
		}
		if screen == "" {
			b.currentID = id
			clear(b.currentByScreen) // todas las pantallas con el mismo
		} else {
			b.currentByScreen[screen] = id
		}
		b.showTarget()
		qml.Emit("applied", true, id, "")
	}, args...)
}

func (b *bridge) setFavorite(id string, on bool) {
	args := []string{"favorite", id}
	if !on {
		args = append(args, "--off")
	}
	b.run(func(r result) {
		if r.err != nil {
			qml.Emit("error", r.err.Error())
		}
		b.loadList()
	}, args...)
}

// ── Pantalla de destino ─────────────────────────────────────────────────────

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
	for _, s := range b.info.Screens {
		if s.Primary {
			return s.Name
		}
	}
	return ""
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
			label = fmt.Sprintf("Pantalla %d · %s", i+1, b.info.Screens[i].Name)
		}
	}
	qml.Set(map[string]any{"currentId": current, "targetLabel": label, "screenPicker": b.perMonitor, "videoSupported": b.video})
	qml.Emit("statusChanged")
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
	qml.Set(map[string]any{"target": order[(slices.Index(order, now)+1)%len(order)]})
}
