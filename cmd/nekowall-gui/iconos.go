// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/LostXXI/nekowall/internal/icons"
	"github.com/LostXXI/nekowall/internal/qml"
)

// runDesktop son los iconos del escritorio de NekoWall: un proceso aparte y ligero, de una sola instancia.
func runDesktop() int {
	capture := slices.Contains(os.Args, "--capture-caja")
	if !capture && !lockDesktop() {
		fmt.Fprintln(os.Stderr, "Los iconos del escritorio de NekoWall ya están en marcha.")
		return 0
	}
	if os.Getenv("QT_QUICK_CONTROLS_STYLE") == "" {
		qml.Style("Fusion")
	}
	if !startUI(true) {
		return 1
	}
	if strings.HasPrefix(qml.GetInfo().Platform, "wayland") {
		return desktopWayland()
	}
	return desktopMate(capture)
}

// lockDesktop: solo unos iconos a la vez. El candado se suelta solo al terminar el proceso.
func lockDesktop() bool {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	fd, err := syscall.Open(filepath.Join(dir, "nekowall-iconos.lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC, 0o600)
	return err != nil || syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB) == nil
}

// desktopWayland pone un escritorio por pantalla, como pcmanfm-qt, también al conectar y desconectar pantallas.
func desktopWayland() int {
	profile := "" // el mismo de su escritorio (--profile=lxqt …)
	for _, a := range os.Args {
		if p, ok := strings.CutPrefix(a, "--profile="); ok {
			profile = p
		}
	}
	qml.Images(nil)
	windows := map[string]*qml.Window{}
	sync := func() {
		names := []string{}
		for _, s := range qml.GetInfo().Screens {
			names = append(names, s.Name)
			if windows[s.Name] != nil {
				continue
			}
			if m := icons.NewPcmanfm(s.Name, profile); m != nil {
				if w := qml.OpenDesktop("DesktopIcons.qml", m.Object(), s.Name); w != nil {
					windows[s.Name] = w
				}
			}
		}
		for name, w := range windows {
			if !slices.Contains(names, name) {
				w.Close()
				delete(windows, name)
			}
		}
	}
	sync()
	if len(windows) == 0 {
		return 1
	}
	qml.On("screens", func() { qml.Post(sync) }) // Qt avisa antes de quitar la pantalla de su lista
	return qml.Exec()
}

// desktopMate imita al escritorio de Caja en una ventana que ocupa todas las pantallas, encima del vídeo de fondo.
func desktopMate(capture bool) int {
	if capture { // antes de sustituir a Caja: guardar dónde tiene ahora cada icono
		fmt.Println("posiciones tomadas de Caja:", icons.CaptureCaja())
		return 0
	}
	m := icons.NewCaja()
	if m == nil {
		fmt.Fprintln(os.Stderr, "Los iconos del escritorio de NekoWall funcionan en Wayland y en MATE (compilado con «-tags caja»).")
		return 1
	}
	qml.Images(m.Draw)
	w := qml.OpenDesktop("DesktopIconsX11.qml", m.Object(), "")
	if w == nil {
		return 1
	}
	m.KeepAboveVideo(w)
	qml.On("geometry", func() { w.Cover(); m.Relayout() })
	return qml.Exec()
}
