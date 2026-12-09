// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package mate pone los fondos en MATE (X11).
//
// Imágenes: clave `org.mate.background picture-filename` de gsettings; Caja la lee y redibuja el escritorio al
// momento. Vídeo: xwinwrap + mpv detrás de las ventanas y un proceso propio que pausa (ver video.go).
//
// Varias pantallas: cada una tiene su fondo (`mon.<pantalla>=<ruta>` en ~/.config/wlselector/mate.conf). Caja solo
// admite UNA imagen, así que con varias pantallas se compone una del tamaño de todo el escritorio (con ffmpeg),
// cada fondo recortado a su pantalla, y se muestra con `picture-options = spanned`. Las pantallas con vídeo llevan
// debajo un fotograma del vídeo.
package mate

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/xvideo"
)

const schema = "org.mate.background"

// Backend es el escritorio MATE.
type Backend struct {
	run sys.Runner
	// video: hay mpv y xwinwrap, se pueden poner vídeos (desactivado en las pruebas).
	video bool
	conf  xvideo.Conf
}

func New() *Backend {
	return &Backend{sys.Exec, sys.Has("mpv") && sys.Has("xwinwrap"), defaultConf()}
}

func IsCurrentDesktop() bool { return sys.CurrentDesktopIs("MATE") }

func (b *Backend) Name() string { return "mate" }

func (b *Backend) VideoAvailable() bool { return b.video }

// LiveScenes: las escenas se ven en vivo con el mismo mpv que los vídeos (ver internal/livefeed).
func (b *Backend) LiveScenes() bool { return b.video }

func (b *Backend) Capabilities() backend.Capabilities {
	return backend.Capabilities{Static: true, Video: b.video, PerMonitor: true, PauseVideo: b.video}
}

// Monitors son las pantallas (xrandr). Sin xrandr, una sola llamada «default».
func (b *Backend) Monitors() []backend.Monitor {
	out, _, _ := b.run("xrandr", "--listmonitors")
	return xvideo.Screens(out)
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
func (b *Backend) assignments(mons []backend.Monitor) xvideo.Assignments {
	a := b.conf.Assignments()
	if a.Missing(mons) {
		a.Fill(mons, b.legacyCurrent())
	}
	return a
}

// legacyCurrent es el fondo único de las versiones anteriores (antes de recordar uno por pantalla), o "".
func (b *Backend) legacyCurrent() string {
	if b.video && host().Running() {
		if v, ok := b.conf.Get("video"); ok {
			return v
		}
	}
	raw, err := b.gsettings("get", schema, "picture-filename")
	p := parseGVariant(raw)
	// Las imágenes que genera WLSelector (fotogramas, composiciones) no son «el fondo».
	if err != nil || strings.HasPrefix(p, sys.CacheDir()+"/") {
		return ""
	}
	return p
}

// render pone lo que debe mostrar Caja: el fondo, o una imagen compuesta con varias pantallas.
func (b *Backend) render(a xvideo.Assignments, mons []backend.Monitor) error {
	stills := xvideo.Stills(a, mons)
	if len(stills) == 0 {
		return nil
	}
	options, _ := b.gsettings("get", schema, "picture-options")
	options = strings.Trim(options, "'")
	file := stills[0].Path
	// Con varias pantallas SIEMPRE se compone (aunque sea la misma imagen en todas): así cada una la recibe recortada
	// a su tamaño, y no estirada sobre el escritorio entero como hace Caja en algunas configuraciones.
	if len(mons) == 1 {
		// Un solo fondo: el modo de siempre (y se deshace el «spanned» que puso WLSelector).
		if options == "spanned" || options == "none" {
			back, _ := b.conf.Get("options_before")
			if back == "" || back == "spanned" || back == "none" {
				back = "zoom"
			}
			if err := b.set("picture-options", back); err != nil {
				return err
			}
		}
	} else {
		if file = xvideo.Compose(stills, mons); file == "" {
			return backend.ErrCommand("ffmpeg (componer el fondo de varias pantallas)", "no se pudo crear la imagen; ¿está instalado ffmpeg?")
		}
		if options != "spanned" {
			if err := b.conf.Set("options_before", options); err != nil {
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

func (b *Backend) Apply(w *backend.Wallpaper, monitor string) error {
	if (w.Kind == backend.Video || w.Kind == backend.Scene) && !b.video {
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
	if err := b.conf.SaveAssignments(a); err != nil {
		return err
	}
	if !b.video {
		return nil
	}
	if a.HasVideo(mons) {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if err := host().Start(exe); err != nil {
			return err
		}
		if !sys.Trial() { // modo prueba de la portable: solo esta sesión
			if err := setAutostart(exe); err != nil {
				return err
			}
		}
	} else {
		host().Stop()
		if err := removeAutostart(); err != nil {
			return err
		}
	}
	// Versiones anteriores apagaban el escritorio de Caja: si quedó apagado, se restaura.
	if prev, ok := b.conf.Get("caja_icons"); ok {
		b.conf.Remove("caja_icons")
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
