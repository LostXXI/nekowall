// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package colors

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/rcfile"
	"github.com/LostXXI/wlselector/internal/sys"
)

// ── Dónde guarda cada escritorio el tema ────────────────────────────────────

type kind int

const (
	gtk kind = iota
	icons
)

var kinds = []string{"gtk", "icons"}

// store es un sitio donde se elige el tema. set con "" quita la elección.
type store struct {
	name string
	get  func(k kind) string
	set  func(k kind, v string) error
}

func gsettings(name, schema string) store {
	key := []string{"gtk-theme", "icon-theme"}
	get := func(k kind) string {
		return strings.Trim(strings.TrimSpace(sys.Output("gsettings", "get", schema, key[k])), "'")
	}
	return store{name, get, func(k kind, v string) error {
		args := []string{"set", schema, key[k], v}
		if v == "" {
			args = []string{"reset", schema, key[k]}
		}
		_, err := sys.Run("gsettings", args...)
		if err == nil && v != "" && get(k) != v { // sin D-Bus no guarda nada, y no da error
			err = errors.New("el sistema no guardó el tema: la sesión no tiene D-Bus (inicia el compositor con «dbus-run-session»)")
		}
		return err
	}}
}

func ini(name, file, section string, key [2]string) store {
	path := filepath.Join(sys.ConfigHome(), file)
	return store{name, func(k kind) string {
		return strings.Trim(rcfile.IniGet(sys.ReadText(path), section, key[k]), `"`)
	}, func(k kind, v string) error {
		text := sys.ReadText(path)
		if key[k] == "" {
			return nil
		}
		if v == "" {
			return sys.WriteIfChanged(path, rcfile.IniRemove(text, section, key[k]))
		}
		return sys.WriteIfChanged(path, rcfile.IniSet(text, section, key[k], v))
	}}
}

var (
	mateStore = gsettings("mate", "org.mate.interface")
	xfceStore = store{"xfce", func(k kind) string {
		return strings.TrimSpace(sys.Output("xfconf-query", "-c", "xsettings", "-p", xfceKey[k]))
	}, func(k kind, v string) error {
		args := []string{"-c", "xsettings", "-p", xfceKey[k], "-n", "-t", "string", "-s", v}
		if v == "" {
			args = []string{"-c", "xsettings", "-p", xfceKey[k], "-r"}
		}
		_, err := sys.Run("xfconf-query", args...)
		return err
	}}
	xfceKey    = []string{"/Net/ThemeName", "/Net/IconThemeName"}
	gnomeStore = gsettings("gnome", "org.gnome.desktop.interface") // GTK en Wayland, y los portales
)

func gtkStore() store {
	return ini("gtk3", "gtk-3.0/settings.ini", "Settings", [2]string{"gtk-theme-name", "gtk-icon-theme-name"})
}
func lxqtStore() store { return ini("lxqt", "lxqt/lxqt.conf", "General", [2]string{"", "icon_theme"}) }

// storesOf son los sitios de un escritorio; el primero manda para saber el tema que había.
func storesOf(desktop string) []store {
	switch desktop {
	case "mate":
		return []store{mateStore}
	case "xfce":
		return []store{xfceStore}
	case "lxqt":
		return []store{lxqtStore(), gtkStore()}
	case "x11":
		return []store{gtkStore()}
	}
	out := []store{gtkStore()}
	if gnomeStore.get(gtk) != "" { // sin ese esquema instalado, gsettings no sirve
		out = append([]store{gnomeStore}, out...)
	}
	return out
}

// everyStore son los sitios donde puede estar el tema, de todos los escritorios (el usuario puede tener varios).
func everyStore() []store { return []store{mateStore, xfceStore, gnomeStore, lxqtStore(), gtkStore()} }

func prevKey(s store, k kind) string { return "prev." + s.name + "." + kinds[k] }

// remember apunta el tema que hay, si no es el de WLSelector.
func remember(st sys.State, stores []store) {
	for _, s := range stores {
		for k := range kinds {
			if v := s.get(kind(k)); !ours(v) {
				st[prevKey(s, kind(k))] = v
			}
		}
	}
}

// wasDark dice si el tema del usuario es oscuro, por su nombre o por la preferencia del sistema.
func wasDark(st sys.State, stores []store) bool {
	for _, s := range stores {
		for k := range kinds {
			if strings.Contains(strings.ToLower(st[prevKey(s, kind(k))]), "dark") {
				return true
			}
		}
	}
	return strings.Contains(sys.Output("gsettings", "get", "org.gnome.desktop.interface", "color-scheme"), "dark")
}

// restoreKind devuelve los temas que había, salvo que el usuario ya haya elegido otro.
func restoreKind(st sys.State, k kind) {
	for _, s := range everyStore() {
		old, ok := st[prevKey(s, k)]
		if !ok {
			continue
		}
		if ours(s.get(k)) {
			s.set(k, old)
		}
		delete(st, prevKey(s, k))
	}
}

// ── KDE Plasma ──────────────────────────────────────────────────────────────

func kdeGeneral(key string) string {
	return strings.TrimSpace(sys.Output("kreadconfig6", "--group", "General", "--key", key))
}

// plasmaAccent pone el color de énfasis. El tono 60 se lee bien con esquemas claros y oscuros.
func plasmaAccent(st sys.State, p *palette) error {
	if _, ok := st["plasma"]; !ok {
		st["plasma"] = kdeGeneral("AccentColor")
	}
	_, err := sys.Run("plasma-apply-colorscheme", "--accent-color", p.tone("60"))
	return err
}

// plasmaRestore vuelve al énfasis que había («r,g,b»), o al del esquema de colores si no había ninguno.
func plasmaRestore(old string) error {
	if hex := rgbHex(old); hex != "" {
		_, err := sys.Run("plasma-apply-colorscheme", "--accent-color", hex)
		return err
	}
	// Plasma no vuelve a aplicar el esquema que ya está puesto: hay que pasar por otro.
	current, other := schemes(sys.Output("plasma-apply-colorscheme", "--list-schemes"))
	if current == "" || other == "" {
		return fmt.Errorf("no se pudo volver al color de énfasis anterior: elígelo en Ajustes del sistema → Colores")
	}
	if _, err := sys.Run("plasma-apply-colorscheme", other); err != nil {
		return err
	}
	_, err := sys.Run("plasma-apply-colorscheme", current)
	return err
}

// schemes lee la lista de esquemas: el que está en uso (lleva una nota entre paréntesis) y otro cualquiera.
func schemes(list string) (current, other string) {
	for _, l := range sys.Lines(list) {
		name, ok := strings.CutPrefix(strings.TrimSpace(l), "* ")
		if !ok {
			continue
		}
		if i := strings.Index(name, " ("); i > 0 {
			current = name[:i]
		} else {
			other = name
		}
	}
	return current, other
}

func rgbHex(s string) string {
	parts := strings.Split(s, ",")
	if len(parts) < 3 {
		return ""
	}
	out := "#"
	for _, p := range parts[:3] {
		n, err := strconv.ParseUint(strings.TrimSpace(p), 10, 8)
		if err != nil {
			return ""
		}
		out += fmt.Sprintf("%02x", n)
	}
	return out
}
