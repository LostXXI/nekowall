// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// wlselector-gui es la interfaz gráfica de WLSelector. Para todo lo que toca el escritorio o la biblioteca llama a la CLI
// `wlselector` sin esperar: la interfaz nunca se queda parada por Plasma ni por ffmpeg.
//
//	wlselector-gui                      ventana principal (--page=N: 0 Biblioteca, 1 Workshop, 2 Ajustes, 3 Acerca de)
//	wlselector-gui --hud                selector rápido a pantalla completa (--imagenes: empieza en imágenes)
//	wlselector-gui --desktop            iconos del escritorio de WLSelector, encima del fondo animado (--profile=P: el de pcmanfm-qt)
//	wlselector-gui --import <ruta>...   ventana principal e importa esas rutas («Abrir con» desde el gestor de archivos)
//	wlselector-gui --link=<enlace>      «Descargar con enlace» con ese enlace ya analizado
//	wlselector-gui --appimage-thumb <AppImage> <salida.png> [tamaño]   icono de un AppImage (para el gestor de archivos)
//
// WLSELECTOR_TIMING=1 imprime cuánto tarda en aparecer el primer fotograma.
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/LostXXI/wlselector"
	"github.com/LostXXI/wlselector/internal/apps"
	"github.com/LostXXI/wlselector/internal/gpu"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/workshop"
)

var started = time.Now()

func main() {
	if slices.Contains(os.Args, "--version") {
		fmt.Println("WLSelector", wlselector.Version())
		return
	}
	if i := slices.Index(os.Args, "--appimage-thumb"); i >= 0 { // lo llama el gestor de archivos (miniaturas.go)
		os.Exit(runAppImageThumb(os.Args[i+1:]))
	}
	sys.MoveLegacy() // las carpetas de cuando se llamaba NekoWall (antes que Qt, que crearía la de ajustes vacía)
	sys.AddUserBin()
	if slices.Contains(os.Args, "--hud") {
		os.Exit(runHud())
	}
	if slices.Contains(os.Args, "--desktop") {
		os.Exit(runDesktop())
	}
	os.Exit(runMain())
}

// startUI arranca Qt y prepara los archivos de las ventanas. widgets: si usan controles (el selector no).
func startUI(widgets bool) bool {
	// Gráfica antigua: Qt dibuja con el procesador y las ventanas prescinden de los efectos, que pueden colgarla.
	old := gpu.Old()
	if old && os.Getenv("QT_QUICK_BACKEND") == "" {
		sys.SetOwnEnv("QT_QUICK_BACKEND", "software")
		sys.SetOwnEnv("QT_FFMPEG_DECODING_HW_DEVICE_TYPES", ",") // la vista previa de los enlaces, sin decodificar por hardware
	}
	if d := sys.QtSettingsHome(); d != "" { // versión portable: los ajustes y las cachés de la ventana, en su carpeta
		qml.SettingsHome(d)
		sys.PortableCaches()
	}
	qml.Init(widgets)
	apps.PreferredFileManager = preferredFileManager
	qml.Context("wlSimple", old || os.Getenv("QT_QUICK_BACKEND") == "software")
	qml.Context("wlVersion", wlselector.Version())
	dir, err := uiDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: no se pudieron preparar las ventanas:", err)
		return false
	}
	qml.Dir = dir
	return true
}

func timing() {
	if os.Getenv("WLSELECTOR_TIMING") == "1" {
		fmt.Fprintf(os.Stderr, "[timing] primer fotograma: %d ms desde main (epoch %d)\n", time.Since(started).Milliseconds(), time.Now().UnixMilli())
	}
}

func runHud() int {
	s := openSession()
	if s == nil {
		return 0 // había un selector abierto: se le ha pedido que se cierre
	}
	b := newBridge()
	b.prefetch() // la lista se va leyendo mientras Qt arranca
	if !startUI(false) || !b.connect() {
		return 1
	}
	b.Do("hudClosing", func(qml.Args) { s.close() })
	b.Expose("Bridge")
	// Con layer-shell en Wayland si el módulo existe; si no (X11, p. ej. MATE), el selector normal.
	file := "Hud.qml"
	if b.wayland && qml.HasModule("org/kde/layershell") {
		file = "HudWayland.qml"
	}
	var w *qml.Window
	qml.On("frame", func() {
		if b.glass {
			w.BlurBehind() // KWin puede ignorarlo antes del primer fotograma
		}
		timing()
		b.watch()
		b.syncFolders() // fondos nuevos en las carpetas, sin retrasar la apertura
	})
	if w = qml.Open(file); w == nil {
		return 1
	}
	if b.glass {
		w.BlurBehind()
	}
	s.onPress = func() { w.Call("leave") }
	s.onStay = func() { w.Call("stay") }
	s.onToggle = func() { w.Call("close") }
	return qml.Exec()
}

func runMain() int {
	go ensureThumbnailer()
	b := newBridge()
	if !openMain(b) {
		return 1
	}
	if paths := importArgs(os.Args); len(paths) > 0 {
		qml.Post(func() { b.importPaths(paths) })
	}
	return qml.Exec()
}

// openMain abre la ventana principal.
func openMain(b *bridge) bool {
	b.prefetch()
	if !startUI(true) {
		return false
	}
	qml.Context("wlDark", chooseStyle())
	qml.NetworkCache(workshop.ThumbsDir(), 200<<20)
	if !b.connect() {
		return false
	}
	b.connectLibrary()
	b.connectFolders()
	b.connectTasks()
	b.connectSteam()
	b.connectDesktop()
	b.connectTrial()
	b.connectScenes()
	b.Expose("Bridge")
	qml.On("frame", timing)
	if !connectWorkshop() || !connectSteamShop() || qml.Open("Main.qml") == nil {
		return false
	}
	b.watch()
	b.loadVideoSettings()
	b.syncFolders()
	return true
}

// importArgs son las rutas que siguen a --import.
func importArgs(args []string) []string {
	i := slices.Index(args, "--import")
	if i < 0 {
		return nil
	}
	rest := args[i+1:]
	if end := slices.IndexFunc(rest, func(a string) bool { return strings.HasPrefix(a, "--") }); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

// chooseStyle elige el aspecto de los controles: Breeze en KDE si su módulo de QML está instalado (qqc2-desktop-style); si
// no, Fusion, que viene con Qt. Sin comprobarlo, fuera de KDE la ventana no abriría. Devuelve si se ponen los colores
// oscuros propios: fuera de KDE, salvo que el sistema pida claro o ya dé una paleta oscura. (En niri, por ejemplo, Qt no
// sabe el modo del sistema y caía en la paleta clara.)
func chooseStyle() (dark bool) {
	if os.Getenv("QT_QUICK_CONTROLS_STYLE") != "" {
		return false
	}
	if sys.CurrentDesktopIs("KDE") && qml.HasModule("org/kde/desktop") {
		qml.Style("org.kde.desktop")
		return false
	}
	qml.Style("Fusion")
	if i := qml.GetInfo(); os.Getenv("WLSELECTOR_LIGHT") != "" || i.LightAsked || i.DarkPalette {
		return false
	}
	qml.Palette(darkColors())
	return true
}

// darkColors es la paleta oscura propia. Main.qml repite los mismos colores para los controles de Qt Quick, que toman la
// paleta de la ventana y no la de la aplicación.
func darkColors() []qml.Color {
	const all, disabled = 5, 1 // QPalette::All y Disabled
	// Papeles de QPalette.
	const (
		windowText      = 0
		button          = 1
		light           = 2
		midlight        = 3
		darkRole        = 4
		mid             = 5
		text            = 6
		brightText      = 7
		buttonText      = 8
		base            = 9
		window          = 10
		shadow          = 11
		highlight       = 12
		highlightedText = 13
		link            = 14
		alternateBase   = 16
		toolTipBase     = 18
		toolTipText     = 19
		placeholderText = 20
	)
	return []qml.Color{
		{Group: all, Role: window, Value: "#1c2026"}, {Group: all, Role: windowText, Value: "#e6e9ed"},
		{Group: all, Role: base, Value: "#14171c"}, {Group: all, Role: alternateBase, Value: "#1c2026"},
		{Group: all, Role: toolTipBase, Value: "#262b33"}, {Group: all, Role: toolTipText, Value: "#e6e9ed"},
		{Group: all, Role: placeholderText, Value: "#8a919a"}, {Group: all, Role: text, Value: "#e6e9ed"},
		{Group: all, Role: button, Value: "#262b33"}, {Group: all, Role: buttonText, Value: "#e6e9ed"},
		{Group: all, Role: brightText, Value: "#ff8a80"}, {Group: all, Role: link, Value: "#39c5bb"},
		{Group: all, Role: highlight, Value: "#39c5bb"}, {Group: all, Role: highlightedText, Value: "#0b0f14"},
		{Group: all, Role: light, Value: "#343a44"}, {Group: all, Role: midlight, Value: "#2c323b"},
		{Group: all, Role: mid, Value: "#22272e"}, {Group: all, Role: darkRole, Value: "#101216"}, {Group: all, Role: shadow, Value: "#000000"},
		{Group: disabled, Role: windowText, Value: "#6b727c"}, {Group: disabled, Role: text, Value: "#6b727c"},
		{Group: disabled, Role: buttonText, Value: "#6b727c"}, {Group: disabled, Role: highlight, Value: "#3a4048"},
	}
}

// ── Workshop ────────────────────────────────────────────────────────────────

// workshopPage conecta internal/workshop con la página («Workshop» en QML, app/qml/Taller.qml).
type workshopPage struct {
	*qml.Object
	rows *qml.Model
}

func (p workshopPage) Clear()                       { p.rows.Reset(nil) }
func (p workshopPage) Append(rows []map[string]any) { p.rows.Append(rows) }

func connectWorkshop() bool {
	o := qml.NewObject("Taller.qml")
	if o == nil {
		return false
	}
	w := workshop.New(workshopPage{o, o.Model("model", "wp")}, qml.Post)
	o.Do("setFolder", func(a qml.Args) { w.SetFolder(a.Str(0)) })
	o.Do("setLibraryPaths", func(a qml.Args) { w.SetLibraryPaths(a.Strs(0)) })
	o.Do("search", func(a qml.Args) { w.Search(a.Str(0), a.Str(1), a.Str(2), a.Str(3)) })
	o.Do("loadMore", func(qml.Args) { w.LoadMore() })
	o.Do("fetchTags", func(a qml.Args) { w.FetchTags(a.Str(0)) })
	o.Do("download", func(a qml.Args) { w.Download(a.At(0).Get("id").StrOr(""), a.At(0).Get("full").StrOr(""), a.Bool(1)) })
	o.Handle("fileFor", func(a qml.Args) any { return w.FileFor(a.Str(0)) })
	o.Expose("Workshop")
	return true
}
