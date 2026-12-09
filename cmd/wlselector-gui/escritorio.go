// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Ajustes que dependen del escritorio: atajos, pausa del vídeo e iconos.

func (b *bridge) connectDesktop() {
	b.Do("setVideoSettings", func(a qml.Args) { b.setVideoSettings(a.Int(0), a.Bool(1), a.Int(2), a.Bool(3), a.Int(4)) })
	b.Do("setDesktopIcons", func(a qml.Args) { b.setDesktopIcons(a.Bool(0)) })
	b.Do("loadDesktopIcons", func(qml.Args) { b.loadDesktopIcons() })
	b.Do("loadColors", func(qml.Args) { b.loadColors() })
	b.Do("setColors", func(a qml.Args) { b.setColors(a.Bool(0), a.Bool(1), a.Str(2)) })
	b.Do("openShortcutSettings", func(qml.Args) { b.openShortcutSettings() })
	b.Do("registerMateShortcut", func(qml.Args) { b.registerMateShortcut() })
	b.Do("registerShortcut", func(a qml.Args) {
		b.run(b.report("No se pudo registrar el atajo"), a.Str(0), "--gui", b.exe)
	})
	b.Do("openHud", func(qml.Args) { sys.Detach(exec.Command(b.exe, "--hud")) })
}

// report muestra lo que dijo la CLI, o el error con ese texto delante.
func (b *bridge) report(failure string) func(result) {
	return func(r result) {
		if r.err != nil {
			b.problem("%s: %v", failure, r.err)
		} else {
			b.notice("%s", strings.TrimSpace(r.out))
		}
	}
}

func (b *bridge) loadVideoSettings() {
	b.run(func(r result) {
		if r.err != nil {
			return
		}
		o := r.json()
		b.Set(map[string]any{"pauseMode": o.Get("pause_mode").Int(), "batteryPauses": o.Get("battery_pauses").BoolOr(true),
			"batteryLevel": o.Get("battery_level").Int(), "videoPluginInstalled": o.Get("plugin").BoolOr(false),
			"videoSound": o.Get("sound").BoolOr(false), "videoVolume": o.Get("volume").Int(),
			"linkAudio": qml.Setting(linkAudioKey, "false") == "true"})
	}, "video-settings", "--json")
}

func (b *bridge) setVideoSettings(mode int, battery bool, level int, sound bool, volume int) {
	onOff := map[bool]string{true: "on", false: "off"}
	b.run(func(r result) {
		if r.err != nil {
			b.problem("No se pudieron cambiar los ajustes del vídeo: %v", r.err)
		} else {
			b.notice("Ajustes del vídeo guardados")
		}
		b.loadVideoSettings() // refleja lo que de verdad quedó guardado
	}, "video-settings", "--json", "--pause-mode", strconv.Itoa(mode), "--battery", onOff[battery], "--battery-level", strconv.Itoa(level),
		"--sound", onOff[sound], "--volume", strconv.Itoa(volume))
}

func (b *bridge) loadColors() {
	b.run(func(r result) {
		if r.err == nil {
			b.Set(map[string]any{"colors": r.json().Map()}) // siempre un objeto nuevo: las casillas vuelven a lo guardado
		}
	}, "colors", "--json")
}

func (b *bridge) setColors(on, folders bool, tone string) {
	onOff := map[bool]string{true: "on", false: "off"}
	b.run(func(r result) {
		switch {
		case r.err != nil:
			b.problem("No se pudieron cambiar los colores: %v", r.err)
		case on:
			b.notice("Colores del sistema según el fondo")
		default:
			b.notice("Colores del sistema como estaban")
		}
		b.loadColors() // refleja lo que de verdad quedó guardado
	}, "colors", onOff[on], "--folders", onOff[folders], "--tone", tone)
}

// iconsCommand es la orden de la CLI para los iconos del escritorio de WLSelector, o "" si este escritorio no los usa.
func (b *bridge) iconsCommand() string {
	return map[string]string{"mate": "mate-desktop-icons", "wlroots": "wlr-desktop-icons", "xfce": "x11-desktop-icons", "lxqt": "x11-desktop-icons",
		"x11": "x11-desktop-icons"}[b.backend]
}

func (b *bridge) loadDesktopIcons() {
	if c := b.iconsCommand(); c != "" {
		b.run(func(r result) { b.Set(map[string]any{"desktopIcons": strings.TrimSpace(r.out) == "on"}) }, c, "status")
	}
}

func (b *bridge) setDesktopIcons(on bool) {
	c := b.iconsCommand()
	if c == "" {
		return
	}
	b.run(func(r result) {
		b.report("No se pudo cambiar")(r)
		b.loadDesktopIcons()
	}, c, map[bool]string{true: "on", false: "off"}[on], "--gui", b.exe)
}

func (b *bridge) openShortcutSettings() {
	if b.backend == "niri" {
		// niri no tiene ventana de ajustes: se abre el archivo de WLSelector (o config.kdl) en el editor.
		f := filepath.Join(sys.ConfigHome(), "niri/wlselector.kdl")
		if !sys.Exists(f) {
			f = filepath.Join(sys.ConfigHome(), "niri/config.kdl")
		}
		if !openURL(f) {
			b.problem("No se pudo abrir %s", f)
		}
		return
	}
	c := exec.Command("systemsettings", "kcm_keys")
	switch b.backend {
	case "mate":
		c = exec.Command("mate-keybinding-properties")
	case "xfce":
		c = exec.Command("xfce4-keyboard-settings")
	case "lxqt":
		c = exec.Command("lxqt-config-globalkeyshortcuts")
	}
	if _, err := sys.Detach(c); err != nil {
		b.problem("No se pudo abrir la configuración de atajos")
	}
}

// registerMateShortcut crea dos atajos personalizados de MATE (efecto inmediato): Meta+Alt+W → selector rápido, y
// Meta+Alt+D → mostrar u ocultar los iconos con un vídeo de fondo.
func (b *bridge) registerMateShortcut() {
	const base = "org.mate.control-center.keybinding:/org/mate/desktop/keybindings/"
	// gsettings analiza el valor como GVariant: hay que envolver el texto en comillas.
	quote := func(s string) string { return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'" }
	go func() {
		var err error
		for _, k := range [][4]string{
			{"wlselector/", "WLSelector · Selector rápido", `"` + b.exe + `" --hud`, "<Mod4><Alt>w"},
			{"wlselector-peek/", "WLSelector · Mostrar escritorio", `"` + b.cli + `" peek`, "<Mod4><Alt>d"},
		} {
			for i, key := range []string{"name", "action", "binding"} {
				if err == nil {
					_, err = sys.Run("gsettings", "set", base+k[0], key, quote(k[i+1]))
				}
			}
		}
		qml.Post(func() {
			if err != nil {
				b.problem("No se pudo registrar el atajo: %v", err)
			} else {
				b.notice("Atajos registrados: Meta+Alt+W (selector) y Meta+Alt+D (mostrar escritorio)")
			}
		})
	}()
}
