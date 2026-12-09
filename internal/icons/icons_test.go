// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package icons

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LostXXI/wlselector/internal/apps"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Las pruebas usan Qt de verdad, sin pantalla, con una carpeta personal de mentira.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "wlselector-iconos-")
	if err != nil {
		panic(err)
	}
	for k, v := range map[string]string{"HOME": home, "XDG_CONFIG_HOME": home + "/.config", "XDG_DATA_HOME": home + "/.local/share",
		"XDG_CACHE_HOME": home + "/.cache", "QT_QPA_PLATFORM": "offscreen", "QT_QUICK_BACKEND": "software", "LC_ALL": "es_CL.UTF-8"} {
		os.Setenv(k, v)
	}
	qml.Init(true)
	qml.Context("wlSimple", false)
	qml.Dir, _ = filepath.Abs("../../app/qml")
	go func() {
		code := m.Run()
		os.RemoveAll(home)
		os.Exit(code)
	}()
	qml.Exec()
}

// on ejecuta f en el hilo principal y espera.
func on(f func()) {
	done := make(chan struct{})
	qml.Post(func() { f(); close(done) })
	<-done
}

func wait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for limit := time.Now().Add(5 * time.Second); time.Now().Before(limit); time.Sleep(10 * time.Millisecond) {
		good := false
		on(func() { good = ok() })
		if good {
			return
		}
	}
	t.Fatal("no llegó: " + what)
}

// desk es un escritorio de 1000×600 con esos archivos («x/» = carpeta).
func desk(t *testing.T, files ...string) *Model {
	t.Helper()
	dir := desktopDir()
	os.RemoveAll(dir)
	os.RemoveAll(filepath.Join(sys.ConfigHome(), "wlselector"))
	os.RemoveAll(trashDir())
	for _, f := range files {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if strings.HasSuffix(f, "/") {
			os.Mkdir(p, 0o755)
		} else if err := os.WriteFile(p, []byte("hola"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var m *Model
	on(func() {
		m = NewPcmanfm("P1", "")
		m.ui.Emit("setViewSize", 1000, 600)
	})
	return m
}

func (m *Model) names() string {
	var out []string
	for _, it := range m.items {
		n := it.name
		if it.selected {
			n += "*"
		}
		out = append(out, n)
	}
	return strings.Join(out, " ")
}

func (m *Model) row(name string) int {
	return slices.IndexFunc(m.items, func(it *item) bool { return it.name == name })
}

// use llama a una función del objeto QML, como la ventana.
func (m *Model) use(name string, args ...any) { on(func() { m.ui.Emit(name, args...) }) }

func (m *Model) want(t *testing.T, names string) {
	t.Helper()
	on(func() {
		if got := m.names(); got != names {
			t.Errorf("hay «%s», quería «%s»", got, names)
		}
	})
}

func TestListsSortsAndSelects(t *testing.T) {
	m := desk(t, "b10.txt", "b2.txt", "Zeta/", "a.txt", ".oculto")
	m.want(t, "Zeta a.txt b2.txt b10.txt") // carpetas primero y números en su orden
	m.use("select", 1, only)
	m.use("select", 3, extend)
	m.want(t, "Zeta a.txt* b2.txt* b10.txt*")
	m.use("select", 2, toggle)
	m.want(t, "Zeta a.txt* b2.txt b10.txt*")
	m.use("invertSelection")
	m.want(t, "Zeta* a.txt b2.txt* b10.txt")
	m.use("navigate", keyHome, false)
	m.want(t, "Zeta* a.txt b2.txt b10.txt")
	m.use("navigate", keyDown, true)
	m.want(t, "Zeta* a.txt* b2.txt b10.txt")
	m.use("navigate", keyPageDown, false) // hasta el final de la columna
	m.want(t, "Zeta a.txt b2.txt b10.txt*")
	m.use("setShowHidden", true)
	on(func() {
		if i := m.row(".oculto"); i < 0 || !m.items[i].hidden || !m.items[m.row("b10.txt")].selected {
			t.Error("con ocultos:", m.names())
		}
	})
}

func TestRubberBandAndRowAt(t *testing.T) {
	m := desk(t, "a", "b", "c", "d/")
	on(func() {
		p := m.items[1].pos
		c := p.Add(m.f.(*pcmanfm).grid.Div(2))
		if r := m.rowAt(float64(c.X), float64(c.Y)); r != 1 {
			t.Errorf("rowAt = %d", r)
		}
		if r := m.rowAt(900, 500); r != -1 {
			t.Errorf("hay algo en el hueco: %d", r)
		}
	})
	m.use("beginRubberBand", false)
	m.use("rubberBand", 0, 0, 1000, 80) // solo la primera fila
	on(func() {
		if n := len(m.selected()); n != 1 {
			t.Errorf("seleccionados %d: %s", n, m.names())
		}
	})
	m.use("rubberBand", 0, 0, 1000, 600)
	on(func() {
		if n := len(m.selected()); n != 4 {
			t.Errorf("seleccionados %d", n)
		}
	})
}

func TestDragKeepsPositionAcrossRestartsAndRename(t *testing.T) {
	m := desk(t, "a", "b", "c")
	m.use("select", 1, only)
	m.use("moveSelection", 300, 100)
	var at image.Point
	on(func() { at = m.items[m.row("b")].pos })
	if at.X < 200 {
		t.Fatal("no se movió:", at)
	}
	same := func(m *Model, name string) {
		t.Helper()
		on(func() {
			if i := m.row(name); i < 0 || m.items[i].pos != at || !m.f.sticky(m.items[i]) {
				t.Errorf("%s no está en %v: %s", name, at, m.names())
			}
		})
	}
	same(m, "b")
	m.use("renameItem", 1, "b nueva.txt")
	same(m, "b nueva.txt")
	var again *Model // al volver a abrir
	on(func() { again = NewPcmanfm("P1", ""); again.ui.Emit("setViewSize", 1000, 600) })
	same(again, "b nueva.txt")
	// Dos en el mismo sitio: el segundo va debajo.
	again.use("select", 1, only) // a y c son 0 y 2
	again.use("select", again.row("a"), only)
	on(func() {
		a := again.items[again.row("a")]
		again.ui.Emit("moveSelection", at.X-a.pos.X, at.Y-a.pos.Y)
		if a = again.items[again.row("a")]; a.pos.X != at.X || a.pos.Y <= at.Y {
			t.Errorf("a quedó en %v", a.pos)
		}
	})
}

func TestCreateRenameAndErrors(t *testing.T) {
	m := desk(t, "a.txt")
	m.use("createFolder")
	m.use("createFolder")
	m.use("createFile")
	m.want(t, "Carpeta nueva Carpeta nueva (2) a.txt Archivo nuevo*")
	on(func() {
		if msg := m.rename(m.row("a.txt"), "Archivo nuevo"); !strings.Contains(msg, "Ya existe") {
			t.Error(msg)
		}
		if msg := m.rename(m.row("a.txt"), "x/y"); !strings.Contains(msg, "«/»") {
			t.Error(msg)
		}
		if msg := m.rename(99, "x"); msg != "" {
			t.Error(msg)
		}
		if !m.createLauncher("Mi juego/2", "juego --x", "", true) || m.createLauncher(" ", "x", "", false) {
			t.Error("createLauncher")
		}
	})
	wait(t, "el lanzador", func() bool { return m.row("Mi juego/2") >= 0 })
	on(func() {
		it := m.items[m.row("Mi juego/2")]
		if it.file != "Mi juego-2.desktop" || it.exec != "juego --x" || !it.terminal || !it.launcher {
			t.Errorf("%+v", it)
		}
		m.rename(m.row("Mi juego/2"), "Otro nombre")
	})
	wait(t, "el lanzador renombrado", func() bool { return m.row("Otro nombre") >= 0 })
}

func TestCopyPasteTrashAndDrop(t *testing.T) {
	m := desk(t, "a.txt", "b.txt", "Sub/")
	m.use("select", m.row("a.txt"), only)
	m.use("copySelected", false)
	m.use("paste", -1)
	wait(t, "la copia", func() bool { return m.row("a (2).txt") >= 0 })
	// Cortar y pegar dentro de una carpeta.
	m.use("select", m.row("b.txt"), only)
	m.use("copySelected", true)
	on(func() {
		if !m.items[m.row("b.txt")].cut {
			t.Error("no se ve cortado")
		}
	})
	m.use("paste", m.row("Sub"))
	wait(t, "mover a la carpeta", func() bool { return m.row("b.txt") < 0 && sys.Exists(filepath.Join(m.folder, "Sub/b.txt")) })
	// Soltar un archivo de fuera en un sitio: queda fijo ahí.
	out := filepath.Join(os.Getenv("HOME"), "de fuera.txt")
	os.WriteFile(out, nil, 0o644)
	m.use("dropUrls", []string{"file://" + strings.ReplaceAll(out, " ", "%20") + "\r"}, 600, 300, false)
	wait(t, "lo soltado", func() bool {
		i := m.row("de fuera.txt")
		return i >= 0 && m.items[i].pos == m.f.dropCell(600, 300) && m.f.sticky(m.items[i])
	})
	if sys.Exists(out) {
		t.Error("en el mismo disco se mueve, no se copia")
	}
	// A la papelera, y arrastrar a una carpeta.
	m.use("select", m.row("a (2).txt"), only)
	m.use("trashSelected")
	wait(t, "la papelera", func() bool { return m.row("a (2).txt") < 0 && trashCount() == 1 })
	m.use("select", m.row("a.txt"), only)
	on(func() {
		if !m.isDropTarget(m.row("Sub")) || m.isDropTarget(m.row("a.txt")) || m.isDropTarget(m.row("de fuera.txt")) {
			t.Error("isDropTarget")
		}
	})
	m.use("dropSelectionOn", m.row("Sub"))
	wait(t, "arrastrar a la carpeta", func() bool { return m.names() == "Sub de fuera.txt" })
	m.use("emptyTrash")
	wait(t, "vaciar la papelera", func() bool { return trashCount() == 0 })
}

func TestPreferencesAreSavedLikePcmanfm(t *testing.T) {
	m := desk(t, "a")
	on(func() {
		m.ui.Emit("savePrefs", map[string]any{"fontFamily": "Serif", "fontSize": 14, "iconSize": 64, "fgColor": "#ff0000", "shadowOn": false, "shadowColor": "#000000",
			"singleClick": true, "showHidden": false, "marginW": 5, "marginH": 2, "workLeft": 1, "workTop": 2, "workRight": 3, "workBottom": 4,
			"tooltips": false, "allSticky": false, "shortcuts": []string{"Trash"}})
		p := m.f.(*pcmanfm)
		if m.iconSize != 64 || !m.singleClick || p.shadow != "" || p.work != [4]int{1, 2, 3, 4} || p.baseMargins != image.Pt(5, 2) || p.font.Size != 14 {
			t.Errorf("%+v %+v", m.settings, p)
		}
	})
	text := sys.ReadText(m.f.(*pcmanfm).settingsFile)
	for _, want := range []string{"[Desktop]", "DesktopCellMargins=@Size(5 2)", "DesktopIconSize=64", `Font="Serif,14,`, "ShadowColor=\n", "SingleClick=true", "DesktopShortcuts=Trash"} {
		if !strings.Contains(text, want) {
			t.Errorf("falta %s en\n%s", want, text)
		}
	}
	wait(t, "el acceso a la papelera", func() bool { return m.row("Papelera (vacía)") >= 0 })
	on(func() { m.ui.Emit("savePrefs", map[string]any{"shortcuts": []string{}}) })
	wait(t, "quitar el acceso", func() bool { return m.row("Papelera (vacía)") < 0 })
	// Un cambio hecho por pcmanfm-qt (reemplaza el archivo) se aplica al momento.
	sys.WriteAtomic(m.f.(*pcmanfm).settingsFile, "[Desktop]\nDesktopIconSize=32\n")
	wait(t, "el cambio de fuera", func() bool { return m.iconSize == 32 })
}

func TestLaunching(t *testing.T) {
	for in, want := range map[string][]string{
		`env A=B prog "con espacios" %f --x`: {"env", "A=B", "prog", "con espacios", "/a b.txt", "--x"},
		`sh -c "echo \"hola\" 100%%" %i`:     {"sh", "-c", `echo "hola" 100%`},
		`prog --file=%u`:                     {"prog", "--file=/a b.txt"},
	} {
		if got := apps.Expand(in, "/a b.txt"); !slices.Equal(got, want) {
			t.Errorf("%s → %q", in, got)
		}
	}
	dir := filepath.Join(t.TempDir(), "applications")
	os.MkdirAll(dir, 0o755)
	t.Setenv("XDG_DATA_DIRS", filepath.Dir(dir))
	write := func(id, extra string) {
		os.WriteFile(filepath.Join(dir, id), []byte("[Desktop Entry]\nType=Application\nName=X\nName[es]="+strings.TrimSuffix(id, ".desktop")+"\nExec=true %f\n"+extra), 0o644)
	}
	write("zeta.desktop", "MimeType=text/plain;\n")
	write("alfa.desktop", "MimeType=text/plain;\n")
	write("oculto.desktop", "MimeType=text/plain;\nNoDisplay=true\n")
	write("fotos.desktop", "MimeType=image/png;\n")
	os.WriteFile(filepath.Join(dir, "mimeapps.list"), []byte("[Added Associations]\ntext/plain=alfa.desktop;\n[Default Applications]\ntext/plain=zeta.desktop;\n"), 0o644)
	m := desk(t, "nota.txt")
	on(func() {
		var got []string
		for _, a := range m.appsFor(0) {
			got = append(got, fmt.Sprint(a["name"], a["isDefault"]))
		}
		if !slices.Equal(got, []string{"zetatrue", "alfafalse"}) {
			t.Error(got)
		}
		p := m.properties(0)
		if p["permissions"] != "rw-r--r--" || p["mime"] != "text/plain" || !strings.Contains(fmt.Sprint(p["size"]), "(4 bytes)") || p["location"] != m.folder {
			t.Errorf("%+v", p)
		}
	})
}

// Una expresión de QML que llama a Go no debe repetirse cada vez que se llama a otra cosa.
func TestCallsInsideBindingsDoNotLoop(t *testing.T) {
	m := desk(t, "a")
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "P.qml"), []byte(`import QtQuick
Window { required property var dm; visible: true; property string x: dm.cajaText("hola", "") + dm.count }`), 0o644)
	calls := 0
	on(func() {
		m.ui.Handle("cajaText", func(a qml.Args) any { calls++; return a.Str(0) })
		old := qml.Dir
		qml.Dir = dir
		w := qml.OpenDesktop("P.qml", m.Object(), "P1")
		qml.Dir = old
		for range 10 {
			m.ui.Emit("rowAt", 1, 1)
		}
		w.Close()
	})
	if calls != 1 {
		t.Errorf("se evaluó %d veces", calls)
	}
}
