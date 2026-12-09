// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package plasma

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/pause"
)

type call struct {
	prog string
	args []string
}

// fake responde lo mismo a todo, salvo a kscreen-doctor.
type fake struct {
	stdout, stderr, kscreen string
	err                     error
	calls                   []call
}

func (f *fake) run(prog string, args ...string) (string, string, error) {
	f.calls = append(f.calls, call{prog, args})
	if prog == "kscreen-doctor" {
		return f.kscreen, "", nil
	}
	return f.stdout, f.stderr, f.err
}

func (f *fake) lastScript() string { a := f.calls[len(f.calls)-1].args; return a[len(a)-1] }

// failed es el error de un programa que terminó mal.
func failed() error { return exec.Command("false").Run() }

// newBackend es un escritorio con (o sin) plugin de vídeo «instalado».
func newBackend(t *testing.T, f *fake, plugin bool) *Backend {
	dir := t.TempDir()
	if plugin {
		os.MkdirAll(filepath.Join(dir, VideoPlugin), 0o755)
	}
	return &Backend{f.run, "/no/existe", []string{dir}}
}

func file(t *testing.T, name string) *backend.Wallpaper {
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return backend.FromPath(p)
}

func isKind(err error, k backend.ErrorKind) bool {
	e, ok := err.(*backend.Error)
	return ok && e.Kind == k
}

// Fragmento REAL escrito por Plasma 6.7.5 con el plugin de vídeo activo.
const real = `[Containments][1]
activityId=
formfactor=0
lastScreen=0
location=0
plugin=org.kde.plasma.folder
wallpaperplugin=luisbocanegra.smart.video.wallpaper.reborn

[Containments][1][ConfigDialog]
DialogHeight=1006

[Containments][1][Wallpaper][luisbocanegra.smart.video.wallpaper.reborn][General]
VideoUrls=[{"filename":"file:///home/usuario/Pictures/Wallpapers/Videos/Video de prueba - 1080p.mp4","enabled":true,"duration":0,"customDuration":0,"playbackRate":0,"alternativePlaybackRate":0,"loop":false,"dayNightPhase":4}]

[Containments][1][Wallpaper][org.kde.image][General]
Image=file:///home/usuario/Pictures/Wallpapers/imagen-de-prueba.png
SlidePaths=/usr/share/wallpapers/

[Containments][2]
formfactor=2
location=4
plugin=org.kde.panel
`

func TestAppliesStaticWithExpectedCommand(t *testing.T) {
	f, w := &fake{}, file(t, "a.png")
	if err := newBackend(t, f, false).Apply(w, ""); err != nil {
		t.Fatal(err)
	}
	if c := f.calls[0]; c.prog != "plasma-apply-wallpaperimage" || len(c.args) != 1 || c.args[0] != w.Path {
		t.Fatalf("%+v", c)
	}
}

func TestAppliesVideoViaEvaluateScriptWithEscapedPath(t *testing.T) {
	f, w := &fake{}, file(t, `mi "video" <raro> & más.mp4`)
	if err := newBackend(t, f, true).Apply(w, ""); err != nil {
		t.Fatal(err)
	}
	args := strings.Join(f.calls[0].args, " ")
	if f.calls[0].prog != "gdbus" || !strings.Contains(args, "--timeout") || !strings.Contains(args, "/PlasmaShell --method org.kde.PlasmaShell.evaluateScript") {
		t.Fatal(args)
	}
	// Las comillas de la ruta van escapadas; lo demás, tal cual (gdbus estropea los «&»).
	for _, want := range []string{`d.wallpaperPlugin = "` + VideoPlugin + `"`, `writeConfig("VideoUrls"`,
		`mi \"video\" <raro> & más.mp4`, `"dayNightPhase":4`} {
		if !strings.Contains(f.lastScript(), want) {
			t.Errorf("falta %s en\n%s", want, f.lastScript())
		}
	}
}

func TestVideoRequiresPluginAndCapabilityFollowsIt(t *testing.T) {
	f, w := &fake{}, file(t, "a.mp4")
	without := newBackend(t, f, false)
	if without.Capabilities().Video || !isKind(without.Apply(w, ""), backend.Unsupported) {
		t.Fatal("sin plugin no hay vídeo")
	}
	if !newBackend(t, f, true).Capabilities().Video || len(f.calls) != 0 {
		t.Fatal("con plugin sí")
	}
}

func TestRejectsMonitorAndMissingFile(t *testing.T) {
	f := &fake{}
	b := newBackend(t, f, true)
	// kscreen-doctor no devuelve pantallas → «no hay ninguna pantalla DP-1».
	if err := b.Apply(file(t, "a.png"), "DP-1"); !isKind(err, backend.Unsupported) {
		t.Fatal(err)
	}
	if err := b.Apply(backend.FromPath("/no/existe.png"), ""); !isKind(err, backend.NotFound) {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if c.prog != "kscreen-doctor" {
			t.Fatal("aplicó algo:", c)
		}
	}
}

// Recorte de `kscreen-doctor -j` real (Plasma 6.7.5) + una segunda pantalla a la derecha con escala 1,5.
const kscreen = `{"outputs":[
	{"id":2,"name":"HDMI-A-1","enabled":true,"priority":2,"pos":{"x":1920,"y":0},"size":{"width":3840,"height":2160},"scale":1.5,"rotation":1},
	{"id":1,"name":"eDP-1","enabled":true,"priority":1,"pos":{"x":0,"y":0},"size":{"width":1920,"height":1080},"scale":1,"rotation":1},
	{"id":3,"name":"DP-2","enabled":false,"priority":0,"pos":{"x":0,"y":0},"size":{"width":800,"height":600},"scale":1,"rotation":1}]}`

func TestParsesKscreenOutputsInPlasmaOrder(t *testing.T) {
	m := parseKscreen(kscreen)
	if len(m) != 2 || m[0].Name != "eDP-1" || !m[0].Primary {
		t.Fatalf("%+v", m)
	}
	if m[1] != (backend.Monitor{Name: "HDMI-A-1", X: 1920, Width: 2560, Height: 1440}) {
		t.Fatalf("%+v", m[1])
	}
}

func TestAppliesOnOneMonitorByItsPosition(t *testing.T) {
	f, w := &fake{stdout: "('aplicados=1',)", kscreen: kscreen}, file(t, "b.png")
	if err := newBackend(t, f, true).Apply(w, "HDMI-A-1"); err != nil {
		t.Fatal(err)
	}
	s := f.lastScript()
	if !strings.Contains(s, "g.x != 1920 || g.y != 0") || !strings.Contains(s, `"file://`+w.Path+`"`) || strings.Contains(s, `\n`) {
		t.Fatal(s)
	}
	// Si Plasma no tiene escritorio en esa pantalla, es un error (no un éxito silencioso).
	g := &fake{stdout: "('aplicados=0',)", kscreen: kscreen}
	if newBackend(t, g, true).Apply(w, "eDP-1") == nil {
		t.Fatal("debía fallar")
	}
}

func TestCurrentPerScreenUsesLastScreen(t *testing.T) {
	two := real + "\n[Containments][7]\nlastScreen=1\nplugin=org.kde.plasma.folder\nwallpaperplugin=org.kde.image\n\n" +
		"[Containments][7][Wallpaper][org.kde.image][General]\nImage=file:///x/Segunda.png\n"
	if w := parseCurrent(two, 1); w == nil || w.Path != "/x/Segunda.png" {
		t.Fatalf("%+v", w)
	}
	if w := parseCurrent(two, 0); w == nil || w.Kind != backend.Video {
		t.Fatalf("%+v", w)
	}
}

func TestErrorMapping(t *testing.T) {
	w := file(t, "a.png")
	apply := func(f *fake) error { return newBackend(t, f, false).Apply(w, "") }
	// Herramienta ausente.
	if err := apply(&fake{err: exec.ErrNotFound}); !isKind(err, backend.Unavailable) {
		t.Error(err)
	}
	// plasmashell colgado: /PlasmaShell no existe (caso real).
	if err := apply(&fake{err: failed(), stderr: "Error: GDBus.Error:org.freedesktop.DBus.Error.UnknownObject: No such object path '/PlasmaShell'"}); !isKind(err, backend.Unavailable) {
		t.Error(err)
	}
	// Salida solo por stdout: no se pierde el mensaje.
	if err := apply(&fake{err: failed(), stdout: "motivo en stdout"}); !isKind(err, backend.CommandFailed) || !strings.HasSuffix(err.Error(), ": motivo en stdout") {
		t.Error(err)
	}
	// Sin ninguna salida.
	if err := apply(&fake{err: failed()}); !isKind(err, backend.CommandFailed) || !strings.Contains(err.Error(), "plasmashell") {
		t.Error(err)
	}
}

func TestCurrentPrefersActivePlugin(t *testing.T) {
	// Con el plugin de vídeo activo, manda el vídeo aunque quede `Image=` guardado.
	if w := parseCurrent(real, -1); w == nil || w.Kind != backend.Video || w.Path != "/home/usuario/Pictures/Wallpapers/Videos/Video de prueba - 1080p.mp4" {
		t.Fatalf("%+v", w)
	}
	img := strings.Replace(real, "wallpaperplugin="+VideoPlugin, "wallpaperplugin=org.kde.image", 1)
	if w := parseCurrent(img, -1); w == nil || w.Kind != backend.Static || w.Path != "/home/usuario/Pictures/Wallpapers/imagen-de-prueba.png" {
		t.Fatalf("%+v", w)
	}
}

func TestCurrentEdgeCases(t *testing.T) {
	i := strings.Index(real, "VideoUrls=") + len("VideoUrls=")
	j := i + strings.Index(real[i:], "\n")
	for name, text := range map[string]string{
		"lista vacía":        real[:i] + real[j:],
		"todos desactivados": strings.Replace(real, `"enabled":true`, `"enabled":false`, 1),
		"sin configuración":  "",
	} {
		if w := parseCurrent(text, -1); w != nil {
			t.Errorf("%s: %+v", name, w)
		}
	}
	// Sin `wallpaperplugin`, se usa Image= (configuración antigua).
	old := "[Containments][1][Wallpaper][org.kde.image][General]\nImage=file:///x/Gato%20Negro.png\n"
	if w := parseCurrent(old, -1); w == nil || w.Path != "/x/Gato Negro.png" {
		t.Fatalf("%+v", w)
	}
}

func TestPercentDecodeHandlesEdges(t *testing.T) {
	for in, want := range map[string]string{"a%20b": "a b", "a%20": "a ", "100%": "100%", "%zz": "%zz"} {
		if got := percentDecode(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
}

func TestPauseSettingsParseAndDefaults(t *testing.T) {
	if parsePause("") != pause.Default() {
		t.Fatal("por defecto")
	}
	cfg := "[Containments][1][Wallpaper][" + VideoPlugin + "][General]\nPauseMode=2\nBatteryPausesVideo=false\nPauseBatteryLevel=25\n" +
		"[Containments][7][Wallpaper][" + VideoPlugin + "][General]\nPauseMode=3\n"
	if s := parsePause(cfg); s != (pause.Settings{Mode: 2, BatteryPauses: false, BatteryPercent: 25, Volume: 50}) {
		t.Fatalf("%+v", s)
	}
	// Sonido: MuteMode distinto de 5 (siempre en silencio) = suena; Volume va de 0 a 1.
	cfg = "[Containments][1][Wallpaper][" + VideoPlugin + "][General]\nMuteMode=4\nVolume=0.35\n"
	if s := parsePause(cfg); !s.Sound || s.Volume != 35 {
		t.Fatalf("%+v", s)
	}
	// Solo con la sección del plugin de imagen: valores por defecto.
	if parsePause("[Containments][1][Wallpaper][org.kde.image][General]\nPauseMode=3\n") != pause.Default() {
		t.Fatal("leyó la del plugin de imagen")
	}
}

func TestPauseSettingsScriptAndValidation(t *testing.T) {
	f := &fake{}
	b := newBackend(t, f, true)
	s := pause.Settings{Mode: 1, BatteryPauses: false, BatteryPercent: 30, Sound: true, Volume: 70}
	if err := b.SetPauseSettings(s); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`writeConfig("PauseMode", 1)`, `writeConfig("BatteryPausesVideo", false)`, `writeConfig("PauseBatteryLevel", 30)`,
		`writeConfig("MuteMode", 4)`, `writeConfig("Volume", 0.70)`} {
		if !strings.Contains(f.lastScript(), want) {
			t.Errorf("falta %s", want)
		}
	}
	s.Mode = 9
	if b.SetPauseSettings(s) == nil {
		t.Fatal("aceptó un modo inexistente")
	}
	s.Mode, s.Volume = 1, 101
	if b.SetPauseSettings(s) == nil {
		t.Fatal("aceptó un volumen imposible")
	}
}

// Con el fondo de escenas en vivo, el fondo actual es la escena (su project.json).
func TestCurrentScene(t *testing.T) {
	text := strings.Replace(real, "wallpaperplugin=luisbocanegra.smart.video.wallpaper.reborn", "wallpaperplugin="+ScenePlugin, 1) +
		"\n[Containments][1][Wallpaper][" + ScenePlugin + "][General]\nScene=/home/u/Pictures/nekowallpapers/Mi escena/project.json\nFps=30\n"
	w := parseCurrent(text, -1)
	if w == nil || w.Kind != backend.Scene || w.Path != "/home/u/Pictures/nekowallpapers/Mi escena/project.json" {
		t.Fatalf("%+v", w)
	}
	body := (&Backend{}).sceneBody("/a b/project.json")
	for _, want := range []string{`d.wallpaperPlugin = "` + ScenePlugin + `"`, `d.writeConfig("Scene", "/a b/project.json")`, `"PauseMode"`} {
		if !strings.Contains(body, want) {
			t.Errorf("falta %s en\n%s", want, body)
		}
	}
}
