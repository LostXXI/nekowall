// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package colors

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LostXXI/wlselector/internal/rcfile"
	"github.com/LostXXI/wlselector/internal/sys"
)

// ── Dónde están los temas ───────────────────────────────────────────────────

// findTheme busca un tema instalado («themes» o «icons»), o "".
func findTheme(sort, name string) string {
	dirs := []string{filepath.Join(sys.DataHome(), sort), rcfile.Home("." + sort)}
	data := os.Getenv("XDG_DATA_DIRS")
	if data == "" {
		data = "/usr/local/share:/usr/share"
	}
	for _, d := range filepath.SplitList(data) {
		dirs = append(dirs, filepath.Join(d, sort))
	}
	for _, d := range dirs {
		if sys.IsFile(filepath.Join(d, name, "index.theme")) {
			return filepath.Join(d, name)
		}
	}
	return ""
}

func ownTheme(sort, slot string) string { return filepath.Join(sys.DataHome(), sort, themeName+slot) }

func removeThemes(sort string) {
	for _, s := range []string{"a", "b"} {
		os.RemoveAll(ownTheme(sort, s))
	}
	removeLegacyThemes()
}

// removeLegacyThemes quita los temas de cuando se llamaba NekoWall, si ya no los usa ningún escritorio.
func removeLegacyThemes() {
	for k, sort := range map[kind]string{gtk: "themes", icons: "icons"} {
		if !sys.IsDir(filepath.Join(sys.DataHome(), sort, legacyThemeName+"a")) &&
			!sys.IsDir(filepath.Join(sys.DataHome(), sort, legacyThemeName+"b")) {
			continue
		}
		if slices.ContainsFunc(everyStore(), func(s store) bool { return strings.HasPrefix(s.get(k), legacyThemeName) }) {
			continue
		}
		for _, s := range []string{"a", "b"} {
			os.RemoveAll(filepath.Join(sys.DataHome(), sort, legacyThemeName+s))
		}
	}
}

// ── GTK ─────────────────────────────────────────────────────────────────────

// roles: cada color de adw-gtk3 (y de libadwaita) y el papel de Material que le toca.
var roles = [][2]string{
	{"accent_color", "primary"}, {"accent_bg_color", "primary"}, {"accent_fg_color", "on_primary"},
	{"destructive_color", "error"}, {"destructive_bg_color", "error"}, {"destructive_fg_color", "on_error"},
	{"error_color", "error"}, {"error_bg_color", "error"}, {"error_fg_color", "on_error"},
	{"window_bg_color", "surface"}, {"window_fg_color", "on_surface"},
	{"view_bg_color", "surface_container_lowest"}, {"view_fg_color", "on_surface"},
	{"headerbar_bg_color", "surface_container"}, {"headerbar_fg_color", "on_surface"}, {"headerbar_backdrop_color", "surface"},
	{"sidebar_bg_color", "surface_container"}, {"sidebar_fg_color", "on_surface"}, {"sidebar_backdrop_color", "surface_container_low"},
	{"secondary_sidebar_bg_color", "surface_container_low"}, {"secondary_sidebar_fg_color", "on_surface"},
	{"card_bg_color", "surface_container_high"}, {"card_fg_color", "on_surface"},
	{"thumbnail_bg_color", "surface_container_high"}, {"thumbnail_fg_color", "on_surface"},
	{"dialog_bg_color", "surface_container_high"}, {"dialog_fg_color", "on_surface"},
	{"popover_bg_color", "surface_container_high"}, {"popover_fg_color", "on_surface"},
	{"panel_bg_color", "surface_container"}, {"panel_fg_color", "on_surface"},
}

func defines(dark bool, p *palette) string {
	var b strings.Builder
	for _, r := range roles {
		b.WriteString("@define-color " + r[0] + " " + p.role(r[1], dark) + ";\n")
	}
	return b.String()
}

// gtk4 es el bloque de los programas de GTK 4, que no usan temas. Se ve al volver a abrirlos.
func gtk4(tone string, p *palette) rcfile.Edit {
	e := rcfile.Edit{File: filepath.Join(sys.ConfigHome(), "gtk-4.0/gtk.css"), Open: "/*", Close: "*/", Title: "colores según el fondo"}
	if p != nil {
		e.Body = strings.TrimSuffix(defines(tone == "dark", p), "\n")
	}
	return e
}

func toneName(dark bool) string { return map[bool]string{true: "dark", false: "light"}[dark] }

func writeGtk(slot string, dark bool, p *palette) error {
	base := findTheme("themes", "adw-gtk3")
	if dark {
		if d := findTheme("themes", "adw-gtk3-dark"); d != "" {
			base = d
		}
	}
	dir := ownTheme("themes", slot)
	css := `@import url("` + (&url.URL{Scheme: "file", Path: filepath.Join(base, "gtk-3.0/gtk.css")}).String() + "\");\n" + defines(dark, p)
	for name, text := range map[string]string{
		"index.theme":          "[Desktop Entry]\nType=X-GNOME-Metatheme\nName=" + themeName + slot + "\nComment=Colores según el fondo (lo crea WLSelector)\n",
		"gtk-3.0/gtk.css":      css,
		"gtk-3.0/gtk-dark.css": css,
	} {
		f := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return err
		}
		if err := sys.WriteAtomic(f, text); err != nil {
			return err
		}
	}
	return gtk4(toneName(dark), p).Write()
}

// ── Carpetas ────────────────────────────────────────────────────────────────

var folderSizes = []string{"22x22", "24x24", "32x32", "48x48", "64x64", "96x96", "128x128"}

// Colores de las carpetas azules de Papirus (cara, fondo y dibujo) y el tono que los sustituye.
var papirusBlue = [][2]string{{"#5294e2", "60"}, {"#4877b1", "50"}, {"#1d344f", "20"}}

var blueFolder = regexp.MustCompile(`^(folder|user)-blue(-.+)?\.svg$`)

// writeFolders crea el tema de iconos: las carpetas de Papirus con el color del fondo, y lo demás heredado.
func writeFolders(slot string, dark bool, p *palette) error {
	papirus, dir := findTheme("icons", "Papirus"), ownTheme("icons", slot)
	if err := os.RemoveAll(dir); err != nil { // con los nombres de antes de actualizar Papirus no se queda nada
		return err
	}
	var pairs []string
	for _, c := range papirusBlue {
		pairs = append(pairs, c[0], p.tone(c[1]), strings.ToUpper(c[0]), p.tone(c[1]))
	}
	paint := strings.NewReplacer(pairs...)
	var dirs []string
	index := ""
	for _, size := range folderSizes {
		src, dst := filepath.Join(papirus, size, "places"), filepath.Join(dir, size, "places")
		entries, err := os.ReadDir(src)
		if err != nil {
			continue
		}
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
		// Papirus enlaza «folder-documents» con la carpeta de su color («folder-blue-documents», o de otro si se usó
		// papirus-folders): ese color es el que hay que quitar del destino de los demás enlaces.
		colour := "blue"
		if t, err := os.Readlink(filepath.Join(src, "folder.svg")); err == nil {
			colour = strings.TrimSuffix(strings.TrimPrefix(filepath.Base(t), "folder-"), ".svg")
		}
		for _, e := range entries {
			name, plain := e.Name(), ""
			if m := blueFolder.FindStringSubmatch(name); m != nil && e.Type().IsRegular() {
				plain = m[1] + m[2] + ".svg"
				text := paint.Replace(sys.ReadText(filepath.Join(src, name)))
				if err := os.WriteFile(filepath.Join(dst, plain), []byte(text), 0o644); err != nil {
					return err
				}
			}
		}
		for _, e := range entries {
			if e.Type()&os.ModeSymlink == 0 || sys.Exists(filepath.Join(dst, e.Name())) {
				continue
			}
			real, err := filepath.EvalSymlinks(filepath.Join(src, e.Name()))
			if err != nil {
				continue
			}
			target := filepath.Base(real)
			for _, kind := range []string{"folder-", "user-"} {
				if rest, ok := strings.CutPrefix(target, kind+colour); ok {
					target = strings.TrimSuffix(kind, "-") + rest
				}
			}
			if target != e.Name() && sys.IsFile(filepath.Join(dst, target)) {
				os.Symlink(target, filepath.Join(dst, e.Name()))
			}
		}
		dirs = append(dirs, size+"/places")
		index += "\n[" + size + "/places]\nContext=Places\nSize=" + strings.SplitN(size, "x", 2)[0] + "\nType=Fixed\n"
	}
	parent := "Papirus-Light"
	if dark {
		parent = "Papirus-Dark"
	}
	return sys.WriteAtomic(filepath.Join(dir, "index.theme"), "[Icon Theme]\nName="+themeName+slot+
		"\nComment=Carpetas con el color del fondo (lo crea WLSelector)\nInherits="+parent+",Papirus,hicolor\nExample=folder\nDirectories="+
		strings.Join(dirs, ",")+"\n"+index)
}
