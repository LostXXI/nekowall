// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestBuildDefinesUnknownNames(t *testing.T) {
	s := &source{text: "#if MASK == 1 && defined(FOO)\nx\n#elif BAR // comentario HLSL\n#endif\n#define BAZ 2\n#if BAZ\n#endif\n"}
	out := s.build(map[string]int{"MASK": 1})
	for _, want := range []string{"#version 130", "#define MASK 1\n", "#define FOO 0\n", "#define BAR 0\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
	if strings.Contains(out, "#define BAZ 0") || strings.Contains(out, "#define defined 0") || strings.Contains(out, "#define comentario") {
		t.Error("no debe redefinir lo que ya está definido ni lo de los comentarios")
	}
}

func TestLoadSource(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "shaders", "effects"), 0o755)
	os.WriteFile(filepath.Join(dir, "shaders", "effects", "x.frag"), []byte("// [COMBO] {\"material\":\"m\",\"combo\":\"MODE\",\"default\":2}\n#include \"common.h\"\n#include \"common.h\"\n#require LightingV1\nuniform mediump float g_Speed; // {\"material\":\"ui_speed\",\"default\":5}\nuniform sampler2D g_Texture1; // {\"combo\":\"MASK\",\"default\":\"util/white\"}\nuniform vec3 g_Tint; // {\"material\":\"tint\",\"default\":\"1 0.5 0\"}\n"), 0o644)
	we := filepath.Join(dir, "we")
	os.MkdirAll(filepath.Join(we, "shaders"), 0o755)
	os.WriteFile(filepath.Join(we, "shaders", "common.h"), []byte("#define M_PI 3.14\nuniform float g_Time;\n"), 0o644)
	a := &assets{dir: dir, we: we}
	s, err := loadSource(a, "effects/x.frag", "x")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(s.text, "M_PI") != 1 || strings.Contains(s.text, "#require") {
		t.Errorf("include o require mal:\n%s", s.text)
	}
	if s.combos["MODE"] != 2 {
		t.Error(s.combos)
	}
	if u := s.uniforms["g_Speed"]; u.Type != "float" || u.Material != "ui_speed" || number(u.Default) != 5 {
		t.Errorf("%+v", u)
	}
	if u := s.uniforms["g_Texture1"]; u.Combo != "MASK" || u.Default != "util/white" {
		t.Errorf("%+v", u)
	}
	if f := floats(s.uniforms["g_Tint"].Default); len(f) != 3 || f[1] != 0.5 {
		t.Error(f)
	}
	if _, ok := s.uniforms["g_Time"]; !ok {
		t.Error("faltan las variables de los #include")
	}
	if _, err := a.read("../../etc/passwd", ""); err == nil {
		t.Error("no debe salirse de la carpeta")
	}
}

func TestProps(t *testing.T) {
	p := parseProp(json.RawMessage(`"10 20 0"`), 0, 0, 0)
	if v := p.at(5); v[0] != 10 || v[1] != 20 {
		t.Error(v)
	}
	anim := `{"value":1,"animation":{"c0":[{"frame":0,"value":1},{"frame":10,"value":0}],"options":{"fps":10,"length":20,"mode":"loop"}}}`
	p = parseProp(json.RawMessage(anim), 1)
	if v := p.at(0.5)[0]; v < 0.49 || v > 0.51 {
		t.Error("a mitad de camino", v)
	}
	if v := p.at(1.5)[0]; v != 0 {
		t.Error("después del último fotograma clave", v)
	}
	if v := p.at(2.5)[0]; v < 0.49 || v > 0.51 {
		t.Error("en bucle", v)
	}
	if v := parseProp(json.RawMessage(`{"user":"x","value":false}`), 1).at(0)[0]; v != 0 {
		t.Error("visible: false", v)
	}
	if v := parseProp(json.RawMessage(`true`), 0).at(0)[0]; v != 1 {
		t.Error(v)
	}
}

func TestAffine(t *testing.T) {
	o := &object{size: [2]float64{200, 100}, alignment: "topleft"}
	x, y := o.quad().apply(-1, -1) // esquina de arriba a la izquierda (v = 0)
	if x != 0 || y != 0 {
		t.Error("con alineación arriba-izquierda el origen es esa esquina:", x, y)
	}
	r := &renderer{s: &Scene{Width: 1920, Height: 1080}, w: 1920, h: 1080, k: 1}
	cx, cy := r.projection().apply(0, 1080)
	if cx != -1 || cy != -1 {
		t.Error("la esquina de arriba a la izquierda de la escena va a la fila 0:", cx, cy)
	}
}

func TestMix(t *testing.T) {
	a, b := []byte{0, 255, 100}, []byte{255, 0, 100}
	mix(a, b, 0.5)
	if a[0] < 126 || a[0] > 128 || a[1] < 127 || a[1] > 129 || a[2] != 100 {
		t.Error(a)
	}
}

// TestRenderReal dibuja un fotograma de una escena real. Solo con WLSELECTOR_SCENE=<carpeta de la escena>,
// WLSELECTOR_WE_ASSETS=<…/wallpaper_engine/assets> y WLSELECTOR_SCENE_OUT=<archivo.png>.
func TestRenderReal(t *testing.T) {
	dir, we, out := os.Getenv("WLSELECTOR_SCENE"), os.Getenv("WLSELECTOR_WE_ASSETS"), os.Getenv("WLSELECTOR_SCENE_OUT")
	if dir == "" || out == "" {
		t.Skip("sin WLSELECTOR_SCENE")
	}
	s, err := Load(dir, we)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if n, err := strconv.Atoi(os.Getenv("WLSELECTOR_SCENE_FX")); err == nil { // depuración: solo los n primeros efectos
		for _, o := range s.objects {
			o.effects = o.effects[:min(n, len(o.effects))]
		}
	}
	if os.Getenv("WLSELECTOR_SCENE_NOPART") == "1" { // depuración: sin partículas, para comparar
		s.objects = slices.DeleteFunc(s.objects, func(o *object) bool { return o.kind == "particle" })
	}
	pix, err := s.Still(Options{Width: 1280, Height: 720}, 1.5)
	if err != nil {
		t.Fatal(err)
	}
	img := &image.NRGBA{Pix: pix, Stride: 1280 * 4, Rect: image.Rect(0, 0, 1280, 720)}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
	particles := 0
	for _, o := range s.objects {
		if o.kind == "particle" {
			particles++
		}
	}
	t.Logf("%d capas (%d de partículas) · le faltará: %v", len(s.objects), particles, s.Missing)
	for _, p := range s.problems {
		t.Logf("    %s", strings.ReplaceAll(p, "\n", " | "))
	}
}

// TestRenderAll dibuja un fotograma de cada escena de una carpeta del Workshop y los junta en una hoja de contactos.
// Solo con WLSELECTOR_WE_CONTENT, WLSELECTOR_WE_ASSETS y WLSELECTOR_SCENE_OUT (carpeta donde dejar los PNG).
func TestRenderAll(t *testing.T) {
	root, we, out := os.Getenv("WLSELECTOR_WE_CONTENT"), os.Getenv("WLSELECTOR_WE_ASSETS"), os.Getenv("WLSELECTOR_SCENE_OUT")
	if root == "" || out == "" {
		t.Skip("sin WLSELECTOR_WE_CONTENT")
	}
	dirs, _ := os.ReadDir(root)
	for _, d := range dirs {
		dir := filepath.Join(root, d.Name())
		if _, err := os.Stat(filepath.Join(dir, "scene.pkg")); err != nil {
			continue
		}
		s, err := Load(dir, we)
		if err != nil {
			t.Errorf("%s: %v", d.Name(), err)
			continue
		}
		pix, err := s.Still(Options{Width: 480, Height: 270}, 1.5)
		if err != nil {
			t.Errorf("%s: %v", d.Name(), err)
			s.Close()
			continue
		}
		img := &image.NRGBA{Pix: pix, Stride: 480 * 4, Rect: image.Rect(0, 0, 480, 270)}
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
		f, _ := os.Create(filepath.Join(out, d.Name()+".png"))
		png.Encode(f, img)
		f.Close()
		t.Logf("%s · %d capas · falta: %v", d.Name(), len(s.objects), s.Missing)
		for _, p := range s.problems {
			t.Logf("    %s", strings.ReplaceAll(p, "\n", " | "))
		}
		s.Close()
	}
}

func TestFixHLSL(t *testing.T) {
	in := "varying vec2 v_TexCoord\nuniform float g_X; // {\"a\":1}\nvec3 c = texSample2D(g_Texture0, frac(uv * (1.0 + a)));\nvec4 d = texSample2D(g_Texture0, uv);\nfloat m = texSample2D(g_Texture1, uv).r;\n#elif SAMPLES == 32; // x\n"
	out := fixHLSL(in)
	for _, want := range []string{"varying vec2 v_TexCoord;", "uniform float g_X; // {", "frac(uv * (1.0 + a))).rgb;", "vec4 d = texSample2D(g_Texture0, uv);", ".r;\n", "#elif SAMPLES == 32 // x\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
	if strings.Contains(out, ".r.r") || strings.Contains(out, ";;") {
		t.Error(out)
	}
}

// TestEncodeReal graba el bucle de una escena real. Solo con WLSELECTOR_SCENE, WLSELECTOR_WE_ASSETS y
// WLSELECTOR_SCENE_VIDEO=<archivo.mp4>.
func TestEncodeReal(t *testing.T) {
	dir, we, out := os.Getenv("WLSELECTOR_SCENE"), os.Getenv("WLSELECTOR_WE_ASSETS"), os.Getenv("WLSELECTOR_SCENE_VIDEO")
	if dir == "" || out == "" {
		t.Skip("sin WLSELECTOR_SCENE_VIDEO")
	}
	s, err := Load(dir, we)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Encode(context.Background(), Options{Width: 1920, Height: 1080, FPS: 30, Seconds: 20, Fade: 2}, out, nil, nil); err != nil {
		t.Fatal(err)
	}
}
