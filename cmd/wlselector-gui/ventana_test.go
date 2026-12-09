// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
)

// La ventana principal de verdad (Qt sin pantalla) con la CLI de verdad, en una carpeta personal de mentira. Se usa como lo
// haría el usuario: llamando a las funciones de «Bridge» que llaman los botones.
var gui struct {
	home string
	b    *bridge
	err  error
}

func TestMain(m *testing.M) {
	for _, p := range []string{"ffmpeg", "ffprobe", "curl"} {
		if !sys.Has(p) {
			gui.err = errors.New("falta " + p)
		}
	}
	if gui.err == nil {
		gui.err = startGUI()
	}
	code := make(chan int, 1)
	go func() {
		code <- m.Run()
		os.RemoveAll(gui.home)
		os.Exit(<-code) // Qt ocupa el hilo principal hasta el final
	}()
	if gui.err == nil {
		qml.Exec()
	}
	select {}
}

func startGUI() error {
	home, err := os.MkdirTemp("", "wlselector-gui-")
	if err != nil {
		return err
	}
	gui.home = home
	bin := filepath.Join(home, "bin")
	os.MkdirAll(bin, 0o755)
	// MATE de mentira: gsettings lo acepta todo, y sin xrandr hay una sola pantalla.
	os.WriteFile(filepath.Join(bin, "gsettings"), []byte("#!/bin/sh\n[ \"$1\" = get ] && echo \"'zoom'\"\necho \"$@\" >> \"$HOME/gsettings.log\"\n"), 0o755)
	for _, p := range []string{"ffmpeg", "ffprobe", "curl", "nice", "sh"} {
		real, err := exec.LookPath(p)
		if err != nil {
			return err
		}
		os.Symlink(real, filepath.Join(bin, p))
	}
	if out, err := exec.Command("go", "build", "-o", filepath.Join(bin, "wlselector"), "../wlselector").CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	for k, v := range map[string]string{"HOME": home, "PATH": bin, "WLSELECTOR_CLI": filepath.Join(bin, "wlselector"), "WLSELECTOR_BACKEND": "mate",
		"XDG_CACHE_HOME": home + "/.cache", "XDG_DATA_HOME": home + "/.local/share", "XDG_CONFIG_HOME": home + "/.config",
		"QT_QPA_PLATFORM": "offscreen", "QT_QUICK_BACKEND": "software", "XDG_CURRENT_DESKTOP": "MATE"} {
		os.Setenv(k, v)
	}
	os.Unsetenv("WLSELECTOR_DB")
	gui.b = newBridge()
	if !openMain(gui.b) {
		return errors.New("la ventana no se abrió")
	}
	return nil
}

// on ejecuta f en el hilo principal y espera.
func on(f func()) {
	done := make(chan struct{})
	qml.Post(func() { f(); close(done) })
	<-done
}

// wait espera a que se cumpla algo, mirándolo en el hilo principal.
func wait(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for limit := time.Now().Add(20 * time.Second); time.Now().Before(limit); time.Sleep(20 * time.Millisecond) {
		good := false
		on(func() { good = ok() })
		if good {
			return
		}
	}
	out, _ := exec.Command(gui.b.cli, "list").CombinedOutput()
	t.Fatalf("no llegó: %s\n%s", what, out)
}

// use llama a una función de Bridge como lo hacen los botones de la ventana.
func use(name string, args ...any) { on(func() { gui.b.Emit(name, args...) }) }

// names son los fondos que muestra la ventana (sin los oficiales de neko-void, si el equipo los tiene).
func names() []string {
	var out []string
	for _, w := range (jsonv.V{Any: gui.b.wallpapers}).List() {
		if !strings.HasPrefix(w.Get("path").StrOr(""), gui.home) {
			continue
		}
		n := w.Get("name").StrOr("")
		if w.Get("favorite").BoolOr(false) {
			n += "★"
		}
		out = append(out, n)
	}
	return out
}

func shows(want ...string) func() bool {
	return func() bool { return fmt.Sprint(names()) == fmt.Sprint(want) }
}

func idOf(name string) (id string) {
	on(func() {
		for _, w := range (jsonv.V{Any: gui.b.wallpapers}).List() {
			if w.Get("name").StrOr("") == name {
				id = w.Get("id").StrOr("")
			}
		}
	})
	return
}

func media(t *testing.T, path string, args ...string) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if out, err := exec.Command("ffmpeg", append(append([]string{"-v", "error", "-y", "-f", "lavfi", "-i"}, args...), path)...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	old := time.Now().Add(-time.Minute)
	os.Chtimes(path, old, old)
	return path
}

func TestMainWindow(t *testing.T) {
	if gui.err != nil {
		t.Skip(gui.err)
	}
	b, dir := gui.b, filepath.Join(gui.home, "Mis fondos")
	wait(t, "la carpeta propia", func() bool { return b.sync.defaultFolder == filepath.Join(gui.home, "Pictures/WLSelector") })
	wait(t, "el escritorio", func() bool { return b.backend == "mate" && b.loaded })

	// Importar una carpeta con un vídeo más grande que la pantalla (la de Qt sin pantalla es de 800×800).
	media(t, dir+"/a.png", "testsrc=s=1600x900", "-frames:v", "1")
	media(t, dir+"/b.jpg", "testsrc=s=300x200", "-frames:v", "1")
	media(t, dir+"/grande.mp4", "testsrc=s=1280x960:r=30:d=1", "-pix_fmt", "yuv420p")
	on(func() { b.largePolicy = "30" }) // como si ya hubiera elegido «convertir a 30 fps y no volver a preguntar»
	use("importPaths", []string{"file://" + strings.ReplaceAll(dir, " ", "%20")})
	wait(t, "la conversión", shows("a", "b", "grande (800p30)"))
	wait(t, "las miniaturas", func() bool {
		for _, w := range (jsonv.V{Any: b.wallpapers}).List() {
			if !sys.NotEmpty(w.Get("thumb").StrOr("")) {
				return false
			}
		}
		return !b.tasks.running
	})

	use("setFavorite", idOf("b"), true)
	wait(t, "el favorito", shows("a", "b★", "grande (800p30)"))

	// Aplicar, y ajustar el que está puesto: la copia lo sustituye también en el escritorio.
	use("apply", idOf("a"))
	a := idOf("a")
	wait(t, "el fondo aplicado", func() bool { return b.currentID == a && !b.busy })
	use("adjustImage", dir+"/a.png", "a", 0.5, 0.5, 0, 175, "black", false)
	wait(t, "el ajuste", shows("a (800x800)", "b★", "grande (800p30)"))
	fitted := idOf("a (800x800)")
	wait(t, "la copia puesta", func() bool { return b.currentID == fitted })
	if log := sys.ReadText(gui.home + "/gsettings.log"); !strings.Contains(log, "a (800x800).jpg") {
		t.Error("no se aplicó la copia:", log)
	}

	// Copiar un archivo a una carpeta añadida lo muestra solo.
	media(t, filepath.Join(gui.home, "c.png"), "testsrc=s=200x200", "-frames:v", "1")
	os.Rename(filepath.Join(gui.home, "c.png"), dir+"/c.png")
	wait(t, "el archivo copiado", shows("a (800x800)", "b★", "c", "grande (800p30)"))

	// Quitar (el archivo se queda) y eliminar a la papelera.
	use("removeWallpaper", idOf("c"))
	wait(t, "quitarlo", shows("a (800x800)", "b★", "grande (800p30)"))
	if !sys.Exists(dir + "/c.png") {
		t.Error("borró el archivo")
	}
	use("removeMany", []string{idOf("b"), fitted}, true)
	wait(t, "la papelera", shows("grande (800p30)"))
	if sys.Exists(dir+"/b.jpg") || sys.Exists(dir+"/a (800x800).jpg") {
		t.Error("los archivos siguen en su sitio")
	}
	wait(t, "el original de la copia ajustada, también a la papelera", func() bool { return !sys.Exists(dir + "/a.png") })

	// Descargar un enlace y aplicarlo.
	ts := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer ts.Close()
	use("linkDownload", ts.URL+"/grande.mp4", "directo", 480, false, "Bajado: 1/2", false)
	wait(t, "la descarga", shows("grande (800p30)", "Bajado 1 2 (480p)"))

	// Los ajustes llegan a la CLI y vuelven.
	use("setVideoSettings", 2, false, 33, true, 40)
	wait(t, "los ajustes de pausa y sonido", func() bool {
		c := sys.ReadText(gui.home + "/.config/wlselector/mate.conf")
		return strings.Contains(c, "battery_level=33") && strings.Contains(c, "sound=true") && strings.Contains(c, "volume=40")
	})
	use("registerMateShortcut")
	wait(t, "los atajos", func() bool {
		return strings.Contains(sys.ReadText(gui.home+"/gsettings.log"), "wlselector-peek/ binding '<Mod4><Alt>d'")
	})

	// Un cambio hecho desde la terminal se ve en la ventana.
	if err := exec.Command(b.cli, "favorite", idOf("grande (800p30)")).Run(); err != nil {
		t.Fatal(err)
	}
	wait(t, "el cambio desde la terminal", shows("grande (800p30)★", "Bajado 1 2 (480p)"))

	// Ajustes → Biblioteca: el gestor de archivos elegido se guarda, y quitar la carpeta quita sus fondos (no los archivos).
	use("setFileManager", "org.kde.dolphin.desktop")
	wait(t, "el gestor de archivos", func() bool { return preferredFileManager() == "org.kde.dolphin.desktop" })
	use("setFileManager", "")
	wait(t, "volver al automático", func() bool { return preferredFileManager() == "" })
	use("removeFolder", dir)
	wait(t, "quitar la carpeta", shows("Bajado 1 2 (480p)")) // la descarga está en la carpeta propia, que sigue
	if !sys.Exists(dir + "/grande.mp4") {
		t.Error("quitar la carpeta no debe borrar sus archivos")
	}
	if out, _ := exec.Command(b.cli, "folders").CombinedOutput(); strings.Contains(string(out), dir+" ") {
		t.Error("la carpeta sigue en la biblioteca:", string(out))
	}
}
