// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package hw

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// fakeCard crea en root (un /sys/class/drm de mentira) una tarjeta con su salida de vídeo y su nodo de dibujo.
func fakeCard(t *testing.T, root, name, vendor, device, driver, bootVGA, render string) {
	t.Helper()
	dev := filepath.Join(root, "devices", name)
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dev, "drm", render), 0o755))
	must(os.MkdirAll(filepath.Join(root, "drivers", driver), 0o755))
	for f, v := range map[string]string{"vendor": vendor, "device": device, "boot_vga": bootVGA} {
		if v != "" {
			must(os.WriteFile(filepath.Join(dev, f), []byte(v+"\n"), 0o644))
		}
	}
	must(os.Symlink(filepath.Join(root, "drivers", driver), filepath.Join(dev, "driver")))
	must(os.MkdirAll(filepath.Join(root, "class", name), 0o755))
	must(os.Symlink(dev, filepath.Join(root, "class", name, "device")))
	must(os.MkdirAll(filepath.Join(root, "class", name+"-eDP-1"), 0o755)) // una salida: no es otra tarjeta
	must(os.Symlink(dev, filepath.Join(root, "class", name+"-eDP-1", "device")))
}

const pciIDs = `# prueba
10de  NVIDIA Corporation
	1f99  TU117M [GeForce GTX 1650 Mobile / Max-Q]
8086  Intel Corporation
	3ea0  WhiskeyLake-U GT2 [UHD Graphics 620]
	5917  UHD Graphics 620
	56a0  DG2 [Arc A770]
9005  Adaptec
	5917  No es una gráfica
`

func TestReadCardsHybridLaptop(t *testing.T) {
	root := t.TempDir()
	fakeCard(t, root, "card0", "0x8086", "0x3ea0", "i915", "1", "renderD128")
	fakeCard(t, root, "card1", "0x10de", "0x1f99", "nvidia", "0", "renderD129")
	ids := filepath.Join(root, "pci.ids")
	os.WriteFile(ids, []byte(pciIDs), 0o644)

	cards := readCards(filepath.Join(root, "class"), ids)
	if len(cards) != 2 {
		t.Fatalf("%+v", cards)
	}
	intel, nv := cards[0], cards[1]
	if intel.Label() != "Intel UHD Graphics 620" || !intel.Integrated || !intel.Primary || intel.Driver != "i915" ||
		intel.Render != "/dev/dri/renderD128" || intel.ID != "8086:3ea0" {
		t.Errorf("intel: %+v", intel)
	}
	if nv.Label() != "NVIDIA GeForce GTX 1650 Mobile / Max-Q" || nv.Integrated || nv.Primary || nv.Render != "/dev/dri/renderD129" {
		t.Errorf("nvidia: %+v", nv)
	}
}

func TestReadCardsWithoutBootVGA(t *testing.T) {
	root := t.TempDir()
	fakeCard(t, root, "card0", "0x1af4", "0x1050", "virtio-pci", "", "renderD128")
	cards := readCards(filepath.Join(root, "class"), "/no/existe")
	if len(cards) != 1 || !cards[0].Primary || !cards[0].Virtual || cards[0].Label() != "Virtio (1af4:1050)" {
		t.Fatalf("%+v", cards)
	}
}

func TestPciNameStaysInsideVendor(t *testing.T) {
	ids := filepath.Join(t.TempDir(), "pci.ids")
	os.WriteFile(ids, []byte(pciIDs), 0o644)
	if v, n := pciName(ids, 0x8086, 0x5917); v != "Intel Corporation" || n != "UHD Graphics 620" {
		t.Fatal(v, n)
	}
	if _, n := pciName(ids, 0x8086, 0x9999); n != "" { // no debe seguir buscando en el fabricante siguiente
		t.Fatal(n)
	}
}

func TestIntegrated(t *testing.T) {
	for _, c := range []struct {
		vendor, device, vram uint64
		want                 bool
	}{
		{0x8086, 0x5917, 0, true}, {0x8086, 0x56a0, 0, false}, {0x10de, 0x1f99, 0, false},
		{0x1002, 0x1636, 512 << 20, true}, {0x1002, 0x73bf, 16 << 30, false},
	} {
		if got := integrated(Card{vendorID: c.vendor, deviceID: c.device}, c.vram); got != c.want {
			t.Errorf("%04x:%04x → %v", c.vendor, c.device, got)
		}
	}
}

var all = []string{"h264", "hevc", "vp9", "mpeg2video"}

func withDecode(d map[string]int) Info {
	return Info{Cards: []Card{{Primary: true, VA: VA{Decode: d}}}, Encoders: all}
}

func ids(fs []Format) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.ID)
	}
	return out
}

func TestFormatsFollowTheCard(t *testing.T) {
	uhd620 := withDecode(map[string]int{"h264": 8, "hevc": 10, "vp9": 10, "vp8": 8, "mpeg2video": 8})
	if got := ids(uhd620.Formats()); !slices.Equal(got, all) || !uhd620.Formats()[0].Recommended {
		t.Errorf("UHD 620: %v", got)
	}
	// Una gráfica que solo decodifica MPEG-2 y VC-1 (como la Intel GM965 en Windows).
	if got := ids(withDecode(map[string]int{"mpeg2video": 8, "vc1": 8}).Formats()); !slices.Equal(got, []string{"mpeg2video"}) {
		t.Errorf("MPEG-2 y VC-1: %v", got)
	}
	// Sin controlador de vídeo o con una gráfica antigua: lo más ligero para el procesador.
	for _, i := range []Info{{Encoders: all}, {Old: true, Encoders: all, Cards: uhd620.Cards}} {
		f := i.Formats()
		if !slices.Equal(ids(f), []string{"h264", "mpeg2video"}) || f[0].HW || !f[0].Recommended {
			t.Errorf("sin decodificación: %+v", f)
		}
	}
	// Solo se ofrece lo que ffmpeg sabe crear.
	noX265 := uhd620
	noX265.Encoders = []string{"h264", "mpeg2video"}
	if got := ids(noX265.Formats()); !slices.Equal(got, []string{"h264", "mpeg2video"}) {
		t.Errorf("sin libx265: %v", got)
	}
}

func TestTarget(t *testing.T) {
	uhd620 := withDecode(map[string]int{"h264": 8, "hevc": 10, "vp9": 10, "mpeg2video": 8})
	for _, c := range []struct {
		info          Info
		choice, codec string
		bits          int
		resize        bool
		want          string
	}{
		{uhd620, "auto", "hevc", 10, false, ""},     // la gráfica lo decodifica: se queda como está
		{uhd620, "auto", "av1", 10, false, "h264"},  // AV1 no: a H.264
		{uhd620, "auto", "hevc", 8, true, "h264"},   // hay que recodificar igualmente: a lo más rápido de crear
		{uhd620, "hevc", "av1", 8, false, "hevc"},   // lo que elija el usuario
		{uhd620, "auto", "h264", 10, false, "h264"}, // H.264 de 10 bits: casi ninguna gráfica lo decodifica
		{Info{Encoders: all}, "auto", "vp9", 8, false, "h264"},
		{Info{Encoders: all}, "auto", "h264", 8, false, ""},
	} {
		if got := c.info.Target(c.choice, c.codec, c.bits, c.resize); got != c.want {
			t.Errorf("%s %s/%d resize=%v → %q, quería %q", c.choice, c.codec, c.bits, c.resize, got, c.want)
		}
	}
}

func TestIntelModern(t *testing.T) {
	for d, want := range map[uint64]bool{0x5917: true, 0x3ea0: true, 0x9a49: true, 0x1616: true, 0x5a84: true,
		0x0416: false, 0x0166: false, 0x2a42: false} {
		if intelModern(d) != want {
			t.Errorf("%04x", d)
		}
	}
}
