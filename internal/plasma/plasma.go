// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package plasma pone los fondos en KDE Plasma (Wayland).
//
// Imágenes: `plasma-apply-wallpaperimage` (plasma-workspace). Validado en Plasma 6.7.5.
// Vídeo: plugin «Smart Video Wallpaper Reborn», configurado enviando un script a
// `org.kde.plasmashell /PlasmaShell evaluateScript` (con gdbus). El formato de `VideoUrls` se copió de lo que
// Plasma escribió realmente.
//
// Varias pantallas: Plasma tiene un escritorio (contenedor) por pantalla. El script elige el de la pantalla
// pedida comparando `screenGeometry(d.screen)` con la posición que da `kscreen-doctor -j` (comprobado en
// Plasma 6.7.5 con dos pantallas reales).
package plasma

import (
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/sys"
)

const (
	VideoPlugin = "luisbocanegra.smart.video.wallpaper.reborn"
	ScenePlugin = "org.wlselector.escena" // el fondo propio de WLSelector para las escenas en vivo (packaging/plasma-escena)
	// LegacyScenePlugin es el de cuando se llamaba NekoWall: se reconoce, y se quita cuando ya no lo usa nadie.
	LegacyScenePlugin = "org.nekowall.escena"
	imagePlugin       = "org.kde.image"
	applyTool         = "plasma-apply-wallpaperimage"
)

// Backend es el escritorio KDE Plasma.
type Backend struct {
	run sys.Runner
	// configPath es el archivo donde Plasma guarda la configuración de applets y fondos.
	configPath string
	// pluginDirs son las carpetas donde buscar plugins de fondo instalados.
	pluginDirs []string
}

func New() *Backend {
	// los del sistema y los del usuario (~/.local/share, o $XDG_DATA_HOME: donde los busca Plasma)
	dirs := []string{"/usr/share/plasma/wallpapers", filepath.Join(sys.DataHome(), "plasma", "wallpapers")}
	return &Backend{sys.Exec, filepath.Join(sys.ConfigHome(), "plasma-org.kde.plasma.desktop-appletsrc"), dirs}
}

// IsCurrentDesktop mira XDG_CURRENT_DESKTOP; lo que se puede hacer de verdad se comprueba al aplicar.
func IsCurrentDesktop() bool { return sys.CurrentDesktopIs("KDE") }

func (b *Backend) Name() string { return "plasma" }

func (b *Backend) VideoPluginInstalled() bool {
	for _, d := range b.pluginDirs {
		if sys.IsDir(filepath.Join(d, VideoPlugin)) {
			return true
		}
	}
	return false
}

// ScenePluginInstalled dice si está el fondo «WLSelector · Escena» con su módulo compilado.
func (b *Backend) ScenePluginInstalled() bool {
	for _, d := range b.pluginDirs {
		if sys.IsFile(filepath.Join(d, ScenePlugin, "contents", "ui", "escena", "libwlselectorescena.so")) {
			return true
		}
	}
	return false
}

// LiveScenes: Plasma muestra las escenas en vivo con su fondo propio, si está instalado o lo traen los programas
// (versión portable: se copia al poner la escena).
func (b *Backend) LiveScenes() bool { return b.ScenePluginInstalled() || bundledScenePlugin() != "" }

func (b *Backend) Capabilities() backend.Capabilities {
	return backend.Capabilities{Static: true, Video: b.VideoPluginInstalled(), PerMonitor: true}
}

// call ejecuta un programa y traduce los fallos a errores comprensibles. label es cómo llamarlo en el error.
func (b *Backend) call(label, program string, args ...string) (string, error) {
	stdout, stderr, err := b.run(program, args...)
	if err == nil {
		return stdout, nil
	}
	if errors.Is(err, exec.ErrNotFound) {
		return "", backend.ErrUnavailable("no se encontró `%s` (¿instalado y en PATH?)", program)
	}
	if !sys.ExitedWithError(err) {
		return "", fmt.Errorf("error de E/S: %w", err)
	}
	var parts []string
	for _, s := range []string{stderr, stdout} {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	detail := strings.Join(parts, " | ")
	// Un plasmashell colgado o ausente no expone /PlasmaShell (visto en un equipo real).
	for _, dead := range []string{"UnknownObject", "ServiceUnknown", "NameHasNoOwner", "Timeout"} {
		if strings.Contains(detail, dead) {
			return "", backend.ErrUnavailable("plasmashell no responde por D-Bus (¿colgado o no iniciado?)")
		}
	}
	if detail == "" {
		detail = "sin salida; comprueba que plasmashell responde"
	}
	return "", backend.ErrCommand(label, detail)
}

// evaluate ejecuta un script de Plasma y devuelve lo que imprimió (`print`).
func (b *Backend) evaluate(script string) (string, error) {
	return b.call("gdbus … evaluateScript", "gdbus", "call", "--session", "--timeout", "5",
		"--dest", "org.kde.plasmashell", "--object-path", "/PlasmaShell",
		"--method", "org.kde.PlasmaShell.evaluateScript", script)
}

// Monitors son las pantallas encendidas según `kscreen-doctor -j` (tamaño lógico: modo ÷ escala, girado si toca).
func (b *Backend) Monitors() []backend.Monitor {
	out, _, _ := b.run("kscreen-doctor", "-j")
	return parseKscreen(out)
}

func (b *Backend) Apply(w *backend.Wallpaper, monitor string) error {
	err := b.apply(w, monitor)
	if err == nil {
		b.dropLegacyScenePlugin()
	}
	return err
}

func (b *Backend) apply(w *backend.Wallpaper, monitor string) error {
	if !sys.IsFile(w.Path) {
		return backend.ErrNotFound(w.Path)
	}
	if w.Kind == backend.Video && !b.VideoPluginInstalled() {
		return backend.ErrUnsupported("falta el plugin de vídeo `%s` (Smart Video Wallpaper Reborn)", VideoPlugin)
	}
	if w.Kind == backend.Scene {
		if err := b.ensureScenePlugin(); err != nil {
			return fmt.Errorf("no se pudo copiar el fondo «WLSelector · Escena»: %w", err)
		}
		if !b.ScenePluginInstalled() {
			return backend.ErrUnsupported("falta el fondo «WLSelector · Escena» (%s)", ScenePlugin)
		}
	}
	if monitor != "" {
		return b.applyOn(w, monitor)
	}
	switch w.Kind {
	case backend.Video:
		_, err := b.evaluate(allDesktops(videoBody(w.Path)))
		return err
	case backend.Scene:
		_, err := b.evaluate(allDesktops(b.sceneBody(w.Path)))
		return err
	}
	_, err := b.call(applyTool+" "+w.Path, applyTool, w.Path)
	return err
}

// applyOn aplica en UNA pantalla: el script cambia solo el escritorio cuya geometría empieza en la posición de
// esa pantalla, y avisa si no encontró ninguno.
func (b *Backend) applyOn(w *backend.Wallpaper, name string) error {
	mons := b.Monitors()
	m := backend.Find(mons, name)
	if m == nil {
		list := strings.Join(backend.Names(mons), ", ")
		if list == "" {
			list = "ninguna detectada; ¿está kscreen-doctor?"
		}
		return backend.ErrUnsupported("no hay ninguna pantalla «%s» (hay: %s)", name, list)
	}
	body := imageBody(w.Path)
	switch w.Kind {
	case backend.Video:
		body = videoBody(w.Path)
	case backend.Scene:
		body = b.sceneBody(w.Path)
	}
	out, err := b.evaluate(fmt.Sprintf(`var n = 0; var ds = desktops();
for (var i = 0; i < ds.length; i++) {
  var d = ds[i];
  if (d.screen < 0) continue;
  var g = screenGeometry(d.screen);
  if (g.x != %d || g.y != %d) continue;
  %s
  n++;
}
print('aplicados=' + n);`, m.X, m.Y, body))
	if err != nil {
		return err
	}
	if strings.Contains(out, "aplicados=0") {
		return backend.ErrCommand("evaluateScript", "Plasma no tiene ningún escritorio en la pantalla "+name)
	}
	return nil
}

func (b *Backend) Current(monitor string) (*backend.Wallpaper, error) {
	// Número de pantalla de Plasma = prioridad − 1 (la lista ya viene ordenada por prioridad).
	screen := -1
	if monitor != "" {
		for i, m := range b.Monitors() {
			if m.Name == monitor {
				screen = i
				break
			}
		}
	}
	text, err := os.ReadFile(b.configPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("error de E/S: %w", err)
	}
	return parseCurrent(string(text), screen), nil
}

// PauseSettings lee las opciones de pausa del primer escritorio; lo que falte toma el valor por defecto.
func (b *Backend) PauseSettings() pause.Settings { return parsePause(sys.ReadText(b.configPath)) }

// SetPauseSettings escribe las opciones de pausa en todos los escritorios. Plasma las aplica al momento.
func (b *Backend) SetPauseSettings(s pause.Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	_, err := b.evaluate(allDesktops(fmt.Sprintf(`%s
  d.writeConfig("PauseMode", %d);
  d.writeConfig("BatteryPausesVideo", %t);
  d.writeConfig("PauseBatteryLevel", %d);
  d.writeConfig("MuteMode", %d);
  d.writeConfig("Volume", %s);
  %s`, configGroup(VideoPlugin), s.Mode, s.BatteryPauses, s.BatteryPercent, muteMode(s),
		strconv.FormatFloat(float64(s.Volume)/100, 'f', 2, 64), scenePause(s))))
	return err
}

// muteMode es el «MuteMode» del plugin: 5 = siempre en silencio (sin salida de audio); 4 = nunca (el sonido se para
// igualmente cuando el vídeo se pausa).
func muteMode(s pause.Settings) int {
	if s.Sound {
		return 4
	}
	return 5
}

// ── Scripts de Plasma ───────────────────────────────────────────────────────
// Los saltos de línea tienen que ser de verdad: gdbus estropea los «\n» escritos dentro del script.

// allDesktops repite un cuerpo (que usa la variable `d`) en todos los escritorios.
func allDesktops(body string) string {
	return "var ds = desktops();\nfor (var i = 0; i < ds.length; i++) {\n  var d = ds[i];\n  " + body + "\n}\n"
}

func configGroup(plugin string) string {
	return fmt.Sprintf(`d.currentConfigGroup = ["Wallpaper", "%s", "General"];`, plugin)
}

// activate elige el plugin de fondo del escritorio `d` y su grupo de configuración.
func activate(plugin string) string {
	return fmt.Sprintf("d.wallpaperPlugin = \"%s\";\n  %s", plugin, configGroup(plugin))
}

// videoBody activa el plugin de vídeo con un único vídeo. Los campos son los que Plasma escribe.
func videoBody(path string) string {
	videos := jsonv.Text([]any{map[string]any{
		"filename": "file://" + path, "enabled": true, "duration": 0, "customDuration": 0, "playbackRate": 0,
		"alternativePlaybackRate": 0, "loop": false, "dayNightPhase": 4,
	}})
	return activate(VideoPlugin) + "\n  d.writeConfig(\"VideoUrls\", JSON.stringify(" + videos + "));"
}

// SceneSettings son el ritmo y la calidad de las escenas en vivo (los pone el núcleo antes de aplicar).
var SceneSettings = struct {
	FPS     int
	Quality float64
	CLI     string // el programa wlselector que las dibuja ("" = este mismo)
}{FPS: 30, Quality: 1}

// sceneBody activa el fondo de escenas en vivo con esa escena, con las mismas pausas que los vídeos.
func (b *Backend) sceneBody(path string) string {
	return activate(ScenePlugin) + fmt.Sprintf(`
  d.writeConfig("Scene", %s);
  d.writeConfig("Cli", %s);
  d.writeConfig("Fps", %d);
  d.writeConfig("Quality", %s);
  %s`, jsonv.Text(path), jsonv.Text(sceneCLI()), SceneSettings.FPS,
		strconv.FormatFloat(SceneSettings.Quality, 'f', 2, 64), scenePause(b.PauseSettings()))
}

// sceneCLI es el programa wlselector que dibuja las escenas.
func sceneCLI() string {
	if SceneSettings.CLI != "" {
		return SceneSettings.CLI
	}
	cli, _ := os.Executable()
	return cli
}

// scenePause escribe las pausas en el grupo del fondo de escenas del escritorio `d`.
func scenePause(s pause.Settings) string {
	return fmt.Sprintf(`d.currentConfigGroup = ["Wallpaper", "%s", "General"];
  d.writeConfig("PauseMode", %d);
  d.writeConfig("BatteryPausesVideo", %t);
  d.writeConfig("PauseBatteryLevel", %d);`, ScenePlugin, s.Mode, s.BatteryPauses, s.BatteryPercent)
}

// imageBody pone una imagen (lo mismo que hace plasma-apply-wallpaperimage).
func imageBody(path string) string {
	return activate(imagePlugin) + "\n  d.writeConfig(\"Image\", " + jsonv.Text("file://"+path) + ");"
}

// ── Lectura de la configuración ─────────────────────────────────────────────

// parseKscreen lee `kscreen-doctor -j`. Plasma numera sus pantallas por prioridad (1 = principal).
func parseKscreen(text string) []backend.Monitor {
	v, _ := jsonv.Parse([]byte(text))
	type item struct {
		prio int
		m    backend.Monitor
	}
	var items []item
	for _, o := range v.Get("outputs").List() {
		if !o.Get("enabled").BoolOr(false) {
			continue
		}
		scale := max(o.Get("scale").NumOr(0), 0.1)
		w, h := o.Get("size", "width").NumOr(0)/scale, o.Get("size", "height").NumOr(0)/scale
		// rotation: 1 normal, 2 izquierda, 4 invertida, 8 derecha
		if r := o.Get("rotation").Int(); r == 2 || r == 8 {
			w, h = h, w
		}
		prio := int(o.Get("priority").NumOr(99))
		items = append(items, item{prio, backend.Monitor{
			Name: o.Get("name").StrOr(""), X: o.Get("pos", "x").Int(), Y: o.Get("pos", "y").Int(),
			Width: int(math.Round(w)), Height: int(math.Round(h)), Primary: prio == 1,
		}})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].prio < items[j].prio })
	var out []backend.Monitor
	for _, it := range items {
		out = append(out, it.m)
	}
	return out
}

type section int

const (
	other section = iota
	root
	image
	video
	sceneSec
	legacyScene
)

// header interpreta el título de una sección ([Containments][N]…): el escritorio y qué parte es.
func header(line string) (id string, s section) {
	parts := strings.Split(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"), "][")
	if len(parts) < 2 || parts[0] != "Containments" {
		return "", other
	}
	switch {
	case len(parts) == 2:
		return parts[1], root
	case len(parts) == 5 && parts[2] == "Wallpaper" && parts[4] == "General" && parts[3] == imagePlugin:
		return parts[1], image
	case len(parts) == 5 && parts[2] == "Wallpaper" && parts[4] == "General" && parts[3] == VideoPlugin:
		return parts[1], video
	case len(parts) == 5 && parts[2] == "Wallpaper" && parts[4] == "General" && parts[3] == ScenePlugin:
		return parts[1], sceneSec
	case len(parts) == 5 && parts[2] == "Wallpaper" && parts[4] == "General" && parts[3] == LegacyScenePlugin:
		return parts[1], legacyScene
	}
	return "", other
}

func isHeader(line string) bool { return strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") }

type containment struct {
	plugin, image, videos string
	scene, legacyScene    string // Plasma guarda la configuración de los dos: cuenta la del plugin activo
	screen                int
	hasPlugin, hasImage   bool
}

// parseCurrent determina el fondo activo de la pantalla screen (o del primer escritorio, con −1). Plasma
// conserva la configuración de plugins que ya no están activos (p. ej. `Image=` con el vídeo activo), así que
// manda `wallpaperplugin=`.
func parseCurrent(text string, screen int) *backend.Wallpaper {
	var order []*containment
	byID := map[string]*containment{}
	var c *containment
	sec := other
	for _, line := range sys.Lines(text) {
		line = strings.TrimSpace(line)
		if isHeader(line) {
			var id string
			if id, sec = header(line); sec == other {
				continue
			}
			if c = byID[id]; c == nil {
				c = &containment{screen: -1}
				byID[id] = c
				order = append(order, c)
			}
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		switch {
		case !ok || sec == other:
		case sec == root && k == "wallpaperplugin":
			c.plugin, c.hasPlugin = v, true
		case sec == root && k == "lastScreen":
			if n, err := strconv.Atoi(v); err == nil {
				c.screen = n
			}
		case sec == image && k == "Image":
			c.image, c.hasImage = v, true
		case sec == video && k == "VideoUrls":
			c.videos = v
		case sec == sceneSec && k == "Scene":
			c.scene = v
		case sec == legacyScene && k == "Scene":
			c.legacyScene = v
		}
	}
	// Primer contenedor de escritorio (los paneles no tienen wallpaperplugin) de esa pantalla.
	var chosen *containment
	for _, x := range order {
		if x.hasPlugin && (screen < 0 || x.screen == screen) {
			chosen = x
			break
		}
	}
	if chosen == nil {
		for _, x := range order {
			if x.hasImage {
				chosen = x
				break
			}
		}
	}
	switch {
	case chosen == nil:
		return nil
	case chosen.plugin == VideoPlugin:
		return firstEnabledVideo(chosen.videos)
	case chosen.plugin == ScenePlugin || chosen.plugin == LegacyScenePlugin:
		scene := chosen.scene
		if chosen.plugin == LegacyScenePlugin {
			scene = chosen.legacyScene
		}
		if scene == "" {
			return nil
		}
		return &backend.Wallpaper{ID: backend.IDForPath(scene), Path: scene, Kind: backend.Scene}
	case !chosen.hasImage:
		return nil
	}
	return backend.FromPath(percentDecode(strings.TrimPrefix(chosen.image, "file://")))
}

func firstEnabledVideo(text string) *backend.Wallpaper {
	v, _ := jsonv.Parse([]byte(text))
	for _, e := range v.List() {
		if !e.Get("enabled").BoolOr(true) {
			continue
		}
		f, ok := e.Get("filename").Str()
		if !ok {
			return nil
		}
		// Plasma guarda la ruta sin codificar (espacios literales): no se decodifica.
		return backend.FromPath(strings.TrimPrefix(f, "file://"))
	}
	return nil
}

// percentDecode deja tal cual los «%» que no son un código (una ruta puede llevarlos).
func percentDecode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(n))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// parsePause lee la primera sección `[Containments][N][Wallpaper][<plugin de vídeo>][General]`.
func parsePause(text string) pause.Settings {
	values := map[string]string{}
	inside, seen := false, false
	for _, line := range sys.Lines(text) {
		line = strings.TrimSpace(line)
		if isHeader(line) {
			if inside && seen {
				break // solo el primer escritorio
			}
			_, s := header(line)
			inside = s == video
			seen = seen || inside
		} else if k, v, ok := strings.Cut(line, "="); ok && inside {
			values[k] = v
		}
	}
	names := map[string]string{"pause_mode": "PauseMode", "battery_pauses": "BatteryPausesVideo", "battery_level": "PauseBatteryLevel"}
	s := pause.Load(func(k string) (string, bool) {
		v, ok := values[names[k]]
		return strings.ToLower(v), ok
	})
	// Sonido: el plugin calla siempre con MuteMode 5 (su valor por defecto); con otro valor, suena.
	if v, ok := values["MuteMode"]; ok {
		s.Sound = strings.TrimSpace(v) != "5"
	}
	if v, err := strconv.ParseFloat(strings.TrimSpace(values["Volume"]), 64); err == nil && v >= 0 && v <= 1 {
		s.Volume = int(math.Round(v * 100))
	}
	return s
}
