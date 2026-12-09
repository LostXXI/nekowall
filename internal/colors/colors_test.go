// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package colors

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LostXXI/wlselector/internal/sys"
)

// sample es una respuesta de Matugen 4 con un color distinto para cada papel.
func sample(t *testing.T) *palette {
	var roleText []string
	for i, r := range roles {
		roleText = append(roleText, fmt.Sprintf(`%q:{"dark":{"color":"#0000%02x"},"light":{"color":"#ffff%02x"},"default":{"color":"#000000"}}`, r[1], i, i))
	}
	p, err := parsePalette([]byte(`{"colors":{` + strings.Join(roleText, ",") + `},"is_dark_mode":true,` +
		`"palettes":{"primary":{"20":{"color":"#202020"},"50":{"color":"#505050"},"60":{"color":"#606060"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// home prepara un usuario con adw-gtk3 y unas carpetas como las de Papirus.
func home(t *testing.T) string {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("XDG_CONFIG_HOME", h+"/.config")
	t.Setenv("XDG_DATA_HOME", h+"/share")
	t.Setenv("XDG_DATA_DIRS", h+"/sys")
	write := func(p, text string) {
		os.MkdirAll(filepath.Dir(h+"/sys/"+p), 0o755)
		os.WriteFile(h+"/sys/"+p, []byte(text), 0o644)
	}
	write("themes/adw-gtk3/index.theme", "")
	write("themes/adw-gtk3-dark/index.theme", "")
	write("icons/Papirus/index.theme", "")
	for _, c := range []string{"blue", "red"} {
		write("icons/Papirus/48x48/places/folder-"+c+".svg", c+" #5294e2 #4877B1")
		write("icons/Papirus/48x48/places/folder-"+c+"-documents.svg", c+" #5294e2 #1d344f")
	}
	for link, target := range map[string]string{"folder": "folder-red", "folder-documents": "folder-red-documents", "inode-directory": "folder", "library": "folder-documents"} {
		if err := os.Symlink(target+".svg", h+"/sys/icons/Papirus/48x48/places/"+link+".svg"); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func TestPaintsTheFolders(t *testing.T) {
	h := home(t)
	if err := writeFolders("a", true, sample(t)); err != nil {
		t.Fatal(err)
	}
	// Aunque papirus-folders haya puesto las rojas, se parte de las azules, y los demás nombres las siguen.
	for name, want := range map[string]string{"folder": "blue #606060 #505050", "inode-directory": "blue #606060 #505050",
		"folder-documents": "blue #606060 #202020", "library": "blue #606060 #202020"} {
		if got := sys.ReadText(h + "/share/icons/WLSelector-a/48x48/places/" + name + ".svg"); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	index := sys.ReadText(h + "/share/icons/WLSelector-a/index.theme")
	if !strings.Contains(index, "Inherits=Papirus-Dark,") || !strings.Contains(index, "Directories=48x48/places\n") {
		t.Error(index)
	}
}

func TestGtkThemeAndWayBack(t *testing.T) {
	h := home(t)
	settings := h + "/.config/gtk-3.0/settings.ini"
	os.MkdirAll(filepath.Dir(settings), 0o755)
	const own = "[Settings]\ngtk-theme-name = Menta-Dark\ngtk-font-name = Sans\n"
	os.WriteFile(settings, []byte(own), 0o644)
	st := sys.State{"folders": "1", "tone": "auto"}
	for _, slot := range []string{"a", "b", "a"} { // cada fondo cambia el nombre del tema
		if err := applyThemes(st, "x11", sample(t)); err != nil {
			t.Fatal(err)
		}
		if got := gtkStore().get(gtk) + gtkStore().get(icons); got != themeName+slot+themeName+slot {
			t.Fatal(got)
		}
		css := sys.ReadText(h + "/share/themes/WLSelector-" + slot + "/gtk-3.0/gtk.css")
		if !strings.Contains(css, "sys/themes/adw-gtk3-dark/gtk-3.0/gtk.css\");\n@define-color accent_color #0000") {
			t.Fatal(css)
		}
	}
	if css := sys.ReadText(h + "/.config/gtk-4.0/gtk.css"); strings.Count(css, "@define-color window_bg_color") != 1 {
		t.Fatal(css)
	}
	if err := restore(st); err != nil {
		t.Fatal(err)
	}
	if got := sys.ReadText(settings); got != own {
		t.Error(got)
	}
	if sys.Exists(h+"/share/themes/WLSelector-a") || sys.Exists(h+"/share/icons/WLSelector-a") || sys.Exists(h+"/.config/gtk-4.0/gtk.css") {
		t.Error("queda algo del tema")
	}
	if len(st.Keys("prev.")) > 0 {
		t.Error(st)
	}
}

func TestPlasmaValues(t *testing.T) {
	if rgbHex("255,136,0") != "#ff8800" || rgbHex("") != "" || rgbHex("1,2,x") != "" {
		t.Error("rgbHex")
	}
	if c, o := schemes("Esquemas:\n * BreezeClassic\n * BreezeDark (esquema actual)\n * BreezeLight\n"); c != "BreezeDark" || o != "BreezeLight" {
		t.Error(c, o)
	}
}

func TestMatugenErrors(t *testing.T) {
	if _, err := parsePalette([]byte(`{"colors":{}}`)); err == nil {
		t.Error("tendría que pedir una versión más nueva")
	}
	if r := reason("Error: \n   0: \x1b[91mFailed.\x1b[0m\n   1: \x1b[91mNo such file\x1b[0m\n\nBacktrace omitted. Run with RUST_BACKTRACE=1 x\n", "x"); r != "No such file" {
		t.Error(r)
	}
}
