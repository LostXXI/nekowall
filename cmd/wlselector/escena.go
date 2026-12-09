// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/png"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/LostXXI/wlselector/internal/audio"
	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/core"
	"github.com/LostXXI/wlselector/internal/gpu"
	"github.com/LostXXI/wlselector/internal/media"
	"github.com/LostXXI/wlselector/internal/plasma"
	"github.com/LostXXI/wlselector/internal/scene"
	"github.com/LostXXI/wlselector/internal/steam"
	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/wl"
	"github.com/LostXXI/wlselector/internal/xwin"
)

// `wlselector scene props|set|reset|frame`: las propiedades de una escena de Wallpaper Engine (las opciones que deja
// cambiar su autor) y un fotograma para la vista previa. La escena se indica con su carpeta, su id de la biblioteca o
// su número del Workshop.

func (a *app) cmdScene(o options) error {
	args := o.args()
	if len(args) > 0 && args[0] == "settings" {
		return a.sceneSettingsCmd(o)
	}
	if len(args) < 2 {
		return errors.New("uso: wlselector scene props|set|reset|frame <escena> …")
	}
	dir, err := a.sceneDir(args[1])
	if err != nil {
		return err
	}
	key := sceneKey(dir)
	switch args[0] {
	case "props":
		return a.sceneProps(dir, key)
	case "set":
		props, err := sceneOptions(dir)
		if err != nil {
			return err
		}
		user := loadSceneValues(key)
		if o.has("--replace") { // solo quedan las que se dan (las demás, como las dejó el autor)
			user = scene.Values{}
		}
		for _, kv := range args[2:] {
			name, value, ok := strings.Cut(kv, "=")
			if !ok {
				return fmt.Errorf("«%s»: escribe nombre=valor", kv)
			}
			p, found := findProperty(props, name)
			if !found {
				return fmt.Errorf("la escena no tiene la propiedad «%s»", name)
			}
			v, err := p.Parse(value)
			if err != nil {
				return err
			}
			user[name] = v
		}
		if err := saveSceneValues(key, user); err != nil {
			return err
		}
		return a.sceneProps(dir, key)
	case "reset":
		user := loadSceneValues(key)
		if len(args) == 2 {
			clear(user)
		}
		for _, name := range args[2:] {
			delete(user, name)
		}
		if err := saveSceneValues(key, user); err != nil {
			return err
		}
		return a.sceneProps(dir, key)
	case "frame":
		return a.sceneFrame(dir, key, o)
	}
	return fmt.Errorf("«%s» no es una orden de scene (props, set, reset, frame)", args[0])
}

// sceneDir encuentra la carpeta de la escena: una carpeta (o su project.json), un fondo de la biblioteca o un número
// del Workshop que ya esté en el equipo.
func (a *app) sceneDir(arg string) (string, error) {
	if st, err := os.Stat(arg); err == nil {
		dir := arg
		if !st.IsDir() {
			dir = filepath.Dir(arg)
		}
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
		if sys.IsFile(filepath.Join(dir, "project.json")) {
			return dir, nil
		}
		return "", fmt.Errorf("%s no es la carpeta de una escena (falta project.json)", arg)
	}
	if e, err := a.Library.Get(arg); err == nil && e != nil && filepath.Base(e.Path) == "project.json" {
		return filepath.Dir(e.Path), nil
	}
	if _, err := strconv.ParseUint(arg, 10, 64); err == nil {
		if dir := steam.LocalDir(arg); dir != "" {
			return dir, nil
		}
	}
	return "", fmt.Errorf("no encuentro la escena «%s» (una carpeta, un fondo de la biblioteca o un número del Workshop)", arg)
}

// sceneKey identifica la escena para guardar sus valores: su número del Workshop (sigue igual aunque se mueva la
// carpeta) o, si no tiene, su ruta.
func sceneKey(dir string) string {
	var p struct {
		WorkshopID any `json:"workshopid"`
	}
	if b, err := os.ReadFile(filepath.Join(dir, "project.json")); err == nil {
		json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &p)
	}
	switch id := p.WorkshopID.(type) {
	case string:
		if id != "" {
			return id
		}
	case float64:
		return strconv.FormatFloat(id, 'f', 0, 64)
	}
	return backend.IDForPath(dir)
}

func sceneValuesFile(key string) string {
	return filepath.Join(sys.ConfigDir(), "escenas", key+".json")
}

// sceneStorageFile es donde los scripts de la escena guardan lo suyo (localStorage): botones pulsados, capas
// arrastradas…
func sceneStorageFile(key string) string {
	return filepath.Join(sys.DataDir(), "escenas", key+".almacen.json")
}

// loadSceneValues son los valores que eligió el usuario (vacío si no cambió nada). Las opciones propias se llamaban
// «nekowall_…» cuando el programa se llamaba NekoWall: se leen con su nombre de ahora.
func loadSceneValues(key string) scene.Values {
	v := scene.Values{}
	if b, err := os.ReadFile(sceneValuesFile(key)); err == nil {
		json.Unmarshal(b, &v)
	}
	for k, val := range v {
		if rest, ok := strings.CutPrefix(k, sys.LegacyName+"_"); ok {
			if _, has := v[sys.Name+"_"+rest]; !has {
				v[sys.Name+"_"+rest] = val
			}
			delete(v, k)
		}
	}
	return v
}

func saveSceneValues(key string, v scene.Values) error {
	f := sceneValuesFile(key)
	if len(v) == 0 {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return os.WriteFile(f, append(b, '\n'), 0o644)
}

func findProperty(props []scene.Property, name string) (scene.Property, bool) {
	for _, p := range props {
		if p.Name == name && p.Editable() {
			return p, true
		}
	}
	return scene.Property{}, false
}

// sceneProps muestra las propiedades con sus valores (los del usuario o, si no los cambió, los del autor).
func (a *app) sceneProps(dir, key string) error {
	props, err := sceneOptions(dir)
	if err != nil {
		return err
	}
	user := loadSceneValues(key)
	vals := scene.Merge(props, user)
	var missing []string
	width, height := 1920.0, 1080.0
	if we := steam.EngineAssets(); we != "" {
		if s, err := scene.LoadWith(dir, we, user); err == nil {
			missing, width, height = s.Missing, s.Width, s.Height
			s.Close()
		}
	}
	if a.json {
		list := []any{}
		for _, p := range props {
			_, changed := user[p.Name]
			list = append(list, map[string]any{"name": p.Name, "type": p.Type, "label": p.Label, "default": p.Value,
				"value": vals[p.Name], "changed": changed, "editable": p.Editable(), "shown": p.Shown(vals), "condition": p.Condition,
				"min": p.Min, "max": p.Max, "step": p.Step, "precision": p.Precision, "options": p.Options})
		}
		if missing == nil {
			missing = []string{}
		}
		printJSON(map[string]any{"key": key, "dir": dir, "title": sceneTitle(dir), "properties": list, "missing": missing,
			"engine": steam.EngineAssets() != "", "width": width, "height": height})
		return nil
	}
	fmt.Println("Escena:", sceneTitle(dir))
	if len(props) == 0 {
		fmt.Println("No tiene opciones.")
	}
	for _, p := range props {
		if !p.Shown(vals) {
			continue
		}
		switch {
		case p.Type == "group":
			fmt.Printf("\n%s\n", p.Label)
		case !p.Editable():
			if p.Type != "text" {
				fmt.Printf("  %s (%s: aún no se puede cambiar)\n", p.Label, p.Type)
			}
		default:
			mark := ""
			if _, ok := user[p.Name]; ok {
				mark = "  (cambiado)"
			}
			fmt.Printf("  %-22s %-10s %s%s\n", p.Name, p.Type, describeValue(p, vals[p.Name]), mark)
		}
	}
	if len(missing) > 0 {
		fmt.Println("\nAún no se dibujan:", strings.Join(missing, ", "))
	}
	return nil
}

// describeValue escribe el valor para la terminal, con lo que admite («1–10», las opciones).
func describeValue(p scene.Property, v any) string {
	switch p.Type {
	case "slider":
		return fmt.Sprintf("%v  (%v–%v)", v, p.Min, p.Max)
	case "combo":
		var opts []string
		cur := fmt.Sprint(v)
		for _, o := range p.Options {
			if o.Value == cur {
				opts = append(opts, "["+o.Label+"]")
			} else {
				opts = append(opts, o.Label)
			}
		}
		return strings.Join(opts, " · ")
	case "bool":
		if v == true {
			return "on"
		}
		return "off"
	}
	return fmt.Sprintf("%v", v)
}

func sceneTitle(dir string) string {
	if p, err := steam.ReadProject(dir); err == nil && p.Title != "" {
		return p.Title
	}
	return filepath.Base(dir)
}

// sceneFrame dibuja un fotograma en un PNG: --out archivo, --size 640x360, --time segundos y --set nombre=valor (para
// la vista previa: valores que aún no se guardan).
func (a *app) sceneFrame(dir, key string, o options) error {
	out, ok := o.value("--out")
	if !ok || out == "" {
		return errors.New("falta --out archivo.png")
	}
	w, h := 640, 360
	if s, ok := o.value("--size"); ok {
		if _, err := fmt.Sscanf(s, "%dx%d", &w, &h); err != nil || w <= 0 || h <= 0 || w > 7680 || h > 4320 {
			return fmt.Errorf("--size espera ANCHOxALTO, no «%s»", s)
		}
	}
	at := 1.5
	if t, err := o.number("--time"); err != nil {
		return err
	} else if t != nil {
		at = *t
	}
	we := steam.EngineAssets()
	if we == "" {
		return errNeedEngine
	}
	user := loadSceneValues(key)
	props, _ := sceneOptions(dir)
	for i, arg := range o {
		if arg != "--set" || i+1 >= len(o) {
			continue
		}
		name, value, _ := strings.Cut(o[i+1], "=")
		if p, found := findProperty(props, name); found {
			if v, err := p.Parse(value); err == nil {
				user[name] = v
			}
		}
	}
	s, err := scene.LoadWith(dir, we, user)
	if err != nil {
		return err
	}
	defer s.Close()
	s.SetCamera(sceneCameraZoom(user, loadSceneSettings())) // con el ratón en el centro: lo que deja ver la ampliación
	pix, err := s.Still(scene.Options{Width: w, Height: h}, at)
	if err != nil {
		return err
	}
	img := &image.NRGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	tmp := out + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, out)
}

// ── Ponerla en el escritorio ────────────────────────────────────────────────

// sceneRenderVersion cambia cuando cambia cómo se graban las escenas: los bucles de antes se vuelven a grabar.
const sceneRenderVersion = "4" // 2: modos de mezcla de color; 3: textos, scripts, shaders relajados, efectos animados y zoom; 4: modelos 3D y luces

// Duración del bucle de las escenas y del fundido entre su final y su principio.
const (
	sceneSeconds = 30
	sceneFade    = 2
)

// sceneVideo es el vídeo que se pone en el escritorio para la escena (su project.json): su bucle de 30 s dibujado con
// las opciones elegidas, a la altura de la pantalla más alta. Se graba una vez por cada combinación de opciones; si ya
// existe, se usa tal cual.
func (a *app) sceneVideo(path string) (string, error) {
	dir := filepath.Dir(path)
	we := steam.EngineAssets()
	if we == "" {
		return "", errNeedEngine
	}
	sc, err := scene.LoadWith(dir, we, loadSceneValues(sceneKey(dir)))
	if err != nil {
		return "", fmt.Errorf("no se pudo leer la escena: %w", err)
	}
	defer sc.Close()
	h := 0
	for _, m := range a.Backend.Monitors() {
		h = max(h, m.Height)
	}
	if h <= 0 {
		h = 1080
	}
	h, fps := min(h, 2160), 30
	if gpu.Old() {
		h, fps = min(h, gpu.MaxHeight), min(fps, gpu.MaxFps)
	}
	h &^= 1
	w := int(float64(h)*sc.Width/sc.Height) &^ 1
	info := hardware()
	target := info.Target("auto", "", 8, true)
	codec := append(encoderArgs(target, !info.HWDecodes(target, 8)), "-pix_fmt", "yuv420p")

	sum := fnv.New64a()
	vals, _ := json.Marshal(sc.Values) // las claves salen ordenadas: el mismo resumen para las mismas opciones
	fmt.Fprintf(sum, "%s|%s|%dx%d@%d|%s", sceneRenderVersion, vals, w, h, fps, strings.Join(codec, " "))
	for _, f := range []string{backend.SceneFile, "scene.pkg", "scene.json"} {
		if st, err := os.Stat(filepath.Join(dir, f)); err == nil {
			fmt.Fprintf(sum, "|%s:%d:%d", f, st.Size(), st.ModTime().UnixNano())
		}
	}
	out := core.SceneVideoPath(path, fmt.Sprintf("%016x", sum.Sum64()))
	if sys.NotEmpty(out) {
		return out, nil
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return "", err
	}
	tmp := filepath.Join(filepath.Dir(out), ".grabando-"+filepath.Base(out))
	defer os.Remove(tmp)
	if a.progress {
		wholeBar.report(0)
	} else if !a.json {
		fmt.Fprintf(os.Stderr, "Dibujando «%s» con sus opciones (%d×%d, %d s en bucle; solo la primera vez)…\n", sceneTitle(dir), w, h, sceneSeconds)
	}
	last := -1
	err = sc.Encode(context.Background(), scene.Options{Width: w, Height: h, FPS: fps, Seconds: sceneSeconds, Fade: sceneFade},
		tmp, codec, func(f float64) {
			if pct := int(f * 99); a.progress && pct != last {
				last = pct
				wholeBar.report(pct)
			}
		})
	if err != nil {
		return "", err
	}
	return out, os.Rename(tmp, out)
}

// ── En vivo ─────────────────────────────────────────────────────────────────

// liveScene es `wlselector _scene <escena> --shm archivo --size ANCHOxALTO [--fps N]`: dibuja la escena en vivo en esa
// memoria compartida (la lanza quien la muestra, p. ej. el complemento de fondo de Plasma) hasta que la cierren o el
// lector desaparezca. Con `--fifo tubería [--at X,Y]` la escribe en vídeo y4m para mpv (X11 y Wayland, ver
// internal/livefeed); --at es dónde está la pantalla, para el ratón en X11.
func liveScene(o options) error {
	args := o.args()
	if len(args) < 1 {
		return errors.New("uso: wlselector _scene <escena> (--shm archivo | --fifo tubería) --size ANCHOxALTO [--fps N]")
	}
	path := args[0]
	dir := path
	if filepath.Base(path) == backend.SceneFile {
		dir = filepath.Dir(path)
	}
	out, _ := o.value("--shm")
	fifo, _ := o.value("--fifo")
	if out == "" && fifo == "" {
		return errors.New("falta --shm o --fifo")
	}
	settings := loadSceneSettings()
	w, h := 1920, 1080
	if s, ok := o.value("--size"); ok {
		if _, err := fmt.Sscanf(s, "%dx%d", &w, &h); err != nil || w <= 0 || h <= 0 || w > 7680 || h > 4320 {
			return fmt.Errorf("--size espera ANCHOxALTO, no «%s»", s)
		}
	}
	fps, err := o.integer("--fps", settings.FPS)
	if err != nil {
		return err
	}
	fps = max(1, min(fps, 144))
	screenW, screenH := w, h
	quality := settings.Quality
	if q, err := o.number("--quality"); err == nil && q != nil {
		quality = *q
	}
	if quality > 0 && quality < 1 { // dibujar más pequeño y ampliar
		w, h = max(2, int(float64(w)*quality)), max(2, int(float64(h)*quality))
	}
	w, h = w&^1, h&^1
	if fifo != "" {
		return fifoScene(path, dir, fifo, w, h, fps, screenW, screenH, o)
	}
	shm, err := scene.CreateShm(out, w, h)
	if err != nil {
		return err
	}
	defer shm.Close()
	fail := func(err error) error { shm.SetStatus(2, fps, err.Error()); time.Sleep(30 * time.Second); return err }
	we := steam.EngineAssets()
	if we == "" {
		return fail(errNeedEngine)
	}
	sc, err := scene.LoadWith(dir, we, loadSceneValues(sceneKey(dir)))
	if err != nil {
		return fail(fmt.Errorf("no se pudo leer la escena: %w", err))
	}
	defer sc.Close()
	sc.Storage = sceneStorageFile(sceneKey(dir))
	if settings.Sound {
		a := audio.New()
		defer a.Close()
		sc.Sound = a
	}
	defer sceneSounds(sc)()
	defer sceneMedia(sc, settings.Media)()
	defer sceneCamera(sc, sceneKey(dir))()
	stop := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() { <-sig; close(stop) }()
	return sc.RunLive(shm, fps, stop)
}

// sceneSounds hace sonar la música y los sonidos que trae la escena con el sonido y el volumen de los vídeos (los de
// Ajustes; apagado de serie), al día mientras se ve. Devuelve con qué pararlos. Sin mpv, la escena no suena.
func sceneSounds(sc *scene.Scene) func() {
	load, _, _, ok := videoSettings(detectBackend())
	if !sc.HasSounds() || !ok {
		return func() {}
	}
	p := audio.NewPlayer()
	if !p.Available() {
		p.Close()
		return func() {}
	}
	sc.Player = p
	apply := func() { s := load(); p.SetLevel(s.Sound, s.Volume) }
	apply()
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				apply()
			}
		}
	}()
	return func() { close(done); p.Close() }
}

// sceneMedia sigue lo que suena en los reproductores del escritorio (MPRIS) si la escena lo usa y no se apagó en
// Ajustes; las portadas, solo si las muestra o usa sus colores. Devuelve con qué dejar de seguirlo.
func sceneMedia(sc *scene.Scene, on bool) func() {
	uses, art := sc.UsesMedia()
	if !on || !uses {
		return func() {}
	}
	w := media.Watch(art)
	sc.Media = w
	return w.Close
}

// fifoScene dibuja la escena en vivo en la tubería que lee mpv. Sin manejar SIGTERM: puede estar esperando a que mpv
// lea (en pausa) y así se cierra en el acto.
func fifoScene(path, dir, fifo string, w, h, fps, screenW, screenH int, o options) error {
	we := steam.EngineAssets()
	if we == "" {
		return errNeedEngine
	}
	sc, err := scene.LoadWith(dir, we, loadSceneValues(sceneKey(dir)))
	if err != nil {
		return fmt.Errorf("no se pudo leer la escena %s: %w", path, err)
	}
	defer sc.Close()
	sc.Storage = sceneStorageFile(sceneKey(dir))
	settings := loadSceneSettings()
	if settings.Sound {
		a := audio.New()
		defer a.Close()
		sc.Sound = a
	}
	defer sceneSounds(sc)()
	defer sceneMedia(sc, settings.Media)()
	defer sceneCamera(sc, sceneKey(dir))()
	var mouse func() scene.Pointer
	var reader func()
	if layer, ok := o.value("--layer"); ok && os.Getenv("WAYLAND_DISPLAY") != "" {
		// Wayland: una capa transparente sobre el fondo recibe el ratón (ver internal/wl). Se crea un segundo después
		// de que mpv abra la tubería, y otra vez si se reinicia: así queda encima de la capa del vídeo (en algunos
		// compositores, como Wayfire, la de encima se queda el ratón aunque la del vídeo no lo quiera).
		output, _ := o.value("--output")
		l := uint32(wl.LayerBackground)
		if layer == "bottom" {
			l = wl.LayerBottom
		}
		var p *wl.Pointer
		var due time.Time
		tries := 0
		defer func() { p.Close() }()
		reader = func() {
			p.Close()
			p, due, tries = nil, time.Now().Add(time.Second), 0
		}
		mouse = func() scene.Pointer {
			if p != nil && p.Err() == nil {
				x, y, over := p.At()
				down, presses := p.Button()
				return scene.Pointer{X: x, Y: y, In: over, Free: over, Down: down, Presses: presses}
			}
			if due.IsZero() || time.Now().Before(due) || tries >= 3 {
				return scene.Pointer{}
			}
			p.Close()
			var err error
			if p, err = wl.Watch(output, l); err != nil {
				fmt.Fprintln(os.Stderr, "wlselector: la escena va sin ratón:", err)
				p = nil
			}
			tries++
			due = time.Now().Add(5 * time.Second) // si se corta, se reintenta (pocas veces)
			return scene.Pointer{}
		}
	} else if at, ok := o.value("--at"); ok && os.Getenv("WAYLAND_DISPLAY") == "" {
		var mx, my int
		if _, err := fmt.Sscanf(at, "%d,%d", &mx, &my); err == nil {
			p := xwin.NewPointer()
			defer p.Close()
			mouse = func() scene.Pointer {
				st, ok := p.State()
				fx, fy := float64(st.X-mx)/float64(screenW), float64(st.Y-my)/float64(screenH)
				in := ok && fx >= 0 && fx <= 1 && fy >= 0 && fy <= 1
				return scene.Pointer{X: fx, Y: fy, In: in, Free: in && st.Desktop, Down: st.Down}
			}
		}
	}
	// Si nadie la lee en medio minuto (mpv se cerró sin avisar), se acaba.
	return sc.RunFifo(fifo, w, h, fps, 30*time.Second, mouse, reader, nil)
}

// ── Ajustes generales de las escenas ────────────────────────────────────────

// sceneSettings son los ajustes de todas las escenas: en vivo (si el escritorio sabe) o su bucle grabado, ritmo y
// calidad (dibujar más pequeño y ampliar: gasta menos).
type sceneSettings struct {
	Live    bool    `json:"live"`
	FPS     int     `json:"fps"`
	Quality float64 `json:"quality"`
	Sound   bool    `json:"sound"` // lo que reacciona a la música escucha lo que suena (internal/audio)
	// Media: las escenas con «integración multimedia» saben qué suena en los reproductores (internal/media)
	Media bool `json:"media"`
	// Camera: la cámara sigue al ratón (en vivo), con la escena ampliada CameraZoom % (ver camara.go)
	Camera     bool `json:"camera"`
	CameraZoom int  `json:"cameraZoom"`
}

func sceneSettingsFile() string { return filepath.Join(sys.ConfigDir(), "escenas", "ajustes.json") }

func loadSceneSettings() sceneSettings {
	s := sceneSettings{Live: true, FPS: 30, Quality: 1, Sound: true, Media: true, CameraZoom: cameraZoomDefault}
	if b, err := os.ReadFile(sceneSettingsFile()); err == nil {
		json.Unmarshal(b, &s)
	}
	s.FPS = max(5, min(s.FPS, 144))
	if s.CameraZoom < cameraZoomMin || s.CameraZoom > cameraZoomMax {
		s.CameraZoom = cameraZoomDefault
	}
	if s.Quality < 0.25 || s.Quality > 1 {
		s.Quality = 1
	}
	return s
}

// sceneLive dice si las escenas van en vivo (y deja el ritmo y la calidad para el escritorio). Con una gráfica
// antigua, siempre el bucle grabado: dibujar en vivo la ahogaría.
func (a *app) sceneLive() bool {
	s := loadSceneSettings()
	plasma.SceneSettings.FPS, plasma.SceneSettings.Quality = s.FPS, s.Quality
	return s.Live && !gpu.Old()
}

// sceneSettingsCmd es `wlselector scene settings [--live on|off] [--fps N] [--quality 0.25-1] [--sound on|off]
// [--media on|off] [--camera on|off] [--camera-zoom 105-130]`.
func (a *app) sceneSettingsCmd(o options) error {
	s := loadSceneSettings()
	changed := false
	if v, ok := o.value("--live"); ok {
		if v != "on" && v != "off" {
			return errors.New("--live espera on u off")
		}
		s.Live, changed = v == "on", true
	}
	if v, ok := o.value("--sound"); ok {
		if v != "on" && v != "off" {
			return errors.New("--sound espera on u off")
		}
		s.Sound, changed = v == "on", true
	}
	if v, ok := o.value("--media"); ok {
		if v != "on" && v != "off" {
			return errors.New("--media espera on u off")
		}
		s.Media, changed = v == "on", true
	}
	if v, ok := o.value("--camera"); ok {
		if v != "on" && v != "off" {
			return errors.New("--camera espera on u off")
		}
		s.Camera, changed = v == "on", true
	}
	if _, ok := o.value("--camera-zoom"); ok {
		n, err := o.integer("--camera-zoom", cameraZoomDefault)
		if err != nil || n < cameraZoomMin || n > cameraZoomMax {
			return fmt.Errorf("--camera-zoom espera un número de %d a %d", cameraZoomMin, cameraZoomMax)
		}
		s.CameraZoom, changed = n, true
	}
	if _, ok := o.value("--fps"); ok {
		n, err := o.integer("--fps", 30)
		if err != nil || n < 5 || n > 144 {
			return errors.New("--fps espera un número de 5 a 144")
		}
		s.FPS, changed = n, true
	}
	if q, err := o.number("--quality"); err != nil || q != nil && (*q < 0.25 || *q > 1) {
		return errors.New("--quality espera un número de 0.25 a 1")
	} else if q != nil {
		s.Quality, changed = *q, true
	}
	if changed {
		if err := os.MkdirAll(filepath.Dir(sceneSettingsFile()), 0o755); err != nil {
			return err
		}
		b, _ := json.MarshalIndent(s, "", "  ")
		if err := os.WriteFile(sceneSettingsFile(), append(b, '\n'), 0o644); err != nil {
			return err
		}
	}
	_, canLive := a.Backend.(backend.LiveScener)
	live := canLive && a.Backend.(backend.LiveScener).LiveScenes()
	if a.json {
		printJSON(map[string]any{"live": s.Live, "fps": s.FPS, "quality": s.Quality, "sound": s.Sound, "media": s.Media, "desktopLive": live,
			"oldGpu": gpu.Old(), "camera": s.Camera, "cameraZoom": s.CameraZoom})
		return nil
	}
	mode := "bucle grabado de 30 s"
	switch {
	case s.Live && live && !gpu.Old():
		mode = "en vivo"
	case s.Live && gpu.Old():
		mode += " (gráfica antigua)"
	case s.Live:
		mode += " (este escritorio aún no las muestra en vivo)"
	}
	sound := "reaccionan al sonido"
	if !s.Sound {
		sound = "sin sonido"
	}
	music := "saben qué suena en los reproductores"
	if !s.Media {
		music = "sin saber qué suena"
	}
	cam := "cámara quieta"
	if s.Camera {
		cam = fmt.Sprintf("la cámara sigue al ratón (%d %%)", s.CameraZoom)
	}
	fmt.Printf("Escenas: %s · %d fps · calidad %.0f %% · %s · %s · %s\n", mode, s.FPS, s.Quality*100, sound, music, cam)
	return nil
}
