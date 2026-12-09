// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package mate

import (
	"slices"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/xvideo"
)

// Watcher es el subcomando interno del vigilante de los vídeos.
const Watcher = "_mate-video"

// host es MATE para el reproductor de vídeos de X11.
func host() *xvideo.Host {
	return &xvideo.Host{
		Watcher:   Watcher,
		Conf:      defaultConf(),
		Window:    videoWindow,
		KeepAbove: keepAboveCaja,
		Restacked: func(own []string) {
			// Con los iconos de WLSelector no: su ventana va encima del vídeo y se sube sola; subir el vídeo cada vez que
			// cambia el orden haría que se turnaran sin fin.
			if !DesktopIconsEnabled() {
				// Subir los vídeos YA (sin comprobar antes): si ya estaban arriba no cambia nada.
				xvideo.Raise(own)
				keepAboveCaja(own)
			}
		},
		Render: func(mons []backend.Monitor) { // Caja depende de la disposición de las pantallas
			b := New()
			b.render(b.assignments(mons), mons)
		},
	}
}

// videoWindow: normalmente la ventana del vídeo NO es de tipo «escritorio» sino una ventana normal en la capa «debajo», que
// Marco pone siempre por encima del escritorio. Si las dos fueran de tipo escritorio, un clic en el escritorio subiría Caja
// y sus iconos se verían un instante. Con los iconos de WLSelector (sin escritorio de Caja) sí lo es: la ventana de los
// iconos también lo es y va justo encima; así «Mostrar escritorio» de Marco no oculta ninguna.
func videoWindow() []string {
	if DesktopIconsEnabled() {
		return []string{"-b", "-fdt"}
	}
	return []string{"-b"}
}

// RunWatcher es `wlselector _mate-video`. legacy: ruta que pasaban las versiones de una sola pantalla, o "".
func RunWatcher(legacy string) error { return host().Run(legacy) }

// TogglePeek alterna «mostrar escritorio».
func TogglePeek() (bool, error) { return host().TogglePeek() }

// cajaAbove dice si la ventana de escritorio de Caja quedó ENCIMA de alguno de estos vídeos.
func cajaAbove(own []string) bool {
	stack := xvideo.RootWindows("_NET_CLIENT_LIST_STACKING") // de abajo a arriba
	for i, w := range stack {
		if !slices.Contains(own, w) {
			continue
		}
		// Basta con el vídeo más bajo: lo que esté encima de otro también lo está de este.
		return slices.ContainsFunc(stack[i+1:], func(w string) bool {
			return strings.Contains(xvideo.Xprop("-id", w, "WM_CLASS"), `"desktop_window"`)
		})
	}
	return false
}

// keepAboveCaja: Marco sube el escritorio de Caja al cerrarse cualquier ventana. Se suben los vídeos con `windowraise`:
// no toca Caja, así que los iconos no parpadean. Solo si eso no funciona se recrea el escritorio de Caja (Marco pone
// la nueva debajo).
func keepAboveCaja(own []string) {
	if !cajaAbove(own) {
		return
	}
	xvideo.Raise(own)
	time.Sleep(60 * time.Millisecond)
	if cajaAbove(own) && gsettings("get", schema, "show-desktop-icons") == "true" {
		gsettings("set", schema, "show-desktop-icons", "false")
		time.Sleep(400 * time.Millisecond)
		gsettings("set", schema, "show-desktop-icons", "true")
	}
}
