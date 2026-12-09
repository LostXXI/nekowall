// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/LostXXI/wlselector/internal/hw"
)

// hardware es el análisis de las gráficas (de la caché si no cambió nada). Se hace una vez por proceso.
var hardware = sync.OnceValue(func() hw.Info { return detectHardware(false) })

func detectHardware(refresh bool) hw.Info {
	self, err := os.Executable()
	if err != nil {
		self = "wlselector"
	}
	return hw.Detect(self, refresh)
}

// common son los formatos que se enseñan como «decodifica / no decodifica».
var common = []string{"h264", "hevc", "vp9", "av1", "vp8", "mpeg2video", "vc1"}

// hwCommand: `wlselector hw [--json] [--refresh]`.
func hwCommand(o options) error {
	info := detectHardware(o.has("--refresh"))
	if o.has("--json") {
		printJSON(hardwareJSON(info))
		return nil
	}
	if len(info.Cards) == 0 {
		return errors.New("no se encontró ninguna tarjeta gráfica en /sys/class/drm")
	}
	fmt.Println("Tarjetas gráficas:")
	for _, c := range info.Cards {
		fmt.Printf("  • %s — %s\n", c.Label(), role(c))
		fmt.Printf("    Controlador: %s", c.Driver)
		if c.VA.Driver != "" {
			fmt.Printf(" · vídeo: %s", c.VA.Driver)
		}
		fmt.Println()
		if len(c.VA.Decode) == 0 {
			fmt.Printf("    No se sabe qué decodifica: %s\n", c.VA.Error)
			continue
		}
		yes, no := decodeLists(c.VA.Decode)
		fmt.Printf("    Decodifica: %s\n", strings.Join(yes, ", "))
		if len(no) > 0 {
			fmt.Printf("    No decodifica: %s\n", strings.Join(no, ", "))
		}
	}
	if info.Old {
		fmt.Println("Modo de gráfica antigua: los vídeos los decodifica el procesador (ver `wlselector gpu`).")
	}
	var formats []string
	for _, f := range info.Formats() {
		s := f.Name
		if f.Recommended {
			s += " (recomendado)"
		}
		formats = append(formats, s)
	}
	fmt.Printf("Al convertir vídeos, WLSelector ofrece: %s\n", strings.Join(formats, ", "))
	if info.Advice != "" {
		fmt.Println(info.Advice)
	}
	return nil
}

func role(c hw.Card) string {
	var parts []string
	switch {
	case c.Virtual:
		parts = append(parts, "virtual")
	case c.Integrated:
		parts = append(parts, "integrada")
	default:
		parts = append(parts, "dedicada")
	}
	if c.Old {
		parts = append(parts, "antigua")
	}
	if c.Primary {
		parts = append(parts, "dibuja el escritorio")
	}
	return strings.Join(parts, " · ")
}

// decodeLists separa los formatos habituales en los que decodifica (con «hasta 10 bits» si llega) y los que no.
func decodeLists(decode map[string]int) (yes, no []string) {
	for _, id := range common {
		bits, ok := decode[id]
		switch {
		case !ok:
			no = append(no, hw.Name(id))
		case bits > 8:
			yes = append(yes, fmt.Sprintf("%s hasta %d bits", hw.Name(id), bits))
		default:
			yes = append(yes, hw.Name(id))
		}
	}
	for id := range decode { // otros que no están en la lista habitual
		if !slices.Contains(common, id) && id != "mpeg4" {
			yes = append(yes, hw.Name(id))
		}
	}
	return yes, no
}

// hardwareJSON es lo que lee la interfaz: las tarjetas, lo que decodifica la principal y los formatos que ofrecer.
func hardwareJSON(info hw.Info) map[string]any {
	cards := []any{}
	for _, c := range info.Cards {
		yes, no := decodeLists(c.VA.Decode)
		if len(c.VA.Decode) == 0 {
			yes, no = []string{}, []string{}
		}
		cards = append(cards, map[string]any{"label": c.Label(), "role": role(c), "driver": c.Driver, "vaDriver": c.VA.Driver,
			"error": c.VA.Error, "primary": c.Primary, "decodes": yes, "missing": no})
	}
	decode := map[string]int{}
	if p := info.Primary(); p != nil && !info.Old {
		decode = p.VA.Decode
	}
	formats := []any{}
	for _, f := range info.Formats() {
		formats = append(formats, f)
	}
	return map[string]any{"cards": cards, "decode": decode, "old": info.Old, "formats": formats, "advice": info.Advice,
		"encoders": info.Encoders}
}

// vaProbe: `wlselector _va-probe /dev/dri/renderD128` (interno; lo usa hw.Detect en un proceso aparte).
func vaProbe(o options) error {
	if len(o) != 1 {
		return errors.New("uso: wlselector _va-probe /dev/dri/renderDN")
	}
	printJSON(hw.ProbeVA(o[0]))
	return nil
}
