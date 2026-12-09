// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/LostXXI/wlselector/internal/icons"
	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/xwin"
)

// runDesktop son los iconos del escritorio de WLSelector: un proceso aparte y ligero, de una sola instancia.
func runDesktop() int {
	capture := slices.Contains(os.Args, "--capture-caja")
	if !capture && !lockDesktop() {
		fmt.Fprintln(os.Stderr, "Los iconos del escritorio de WLSelector ya están en marcha.")
		return 0
	}
	if os.Getenv("QT_QUICK_CONTROLS_STYLE") == "" {
		qml.Style("Fusion")
	}
	if !startUI(true) {
		return 1
	}
	if !capture {
		go ensureThumbnailer()
	}
	if capture || sys.CurrentDesktopIs("MATE") {
		return desktopMate(capture)
	}
	return desktopPcmanfm(strings.HasPrefix(qml.GetInfo().Platform, "wayland"))
}

// lockDesktop: solo unos iconos a la vez. El candado se suelta solo al terminar el proceso.
func lockDesktop() bool {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	fd, err := syscall.Open(filepath.Join(dir, "wlselector-iconos.lock"), syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC, 0o600)
	return err != nil || syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB) == nil
}

// desktopPcmanfm pone un escritorio por pantalla, como pcmanfm-qt, también al conectar y desconectar pantallas.
func desktopPcmanfm(wayland bool) int {
	profile := "" // el mismo de su escritorio (--profile=lxqt …)
	for _, a := range os.Args {
		if p, ok := strings.CutPrefix(a, "--profile="); ok {
			profile = p
		}
	}
	qml.Images(nil)
	file := "DesktopIcons.qml"
	if !wayland {
		file = "DesktopIconsX11.qml"
	}
	windows := map[string]*qml.Window{}
	sync := func() {
		names := []string{}
		for i, s := range qml.GetInfo().Screens {
			names = append(names, s.Name)
			if windows[s.Name] != nil {
				continue
			}
			id := s.Name
			if !wayland {
				id = strconv.Itoa(i)
			}
			if m := icons.NewPcmanfm(id, profile); m != nil {
				if w := qml.OpenDesktop(file, m.Object(), s.Name); w != nil {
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
		if !wayland {
			var ids []uint32
			for _, w := range windows {
				ids = append(ids, w.ID())
			}
			xwin.KeepAbove(ids...)
		}
	}
	sync()
	if len(windows) == 0 {
		return 1
	}
	qml.On("screens", func() { qml.Post(sync) }) // Qt avisa antes de quitar la pantalla de su lista
	if !wayland {
		qml.On("geometry", func() {
			for _, w := range windows {
				w.Cover(false)
			}
		})
	}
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
		return 1
	}
	qml.Images(m.Draw)
	w := qml.OpenDesktop("DesktopIconsX11.qml", m.Object(), "")
	if w == nil {
		return 1
	}
	xwin.KeepAbove(w.ID())
	qml.On("geometry", func() { w.Cover(true); m.Relayout() })
	return qml.Exec()
}
