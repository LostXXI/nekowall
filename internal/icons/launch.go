// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package icons

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LostXXI/wlselector/internal/apps"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Lanzadores (.desktop), «Abrir con» y programas.

// desktopDir es la carpeta Escritorio del usuario.
func desktopDir() string {
	home := os.Getenv("HOME")
	for _, l := range sys.Lines(sys.ReadText(filepath.Join(sys.ConfigHome(), "user-dirs.dirs"))) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "XDG_DESKTOP_DIR="); ok {
			p := strings.Trim(strings.TrimSpace(v), `"`)
			if rest, ok := strings.CutPrefix(p, "$HOME"); ok {
				p = home + rest
			}
			if p = filepath.Clean(p); filepath.IsAbs(p) && p != filepath.Clean(home) {
				return p
			}
		}
	}
	return filepath.Join(home, "Desktop")
}

// readLauncher lee un lanzador.
func readLauncher(path string) *item {
	e := apps.Read(path)
	base := filepath.Base(path)
	it := &item{path: path, file: base, name: strings.TrimSuffix(base, ".desktop"), launcher: true, icon: "application-x-executable",
		exec: e["Exec"], terminal: e["Terminal"] == "true", mime: "application/x-desktop"}
	if n := e.Local("Name"); n != "" {
		it.name = n
	}
	if i := e["Icon"]; i != "" {
		it.icon = i
	}
	if e["Type"] == "Link" {
		it.url = e["URL"]
	}
	return it
}

// renameLauncher cambia su nombre visible, como libfm-qt. Devuelve "" si fue bien.
func renameLauncher(path, name string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "No se pudo leer el lanzador"
	}
	lines, in, done := strings.Split(string(b), "\n"), false, false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			in = t == "[Desktop Entry]"
			continue
		}
		key, _, ok := strings.Cut(t, "=")
		for _, lang := range apps.Languages() {
			if ok && in && (key == "Name" || key == "Name["+lang+"]") {
				lines[i], done = key+"="+name, true
			}
		}
	}
	if !done {
		return "El lanzador no tiene nombre"
	}
	if os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644) != nil {
		return "No se pudo guardar el lanzador"
	}
	return ""
}

// ── Abrir ───────────────────────────────────────────────────────────────────

// findTerminal es la terminal para los lanzadores con Terminal=true y «Abrir una terminal aquí»: la del escritorio al que se
// imita, la que diga $TERMINAL o la primera instalada.
func (m *Model) findTerminal() string {
	for _, t := range []string{os.Getenv("TERMINAL"), m.terminal, "qterminal", "foot", "alacritty", "kitty", "xfce4-terminal", "konsole",
		"lxterminal", "mate-terminal", "gnome-terminal", "xterm"} {
		if t != "" && sys.Has(t) {
			return t
		}
	}
	return ""
}

func (m *Model) launch(command, file string, terminal bool, what string) {
	args := apps.Expand(command, file)
	if t := m.findTerminal(); terminal && t != "" && len(args) > 0 {
		pre := []string{t, "-e"}
		switch filepath.Base(t) {
		case "foot", "kitty":
			pre = []string{t}
		case "gnome-terminal":
			pre = []string{t, "--"}
		case "mate-terminal": // su -e quiere la orden entera en un solo argumento; -x, separada
			pre = []string{t, "-x"}
		}
		args = append(pre, args...)
	}
	m.opening(len(args) > 0 && apps.Start(os.Getenv("HOME"), args[0], args[1:]...), what)
}

func (m *Model) opening(ok bool, what string) {
	if ok {
		m.message(fmt.Sprintf("Abriendo «%s»…", what))
	} else {
		m.message(fmt.Sprintf("No se pudo abrir «%s»", what))
	}
}

func (m *Model) open(row int) {
	if !m.valid(row) {
		return
	}
	it, home := m.items[row], os.Getenv("HOME")
	switch {
	case it.special:
		m.opening(apps.Start(home, "caja", "--no-desktop", it.url) || apps.Start(home, "gio", "open", it.url), it.name)
	case it.file == shortcutFiles["Home"] && strings.HasPrefix(it.exec, "pcmanfm-qt"): // los accesos que crea pcmanfm-qt
		m.opening(apps.OpenFolder(home), it.name)
	case it.file == trashCan && strings.HasPrefix(it.exec, "pcmanfm-qt"):
		m.opening(apps.OpenFolder("trash:///"), it.name)
	case it.launcher && it.url != "":
		m.opening(apps.Start(home, "xdg-open", it.url), it.name)
	case it.launcher:
		m.launch(it.exec, "", it.terminal, it.name)
	case it.dir:
		m.opening(apps.OpenFolder(it.path), it.name)
	default:
		m.opening(apps.Start(home, "xdg-open", it.path), it.name)
	}
}

func (m *Model) openFolder() { apps.OpenFolder(m.folder) }

func (m *Model) openTerminal() {
	if t := m.findTerminal(); t != "" {
		apps.Start(m.folder, t)
	} else {
		m.message("No se encontró ninguna terminal")
	}
}

// ── «Abrir con» ─────────────────────────────────────────────────────────────

type application struct {
	id, name, icon, exec string
	mimes                []string
	terminal             bool
}

func installedApps() []application {
	var out []application
	seen := map[string]bool{}
	for _, dir := range apps.Dirs() {
		filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(p, ".desktop") {
				return nil
			}
			rel, _ := filepath.Rel(dir, p)
			id := strings.ReplaceAll(rel, "/", "-")
			if seen[id] {
				return nil // el del usuario tiene prioridad
			}
			seen[id] = true
			if k := apps.Read(p); k["Type"] == "Application" && k["NoDisplay"] != "true" && k["Hidden"] != "true" && k["Exec"] != "" {
				out = append(out, application{id, k.Local("Name"), k["Icon"], k["Exec"], strings.Split(k["MimeType"], ";"), k["Terminal"] == "true"})
			}
			return nil
		})
	}
	return out
}

// appsFor son los programas que abren ese archivo: el predeterminado y después por nombre.
func (m *Model) appsFor(row int) []map[string]any {
	out := []map[string]any{}
	if !m.valid(row) || m.items[row].launcher || m.items[row].special {
		return out
	}
	mime := m.items[row].mime
	_, types := qml.MimeInfo(mime)
	types = append(types, mime)
	def := apps.Default(mime)
	apps := slices.DeleteFunc(installedApps(), func(a application) bool {
		return !slices.ContainsFunc(a.mimes, func(t string) bool { return slices.Contains(types, t) })
	})
	var names []string
	for _, a := range apps {
		names = append(names, a.name)
	}
	ranks := map[string]int{}
	for i, r := range qml.Ranks(names) {
		ranks[names[i]] = r
	}
	slices.SortStableFunc(apps, func(a, b application) int {
		if (a.id == def) != (b.id == def) {
			if a.id == def {
				return -1
			}
			return 1
		}
		return ranks[a.name] - ranks[b.name]
	})
	for _, a := range apps[:min(len(apps), 14)] {
		out = append(out, map[string]any{"id": a.id, "name": a.name, "icon": a.icon, "isDefault": a.id == def})
	}
	return out
}

func (m *Model) openWith(row int, id string) {
	if !m.valid(row) {
		return
	}
	for _, a := range installedApps() {
		if a.id == id {
			m.launch(a.exec, m.items[row].path, a.terminal, m.items[row].name)
			return
		}
	}
}

// ── Tema de iconos ──────────────────────────────────────────────────────────

// pickIconTheme: fuera de KDE, Qt a menudo no sabe qué tema de iconos usa el sistema (sin qt6ct ni portal). Se toma el de LXQt
// o GTK, o el primero instalado de los habituales.
func pickIconTheme() {
	if qml.HasIcon("folder") {
		return
	}
	var themes []string
	for _, f := range [][2]string{{"lxqt/lxqt.conf", "icon_theme"}, {"gtk-3.0/settings.ini", "gtk-icon-theme-name"}} {
		for _, l := range sys.Lines(sys.ReadText(filepath.Join(sys.ConfigHome(), f[0]))) {
			if k, v, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == f[1] {
				themes = append(themes, strings.TrimSpace(v))
			}
		}
	}
	paths := qml.IconPaths()
	for _, t := range append(themes, "Papirus-Dark", "Papirus", "Adwaita", "breeze-dark", "breeze", "elementary", "Tela", "gnome") {
		if slices.ContainsFunc(paths, func(p string) bool { return sys.Exists(filepath.Join(p, t, "index.theme")) }) {
			if qml.SetIconTheme(t); qml.HasIcon("folder") {
				return
			}
		}
	}
}
