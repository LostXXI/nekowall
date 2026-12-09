// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package rcfile

import (
	"os"
	"path/filepath"
	"testing"
)

const begin = "WLSelector (inicio: " + title + ")"

func read(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestKeepsTheUsersFile(t *testing.T) {
	const own = "# mío\nset $mod Mod4\n\nexec picom\n"
	e := Edit{File: filepath.Join(t.TempDir(), "i3/config"), Open: "#", Body: "exec wlselector\nbindsym x"}
	os.MkdirAll(filepath.Dir(e.File), 0o755)
	os.WriteFile(e.File, []byte(own), 0o644)
	if e.Present() || e.Write() != nil || !e.Present() {
		t.Fatal(read(t, e.File))
	}
	want := own + "# " + begin + "\nexec wlselector\nbindsym x\n# " + end + "\n"
	if got := read(t, e.File); got != want {
		t.Fatal(got)
	}
	e.Body = "exec wlselector" // renovarlo no lo duplica
	e.Write()
	if got := read(t, e.File); got != own+"# "+begin+"\nexec wlselector\n# "+end+"\n" {
		t.Fatal(got)
	}
	if e.Remove() != nil || read(t, e.File) != own {
		t.Fatal(read(t, e.File))
	}
}

func TestInsertsBeforeTheAnchorAndCleansUp(t *testing.T) {
	dir := t.TempDir()
	system := filepath.Join(dir, "system.xml")
	os.WriteFile(system, []byte("<a>\n  <keyboard>\n  </keyboard>\n</a>\n"), 0o644)
	e := Edit{File: filepath.Join(dir, "rc.xml"), System: system, Before: "</keyboard>", Open: "<!--", Close: "-->", Body: "  <k/>"}
	if err := e.Write(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, e.File); got != "<a>\n  <keyboard>\n<!-- "+begin+" -->\n  <k/>\n<!-- "+end+" -->\n  </keyboard>\n</a>\n" {
		t.Fatal(got)
	}
	// El archivo solo era una copia del del sistema: al quitar el bloque sobra.
	if e.Remove() != nil || e.Present() {
		t.Fatal("no se quitó")
	}
	if _, err := os.Stat(e.File); !os.IsNotExist(err) {
		t.Fatal("el archivo tendría que haber desaparecido")
	}
}

func TestQuotes(t *testing.T) {
	if Quote("/home/a/b") != "/home/a/b" || Quote("/mis cosas/l'a") != `'/mis cosas/l'\''a'` || XML("a & b") != "a &amp; b" {
		t.Fatal(Quote("/mis cosas/l'a"))
	}
}

// El bloque de cuando se llamaba NekoWall se reconoce: renovarlo lo cambia por el nuevo y quitarlo lo quita.
func TestReplacesTheLegacyBlock(t *testing.T) {
	const own = "# mío\nexec picom\n"
	e := Edit{File: filepath.Join(t.TempDir(), "i3/config"), Open: "#", Body: "exec wlselector"}
	os.MkdirAll(filepath.Dir(e.File), 0o755)
	os.WriteFile(e.File, []byte(own+"# NekoWall (inicio: "+title+")\nexec nekowall\n# NekoWall (fin)\n"), 0o644)
	if !e.Present() || e.Write() != nil {
		t.Fatal(read(t, e.File))
	}
	if got := read(t, e.File); got != own+"# "+begin+"\nexec wlselector\n# "+end+"\n" {
		t.Fatal(got)
	}
	os.WriteFile(e.File, []byte(own+"# NekoWall (inicio: "+title+")\nexec nekowall\n# NekoWall (fin)\n"), 0o644)
	if e.Remove() != nil || read(t, e.File) != own {
		t.Fatal(read(t, e.File))
	}
}
