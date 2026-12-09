// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package xvideo

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/livefeed"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Conf es el estado de un escritorio (~/.config/wlselector/<nombre>.conf): líneas «clave=valor» con el fondo de cada
// pantalla y los ajustes. La lee también el vigilante, que reacciona cuando cambia.
type Conf struct{ Path string }

func UserConf(name string) Conf { return Conf{filepath.Join(sys.ConfigDir(), name)} }

type pair struct{ key, value string }

func (c Conf) read() []pair {
	var out []pair
	for _, l := range sys.Lines(sys.ReadText(c.Path)) {
		if k, v, ok := strings.Cut(l, "="); ok {
			out = append(out, pair{strings.TrimSpace(k), v})
		}
	}
	return out
}

func (c Conf) write(ps []pair) error {
	var b strings.Builder
	for _, p := range ps {
		b.WriteString(p.key + "=" + p.value + "\n")
	}
	return sys.WriteAtomic(c.Path, b.String())
}

func (c Conf) Get(key string) (string, bool) {
	for _, p := range c.read() {
		if p.key == key {
			return p.value, true
		}
	}
	return "", false
}

// without son las líneas que no cumplen drop.
func (c Conf) without(drop func(key string) bool) []pair {
	var out []pair
	for _, p := range c.read() {
		if !drop(p.key) {
			out = append(out, p)
		}
	}
	return out
}

func (c Conf) Set(key, value string) error {
	return c.write(append(c.without(func(k string) bool { return k == key }), pair{key, value}))
}

func (c Conf) Remove(keys ...string) error {
	return c.write(c.without(func(k string) bool {
		for _, x := range keys {
			if k == x {
				return true
			}
		}
		return false
	}))
}

// Assignments es el fondo de cada pantalla (`mon.<pantalla>=<ruta>`).
type Assignments map[string]string

func (a Assignments) Names() []string {
	var out []string
	for n := range a {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func (c Conf) Assignments() Assignments {
	a := Assignments{}
	for _, p := range c.read() {
		if m, ok := strings.CutPrefix(p.key, "mon."); ok {
			a[m] = p.value
		}
	}
	return a
}

// Videos son las pantallas con un vídeo asignado.
func (c Conf) Videos() Assignments {
	a := c.Assignments()
	for m, p := range a {
		if !livefeed.Moving(p) {
			delete(a, m)
		}
	}
	return a
}

func (c Conf) SaveAssignments(a Assignments) error {
	// «video=» era el único vídeo de las versiones de una sola pantalla.
	ps := c.without(func(k string) bool { return k == "video" || strings.HasPrefix(k, "mon.") })
	for _, m := range a.Names() {
		ps = append(ps, pair{"mon." + m, a[m]})
	}
	return c.write(ps)
}

// Settings son los ajustes de pausa.
func (c Conf) Settings() pause.Settings { return pause.Load(c.Get) }

func (c Conf) SaveSettings(s pause.Settings) error {
	keys := map[string]bool{}
	s.Save(func(k, _ string) { keys[k] = true })
	ps := c.without(func(k string) bool { return keys[k] })
	s.Save(func(k, v string) { ps = append(ps, pair{k, v}) })
	return c.write(ps)
}

// Fill da un fondo a las pantallas que aún no tienen: fallback, o el de la principal, o cualquiera.
func (a Assignments) Fill(mons []backend.Monitor, fallback string) {
	if fallback == "" {
		fallback = a[backend.PrimaryName(mons)]
	}
	if names := a.Names(); fallback == "" && len(names) > 0 {
		fallback = a[names[0]]
	}
	for _, m := range mons {
		if a[m.Name] == "" && fallback != "" {
			a[m.Name] = fallback
		}
	}
}

// Missing dice si alguna pantalla no tiene fondo.
func (a Assignments) Missing(mons []backend.Monitor) bool {
	return slices.ContainsFunc(mons, func(m backend.Monitor) bool { return a[m.Name] == "" })
}

// HasVideo dice si alguna de esas pantallas tiene un vídeo (o una escena en vivo, que también se ve con mpv).
func (a Assignments) HasVideo(mons []backend.Monitor) bool {
	return slices.ContainsFunc(mons, func(m backend.Monitor) bool { return livefeed.Moving(a[m.Name]) })
}
