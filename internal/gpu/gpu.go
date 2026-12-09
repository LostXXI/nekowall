// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package gpu reconoce las gráficas antiguas (OpenGL 2.1 o menos). Con ellas WLSelector evita todo lo que puede colgarlas o que no
// saben hacer: la interfaz se dibuja con el procesador y los vídeos se decodifican sin ellas y se escalan de la forma más simple.
package gpu

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/sys"
)

// Lo que un procesador de esa época decodifica con soltura.
const (
	MaxHeight = 720
	MaxFps    = 30
)

// card es una tarjeta: fabricante y modelo (identificadores PCI).
type card struct{ vendor, device uint64 }

// Intel hasta la quinta generación (2010): 8xx, 9xx, G3x, G4x, GM965/GM45, Pineview e Ironlake.
var oldIntel = []uint64{
	0x2562, 0x2572, 0x3577, 0x3582, 0x358e,
	0x2582, 0x258a, 0x2592, 0x2772, 0x27a2, 0x27ae, 0x29b2, 0x29c2, 0x29d2, 0xa001, 0xa011,
	0x2972, 0x2982, 0x2992, 0x29a2, 0x2a02, 0x2a12, 0x2a42, 0x2e02, 0x2e12, 0x2e22, 0x2e32, 0x2e42, 0x2e92,
	0x0042, 0x0046,
}

func (c card) old() bool {
	in := func(from, to uint64) bool { return c.device >= from && c.device <= to }
	switch c.vendor {
	case 0x8086:
		return slices.Contains(oldIntel, c.device)
	case 0x1002: // ATI/AMD: Radeon anteriores a la HD 2000
		return in(0x3150, 0x5fff) || in(0x7100, 0x72ff) || in(0x7900, 0x79ff)
	case 0x10de: // NVIDIA: hasta las GeForce 7
		return c.device < 0x0400 && !in(0x0190, 0x019f) || in(0x0530, 0x053f)
	}
	return false
}

// IsOld dice si esa tarjeta (identificadores PCI de fabricante y modelo) es de las antiguas.
func IsOld(vendor, device uint64) bool { return card{vendor, device}.old() }

func cards(root string) []card {
	var out []card
	dirs, _ := filepath.Glob(filepath.Join(root, "card[0-9]*", "device"))
	for _, d := range dirs {
		id := func(name string) uint64 {
			n, _ := strconv.ParseUint(strings.TrimSpace(sys.ReadText(filepath.Join(d, name))), 0, 32)
			return n
		}
		if c := (card{id("vendor"), id("device")}); c.vendor != 0 && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// settingFile guarda «old» o «normal» si el usuario lo fuerza (wlselector gpu old|normal|auto).
func settingFile() string { return filepath.Join(sys.ConfigDir(), "gpu") }

// Forced es lo que eligió el usuario: "old", "normal" o "" (automático). WLSELECTOR_GPU manda sobre lo guardado.
func Forced() string {
	for _, v := range []string{os.Getenv("WLSELECTOR_GPU"), strings.TrimSpace(sys.ReadText(settingFile()))} {
		if v == "old" || v == "normal" {
			return v
		}
	}
	return ""
}

// Force guarda la elección ("auto" la quita).
func Force(v string) error {
	if v == "auto" {
		if err := os.Remove(settingFile()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return sys.WriteAtomic(settingFile(), v+"\n")
}

// Old dice si hay que tratar la gráfica como antigua. Con varias tarjetas, solo si lo son todas.
func Old() bool {
	if f := Forced(); f != "" {
		return f == "old"
	}
	return allOld(cards("/sys/class/drm"))
}

func allOld(cs []card) bool {
	return len(cs) > 0 && !slices.ContainsFunc(cs, func(c card) bool { return !c.old() })
}
