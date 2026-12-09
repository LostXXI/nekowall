// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// wlselector es el programa de terminal de WLSelector. La interfaz gráfica (wlselector-gui) lo usa para todo: le pide JSON
// con --json y lee su salida de errores («error: …»).
package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector"
	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/colors"
	"github.com/LostXXI/wlselector/internal/core"
	"github.com/LostXXI/wlselector/internal/gpu"
	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/library"
	"github.com/LostXXI/wlselector/internal/mate"
	"github.com/LostXXI/wlselector/internal/niri"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/plasma"
	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/wlr"
	"github.com/LostXXI/wlselector/internal/x11"
)

//go:embed ayuda.txt
var help string

func main() {
	sys.MoveLegacy() // las carpetas de cuando se llamaba NekoWall
	sys.AddUserBin()
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// ── Argumentos ──────────────────────────────────────────────────────────────

// options son los argumentos de una orden: «--nombre», «--nombre valor» y sueltos.
type options []string

// withValue son las opciones a las que sigue un valor.
var withValue = []string{"--height", "--width", "--fps", "--scale", "--scale-x", "--scale-y", "--x", "--y", "--fill", "--monitor",
	"--format", "--convert", "--codec", "--title", "--out", "--gui", "--pause-mode", "--battery", "--battery-level", "--folders", "--tone",
	"--sort", "--type", "--resolution", "--page", "--genre", "--size", "--time", "--set", "--shm", "--quality", "--live", "--sound"}

func (o options) has(name string) bool { return slices.Contains(o, name) }

// value es el valor de «--nombre valor» (ok = false si no está).
func (o options) value(name string) (string, bool) {
	if i := slices.Index(o, name); i >= 0 && i+1 < len(o) {
		return o[i+1], true
	}
	return "", false
}

func (o options) or(name, d string) string {
	if v, ok := o.value(name); ok {
		return v
	}
	return d
}

// integer es un número entero no negativo.
func (o options) integer(name string, d int) (int, error) {
	v, ok := o.value(name)
	if !ok {
		return d, nil
	}
	n, err := strconv.ParseUint(v, 10, 31)
	if err != nil {
		return 0, fmt.Errorf("%s inválido", name)
	}
	return int(n), nil
}

// number es un número con decimales, o nil si no está.
func (o options) number(name string) (*float64, error) {
	v, ok := o.value(name)
	if !ok {
		return nil, nil
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return nil, fmt.Errorf("%s inválido", name)
	}
	return &n, nil
}

// args son los argumentos sueltos (ni opciones ni sus valores).
func (o options) args() []string {
	var out []string
	for i, a := range o {
		if !strings.HasPrefix(a, "--") && (i == 0 || !slices.Contains(withValue, o[i-1])) {
			out = append(out, a)
		}
	}
	return out
}

// first es el primer argumento suelto, o un error que dice qué falta.
func (o options) first(what string) (string, error) {
	if a := o.args(); len(a) > 0 {
		return a[0], nil
	}
	return "", errors.New("falta " + what)
}

func printJSON(v any) { fmt.Println(jsonv.Text(v)) }

// ── Carpetas de WLSelector ────────────────────────────────────────────────────

func dbPath() string {
	if p := os.Getenv("WLSELECTOR_DB"); p != "" {
		return p
	}
	return filepath.Join(sys.DataDir(), "library.db")
}

// followPortable: si la versión portable está en otra ruta que la última vez (el USB se montó en otro sitio, se movió la
// carpeta, se copió), los fondos de dentro de ella se buscan en la ruta nueva. Las miniaturas viajan con ella.
func followPortable(lib *library.Library) {
	dir := sys.Portable()
	if dir == "" {
		return
	}
	const key = "portable_dir"
	old, ok, err := lib.State(key)
	if err != nil || ok && old == dir {
		return
	}
	if ok {
		if moved, err := lib.Relocate(old, dir); err == nil {
			for _, m := range moved {
				os.Rename(thumbPath(m.OldID), thumbPath(m.NewID))
			}
		}
	}
	lib.SetState(key, dir)
}

func thumbsDir() string { return filepath.Join(sys.CacheDir(), "thumbs") }

func thumbPath(id string) string { return filepath.Join(thumbsDir(), id+".jpg") }

// picturesDir es la carpeta de imágenes del usuario (XDG_PICTURES_DIR de ~/.config/user-dirs.dirs; si no, ~/Pictures).
func picturesDir() string {
	home := os.Getenv("HOME")
	for _, l := range sys.Lines(sys.ReadText(filepath.Join(sys.ConfigHome(), "user-dirs.dirs"))) {
		v, ok := strings.CutPrefix(strings.TrimSpace(l), "XDG_PICTURES_DIR=")
		if !ok {
			continue
		}
		p := strings.Trim(strings.TrimSpace(v), `"`)
		if rest, ok := strings.CutPrefix(p, "$HOME"); ok {
			p = filepath.Join(home, rest)
		}
		if p = filepath.Clean(p); filepath.IsAbs(p) && p != filepath.Clean(home) {
			return p
		}
	}
	return filepath.Join(home, "Pictures")
}

// defaultFolder es la carpeta propia de WLSelector: «WLSelector» dentro de Imágenes (en la portable, «fondos» junto a
// «datos»). Se crea y se vigila sola; lo que se copia ahí aparece en la biblioteca. Si el usuario deja de vigilarla, no se
// vuelve a crear. "" si no se puede. Queda guardada: quien venía de NekoWall sigue con la suya («nekowallpapers»).
func defaultFolder(lib *library.Library) string {
	const key = "default_folder"
	p, ok, err := lib.State(key)
	if err != nil {
		return ""
	}
	if ok {
		if !sys.IsDir(p) {
			folders, _ := lib.Folders()
			if slices.Contains(folders, p) && os.MkdirAll(p, 0o755) != nil {
				return ""
			}
		}
		return p
	}
	p = filepath.Join(picturesDir(), "WLSelector")
	if d := sys.Portable(); d != "" { // la versión portable lleva sus fondos consigo
		p = filepath.Join(d, "fondos")
	}
	if os.MkdirAll(p, 0o755) != nil {
		return ""
	}
	if p, err = sys.Canonical(p); err != nil {
		return ""
	}
	if _, err := lib.Import(p); err != nil { // la registra como carpeta vigilada
		return ""
	}
	if lib.SetState(key, p) != nil {
		return ""
	}
	return p
}

// linkOfficial vincula los fondos oficiales de neko-void (paquete «neko-backgrounds») como carpeta vigilada, una sola vez
// y solo en neko-void (se reconoce por marker, un archivo que trae el paquete): en otro sistema dir puede tener cualquier
// cosa. Si el usuario la quita, no vuelve. Los archivos son del sistema: WLSelector solo los lee.
func linkOfficial(lib *library.Library, marker, dir string) {
	const key = "official_folder"
	if _, done, err := lib.State(key); done || err != nil || !sys.IsFile(marker) || !sys.IsDir(dir) {
		return
	}
	dir, err := sys.Canonical(dir)
	if err != nil {
		return
	}
	if _, err := lib.Import(dir); err == nil {
		lib.SetState(key, dir)
	}
}

// ── Escritorio ──────────────────────────────────────────────────────────────

// detectBackend elige el escritorio según el entorno; WLSELECTOR_BACKEND=mate|plasma|niri|wlroots|xfce|lxqt|x11 lo fuerza.
func detectBackend() backend.Backend {
	switch name := os.Getenv("WLSELECTOR_BACKEND"); name {
	case "xfce", "lxqt", "x11":
		return x11.New(name)
	case "mate":
		return mate.New()
	case "plasma":
		return plasma.New()
	case "niri":
		return niri.Backend{}
	case "wlroots", "wlr":
		return wlr.Backend{}
	}
	switch {
	case niri.IsCurrentDesktop():
		return niri.Backend{}
	case wlr.IsCurrentDesktop():
		return wlr.Backend{}
	case mate.IsCurrentDesktop():
		return mate.New()
	case x11.IsCurrentDesktop():
		return x11.New("")
	}
	return plasma.New()
}

// ── Órdenes ─────────────────────────────────────────────────────────────────

func run(args []string) error {
	cmd := "help"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	opts := options(args)
	switch cmd {
	case "help", "-h", "--help":
		fmt.Print(help)
		return nil
	case "version", "--version":
		fmt.Println("WLSelector", wlselector.Version())
		return nil
	case "gui":
		return errors.New("usa el programa `wlselector-gui` (carpeta app/)")
	case "hud":
		return errors.New("usa el programa `wlselector-gui --hud` (carpeta app/)")

	// Procesos internos: los vigilantes de los vídeos de fondo (los lanza apply) y la restauración al iniciar sesión.
	case mate.Watcher:
		legacy := "" // con ruta: autostart de versiones anteriores
		if len(args) > 0 {
			legacy = args[0]
		}
		return mate.RunWatcher(legacy)
	case niri.Watcher:
		niri.RunWatcher()
		return nil
	case wlr.Watcher:
		wlr.RunWatcher()
		return nil
	case x11.Watcher:
		return x11.RunWatcher()
	case "_x11-restore":
		return x11.Restore()
	case "_niri-restore":
		n, err := niri.Backend{}.Restore()
		return say(fmt.Sprint("Vídeos de fondo restaurados: ", n), err)
	case "_wlr-restore":
		n, err := wlr.Backend{}.Restore()
		return say(fmt.Sprint("Fondos restaurados: ", n), err)

	// Integración con cada escritorio.
	case "wlr-desktop-icons":
		return desktopIcons(cmd, opts, wlr.DesktopIconsEnabled, wlr.SetDesktopIcons)
	case "x11-desktop-icons":
		return desktopIcons(cmd, opts, x11.DesktopIconsEnabled, x11.SetDesktopIcons)
	case "x11-shortcut":
		if opts.has("--remove") {
			return say("Arranque y atajos quitados", errors.Join(x11.Unregister(), wlr.Unregister()))
		}
		return shortcut(cmd, opts, x11.RegisterShortcut)
	case "mate-desktop-icons":
		return desktopIcons(cmd, opts, mate.DesktopIconsEnabled, mate.SetDesktopIcons)
	case "wlr-shortcut":
		return shortcut(cmd, opts, wlr.RegisterShortcut)
	case "niri-shortcut":
		return shortcut(cmd, opts, niri.RegisterShortcut)
	case "gpu":
		return gpuCommand(opts)
	case "hw":
		return hwCommand(opts)
	case "steam":
		return steamCommand(opts)
	case "_va-probe":
		return vaProbe(opts)
	case "_scene":
		return liveScene(opts)
	case "peek":
		toggle := mate.TogglePeek
		if x11.IsCurrentDesktop() {
			toggle = x11.TogglePeek
		}
		shown, err := toggle()
		if shown {
			return say("Escritorio visible (vídeo en pausa)", err)
		}
		return say("Vídeo de fondo reanudado", err)
	}

	f, ok := commands[cmd]
	if !ok {
		return fmt.Errorf("comando desconocido: %s (prueba `wlselector help`)", cmd)
	}
	lib, err := library.Open(dbPath())
	if err != nil {
		return err
	}
	defer lib.Close()
	followPortable(lib)
	a := &app{Service: &core.Service{Library: lib, Backend: detectBackend()}, json: opts.has("--json"), progress: opts.has("--progress")}
	a.SceneVideo, a.SceneLive = a.sceneVideo, a.sceneLive
	return f(a, slices.DeleteFunc(opts, func(s string) bool { return s == "--json" || s == "--progress" }))
}

// say imprime el mensaje si no hubo error.
func say(msg string, err error) error {
	if err == nil {
		fmt.Println(msg)
	}
	return err
}

// gpuCommand dice si la gráfica se trata como antigua, o lo fuerza.
func gpuCommand(o options) error {
	if len(o) > 0 {
		if !slices.Contains([]string{"old", "normal", "auto"}, o[0]) {
			return fmt.Errorf("uso: wlselector gpu [auto|old|normal] (no «%s»)", o[0])
		}
		if err := gpu.Force(o[0]); err != nil {
			return err
		}
	}
	text := "normal: efectos y decodificación por hardware"
	if gpu.Old() {
		text = "antigua: la interfaz se dibuja con el procesador y los vídeos se decodifican sin la gráfica"
	}
	how := "detectado"
	if gpu.Forced() != "" {
		how = "elegido por ti; «wlselector gpu auto» para detectarlo"
	}
	fmt.Printf("Gráfica %s (%s)\n", text, how)
	return nil
}

func desktopIcons(cmd string, o options, enabled func() bool, set func(on bool, gui string) (string, error)) error {
	what := "status"
	if len(o) > 0 {
		what = o[0]
	}
	if what == "status" {
		fmt.Println(map[bool]string{true: "on", false: "off"}[enabled()])
		return nil
	}
	if what != "on" && what != "off" {
		return fmt.Errorf("uso: wlselector %s on|off|status --gui RUTA (no «%s»)", cmd, what)
	}
	gui, ok := o.value("--gui")
	if !ok {
		return errors.New("falta --gui /ruta/a/wlselector-gui")
	}
	return say(set(what == "on", gui))
}

func shortcut(cmd string, o options, register func(cli, gui string) (string, error)) error {
	gui, ok := o.value("--gui")
	if !ok {
		return fmt.Errorf("uso: wlselector %s --gui /ruta/a/wlselector-gui", cmd)
	}
	cli, err := os.Executable()
	if err != nil {
		return err
	}
	return say(register(cli, gui))
}

// app es lo que necesitan las órdenes que usan la biblioteca.
type app struct {
	*core.Service
	json     bool // salida para la interfaz gráfica
	progress bool // --progress: el avance de las tareas largas («progress N»), para la interfaz gráfica
}

var commands = map[string]func(*app, options) error{
	"import": (*app).cmdImport, "list": (*app).cmdList, "apply": (*app).cmdApply, "next": (*app).cmdNext, "previous": (*app).cmdPrevious,
	"restore": (*app).cmdRestore, "monitors": (*app).cmdMonitors, "favorite": (*app).cmdFavorite, "remove": (*app).cmdRemove,
	"sync": (*app).cmdSync, "folders": (*app).cmdFolders, "status": (*app).cmdStatus, "thumbs": (*app).cmdThumbs, "probe": (*app).cmdProbe,
	"optimize": (*app).cmdOptimize, "link-info": (*app).cmdLinkInfo, "link-preview": (*app).cmdLinkPreview,
	"link-download": (*app).cmdLinkDownload, "fit-source": (*app).cmdFitSource, "relocate": (*app).cmdRelocate,
	"video-settings": (*app).cmdVideoSettings, "colors": (*app).cmdColors, "desktop-reset": (*app).cmdDesktopReset, "trial": (*app).cmdTrial, "scene": (*app).cmdScene,
	colors.Updater: func(a *app, _ options) error { return colors.Update(a.Backend.Name(), a.mainWallpaper()) },
	migrateCommand: (*app).cmdMigrate,
}

func (a *app) cmdImport(o options) error {
	if len(o) == 0 {
		return errors.New("falta la ruta")
	}
	var total library.ImportReport
	for _, p := range o {
		r, err := a.Library.Import(p)
		if err != nil {
			r.Errors = []library.FileError{{Path: p, Msg: err.Error()}}
		}
		total.Added += r.Added
		total.Duplicates += r.Duplicates
		total.Unsupported += r.Unsupported
		total.Errors = append(total.Errors, r.Errors...)
	}
	if a.json {
		errs := []any{}
		for _, e := range total.Errors {
			errs = append(errs, map[string]any{"path": e.Path, "error": e.Msg})
		}
		printJSON(map[string]any{"added": total.Added, "duplicates": total.Duplicates, "unsupported": total.Unsupported, "errors": errs})
		return nil
	}
	fmt.Printf("Añadidos: %d · duplicados: %d · no soportados: %d · errores: %d\n", total.Added, total.Duplicates, total.Unsupported, len(total.Errors))
	for _, e := range total.Errors {
		fmt.Fprintf(os.Stderr, "  %s: %s\n", e.Path, e.Msg)
	}
	return nil
}

func entryJSON(e library.Entry) map[string]any {
	var size, mtime int64
	if st, err := os.Stat(e.Path); err == nil {
		size, mtime = st.Size(), st.ModTime().Unix()
	}
	if e.Kind == backend.Scene { // lo que ocupa la escena es su carpeta
		size = 0
		filepath.WalkDir(filepath.Dir(e.Path), func(_ string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				if i, err := d.Info(); err == nil {
					size += i.Size()
				}
			}
			return nil
		})
	}
	thumb := thumbPath(e.ID)
	if !sys.Exists(thumb) {
		thumb = ""
	}
	return map[string]any{"id": e.ID, "path": e.Path, "name": backend.Name(e.Path), "kind": e.Kind, "favorite": e.Favorite,
		"missing": e.Missing, "size": size, "mtime": mtime, "thumb": thumb}
}

func (a *app) cmdList(o options) error {
	var f library.Filter
	for i := 0; i < len(o); i++ {
		switch o[i] {
		case "--video":
			f.Kind = backend.Video
		case "--static":
			f.Kind = backend.Static
		case "--scene":
			f.Kind = backend.Scene
		case "--favorites":
			f.FavoritesOnly = true
		case "--search":
			if i++; i >= len(o) {
				return errors.New("falta el texto de --search")
			}
			f.Query = o[i]
		default:
			return fmt.Errorf("opción desconocida: %s", o[i])
		}
	}
	entries, err := a.Library.List(f)
	if err != nil {
		return err
	}
	if a.json {
		out := []any{}
		for _, e := range entries {
			out = append(out, entryJSON(e))
		}
		printJSON(out)
		return nil
	}
	for _, e := range entries {
		star, missing := " ", ""
		if e.Favorite {
			star = "★"
		}
		if e.Missing {
			missing = "  [falta el archivo]"
		}
		fmt.Printf("%s %s %-6s %s%s\n", e.ID, star, e.Kind, e.Path, missing)
	}
	return nil
}

// applied cuenta qué fondo se puso (y en qué pantalla).
func applied(verb string, o options, w *backend.Wallpaper, err error) error {
	if err != nil {
		return err
	}
	if colors.Load().On { // aparte: tarda cerca de un segundo
		if exe, err := os.Executable(); err == nil {
			sys.Detach(exec.Command(exe, colors.Updater))
		}
	}
	on := ""
	if m, ok := o.value("--monitor"); ok {
		on = " (pantalla " + m + ")"
	}
	return say(verb+": "+w.Path+on, nil)
}

func (a *app) cmdApply(o options) error {
	t, err := o.first("el id o la ruta")
	if err != nil {
		return err
	}
	w, err := a.ApplyTarget(t, o.or("--monitor", ""))
	return applied("Aplicado", o, w, err)
}

func (a *app) cmdNext(o options) error {
	w, err := a.Step(1, o.or("--monitor", ""))
	return applied("Aplicado", o, w, err)
}

func (a *app) cmdPrevious(o options) error {
	w, err := a.Step(-1, o.or("--monitor", ""))
	return applied("Aplicado", o, w, err)
}

func (a *app) cmdRestore(o options) error {
	w, err := a.RestorePrevious(o.or("--monitor", ""))
	return applied("Restaurado", o, w, err)
}

// cmdDesktopReset es `wlselector desktop-reset`: quita el fondo que puso WLSelector (lo usa el desinstalador) y deja el que
// tenía el escritorio antes o, si no se sabe, el predeterminado.
func (a *app) cmdDesktopReset(o options) error {
	// Con un fondo de prueba de la portable puesto, el escritorio vuelve a como estaba antes de la prueba.
	if core.TrialActive() {
		if err := a.EndTrial(); err != nil {
			return err
		}
		if a.json {
			printJSON(map[string]any{"original": "", "trial": true})
		} else {
			fmt.Println("Fondo del escritorio: el que tenía antes de probar WLSelector")
		}
		return nil
	}
	orig, err := a.ResetDesktop()
	if err != nil {
		return err
	}
	// --uninstall (el desinstalador): también fuera de la barra de tareas.
	if u, ok := a.Backend.(backend.Unpinner); ok && o.has("--uninstall") {
		if err := u.Unpin(); err != nil {
			fmt.Fprintln(os.Stderr, "aviso: no se pudo quitar WLSelector de la barra de tareas:", err)
		}
	}
	if a.json {
		printJSON(map[string]any{"original": orig})
	} else if orig != "" {
		fmt.Println("Fondo del escritorio: el que tenía antes de WLSelector (" + orig + ")")
	} else {
		fmt.Println("Fondo del escritorio: el predeterminado (no consta cuál había antes de WLSelector)")
	}
	return nil
}

func wallpaperJSON(w *backend.Wallpaper) any {
	if w == nil {
		return nil
	}
	return map[string]any{"id": w.ID, "path": w.Path, "kind": w.Kind}
}

func monitorsJSON(ms []core.MonitorStatus) []any {
	out := []any{}
	for _, m := range ms {
		out = append(out, map[string]any{"name": m.Name, "x": m.X, "y": m.Y, "width": m.Width, "height": m.Height, "primary": m.Primary,
			"current": wallpaperJSON(m.Current)})
	}
	return out
}

func (a *app) cmdMonitors(options) error {
	s, err := a.Status()
	if err != nil {
		return err
	}
	if a.json {
		printJSON(monitorsJSON(s.Monitors))
		return nil
	}
	if len(s.Monitors) == 0 {
		fmt.Println("Este escritorio no informa de sus pantallas.")
	}
	for _, m := range s.Monitors {
		primary, cur := "", "—"
		if m.Primary {
			primary = " (principal)"
		}
		if m.Current != nil {
			cur = m.Current.Path
		}
		fmt.Printf("%s%s  %d×%d en (%d, %d)  %s\n", m.Name, primary, m.Width, m.Height, m.X, m.Y, cur)
	}
	return nil
}

func (a *app) cmdFavorite(o options) error {
	id, err := o.first("el id")
	if err != nil {
		return err
	}
	on := !o.has("--off")
	ok, err := a.Library.SetFavorite(id, on)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("id desconocido: %s", id)
	}
	if on {
		return say("Marcado como favorito", nil)
	}
	return say("Quitado de favorito", nil)
}

// fitSource es el original de una copia ajustada (se recuerda al crearla), o el propio archivo.
func (a *app) fitSource(path string) string {
	if p, _, _ := a.Library.State("fit_source@" + path); p != "" && sys.IsFile(p) {
		return p
	}
	return path
}

// cmdRemove quita varios ids a la vez. --forget: el archivo ya se borró (p. ej. a la papelera): no se marca como
// ignorado, así si el usuario lo recupera vuelve a aparecer.
func (a *app) cmdRemove(o options) error {
	forget, ids := o.has("--forget"), o.args()
	if len(ids) == 0 {
		return errors.New("falta el id")
	}
	// Si era una copia ajustada por WLSelector, su original oculto también sobra: se devuelve para que la interfaz lo mande
	// a la papelera.
	originals := []string{}
	var unknown []string
	for _, id := range ids {
		remove := a.Library.Remove
		if forget {
			remove = a.Library.Forget
			if e, _ := a.Library.Get(id); e != nil {
				src := a.fitSource(e.Path)
				if hidden, _ := a.Library.IsIgnored(src); hidden && src != e.Path {
					originals = append(originals, src)
				}
			}
		}
		ok, err := remove(id)
		if err != nil {
			return err
		}
		if !ok {
			unknown = append(unknown, id)
		}
	}
	switch {
	case len(unknown) > 0:
		return fmt.Errorf("id desconocido: %s", strings.Join(unknown, ", "))
	case a.json:
		printJSON(map[string]any{"removed": len(ids), "originals": originals})
	case forget:
		fmt.Println("Quitados de la biblioteca:", len(ids))
	default:
		fmt.Println("Quitado de la biblioteca (el archivo original no se toca):", len(ids))
	}
	return nil
}

func (a *app) cmdSync(options) error {
	own := defaultFolder(a.Library)
	linkOfficial(a.Library, "/usr/share/mate-background-properties/neko.xml", "/usr/share/backgrounds")
	r, err := a.Library.SyncFolders()
	if err != nil {
		return err
	}
	if a.json {
		printJSON(map[string]any{"added": r.Added, "recent": r.Recent, "removed": r.Removed, "missing": r.Missing,
			"dirs": append([]string{}, r.Dirs...), "default_dir": own})
		return nil
	}
	fmt.Printf("Fondos nuevos: %d · quitados (borrados de la carpeta): %d · archivos que faltan: %d\n", r.Added, r.Removed, r.Missing)
	return nil
}

func (a *app) cmdFolders(o options) error {
	if dir, ok := o.value("--remove"); ok {
		if c, err := sys.Canonical(dir); err == nil {
			dir = c
		}
		ids, ok, err := a.Library.RemoveFolder(dir)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("esa carpeta no está en la biblioteca: %s", dir)
		}
		for _, id := range ids {
			os.Remove(thumbPath(id))
		}
		if a.json {
			printJSON(map[string]any{"removed": len(ids)})
			return nil
		}
		return say(fmt.Sprintf("Quitada de la biblioteca: %s (%d fondos; los archivos no se han tocado)", dir, len(ids)), nil)
	}
	if dir, ok := o.value("--forget"); ok {
		if c, err := sys.Canonical(dir); err == nil {
			dir = c
		}
		ok, err := a.Library.ForgetFolder(dir)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("esa carpeta no se estaba revisando: %s", dir)
		}
		return say("Ya no se revisa "+dir+" (sus fondos siguen en la biblioteca)", nil)
	}
	folders, err := a.Library.FolderInfos()
	if err != nil {
		return err
	}
	own, _, _ := a.Library.State("default_folder")
	if a.json {
		out := []any{}
		for _, f := range folders {
			out = append(out, map[string]any{"path": f.Path, "count": f.Count, "exists": f.Exists, "own": f.Path == own})
		}
		printJSON(out)
		return nil
	}
	if len(folders) == 0 {
		fmt.Println("No hay carpetas: añade una con «wlselector import <carpeta>».")
	}
	for _, f := range folders {
		note := ""
		if !f.Exists {
			note = " · no está (¿disco sin montar?)"
		}
		fmt.Printf("%s (%d fondos%s)\n", f.Path, f.Count, note)
	}
	return nil
}

func (a *app) cmdStatus(options) error {
	missing, err := a.Library.RefreshMissing()
	if err != nil {
		return err
	}
	s, err := a.Status()
	if err != nil {
		return err
	}
	c, kde := s.Capabilities, plasma.IsCurrentDesktop()
	if a.json {
		printJSON(map[string]any{
			"backend": s.Backend, "kde": kde, "db": dbPath(), "thumbs_dir": thumbsDir(), "portable": sys.Portable(),
			"capabilities": map[string]any{"static": c.Static, "video": c.Video, "per_monitor": c.PerMonitor, "pause": c.PauseVideo},
			"current":      wallpaperJSON(s.Current), "monitors": monitorsJSON(s.Monitors),
			"counts": map[string]any{"total": s.Counts.Total, "favorites": s.Counts.Favorites, "missing": missing},
		})
		return nil
	}
	fmt.Printf("Backend: %s (en KDE: %t)\n", s.Backend, kde)
	fmt.Printf("Capacidades: estáticos=%t vídeo=%t por-monitor=%t pausa=%t\n", c.Static, c.Video, c.PerMonitor, c.PauseVideo)
	cur := "(desconocido)"
	if s.Current != nil {
		cur = s.Current.Path
	}
	fmt.Println("Fondo actual:", cur)
	fmt.Printf("Biblioteca: %d fondos · %d favoritos · %d sin archivo\n", s.Counts.Total, s.Counts.Favorites, missing)
	if d := sys.Portable(); d != "" {
		fmt.Println("Versión portable: todo se guarda en", filepath.Join(d, "datos"))
	}
	return nil
}

// mainWallpaper es el fondo de la pantalla principal, o nil si no se sabe.
func (a *app) mainWallpaper() *backend.Wallpaper {
	s, err := a.Status()
	if err != nil {
		return nil
	}
	if len(s.Monitors) > 0 {
		i := max(0, slices.IndexFunc(s.Monitors, func(m core.MonitorStatus) bool { return m.Primary }))
		if w := s.Monitors[i].Current; w != nil {
			return a.seen(w, s.Monitors[i].Name)
		}
	}
	return a.seen(s.Current, "")
}

// seen es lo que se ve de verdad: de una escena, su bucle grabado (los colores salen de ahí).
func (a *app) seen(w *backend.Wallpaper, monitor string) *backend.Wallpaper {
	if w != nil && w.Kind == backend.Scene {
		if v, _ := a.Backend.Current(monitor); v != nil {
			return v
		}
	}
	return w
}

// cmdColors son los colores del sistema según el fondo.
func (a *app) cmdColors(o options) error {
	s, desktop, set := colors.Load(), a.Backend.Name(), false
	onOff := func(v string, dst *bool) error {
		if v != "on" && v != "off" {
			return fmt.Errorf("uso: wlselector colors [on|off] [--folders on|off] [--tone %s] (no «%s»)", strings.Join(colors.Tones, "|"), v)
		}
		*dst, set = v == "on", true
		return nil
	}
	if args := o.args(); len(args) > 0 && args[0] != "status" {
		if err := onOff(args[0], &s.On); err != nil {
			return err
		}
	}
	if v, ok := o.value("--folders"); ok {
		if err := onOff(v, &s.Folders); err != nil {
			return err
		}
	}
	if v, ok := o.value("--tone"); ok {
		if !slices.Contains(colors.Tones, v) {
			return fmt.Errorf("--tone espera %s, no «%s»", strings.Join(colors.Tones, ", "), v)
		}
		s.Tone, set = v, true
	}
	if set {
		if err := colors.Save(desktop, s, a.mainWallpaper()); err != nil {
			return err
		}
	}
	needed, optional := colors.Missing(desktop)
	if a.json {
		printJSON(map[string]any{"on": s.On, "folders": s.Folders, "tone": s.Tone, "busy": colors.Busy(desktop),
			"needed": strings.Join(needed, " "), "optional": strings.Join(optional, " ")})
		return nil
	}
	fmt.Println("Colores del sistema según el fondo:", map[bool]string{true: "activado", false: "desactivado"}[s.On])
	if why := colors.Busy(desktop); why != "" {
		fmt.Println(why + ".")
	}
	if len(needed) > 0 {
		fmt.Println("Falta instalar:", strings.Join(needed, " "))
	}
	if len(optional) > 0 {
		fmt.Println("Para el color de las carpetas falta:", strings.Join(optional, " "))
	}
	return nil
}

func (a *app) cmdRelocate(o options) error {
	if len(o) < 2 {
		return errors.New("uso: wlselector relocate <carpeta-vieja> <carpeta-nueva>")
	}
	// La carpeta vieja ya no existe (se movió): solo se normaliza la nueva.
	dir, err := sys.Canonical(o[1])
	if err != nil {
		return fmt.Errorf("%s: %s", o[1], sys.Reason(err))
	}
	moved, err := a.Library.Relocate(o[0], dir)
	if err != nil {
		return err
	}
	thumbs := 0
	for _, m := range moved {
		if os.Rename(thumbPath(m.OldID), thumbPath(m.NewID)) == nil {
			thumbs++
		}
	}
	fmt.Printf("Rutas actualizadas: %d · miniaturas conservadas: %d\n", len(moved), thumbs)
	return nil
}

// videoSettings da cómo se leen y se guardan los ajustes de los vídeos (pausa, sonido y volumen) en ese escritorio:
// cada uno los guarda en su sitio; las opciones son las mismas. ok es false si ese escritorio no los tiene.
func videoSettings(b backend.Backend) (load func() pause.Settings, save func(pause.Settings) error, available, ok bool) {
	switch b := b.(type) {
	case *plasma.Backend:
		return b.PauseSettings, b.SetPauseSettings, b.VideoPluginInstalled(), true
	case *mate.Backend:
		return mate.LoadSettings, mate.SaveSettings, b.VideoAvailable(), true
	case x11.Backend:
		return x11.LoadSettings, x11.SaveSettings, b.VideoAvailable(), true
	case niri.Backend:
		return niri.LoadSettings, niri.SaveSettings, niri.VideoAvailable(), true
	case wlr.Backend:
		return wlr.LoadSettings, wlr.SaveSettings, wlr.VideoAvailable(), true
	}
	return nil, nil, false, false
}

func (a *app) cmdVideoSettings(o options) error {
	load, save, available, ok := videoSettings(a.Backend)
	if !ok {
		return fmt.Errorf("las opciones de pausa del vídeo no existen en este escritorio (%s)", a.Backend.Name())
	}
	s := load()
	set := false
	number := func(name string, dst *int) error {
		v, ok := o.value(name)
		if !ok {
			return nil
		}
		n, err := strconv.ParseUint(v, 10, 8)
		if err != nil {
			return fmt.Errorf("%s inválido: %s", name, v)
		}
		*dst, set = int(n), true
		return nil
	}
	if err := errors.Join(number("--pause-mode", &s.Mode), number("--battery-level", &s.BatteryPercent),
		number("--volume", &s.Volume)); err != nil {
		return err
	}
	if v, ok := o.value("--sound"); ok {
		switch v {
		case "on", "true", "1":
			s.Sound = true
		case "off", "false", "0":
			s.Sound = false
		default:
			return fmt.Errorf("--sound espera on u off, no «%s»", v)
		}
		set = true
	}
	if v, ok := o.value("--battery"); ok {
		switch v {
		case "on", "true", "1":
			s.BatteryPauses = true
		case "off", "false", "0":
			s.BatteryPauses = false
		default:
			return fmt.Errorf("--battery espera on u off, no «%s»", v)
		}
		set = true
	}
	if set {
		if err := s.Validate(); err != nil {
			return err
		}
		if err := save(s); err != nil {
			return err
		}
	}
	if a.json {
		printJSON(map[string]any{"pause_mode": s.Mode, "battery_pauses": s.BatteryPauses, "battery_level": s.BatteryPercent,
			"sound": s.Sound, "volume": s.Volume, "plugin": available})
		return nil
	}
	yes := map[bool]string{true: "sí", false: "no"}
	fmt.Println("Pausar el vídeo con:", []string{"ventana maximizada o a pantalla completa", "ventana activa", "cualquier ventana visible", "nunca"}[s.Mode])
	fmt.Printf("Pausar con batería baja: %s (por debajo del %d %%)\n", yes[s.BatteryPauses], s.BatteryPercent)
	if s.Sound {
		fmt.Printf("Sonido de los vídeos: sí, volumen %d %%\n", s.Volume)
	} else {
		fmt.Println("Sonido de los vídeos: no")
	}
	return nil
}
