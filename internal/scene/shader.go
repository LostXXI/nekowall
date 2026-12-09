// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Los shaders de Wallpaper Engine están en GLSL antiguo con algunas funciones al estilo de HLSL (mul, frac, lerp,
// saturate…), comentarios JSON con los valores por defecto de cada variable y «combos» (#define que elige el editor).
// Aquí se juntan los #include, se leen esos comentarios y se arma el código que entiende OpenGL 3.0.

// header va delante de cada shader. mul(v, M) en HLSL (vector fila) es M * v en GLSL.
const header = `#version 130
#define GLSL 1
#define mul(x, y) ((y) * (x))
#define texSample2D texture2D
#define texSample2DLod textureLod
#define frac fract
#define saturate(x) clamp(x, 0.0, 1.0)
#define lerp mix
#define CAST2(x) vec2(x)
#define CAST3(x) vec3(x)
#define CAST4(x) vec4(x)
#define CAST3X3(x) mat3(x)
#define atan2 atan
#define ddx dFdx
#define ddy dFdy
#define fmod mod
#define log10(x) (log(x) * 0.4342944819)
#define sampler2DComparison sampler2DShadow
`

// overloads son las formas de max, min, pow y mix que HLSL acepta y GLSL no (max(0.0, vec3), pow(vec3, 2.0),
// mix(1.0, vec3, t)…): se definen con otro nombre y luego un #define las pone en lugar de las originales.
var overloads = func() string {
	var b strings.Builder
	vecs := []string{"vec2", "vec3", "vec4"}
	for _, f := range []string{"max", "min"} {
		fmt.Fprintf(&b, "float nw_%[1]s(float a, float b) { return %[1]s(a, b); }\n", f)
		fmt.Fprintf(&b, "int nw_%[1]s(int a, int b) { return %[1]s(a, b); }\n", f)
		for _, v := range vecs {
			fmt.Fprintf(&b, "%[2]s nw_%[1]s(%[2]s a, %[2]s b) { return %[1]s(a, b); }\n", f, v)
			fmt.Fprintf(&b, "%[2]s nw_%[1]s(%[2]s a, float b) { return %[1]s(a, b); }\n", f, v)
			fmt.Fprintf(&b, "%[2]s nw_%[1]s(float a, %[2]s b) { return %[1]s(%[2]s(a), b); }\n", f, v)
			fmt.Fprintf(&b, "i%[2]s nw_%[1]s(i%[2]s a, i%[2]s b) { return %[1]s(a, b); }\n", f, v)
			fmt.Fprintf(&b, "i%[2]s nw_%[1]s(i%[2]s a, int b) { return %[1]s(a, b); }\n", f, v)
		}
	}
	b.WriteString("float nw_pow(float a, float b) { return pow(a, b); }\n")
	b.WriteString("float nw_mix(float a, float b, float t) { return mix(a, b, t); }\n")
	for _, v := range vecs {
		fmt.Fprintf(&b, "%[1]s nw_pow(%[1]s a, %[1]s b) { return pow(a, b); }\n", v)
		fmt.Fprintf(&b, "%[1]s nw_pow(%[1]s a, float b) { return pow(a, %[1]s(b)); }\n", v)
		fmt.Fprintf(&b, "%[1]s nw_mix(%[1]s a, %[1]s b, float t) { return mix(a, b, t); }\n", v)
		fmt.Fprintf(&b, "%[1]s nw_mix(%[1]s a, %[1]s b, %[1]s t) { return mix(a, b, t); }\n", v)
		fmt.Fprintf(&b, "%[1]s nw_mix(float a, %[1]s b, float t) { return mix(%[1]s(a), b, t); }\n", v)
		fmt.Fprintf(&b, "%[1]s nw_mix(%[1]s a, float b, float t) { return mix(a, %[1]s(b), t); }\n", v)
	}
	b.WriteString("#define max nw_max\n#define min nw_min\n#define pow nw_pow\n#define mix nw_mix\n")
	return b.String()
}()

// rotateVec2 (de common.h) recibe a veces un vec3 o vec4 y HLSL se queda con .xy.
const rotateFix = `vec2 rotateVec2(vec2 v, float r);
vec2 rotateVec2(vec3 v, float r) { return rotateVec2(v.xy, r); }
vec2 rotateVec2(vec4 v, float r) { return rotateVec2(v.xy, r); }
`

// uniform es una variable de un shader, con lo que dice su comentario JSON.
type uniform struct {
	Type, Name string
	Material   string // nombre con el que la escena le da valor (constantshadervalues)
	Default    any    // número, texto «1 0 0» o nombre de textura
	Combo      string // para texturas: combo que se activa si la escena pone una
}

// source es un shader ya con sus #include resueltos.
type source struct {
	text     string
	uniforms map[string]uniform
	combos   map[string]int // combos con su valor por defecto
}

var (
	includeRe = regexp.MustCompile(`(?m)^[ \t]*#include[ \t]+"([^"]+)"[ \t]*$`)
	requireRe = regexp.MustCompile(`(?m)^[ \t]*#require\b.*$`)
	uniformRe = regexp.MustCompile(`(?m)^[ \t]*uniform[ \t]+(?:(?:lowp|mediump|highp)[ \t]+)?(\w+)[ \t]+(\w+)[ \t]*(?:\[[^\]]*\])?[ \t]*;[ \t]*(?://[ \t]*(\{.*\}))?`)
	comboRe   = regexp.MustCompile(`(?m)^[ \t]*//[ \t]*\[COMBO\][ \t]*(\{.*\})`)
	ifRe      = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*(?:if|elif)\b(.*)$`)
	defineRe  = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*define[ \t]+(\w+)`)
	identRe   = regexp.MustCompile(`[A-Za-z_]\w*`)
)

// loadSource lee un shader («effects/waterwaves.frag», «genericimage2.vert»…) y sus #include.
func loadSource(a *assets, name, effect string) (*source, error) {
	raw, err := a.read("shaders/"+name, effect)
	if err != nil {
		return nil, fmt.Errorf("falta el shader %s", name)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	s := &source{uniforms: map[string]uniform{}, combos: map[string]int{}}
	seen := map[string]bool{}
	var expand func(text string, depth int) (string, error)
	expand = func(text string, depth int) (string, error) {
		if depth > 8 {
			return "", fmt.Errorf("%s: demasiados #include anidados", name)
		}
		var failed error
		out := includeRe.ReplaceAllStringFunc(text, func(line string) string {
			inc := includeRe.FindStringSubmatch(line)[1]
			if seen[inc] {
				return ""
			}
			seen[inc] = true
			b, err := a.read("shaders/"+inc, effect)
			if err != nil {
				failed = fmt.Errorf("falta %s (lo pide %s)", inc, name)
				return ""
			}
			body, err := expand(strings.ReplaceAll(string(b), "\r\n", "\n"), depth+1)
			if err != nil {
				failed = err
			}
			return body
		})
		return out, failed
	}
	full, err := expand(string(text), 0)
	if err != nil {
		return nil, err
	}
	s.text = fixHLSL(requireRe.ReplaceAllString(full, ""))
	for _, m := range comboRe.FindAllStringSubmatch(s.text, -1) {
		var c struct {
			Combo   string `json:"combo"`
			Default any    `json:"default"`
		}
		if json.Unmarshal([]byte(m[1]), &c) == nil && c.Combo != "" {
			s.combos[c.Combo] = int(number(c.Default))
		}
	}
	for _, m := range uniformRe.FindAllStringSubmatch(s.text, -1) {
		u := uniform{Type: m[1], Name: m[2]}
		var meta struct {
			Material string `json:"material"`
			Default  any    `json:"default"`
			Combo    string `json:"combo"`
		}
		if m[3] != "" && json.Unmarshal([]byte(m[3]), &meta) == nil {
			u.Material, u.Default, u.Combo = meta.Material, meta.Default, meta.Combo
		}
		s.uniforms[u.Name] = u
	}
	return s, nil
}

// build arma el código final con los combos que tocan. Los nombres que aparecen en un #if sin estar definidos valen 0
// (como en HLSL; en GLSL serían un error).
func (s *source) build(combos map[string]int) string {
	var b strings.Builder
	b.WriteString(header)
	for _, k := range slices.Sorted(maps.Keys(combos)) {
		fmt.Fprintf(&b, "#define %s %d\n", k, combos[k])
	}
	defined := map[string]bool{"defined": true}
	for k := range combos {
		defined[k] = true
	}
	for _, m := range defineRe.FindAllStringSubmatch(s.text, -1) {
		defined[m[1]] = true
	}
	var missing []string
	for _, m := range ifRe.FindAllStringSubmatch(s.text, -1) {
		cond := m[1]
		if i := strings.Index(cond, "//"); i >= 0 {
			cond = cond[:i]
		}
		for _, id := range identRe.FindAllString(cond, -1) {
			if !defined[id] {
				defined[id] = true
				missing = append(missing, id)
			}
		}
	}
	for _, id := range missing {
		fmt.Fprintf(&b, "#define %s 0\n", id)
	}
	b.WriteString(overloads)
	if strings.Contains(s.text, "vec2 rotateVec2(") {
		b.WriteString(rotateFix)
	}
	uniforms, text := hoist(s.text)
	b.WriteString(uniforms)
	b.WriteString("#line 1\n")
	b.WriteString(text)
	return b.String()
}

// hoist sube al principio las variables uniform que no están dentro de un #if (algunos shaders antiguos las usan antes
// de declararlas, y Wallpaper Engine lo permite) y quita las repetidas. Deja líneas vacías para no mover los números.
func hoist(text string) (string, string) {
	lines := strings.Split(text, "\n")
	var up strings.Builder
	seen := map[string]bool{}
	depth := 0
	for i, line := range lines {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "#if"):
			depth++
			continue
		case strings.HasPrefix(t, "#endif"):
			depth--
			continue
		}
		if depth != 0 {
			continue
		}
		m := uniformRe.FindStringSubmatch(line)
		if m == nil || strings.Contains(line, "[") {
			continue
		}
		if !seen[m[2]] {
			seen[m[2]] = true
			up.WriteString(strings.TrimSpace(line) + "\n")
		}
		lines[i] = ""
	}
	return up.String(), strings.Join(lines, "\n")
}

// number convierte un valor JSON (número, booleano o texto) a número.
func number(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case bool:
		if x {
			return 1
		}
	case string:
		f, _ := strconv.ParseFloat(strings.Fields(x + " 0")[0], 64)
		return f
	case map[string]any:
		return number(x["value"])
	}
	return 0
}

// floats convierte un valor JSON a una lista de números: «1 0.5 0» → [1 0.5 0].
func floats(v any) []float64 {
	switch x := v.(type) {
	case string:
		var out []float64
		for _, f := range strings.Fields(x) {
			n, err := strconv.ParseFloat(f, 64)
			if err != nil {
				return nil
			}
			out = append(out, n)
		}
		return out
	case map[string]any:
		return floats(x["value"])
	case nil:
		return nil
	}
	return []float64{number(v)}
}

var (
	declRe   = regexp.MustCompile(`(?m)^([ \t]*(?:varying|uniform|attribute)[ \t]+[^;/\n]*?\w)[ \t]*(//.*)?$`)
	narrowRe = regexp.MustCompile(`\b(float|vec2|vec3)[ \t]+\w+[ \t]*=[ \t]*texSample2D(?:Lod)?[ \t]*\(`)
	// «#elif AUDIOSAMPLES == 32;»: un «;» al final de una condición del preprocesador
	directiveRe = regexp.MustCompile(`(?m)^([ \t]*#[ \t]*(?:if|elif)\b[^;\n]*?)[ \t]*;+[ \t]*(//.*)?$`)
)

// fixHLSL arregla descuidos que el compilador de Wallpaper Engine (HLSL) perdona y GLSL no: declaraciones sin «;» al
// final, un «;» de más tras una condición del preprocesador y guardar una muestra de textura (vec4) en un float, vec2
// o vec3 (HLSL se queda con las primeras componentes).
func fixHLSL(text string) string {
	text = declRe.ReplaceAllString(text, "$1; $2")
	text = directiveRe.ReplaceAllString(text, "$1 $2")
	var b strings.Builder
	for {
		loc := narrowRe.FindStringSubmatchIndex(text)
		if loc == nil {
			break
		}
		b.WriteString(text[:loc[1]])
		text = text[loc[1]:]
		depth, end := 1, -1
		for i, c := range text {
			if c == '(' {
				depth++
			} else if c == ')' {
				if depth--; depth == 0 {
					end = i
					break
				}
			}
		}
		if end < 0 {
			continue
		}
		b.WriteString(text[:end+1])
		text = text[end+1:]
		if strings.HasPrefix(strings.TrimLeft(text, " \t"), ";") {
			b.WriteString(map[string]string{"float": ".r", "vec2": ".rg", "vec3": ".rgb"}[b.String()[loc[2]:loc[3]]])
		}
	}
	b.WriteString(text)
	return b.String()
}
