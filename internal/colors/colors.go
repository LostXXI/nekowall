// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package colors pone los colores del sistema según el fondo (desactivado por defecto).
//
//   - Matugen saca la paleta de la imagen (en un vídeo, de un fotograma). No se usa la configuración de Matugen del
//     usuario ni sus plantillas.
//   - GTK 3: un tema propio en ~/.local/share/themes que es adw-gtk3 con otros colores. GTK 4: un bloque en
//     ~/.config/gtk-4.0/gtk.css.
//   - Carpetas: un tema de iconos propio que hereda de Papirus y cambia solo las carpetas. Así se usa el color exacto y
//     no hace falta ser administrador (papirus-folders modifica /usr y solo tiene 25 colores).
//   - KDE Plasma: el color de énfasis.
//
// Los temas propios alternan entre dos nombres: al cambiar el nombre, los programas abiertos lo vuelven a leer.
// Estado: ~/.config/wlselector/colors.conf, con los temas que había antes para devolverlos al desactivarlo.
package colors

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Updater es la orden interna que actualiza los colores después de cambiar de fondo.
const Updater = "_colors"

const themeName = "WLSelector-" // + «a» o «b»

// legacyThemeName es el de los temas de cuando se llamaba NekoWall: también son suyos (no del usuario) y se quitan.
const legacyThemeName = "NekoWall-"

// ours dice si un tema es de WLSelector (o de NekoWall).
func ours(theme string) bool {
	return strings.HasPrefix(theme, themeName) || strings.HasPrefix(theme, legacyThemeName)
}

// Tones son los tonos que se pueden elegir; «auto» sigue al tema que tenía el usuario.
var Tones = []string{"auto", "dark", "light"}

func statePath() string { return filepath.Join(sys.ConfigDir(), "colors.conf") }

// Settings son las opciones del usuario.
type Settings struct {
	On      bool
	Folders bool   // también las carpetas
	Tone    string // uno de Tones
}

func settings(st sys.State) Settings {
	s := Settings{On: st["on"] == "1", Folders: st["folders"] != "0", Tone: st["tone"]}
	if s.Tone == "" {
		s.Tone = "auto"
	}
	return s
}

// Load lee las opciones.
func Load() Settings { return settings(sys.ReadState(statePath())) }

// Missing son los paquetes que faltan en ese escritorio; optional, los que solo hacen falta para las carpetas.
func Missing(desktop string) (needed, optional []string) {
	if !sys.Has("matugen") {
		needed = append(needed, "matugen")
	}
	if desktop == "plasma" {
		return needed, nil
	}
	if findTheme("themes", "adw-gtk3") == "" {
		name := "adw-gtk3"
		if sys.Has("pacman") {
			name = "adw-gtk-theme" // así se llama en Arch
		}
		needed = append(needed, name)
	}
	if findTheme("icons", "Papirus") == "" {
		optional = append(optional, "papirus-icon-theme")
	}
	return needed, optional
}

// Busy es por qué no se puede usar en este momento, o "".
func Busy(desktop string) string {
	if desktop == "niri" && sys.ProcessNamed("noctalia") {
		return "Noctalia ya pone los colores del sistema según el fondo"
	}
	return ""
}

// locked ejecuta f con el estado para ella sola: dos cambios de fondo seguidos no se pisan.
func locked(f func(st sys.State) error) error {
	if err := errors.Join(os.MkdirAll(filepath.Dir(statePath()), 0o755), os.MkdirAll(sys.RuntimeDir(), 0o700)); err != nil {
		return err
	}
	l, err := os.OpenFile(filepath.Join(sys.RuntimeDir(), "wlselector-colors.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer l.Close()
	if err := syscall.Flock(int(l.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	st := sys.ReadState(statePath())
	if err := f(st); err != nil {
		return err
	}
	return st.Write(statePath())
}

// Save guarda las opciones y las aplica con el fondo actual. Al desactivarlo devuelve los temas que había.
func Save(desktop string, s Settings, current *backend.Wallpaper) error {
	if s.On {
		if why := Busy(desktop); why != "" {
			return errors.New(why)
		}
		if needed, _ := Missing(desktop); len(needed) > 0 {
			return fmt.Errorf("falta instalar: %s", strings.Join(needed, " "))
		}
		if current == nil {
			return errors.New("no se sabe qué fondo hay puesto: pon uno con WLSelector y vuelve a probar")
		}
	}
	bit := map[bool]string{true: "1", false: "0"}
	var failed error
	err := locked(func(st sys.State) error {
		old := settings(st)
		st["folders"], st["tone"] = bit[s.Folders], s.Tone
		if !s.On {
			st["on"] = "0"
			return restore(st)
		}
		if old.On && old.Folders && !s.Folders {
			restoreKind(st, icons)
			removeThemes("icons")
		}
		if failed = apply(st, desktop, current); failed == nil {
			st["on"] = "1"
		} else if !old.On { // que no quede a medias
			return restore(st)
		}
		return nil
	})
	if failed != nil {
		return failed
	}
	return err
}

// Update pone los colores del fondo si está activado y todavía no son los suyos.
func Update(desktop string, w *backend.Wallpaper) error {
	if w == nil || !Load().On || Busy(desktop) != "" {
		return nil
	}
	return locked(func(st sys.State) error {
		if st["on"] != "1" || st["last@"+desktop] == w.Path {
			return nil
		}
		return apply(st, desktop, w)
	})
}

func apply(st sys.State, desktop string, w *backend.Wallpaper) error {
	image := w.Path
	if w.Kind == backend.Video || w.Kind == backend.Scene { // un fotograma (las escenas, dibujado)
		if image = pause.StillFrame(w.Path); image == "" {
			return fmt.Errorf("no se pudo sacar un fotograma de %s", w.Path)
		}
	}
	p, err := extract(image)
	if err != nil {
		return err
	}
	if desktop == "plasma" {
		err = plasmaAccent(st, p)
	} else {
		err = applyThemes(st, desktop, p)
	}
	if err == nil {
		st["last@"+desktop] = w.Path
	}
	return err
}

func applyThemes(st sys.State, desktop string, p *palette) error {
	stores := storesOf(desktop)
	remember(st, stores)
	dark := settings(st).Tone == "dark" || settings(st).Tone == "auto" && wasDark(st, stores)
	slot := "a"
	if st["slot"] == "a" {
		slot = "b"
	}
	if err := writeGtk(slot, dark, p); err != nil {
		return err
	}
	st["slot"] = slot
	ready := []kind{gtk}
	if settings(st).Folders && findTheme("icons", "Papirus") != "" {
		if err := writeFolders(slot, dark, p); err != nil {
			return err
		}
		ready = append(ready, icons)
	}
	for _, s := range stores {
		for _, k := range ready {
			if err := s.set(k, themeName+slot); err != nil {
				return err
			}
		}
	}
	removeLegacyThemes()
	return nil
}

// restore devuelve todo a como estaba, también lo de otros escritorios del mismo usuario.
func restore(st sys.State) error {
	restoreKind(st, gtk)
	restoreKind(st, icons)
	removeThemes("themes")
	removeThemes("icons")
	err := gtk4("", nil).Remove()
	if old, ok := st["plasma"]; ok {
		if e := plasmaRestore(old); e != nil {
			return e // se conserva el estado para poder repetirlo
		}
		delete(st, "plasma")
	}
	for _, k := range st.Keys("last@") {
		delete(st, "last@"+k)
	}
	delete(st, "slot")
	return err
}

// ── Paleta ──────────────────────────────────────────────────────────────────

type variant struct {
	Dark  struct{ Color string }
	Light struct{ Color string }
}

// palette es lo que se usa de la salida de Matugen: los papeles de Material y los tonos del color principal (0–100).
type palette struct {
	Colors   map[string]variant
	Palettes map[string]map[string]struct{ Color string }
}

func (p *palette) role(name string, dark bool) string {
	if dark {
		return p.Colors[name].Dark.Color
	}
	return p.Colors[name].Light.Color
}

func (p *palette) tone(t string) string { return p.Palettes["primary"][t].Color }

func parsePalette(text []byte) (*palette, error) {
	var p palette
	if err := json.Unmarshal(text, &p); err != nil {
		return nil, fmt.Errorf("no se entiende la respuesta de Matugen: %w", err)
	}
	for _, t := range []string{p.role("primary", true), p.role("primary", false), p.tone("20"), p.tone("50"), p.tone("60")} {
		if len(t) != 7 || t[0] != '#' {
			return nil, errors.New("no se entiende la respuesta de Matugen: hace falta la versión 4 o posterior")
		}
	}
	return &p, nil
}

func extract(image string) (*palette, error) {
	// Con un archivo de configuración propio y vacío: las plantillas del usuario no se tocan.
	conf := filepath.Join(sys.CacheDir(), "matugen.toml")
	if err := os.MkdirAll(sys.CacheDir(), 0o755); err != nil {
		return nil, err
	}
	if err := sys.WriteIfChanged(conf, "[config]\n[templates]\n"); err != nil {
		return nil, err
	}
	c := exec.Command("matugen", "image", image, "--json", "hex", "--dry-run", "--source-color-index", "0", "-q", "-c", conf)
	var errb strings.Builder
	c.Stderr = &errb
	out, err := c.Output()
	if err != nil {
		return nil, backend.ErrCommand("matugen", reason(errb.String(), err.Error()))
	}
	return parsePalette(out)
}

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

// reason es la causa de un fallo de Matugen: la última línea numerada («   1: …») de las que escribe.
func reason(stderr, fallback string) string {
	for _, l := range sys.Lines(ansi.ReplaceAllString(stderr, "")) {
		if n, text, ok := strings.Cut(strings.TrimSpace(l), ": "); ok && len(n) == 1 && n[0] >= '0' && n[0] <= '9' {
			fallback = text
		}
	}
	return fallback
}
