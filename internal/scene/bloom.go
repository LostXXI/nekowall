// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"errors"
	"strconv"
)

// Resplandor (bloom) de la escena: lo más claro se desenfoca y se suma encima, como en Wallpaper Engine (general.bloom).
// Se dibuja con los shaders de la instalación de Wallpaper Engine (assets/shaders), igual que hace él:
//
//   - Normal: downsample_quarter_bloom (lo que pasa del umbral, a ¼), downsample_eighth_blur_v y blur_h_bloom
//     (desenfoque a ⅛) y util/combine (la escena + el resplandor).
//   - HDR («hdr»: la escena en coma flotante): hdr_downsample con BLOOM (umbral con rodilla suave, en luz lineal),
//     una cadena de reducciones a la mitad (bloomhdriterations), las ampliaciones sumadas (UPSAMPLE, con
//     bloomhdrscatter) y la mezcla de combine_hdr (en lineal y de vuelta a sRGB).
//
// Los ajustes se leen en cada fotograma: algunos scripts los cambian (el brillo que late con los graves).
func (r *renderer) bloom() {
	g := r.s.general
	if !truthy(g["bloom"]) || r.broken["bloom"] {
		return
	}
	var err error
	if r.hdr {
		err = r.bloomHDR(g)
	} else {
		err = r.bloomLDR(g)
	}
	gl.Disable(glBlend)
	gl.ActiveTexture(glTexture0)
	if err != nil {
		r.broken["bloom"] = true
		r.s.missing("resplandor (bloom)")
		r.s.problems = append(r.s.problems, "bloom: "+err.Error())
	}
}

func (r *renderer) bloomLDR(g map[string]any) error {
	w, h := r.w, r.h
	quarter, err := r.buffer("bloom/4", max(1, w/4), max(1, h/4))
	if err != nil {
		return err
	}
	eighthA, err := r.buffer("bloom/8a", max(1, w/8), max(1, h/8))
	if err != nil {
		return err
	}
	eighthB, err := r.buffer("bloom/8b", max(1, w/8), max(1, h/8))
	if err != nil {
		return err
	}
	// el tamaño de un píxel de la escena entera: las tomas de los desenfoques van de 8 en 8 (un píxel de ⅛)
	texel := func(p *program) { setVec(p, "g_TexelSize", 1/float64(w), 1/float64(h)) }
	tint := vecOr(g["bloomtint"], 1, 1, 1)
	gl.Disable(glBlend)
	if err := r.utilPass("downsample_quarter_bloom", nil, quarter, []*glTex{r.frame.tex}, func(p *program) {
		texel(p)
		setVec(p, "g_BloomStrength", numOr(g["bloomstrength"], 2))
		setVec(p, "g_BloomThreshold", numOr(g["bloomthreshold"], 0.65))
		setVec(p, "g_BloomTint", tint...)
	}); err != nil {
		return err
	}
	if err := r.utilPass("downsample_eighth_blur_v", nil, eighthA, []*glTex{quarter.tex}, texel); err != nil {
		return err
	}
	if err := r.utilPass("blur_h_bloom", nil, eighthB, []*glTex{eighthA.tex}, texel); err != nil {
		return err
	}
	r.addOnFrame(eighthB.tex)
	return nil
}

func (r *renderer) bloomHDR(g map[string]any) error {
	threshold := numOr(g["bloomhdrthreshold"], 1)
	knee := threshold*numOr(g["bloomhdrfeather"], 0.1) + 1e-5
	iterations := min(max(int(numOr(g["bloomhdriterations"], 8)), 1), 12)
	// la cadena: cada nivel a la mitad del anterior, hasta las iteraciones o hasta que quede de 2 píxeles
	var levels []*target
	w, h := r.w, r.h
	for i := range iterations {
		w, h = w/2, h/2
		if w < 2 || h < 2 {
			break
		}
		t, err := r.buffer("bloom/hdr"+strconv.Itoa(i), w, h)
		if err != nil {
			return err
		}
		levels = append(levels, t)
	}
	if len(levels) == 0 {
		return nil
	}
	offsets := func(src *glTex, k float64) func(*program) {
		tx, ty := k/float64(src.width), k/float64(src.height)
		return func(p *program) { setVec(p, "g_RenderVar0", -tx, -ty, tx, ty) }
	}
	// en luz lineal (combine_hdr pasa la escena a lineal antes de sumar): así lo oscuro casi no resplandece
	gl.Disable(glBlend)
	lin, err := r.buffer("bloom/lin", r.w, r.h)
	if err != nil {
		return err
	}
	if err := r.ownPass("lin", linFrag, lin, []*glTex{r.frame.tex}); err != nil {
		return err
	}
	if err := r.utilPass("hdr_downsample", map[string]int{"BLOOM": 1}, levels[0], []*glTex{lin.tex}, func(p *program) {
		offsets(lin.tex, 1)(p)
		setVec(p, "g_BloomStrength", numOr(g["bloomhdrstrength"], 2))
		setVec(p, "g_BloomBlendParams", threshold, threshold-knee, 2*knee, 0.25/knee)
		setVec(p, "g_BloomTint", vecOr(g["bloomtint"], 1, 1, 1)...)
	}); err != nil {
		return err
	}
	for i := 1; i < len(levels); i++ {
		if err := r.utilPass("hdr_downsample", nil, levels[i], []*glTex{levels[i-1].tex}, offsets(levels[i-1].tex, 1)); err != nil {
			return err
		}
	}
	// las ampliaciones (UPSAMPLE, por bloomhdrscatter) se suman al primer nivel (util/hdr_upsample: «additive»).
	// Encadenadas (cada una en la anterior) el resplandor crecía como scatterⁿ y Neon skull salía blanca; sumadas
	// así, su brillo cuadra con la vista previa que publicó el autor (53 de media frente a 55).
	scatter := numOr(g["bloomhdrscatter"], 1.619)
	gl.Enable(glBlend)
	gl.BlendFuncSeparate(glOne, glOne, glOne, glOne)
	for i := len(levels) - 1; i >= 1; i-- {
		up := offsets(levels[i].tex, 0.5)
		if err := r.utilPass("hdr_downsample", map[string]int{"UPSAMPLE": 1}, levels[0], []*glTex{levels[i].tex}, func(p *program) {
			up(p)
			setVec(p, "g_BloomScatter", scatter)
		}); err != nil {
			return err
		}
	}
	// combine_hdr: la escena en lineal + el resplandor, de vuelta a sRGB
	out, err := r.buffer("bloom/out", r.w, r.h)
	if err != nil {
		return err
	}
	gl.Disable(glBlend)
	if err := r.ownPass("combinelin", combineLinFrag, out, []*glTex{r.frame.tex, levels[0].tex}); err != nil {
		return err
	}
	r.frame.bind()
	r.useBasic(identity, 0, 0, [4]float32{1, 0, 0, 1}, [4]float32{1, 1, 1, 1}, out.tex, false)
	drawQuad()
	return nil
}

// addOnFrame suma el resplandor encima de la escena (util/combine y combine_hdr: albedo + bloom; el blanco se recorta
// al final, al leer el fotograma).
func (r *renderer) addOnFrame(bloom *glTex) {
	r.frame.bind()
	gl.Enable(glBlend)
	gl.BlendFuncSeparate(glOne, glOne, glZero, glOne)
	r.useBasic(identity, 0, 0, [4]float32{1, 0, 0, 1}, [4]float32{1, 1, 1, 1}, bloom, false)
	drawQuad()
}

// utilPass dibuja a pantalla completa en dst un shader de Wallpaper Engine (assets/shaders) con esas texturas en
// g_Texture0, g_Texture1…; set da valor a sus variables. No borra dst (las ampliaciones se suman a lo que hay).
func (r *renderer) utilPass(shader string, combos map[string]int, dst *target, texs []*glTex, set func(*program)) error {
	vs, err := r.source(shader+".vert", "")
	if err != nil {
		return err
	}
	fs, err := r.source(shader+".frag", "")
	if err != nil {
		return err
	}
	all := map[string]int{}
	for _, src := range []*source{vs, fs} {
		for k, v := range src.combos {
			all[k] = v
		}
	}
	for k, v := range combos {
		all[k] = v
	}
	p, err := r.program(shader, "", vs, fs, all)
	if err != nil {
		return err
	}
	dst.bind()
	gl.UseProgram(p.id)
	for j, t := range texs {
		gl.ActiveTexture(glTexture0 + uint32(j))
		gl.BindTexture(glTexture2D, t.id)
		if l := p.location("g_Texture" + strconv.Itoa(j)); l >= 0 {
			gl.Uniform1i(l, int32(j))
		}
	}
	if set != nil {
		set(p)
	}
	drawQuad()
	gl.ActiveTexture(glTexture0)
	return nil
}

// setVec da valor a una variable float, vec2, vec3 o vec4 del shader (si la tiene).
func setVec(p *program, name string, v ...float64) {
	l := p.location(name)
	if l < 0 {
		return
	}
	switch len(v) {
	case 1:
		gl.Uniform1f(l, float32(v[0]))
	case 2:
		gl.Uniform2f(l, float32(v[0]), float32(v[1]))
	case 3:
		gl.Uniform3f(l, float32(v[0]), float32(v[1]), float32(v[2]))
	case 4:
		gl.Uniform4f(l, float32(v[0]), float32(v[1]), float32(v[2]), float32(v[3]))
	}
}

// numOr es el número de un ajuste (o def si no está).
func numOr(v any, def float64) float64 {
	if f := floats(v); len(f) > 0 {
		return f[0]
	}
	return def
}

// vecOr es un color o vector de un ajuste («1 0.5 0»), o def si no está.
func vecOr(v any, def ...float64) []float64 {
	if f := floats(v); len(f) >= len(def) {
		return f[:len(def)]
	}
	return def
}

const fullVert = `#version 130
attribute vec3 a_Position;
attribute vec2 a_TexCoord;
varying vec2 v_UV;
void main() {
	gl_Position = vec4(a_Position, 1.0);
	v_UV = a_TexCoord;
}
`

// srgbFuncs pasan de sRGB a luz lineal y al revés (las de combine_hdr: chilliant.blogspot.com, 2012).
const srgbFuncs = `
vec3 lin(vec3 v) {
	v = max(v, 0.0);
	vec3 c = step(0.04045, v);
	return c * pow((v + 0.055) / 1.055, vec3(2.4)) + (1.0 - c) * (v / 12.92);
}
vec3 srgb(vec3 v) {
	v = max(v, 0.0);
	vec3 c = step(0.0031308, v);
	return c * (1.055 * pow(v, vec3(1.0 / 2.4)) - 0.055) + (1.0 - c) * (v * 12.92);
}
`

const linFrag = `#version 130
uniform sampler2D u_Tex0;
varying vec2 v_UV;
` + srgbFuncs + `
void main() {
	gl_FragColor = vec4(lin(texture2D(u_Tex0, v_UV).rgb), 1.0);
}
`

const combineLinFrag = `#version 130
uniform sampler2D u_Tex0;
uniform sampler2D u_Tex1;
varying vec2 v_UV;
` + srgbFuncs + `
void main() {
	vec3 a = texture2D(u_Tex0, v_UV).rgb;
	vec3 b = texture2D(u_Tex1, v_UV).rgb;
	gl_FragColor = vec4(srgb(lin(a) + b), 1.0);
}
`

// ownPass dibuja a pantalla completa en dst un shader propio con esas texturas en u_Tex0, u_Tex1…
func (r *renderer) ownPass(name, frag string, dst *target, texs []*glTex) error {
	key := "wlselector|" + name
	p, ok := r.programs[key]
	if !ok {
		id, err := link(fullVert, frag)
		if err != nil {
			r.programs[key] = nil
			return err
		}
		p = &program{id: id, loc: map[string]int32{}, uniforms: map[string]uniform{}}
		r.programs[key] = p
	}
	if p == nil {
		return errors.New("shader roto")
	}
	dst.bind()
	gl.UseProgram(p.id)
	for j, t := range texs {
		gl.ActiveTexture(glTexture0 + uint32(j))
		gl.BindTexture(glTexture2D, t.id)
		if l := p.location("u_Tex" + strconv.Itoa(j)); l >= 0 {
			gl.Uniform1i(l, int32(j))
		}
	}
	drawQuad()
	gl.ActiveTexture(glTexture0)
	return nil
}
