// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package main

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LostXXI/nekowall/internal/jsonv"
	"github.com/LostXXI/nekowall/internal/library"
)

func TestOfficialFolderOnlyOnNekoVoidAndOnlyOnce(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	dir, marker := filepath.Join(base, "backgrounds"), filepath.Join(base, "neko.xml")
	os.Mkdir(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "neko.png"), []byte("x"), 0o644)
	lib, err := library.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	folders := func() []string { f, _ := lib.Folders(); return f }

	// Sin la marca de neko-void no se vincula nada.
	if linkOfficial(lib, marker, dir); folders() != nil {
		t.Fatal(folders())
	}
	// En neko-void sí, con sus fondos.
	os.WriteFile(marker, []byte("<wallpapers/>"), 0o644)
	linkOfficial(lib, marker, dir)
	if l, _ := lib.List(library.Filter{}); !slices.Equal(folders(), []string{dir}) || len(l) != 1 {
		t.Fatal(folders(), l)
	}
	// Si el usuario la quita, no vuelve.
	lib.ForgetFolder(dir)
	if linkOfficial(lib, marker, dir); folders() != nil {
		t.Fatal(folders())
	}
}

func TestOptions(t *testing.T) {
	o := options{"--height", "720", "video 1.mp4", "--apply", "--monitor", "eDP-1", "--x", "-3.5"}
	if a := o.args(); !slices.Equal(a, []string{"video 1.mp4"}) {
		t.Fatal(a)
	}
	h, _ := o.integer("--height", 1)
	x, _ := o.number("--x")
	if h != 720 || *x != -3.5 || o.or("--monitor", "") != "eDP-1" || o.or("--fps", "30") != "30" || !o.has("--apply") {
		t.Fatal("valores")
	}
	if _, err := (options{"--fps", "muchos"}).integer("--fps", 1); err == nil {
		t.Fatal("aceptó un número que no lo es")
	}
}

// ── Conversión ──────────────────────────────────────────────────────────────

func info(w, h int, fps float64) mediaInfo {
	return mediaInfo{width: w, height: h, fps: fps, duration: 10}
}

func TestSizesNeverUpscaleAndStayEven(t *testing.T) {
	for in, want := range map[[2]int][2]int{{3840, 2160}: {1920, 1080}, {1920, 1080}: {1920, 1080}, {1280, 720}: {1280, 720},
		{3440, 1440}: {2580, 1080}, {1081, 1081}: {1080, 1080}} {
		if w, h := targetSize(info(in[0], in[1], 30), 1080); [2]int{w, h} != want {
			t.Errorf("%v → %d×%d", in, w, h)
		}
	}
}

func TestFpsNeverIncreases(t *testing.T) {
	for _, c := range []struct {
		src       float64
		max, want int
	}{{29.97, 60, 30}, {60, 30, 30}, {24, 30, 24}, {0, 30, 30}} {
		if got := targetFps(info(1920, 1080, c.src), c.max); got != c.want {
			t.Errorf("%v → %d", c.src, got)
		}
	}
}

func TestRatesAndNames(t *testing.T) {
	if math.Abs(parseRate("30000/1001")-29.97) > 0.01 || parseRate("0/0") != 0 || parseRate("25") != 25 {
		t.Fatal("parseRate")
	}
	if p := outputPath("/a/Cherry Pop - 4k.mp4", 1080, 30, "h264"); p != "/a/Cherry Pop - 4k (1080p30).mp4" {
		t.Fatal(p)
	}
	if p := partPath("/a/Vídeo (1080p30).mp4", "mp4"); p != "/a/.Vídeo (1080p30).part.mp4" {
		t.Fatal(p)
	}
}

func TestFrameFilterCoverContainAndStretch(t *testing.T) {
	check := func(name string, f frame, want ...string) {
		t.Helper()
		got, err := f.filter(1915, 2456)
		if err != nil {
			t.Fatal(name, err)
		}
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: falta %s en %s", name, w, got)
			}
		}
	}
	// Imagen vertical en 1920×1080, cubriendo: se recorta el centro.
	check("cubrir", coverFrame(1915, 2456, 1920, 1080), "crop=1915:1078:0:689,scale=1920:1081:", "gblur")
	// Entera: se ve toda, centrada, con relleno a los lados.
	s := 1080.0 / 2456
	whole := frame{sw: 1920, sh: 1080, sx: s, sy: s, x: (1920 - 1915*s) / 2, black: true}
	check("entera", whole, "color=c=black:s=1920x1080", "crop=1915:2456:0:0", "overlay=539:0")
	// Estirada: ocupa justo la pantalla.
	check("estirada", frame{sw: 1920, sh: 1080, sx: 1920.0 / 1915, sy: s, black: true}, "crop=1915:2456:0:0,scale=1920:1080")
	// Fuera de la pantalla o con una escala imposible: error.
	for _, f := range []frame{{sw: 1920, sh: 1080, sx: s, sy: s, x: 5000}, {sw: 1920, sh: 1080}, {sw: 1920, sh: 1080, sx: math.NaN(), sy: 1}, {sw: 1920, sh: 1080, sx: math.Inf(1), sy: 1}} {
		if _, err := f.filter(1915, 2456); err == nil {
			t.Errorf("%+v: debía fallar", f)
		}
	}
}

func TestFreeNamesNeverOverwrite(t *testing.T) {
	d := t.TempDir()
	for _, want := range []string{"f (1920x1080).jpg", "f (1920x1080-2).jpg", "f (1920x1080-3).jpg"} {
		p := freeImagePath(d, "f", 1920, 1080)
		if p != filepath.Join(d, want) {
			t.Fatal(p)
		}
		os.WriteFile(p, []byte("x"), 0o644)
	}
}

// ── Enlaces ─────────────────────────────────────────────────────────────────

func raw(id string, h int, fps float64, vcodec, proto string) jsonv.V {
	return jsonv.V{Any: map[string]any{"format_id": id, "height": float64(h), "width": float64(h * 16 / 9), "fps": fps, "vcodec": vcodec,
		"ext": "mp4", "protocol": proto, "filesize": float64(h * 1000)}}
}

func TestOneFormatPerHeightLightestCodec(t *testing.T) {
	got := pickFormats([]jsonv.V{
		raw("a", 1080, 60, "av01.0.09M", "https"), raw("b", 1080, 60, "avc1.64002", "https"), raw("c", 1080, 60, "vp09.00.41", "https"),
		raw("d", 1080, 60, "avc1.64002", "m3u8_native"), // por trozos: no
		raw("e", 2160, 60, "av01.0.13M", "https"), raw("g", 2160, 60, "vp9", "https"), raw("i", 2160, 30, "vp9", "https"),
		raw("h", 720, 30, "none", "https"), // solo audio: no
	})
	if len(got) != 2 || got[0].ID != "b" || got[0].Codec != "H.264" || got[1].ID != "g" || got[1].Codec != "VP9" || *got[0].Size != 1080000 || got[0].Approx {
		t.Fatalf("%+v", got)
	}
}

func source(w, h int, codec string) []format {
	size := int64(100_000_000)
	return []format{{ID: "x", Width: w, Height: h, FPS: 60, Ext: "mp4", Codec: codec, Size: &size}}
}

func TestSingleSourceGetsSmallerConversions(t *testing.T) {
	got := addConversions(source(3840, 2160, "H.264"))
	var h [][2]int
	for _, f := range got {
		h = append(h, [2]int{f.Height, f.ConvertTo})
	}
	if !slices.Equal(h, [][2]int{{480, 480}, {720, 720}, {1080, 1080}, {1440, 1440}, {2160, 0}}) || got[2].Width != 1920 || *got[2].Size != 25_000_000 {
		t.Fatalf("%+v", got)
	}
	if n := len(addConversions(source(3840, 2160, "imagen"))); n != 1 {
		t.Fatal("una imagen no se convierte")
	}
}

func TestAV1SourceGetsH264VersionFirst(t *testing.T) {
	type row struct {
		h        int
		codec    string
		reencode bool
	}
	var got []row
	for _, f := range addConversions(source(1280, 720, "AV1")) {
		got = append(got, row{f.Height, f.Codec, f.Reencode})
	}
	if !slices.Equal(got, []row{{480, "H.264", false}, {720, "H.264", true}, {720, "AV1", false}}) {
		t.Fatalf("%+v", got)
	}
}

func TestNamesAreSafe(t *testing.T) {
	for in, want := range map[string]string{"Miku in the Room 4K 60FPS": "Miku in the Room 4K 60FPS", "../../etc/passwd": "etc passwd",
		"初音ミク / Night": "初音ミク Night", "   ": "fondo", strings.Repeat("ñ", 100): strings.Repeat("ñ", 80)} {
		if got := safeName(in); got != want {
			t.Errorf("%q → %q", in, got)
		}
	}
	if extOf("https://x.com/a/b.MP4?x=1") != "mp4" || extOf("https://x.com/watch?v=1") != "" {
		t.Fatal("extOf")
	}
}
