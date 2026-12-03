// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package mate

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/LostXXI/nekowall/internal/backend"
	"github.com/LostXXI/nekowall/internal/pause"
	"github.com/LostXXI/nekowall/internal/sys"
)

// conf es mate.conf: líneas «clave=valor» (fondo de cada pantalla, ajustes, iconos de Caja guardados). La lee
// también el vigilante, que reacciona cuando cambia.
type conf struct{ path string }

func defaultConf() conf { return conf{filepath.Join(sys.ConfigHome(), "nekowall/mate.conf")} }

type pair struct{ key, value string }

func (c conf) read() []pair {
	var out []pair
	for _, l := range sys.Lines(sys.ReadText(c.path)) {
		if k, v, ok := strings.Cut(l, "="); ok {
			out = append(out, pair{strings.TrimSpace(k), v})
		}
	}
	return out
}

func (c conf) write(ps []pair) error {
	var b strings.Builder
	for _, p := range ps {
		b.WriteString(p.key + "=" + p.value + "\n")
	}
	return sys.WriteAtomic(c.path, b.String())
}

func (c conf) get(key string) (string, bool) {
	for _, p := range c.read() {
		if p.key == key {
			return p.value, true
		}
	}
	return "", false
}

// without son las líneas que no cumplen drop.
func (c conf) without(drop func(key string) bool) []pair {
	var out []pair
	for _, p := range c.read() {
		if !drop(p.key) {
			out = append(out, p)
		}
	}
	return out
}

func (c conf) set(key, value string) error {
	return c.write(append(c.without(func(k string) bool { return k == key }), pair{key, value}))
}

func (c conf) remove(keys ...string) error {
	return c.write(c.without(func(k string) bool {
		for _, x := range keys {
			if k == x {
				return true
			}
		}
		return false
	}))
}

// assignments es el fondo de cada pantalla (`mon.<pantalla>=<ruta>`).
type assignments map[string]string

func (a assignments) names() []string {
	var out []string
	for n := range a {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (c conf) assignments() assignments {
	a := assignments{}
	for _, p := range c.read() {
		if m, ok := strings.CutPrefix(p.key, "mon."); ok {
			a[m] = p.value
		}
	}
	return a
}

// videos son las pantallas con un vídeo asignado.
func (c conf) videos() assignments {
	a := c.assignments()
	for m, p := range a {
		if backend.KindOf(p) != backend.Video {
			delete(a, m)
		}
	}
	return a
}

func (c conf) saveAssignments(a assignments) error {
	// «video=» era el único vídeo de las versiones de una sola pantalla.
	ps := c.without(func(k string) bool { return k == "video" || strings.HasPrefix(k, "mon.") })
	for _, m := range a.names() {
		ps = append(ps, pair{"mon." + m, a[m]})
	}
	return c.write(ps)
}

func LoadSettings() pause.Settings { return pause.Load(defaultConf().get) }

func SaveSettings(s pause.Settings) error {
	c := defaultConf()
	ps := c.without(func(k string) bool { return k == "pause_mode" || k == "battery_pauses" || k == "battery_level" })
	s.Save(func(k, v string) { ps = append(ps, pair{k, v}) })
	return c.write(ps)
}

// ── Autostart XDG ───────────────────────────────────────────────────────────

func autostartFile(name string) string { return filepath.Join(sys.ConfigHome(), "autostart", name) }

// writeAutostart crea un autostart solo para MATE. delay: segundos de espera al iniciar sesión.
func writeAutostart(file, name, exe, arg, delay string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(exe) + `"`
	return os.WriteFile(file, []byte("[Desktop Entry]\nType=Application\nName="+name+"\nExec="+quoted+" "+arg+
		"\nOnlyShowIn=MATE;\nNoDisplay=true\nX-MATE-Autostart-Delay="+delay+"\n"), 0o644)
}

const videoAutostart = "nekowall-video.desktop"

// setAutostart arranca los vídeos al iniciar sesión (se leen de mate.conf).
func setAutostart(exe string) error {
	return writeAutostart(autostartFile(videoAutostart), "NekoWall (fondo de vídeo)", exe, Watcher, "3")
}

func removeAutostart() error {
	if err := os.Remove(autostartFile(videoAutostart)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
