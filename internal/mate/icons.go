// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package mate

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/sys"
)

// Iconos del escritorio de WLSelector en MATE: sustituyen al escritorio de Caja (que no puede ser transparente, así
// que el vídeo de fondo lo tapa) por `wlselector-gui --desktop`, que imita a Caja con sus mismos ajustes, posiciones
// (sus metadatos), menús y textos, y se dibuja ENCIMA del vídeo. Al desactivarlo vuelve el escritorio de Caja
// exactamente como estaba (las posiciones son las suyas).

const (
	iconsOn        = "neko_icons"
	iconsPrev      = "neko_icons_prev"
	iconsAutostart = "wlselector-escritorio.desktop"
)

// DesktopIconsEnabled dice si están activados los iconos de WLSelector.
func DesktopIconsEnabled() bool { v, _ := defaultConf().Get(iconsOn); return v == "true" }

// ourDesktops son los procesos que dibujan los iconos de WLSelector.
func ourDesktops() []int {
	var out []int
	for _, p := range sys.PidsOf("wlselector-gui") {
		if a := sys.Cmdline(p); slices.Contains(a, "--desktop") && !slices.Contains(a, "--capture-caja") {
			out = append(out, p)
		}
	}
	return out
}

// restartVideo: el vídeo de fondo cambia de tipo de ventana con los iconos (ver player.start), así que se reinicia
// su vigilante.
func restartVideo() {
	if h := host(); h.Running() {
		h.Stop()
		if exe, err := os.Executable(); err == nil {
			h.Start(exe)
		}
	}
}

// SetDesktopIcons activa o desactiva los iconos de WLSelector (ahora y al iniciar sesión).
func SetDesktopIcons(on bool, gui string) (string, error) {
	c, file := defaultConf(), autostartFile(iconsAutostart)
	if !on {
		for _, p := range ourDesktops() {
			sys.Term(p)
		}
		os.Remove(file)
		prev, ok := c.Get(iconsPrev)
		if !ok {
			prev = "true"
		}
		if err := c.Remove(iconsOn, iconsPrev); err != nil {
			return "", err
		}
		gsettings("set", schema, "show-desktop-icons", prev)
		restartVideo()
		return "Iconos del escritorio de WLSelector desactivados: vuelve el escritorio de Caja", nil
	}
	caja := gsettings("get", schema, "show-desktop-icons")
	// Antes de apagar el escritorio de Caja: guardar dónde tiene ahora cada icono (lo que el usuario ve), porque Caja
	// no siempre guarda las posiciones de los iconos que coloca él solo.
	if caja == "true" && sys.ProcessNamed("caja") {
		sys.RunBounded(exec.Command(gui, "--desktop", "--capture-caja"), 20*time.Second)
	}
	if _, ok := c.Get(iconsPrev); !ok {
		if caja == "" {
			caja = "true"
		}
		if err := c.Set(iconsPrev, caja); err != nil {
			return "", err
		}
	}
	if err := c.Set(iconsOn, "true"); err != nil {
		return "", err
	}
	gsettings("set", schema, "show-desktop-icons", "false")
	if err := writeAutostart(file, "WLSelector (iconos del escritorio)", gui, "--desktop", "2"); err != nil {
		return "", err
	}
	restartVideo()
	if len(ourDesktops()) == 0 {
		if _, err := sys.Detach(exec.Command(gui, "--desktop")); err != nil {
			return "", err
		}
	}
	return "Iconos del escritorio de WLSelector activados (encima del fondo animado)", nil
}

func gsettings(args ...string) string { return strings.TrimSpace(sys.Output("gsettings", args...)) }
