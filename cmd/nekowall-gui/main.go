// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

// nekowall-gui es la interfaz gráfica de NekoWall. Para todo lo que toca el escritorio o la biblioteca llama a la CLI
// `nekowall` sin esperar: la interfaz nunca se queda parada por Plasma ni por ffmpeg.
package main

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/LostXXI/nekowall/internal/qml"
)

var started = time.Now()

func main() {
	if !slices.Contains(os.Args, "--hud") {
		fmt.Fprintln(os.Stderr, "De momento la versión en Go solo tiene el selector rápido: nekowall-gui --hud")
		os.Exit(1)
	}
	os.Exit(runHud())
}

func runHud() int {
	s := openSession()
	if s == nil {
		return 0 // había un selector abierto: se le ha pedido que se cierre
	}
	b := newBridge()
	b.prefetch() // la lista se va leyendo mientras Qt arranca

	qml.Init()
	dir, err := uiDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: no se pudieron preparar las ventanas:", err)
		return 1
	}
	b.connect()
	qml.Handle("hudClosing", func(qml.Args) any { s.close(); return nil })
	s.onToggle = func() { qml.Invoke("close") }
	qml.On("frame", func() {
		if b.glass {
			qml.BlurBehind() // KWin puede ignorarlo antes del primer fotograma
		}
		if os.Getenv("NEKOWALL_TIMING") == "1" {
			fmt.Fprintf(os.Stderr, "[timing] primer fotograma: %d ms desde main (epoch %d)\n", time.Since(started).Milliseconds(), time.Now().UnixMilli())
		}
	})
	// Con layer-shell en Wayland si el módulo existe; si no (X11, p. ej. MATE), el selector normal.
	window := "Hud.qml"
	if b.wayland && qml.HasModule("org/kde/layershell") {
		window = "HudWayland.qml"
	}
	if !qml.Load(dir, window) {
		return 1
	}
	if b.glass {
		qml.BlurBehind()
	}
	return qml.Exec()
}
