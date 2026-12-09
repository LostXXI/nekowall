// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package x11

import (
	"errors"
	"os/exec"
	"time"

	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/wlr"
	"github.com/LostXXI/wlselector/internal/xwin"
)

// Iconos del escritorio de WLSelector: los del escritorio quedan tapados por el vídeo. Se dibujan en una ventana transparente
// encima de él, con los ajustes y posiciones de pcmanfm-qt si se usa.

const (
	iconsOn    = "neko_icons"
	iconsPrev  = "neko_icons_prev"
	xfceStyle  = "/desktop-icons/style"
	tilingText = "los iconos del escritorio de WLSelector no funcionan en gestores de ventanas de mosaico"
)

func DesktopIconsEnabled() bool { v, _ := conf().Get(iconsOn); return v == "true" }

// ourIcons son los procesos que dibujan los iconos de WLSelector.
func ourIcons() (out []int) {
	for _, p := range sys.PidsOf("wlselector-gui") {
		if sys.Subcommand(p, "--desktop") {
			out = append(out, p)
		}
	}
	return
}

// SetDesktopIcons activa o desactiva los iconos de WLSelector (ahora y al iniciar sesión).
func SetDesktopIcons(on bool, gui string) (string, error) {
	b, c := New(""), conf()
	if on {
		if b.name == "x11" && sys.FirstRunning("i3", "bspwm", "herbstluftwm", "dwm", "awesome", "xmonad", "qtile", "spectrwm") != "" {
			return "", errors.New(tilingText)
		}
		if !xwin.Composited() {
			return "", errors.New("para ver los iconos encima del vídeo hace falta un compositor. En XFCE se activa en «Ajustes del gestor de ventanas " +
				"(retoques)» → Compositor; en los demás, instala y arranca picom")
		}
		if err := c.Set("gui", gui); err != nil {
			return "", err
		}
		if err := c.Set(iconsOn, "true"); err != nil {
			return "", err
		}
	} else if err := c.Remove(iconsOn); err != nil {
		return "", err
	}

	switch {
	case b.name == "xfce":
		if on {
			if _, ok := c.Get(iconsPrev); !ok {
				prev := xfconf("-c", xfceChannel, "-p", xfceStyle)
				if len(prev) != 1 {
					prev = "2" // archivos y lanzadores, lo normal
				}
				c.Set(iconsPrev, prev)
			}
			sys.OK("xfconf-query", "-c", xfceChannel, "-p", xfceStyle, "-n", "-t", "int", "-s", "0")
		} else if prev, ok := c.Get(iconsPrev); ok {
			sys.OK("xfconf-query", "-c", xfceChannel, "-p", xfceStyle, "-n", "-t", "int", "-s", prev)
			c.Remove(iconsPrev)
		}
	case b.name == "lxqt" || wlr.PcmanfmDesktop() || wlr.DesktopIconsEnabled():
		// Como en Wayland: se sustituye el escritorio de pcmanfm-qt, también en el inicio de sesión.
		msg, err := wlr.SetDesktopIcons(on, gui)
		if err == nil {
			mons := b.Monitors()
			sys.WaitFor(30, 100*time.Millisecond, func() bool { return (drawer() == "") == on })
			err = b.render(b.assignments(mons), mons) // ahora la imagen la pone otro
		}
		return msg, err
	}
	if !on {
		for _, p := range ourIcons() {
			sys.Term(p)
		}
		return "Iconos del escritorio de WLSelector desactivados", nil
	}
	if len(ourIcons()) == 0 {
		if _, err := sys.Detach(exec.Command(gui, "--desktop")); err != nil {
			return "", err
		}
	}
	return "Iconos del escritorio de WLSelector activados (encima del fondo animado)", nil
}
