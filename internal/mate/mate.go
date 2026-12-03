// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

// Package mate pone los fondos en MATE (X11).
//
// Imágenes: clave `org.mate.background picture-filename` de gsettings; Caja la lee y redibuja el escritorio al
// momento. Vídeo: xwinwrap + mpv detrás de las ventanas y un proceso propio que pausa (ver video.go).
//
// Varias pantallas: cada una tiene su fondo (`mon.<pantalla>=<ruta>` en ~/.config/nekowall/mate.conf). Caja solo
// admite UNA imagen, así que con varias pantallas se compone una del tamaño de todo el escritorio (con ffmpeg),
// cada fondo recortado a su pantalla, y se muestra con `picture-options = spanned`. Las pantallas con vídeo llevan
// debajo un fotograma del vídeo.
package mate

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/LostXXI/nekowall/internal/backend"
	"github.com/LostXXI/nekowall/internal/pause"
	"github.com/LostXXI/nekowall/internal/sys"
)

const schema = "org.mate.background"

// Backend es el escritorio MATE.
type Backend struct {
	run sys.Runner
	// video: hay mpv y xwinwrap, se pueden poner vídeos (desactivado en las pruebas).
	video bool
	conf  conf
}

func New() *Backend {
	return &Backend{sys.Exec, sys.Has("mpv") && sys.Has("xwinwrap"), defaultConf()}
}

func IsCurrentDesktop() bool { return sys.CurrentDesktopIs("MATE") }

func (b *Backend) Name() string { return "mate" }

func (b *Backend) VideoAvailable() bool { return b.video }

func (b *Backend) Capabilities() backend.Capabilities {
	return backend.Capabilities{Static: true, Video: b.video, PerMonitor: true, PauseVideo: b.video}
}

// Monitors son las pantallas (xrandr). Sin xrandr, una sola llamada «default».
func (b *Backend) Monitors() []backend.Monitor {
	out, _, _ := b.run("xrandr", "--listmonitors")
	if m := parseListMonitors(out); len(m) > 0 {
		return m
	}
	return wholeScreen()
}

func (b *Backend) gsettings(args ...string) (string, error) {
	stdout, stderr, err := b.run("gsettings", args...)
	if errors.Is(err, exec.ErrNotFound) {
		return "", backend.ErrUnavailable("no se encontró `gsettings` (paquete glib)")
	}
	if sys.ExitedWithError(err) {
		detail := strings.TrimSpace(stderr)
		if detail == "" {
			detail = "sin salida (¿hay sesión de MATE?)"
		}
		return "", backend.ErrCommand("gsettings "+strings.Join(args, " "), detail)
	}
	if err != nil {
		return "", fmt.Errorf("error de E/S: %w", err)
	}
	return strings.TrimSpace(stdout), nil
}

func (b *Backend) set(key, value string) error {
	_, err := b.gsettings("set", schema, key, value)
	return err
}

// assignments es el fondo de cada pantalla. Las que aún no tienen (primera vez, versión anterior, pantalla nueva)
// toman el fondo que había, o el de la pantalla principal.
func (b *Backend) assignments(mons []backend.Monitor) assignments {
	a := b.conf.assignments()
	missing := false
	for _, m := range mons {
		missing = missing || a[m.Name] == ""
	}
	if !missing {
		return a
	}
	fallback := b.legacyCurrent()
	if fallback == "" {
		fallback = a[backend.PrimaryName(mons)]
	}
	if names := a.names(); fallback == "" && len(names) > 0 {
		fallback = a[names[0]]
	}
	for _, m := range mons {
		if a[m.Name] == "" && fallback != "" {
			a[m.Name] = fallback
		}
	}
	return a
}

// legacyCurrent es el fondo único de las versiones anteriores (antes de recordar uno por pantalla), o "".
func (b *Backend) legacyCurrent() string {
	if b.video && Running() {
		if v, ok := b.conf.get("video"); ok {
			return v
		}
	}
	raw, err := b.gsettings("get", schema, "picture-filename")
	p := parseGVariant(raw)
	// Las imágenes que genera NekoWall (fotogramas, composiciones) no son «el fondo».
	if err != nil || strings.HasPrefix(p, sys.CacheDir()+"/") {
		return ""
	}
	return p
}

// still es la imagen fija de una pantalla: su fondo, o un fotograma si es un vídeo.
type still struct {
	m    backend.Monitor
	path string
}

// render pone lo que debe mostrar Caja: el fondo, o una imagen compuesta con varias pantallas.
func (b *Backend) render(a assignments, mons []backend.Monitor) error {
	var stills []still
	for _, m := range mons {
		p := a[m.Name]
		if backend.KindOf(p) == backend.Video {
			p = pause.StillFrame(p)
		}
		if p != "" {
			stills = append(stills, still{m, p})
		}
	}
	if len(stills) == 0 {
		return nil
	}
	options, _ := b.gsettings("get", schema, "picture-options")
	options = strings.Trim(options, "'")
	file := stills[0].path
	// Con varias pantallas SIEMPRE se compone (aunque sea la misma imagen en todas): así cada una la recibe recortada
	// a su tamaño, y no estirada sobre el escritorio entero como hace Caja en algunas configuraciones.
	if len(mons) == 1 {
		// Un solo fondo: el modo de siempre (y se deshace el «spanned» que puso NekoWall).
		if options == "spanned" || options == "none" {
			back, _ := b.conf.get("options_before")
			if back == "" || back == "spanned" || back == "none" {
				back = "zoom"
			}
			if err := b.set("picture-options", back); err != nil {
				return err
			}
		}
	} else {
		if file = compose(stills, mons); file == "" {
			return backend.ErrCommand("ffmpeg (componer el fondo de varias pantallas)", "no se pudo crear la imagen; ¿está instalado ffmpeg?")
		}
		if options != "spanned" {
			if err := b.conf.set("options_before", options); err != nil {
				return err
			}
			if err := b.set("picture-options", "spanned"); err != nil {
				return err
			}
		}
	}
	if err := b.set("draw-background", "true"); err != nil {
		return err
	}
	return b.set("picture-filename", gvariant(file))
}

// compose crea una imagen del tamaño de todo el escritorio con el fondo de cada pantalla recortado a su sitio
// (~/.cache/nekowall/span-<hash>.jpg), o "" si falla. Se reutiliza si ya existe la misma combinación.
func compose(stills []still, mons []backend.Monitor) string {
	w, h := 1, 1
	for _, m := range mons {
		w, h = max(w, m.X+m.Width), max(h, m.Y+m.Height)
	}
	key := fmt.Sprintf("%dx%d", w, h)
	for _, s := range stills {
		var t int64
		if st, err := os.Stat(s.path); err == nil {
			t = st.ModTime().UnixNano()
		}
		key += fmt.Sprintf("|%s:%dx%d+%d+%d=%s@%d", s.m.Name, s.m.Width, s.m.Height, s.m.X, s.m.Y, s.path, t)
	}
	dir := sys.CacheDir()
	if os.MkdirAll(dir, 0o755) != nil {
		return ""
	}
	out := filepath.Join(dir, "span-"+backend.IDForPath(key)+".jpg")
	if !sys.Exists(out) {
		args := []string{"-v", "error", "-y", "-nostdin", "-f", "lavfi", "-i", fmt.Sprintf("color=c=black:s=%dx%d", w, h)}
		var graph []string
		last := "0:v"
		for i, s := range stills {
			args = append(args, "-i", s.path)
			graph = append(graph, fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%[2]d:%[3]d,setsar=1[s%[4]d];"+
				"[%[5]s][s%[4]d]overlay=%[6]d:%[7]d[c%[4]d]", i+1, s.m.Width, s.m.Height, i, last, max(s.m.X, 0), max(s.m.Y, 0)))
			last = fmt.Sprintf("c%d", i)
		}
		tmp := filepath.Join(dir, ".span-tmp.jpg")
		c := exec.Command("ffmpeg", append(args, "-filter_complex", strings.Join(graph, ";"), "-map", "["+last+"]", "-frames:v", "1", "-q:v", "2", tmp)...)
		c.Stderr = os.Stderr
		if c.Run() != nil || os.Rename(tmp, out) != nil {
			return ""
		}
	}
	// Composiciones viejas fuera (Caja ya no las usa: el nombre cambia con cada combinación).
	old, _ := filepath.Glob(filepath.Join(dir, "span-*"))
	for _, f := range old {
		if f != out {
			os.Remove(f)
		}
	}
	return out
}

func (b *Backend) Apply(w *backend.Wallpaper, monitor string) error {
	if w.Kind == backend.Video && !b.video {
		return backend.ErrUnsupported("para fondos de vídeo en MATE instala `mpv` y `xwinwrap` (xbps-install mpv xwinwrap)")
	}
	if !sys.IsFile(w.Path) {
		return backend.ErrNotFound(w.Path)
	}
	mons := b.Monitors()
	targets, err := backend.Targets(monitor, mons)
	if err != nil {
		return err
	}
	a := b.assignments(mons)
	for _, t := range targets {
		a[t] = w.Path
	}
	// 1) Primero lo que muestra Caja (con un fotograma donde vaya vídeo): si en algún instante se ve Caja, ya es la
	//    escena nueva. 2) Luego el estado, que hace que el vigilante cree, cambie o cierre los reproductores.
	if err := b.render(a, mons); err != nil {
		return err
	}
	if err := b.conf.saveAssignments(a); err != nil {
		return err
	}
	if !b.video {
		return nil
	}
	hasVideo := false
	for _, m := range mons {
		hasVideo = hasVideo || backend.KindOf(a[m.Name]) == backend.Video
	}
	if hasVideo {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if !Running() {
			Stop() // restos de un vigilante anterior
			if err := spawnWatcher(exe); err != nil {
				return err
			}
		}
		if err := setAutostart(exe); err != nil {
			return err
		}
	} else {
		Stop()
		if err := removeAutostart(); err != nil {
			return err
		}
	}
	// Versiones anteriores apagaban el escritorio de Caja: si quedó apagado, se restaura.
	if prev, ok := b.conf.get("caja_icons"); ok {
		b.conf.remove("caja_icons")
		return b.set("show-desktop-icons", prev)
	}
	return nil
}

func (b *Backend) Current(monitor string) (*backend.Wallpaper, error) {
	mons := b.Monitors()
	if monitor == "" {
		monitor = backend.PrimaryName(mons)
	}
	if p := b.assignments(mons)[monitor]; p != "" {
		return backend.FromPath(p), nil
	}
	raw, err := b.gsettings("get", schema, "picture-filename")
	if err != nil {
		return nil, err
	}
	return backend.FromPath(parseGVariant(raw)), nil
}

// gvariant escribe un texto como cadena GVariant entre comillas simples, para que gsettings nunca interprete la
// ruta como otro tipo de valor.
func gvariant(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

// parseGVariant es la inversa, para lo que imprime `gsettings get` ('…' o "…"). "" si no es una cadena.
func parseGVariant(s string) string {
	s = strings.TrimSpace(s)
	if len(s) < 2 || s[0] != '\'' && s[0] != '"' || s[len(s)-1] != s[0] {
		return ""
	}
	var out strings.Builder
	escaped := false
	for _, c := range s[1 : len(s)-1] {
		if c == '\\' && !escaped {
			escaped = true
			continue
		}
		escaped = false
		out.WriteRune(c)
	}
	return out.String()
}
