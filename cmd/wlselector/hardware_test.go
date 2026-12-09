// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"slices"
	"testing"

	"github.com/LostXXI/wlselector/internal/hw"
	"github.com/LostXXI/wlselector/internal/jsonv"
)

// uhd620 es lo que dice VA-API de una Intel UHD 620 con intel-media-driver (medido en el PC de Lost).
var uhd620 = hw.Info{
	Cards: []hw.Card{{Vendor: "Intel", Name: "UHD Graphics 620", Driver: "i915", Primary: true, Integrated: true,
		VA: hw.VA{Decode: map[string]int{"h264": 8, "hevc": 10, "vp9": 10, "vp8": 8, "mpeg2video": 8}}}},
	Encoders: []string{"h264", "hevc", "vp9", "mpeg2video"},
}

// Las pruebas no deben analizar la gráfica del equipo (ni lanzar el binario de pruebas como `wlselector _va-probe`).
func init() { hardware = func() hw.Info { return uhd620 } }

func TestHardwareDecodeLists(t *testing.T) {
	yes, no := decodeLists(uhd620.Cards[0].VA.Decode)
	if !slices.Contains(yes, "HEVC (H.265) hasta 10 bits") || !slices.Contains(yes, "H.264") ||
		!slices.Equal(no, []string{"AV1", "VC-1 (WMV9)"}) {
		t.Fatalf("decodifica %v, no decodifica %v", yes, no)
	}
}

func TestLinkFormatsPreferWhatTheCardDecodes(t *testing.T) {
	// En la misma altura, H.265 (que la gráfica decodifica) gana a AV1 (que no).
	got := pickFormats([]jsonv.V{raw("a", 1080, 30, "av01.0.08M.08", "https"), raw("h", 1080, 30, "hvc1.1.6.L120", "https")})
	if len(got) != 1 || got[0].ID != "h" {
		t.Fatalf("%+v", got)
	}
	// Una sola versión en H.265: la gráfica lo decodifica, así que no hace falta ofrecerla convertida.
	for _, f := range addConversions(source(1920, 1080, "H.265")) {
		if f.Reencode || !f.Suits {
			t.Fatalf("%+v", f)
		}
	}
	// Sin decodificación por hardware (gráfica antigua o sin controlador), H.265 sí se ofrece convertido a H.264.
	defer func(h func() hw.Info) { hardware = h }(hardware)
	hardware = func() hw.Info { return hw.Info{Old: true, Encoders: []string{"h264", "mpeg2video"}} }
	got = addConversions(source(1920, 1080, "H.265"))
	if n := len(got); n < 2 || !got[n-2].Reencode || got[n-2].Codec != "H.264" || got[n-1].Suits {
		t.Fatalf("%+v", got)
	}
}

func TestOutputPathNamesTheCodec(t *testing.T) {
	if p := outputPath("/a/Miku.mp4", 1080, 30, "hevc"); p != "/a/Miku (1080p30 HEVC).mp4" {
		t.Fatal(p)
	}
	if p := outputPath("/a/Miku.mp4", 720, 30, "mpeg2video"); p != "/a/Miku (720p30 MPEG-2).mp4" {
		t.Fatal(p)
	}
}

func TestBitsOf(t *testing.T) {
	for in, want := range map[string]int{"yuv420p": 8, "yuv420p10le": 10, "yuv444p12le": 12, "": 8, "nv12": 8} {
		if got := bitsOf(in); got != want {
			t.Errorf("%q → %d, quería %d", in, got, want)
		}
	}
}
