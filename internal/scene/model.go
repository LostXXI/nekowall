// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

// Modelos 3D (capas «model») y luces. El formato .mdl de Wallpaper Engine no está documentado; esto es lo medido en
// los archivos (MDLV0021, modelos sin esqueleto):
//
//	«MDLVnnnn» 0 · u32 formato de vértice · u32 (1) · u32 número de mallas
//	por malla: material (texto acabado en 0) · u32 · caja (6 f32) · u32 formato · u32 bytes de vértices · vértices ·
//	           u32 bytes de índices · índices (u16) · ceros hasta la malla siguiente
//	formato de vértice: bit 0 posición (3 f32), bit 1 normal (3), bit 2 tangente (4), bit 3 coordenadas de textura (2)
//
// La luz sigue las fórmulas de los shaders de la instalación de Wallpaper Engine (common_pbr_2.h): caída
// (1 − distancia/radio)^exponente, difuso albedo/π · luz · N·L (o el degradado «toon»), ambiente que mezcla el color del
// cielo y el del ambiente según la normal. Sin brillos especulares ni reflejos.

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unsafe"
)

type meshDef struct {
	material *material
	verts    []float32 // posición, normal y uv (8 por vértice)
	index    []uint32
}

type modelDef struct{ meshes []*meshDef }

type lightDef struct {
	kind                        string // lpoint, lspot, ldirectional
	intensity, radius, exponent float64
}

type rawMesh struct {
	material string
	verts    []float32
	index    []uint32
}

// readMDL lee las mallas de un modelo sin esqueleto.
func readMDL(b []byte) ([]rawMesh, error) {
	if len(b) < 21 || !bytes.HasPrefix(b, []byte("MDLV")) || b[8] != 0 {
		return nil, errors.New("no es un modelo .mdl")
	}
	le := binary.LittleEndian
	o := 9
	u32 := func() (uint32, error) {
		if o+4 > len(b) {
			return 0, errors.New("modelo cortado")
		}
		v := le.Uint32(b[o:])
		o += 4
		return v, nil
	}
	if _, err := u32(); err != nil {
		return nil, err
	}
	if _, err := u32(); err != nil {
		return nil, err
	}
	n, err := u32()
	if err != nil || n == 0 || n > 256 {
		return nil, errors.New("número de mallas raro")
	}
	var out []rawMesh
	for range n {
		for o < len(b) && b[o] == 0 { // ceros entre mallas
			o++
		}
		end := bytes.IndexByte(b[o:], 0)
		if end <= 0 || end > 512 {
			return nil, errors.New("material sin nombre")
		}
		m := rawMesh{material: string(b[o : o+end])}
		o += end + 1
		if _, err := u32(); err != nil {
			return nil, err
		}
		o += 24 // caja
		format, err := u32()
		if err != nil {
			return nil, err
		}
		stride := 0
		for bit, size := range []int{3, 3, 4, 2} {
			if format&(1<<bit) != 0 {
				stride += size * 4
			}
		}
		if format&^15 != 0 || format&1 == 0 || stride == 0 {
			return nil, fmt.Errorf("formato de vértice desconocido (%d)", format)
		}
		vb, err := u32()
		if err != nil || int(vb)%stride != 0 || o+int(vb) > len(b) {
			return nil, errors.New("vértices cortados")
		}
		count := int(vb) / stride
		m.verts = make([]float32, 0, count*8)
		for i := range count {
			v := b[o+i*stride:]
			f := func(k int) float32 { return math.Float32frombits(le.Uint32(v[k*4:])) }
			k := 0
			pos := [3]float32{f(0), f(1), f(2)}
			k = 3
			nrm := [3]float32{0, 1, 0}
			if format&2 != 0 {
				nrm = [3]float32{f(k), f(k + 1), f(k + 2)}
				k += 3
			}
			if format&4 != 0 {
				k += 4
			}
			var uv [2]float32
			if format&8 != 0 {
				uv = [2]float32{f(k), f(k + 1)}
			}
			m.verts = append(m.verts, pos[0], pos[1], pos[2], nrm[0], nrm[1], nrm[2], uv[0], uv[1])
		}
		o += int(vb)
		ib, err := u32()
		if err != nil || ib%2 != 0 || o+int(ib) > len(b) {
			return nil, errors.New("índices cortados")
		}
		m.index = make([]uint32, ib/2)
		for i := range m.index {
			m.index[i] = uint32(le.Uint16(b[o+i*2:]))
			if int(m.index[i]) >= count {
				return nil, errors.New("índice fuera del modelo")
			}
		}
		o += int(ib)
		out = append(out, m)
	}
	return out, nil
}

// parseModel lee una capa «model». Los modelos que no se pueden leer se avisan y no se dibujan.
func (s *Scene) parseModel(o map[string]json.RawMessage) *object {
	var file string
	json.Unmarshal(o["model"], &file)
	b, err := s.assets.read(file, "")
	if err == nil && bytes.Contains(b, []byte("MDLS")) {
		err = errors.New("modelo con esqueleto")
	}
	var raw []rawMesh
	if err == nil {
		raw, err = readMDL(b)
	}
	if err != nil {
		s.missing("modelos 3D (no se dibujan)")
		s.problems = append(s.problems, file+": "+err.Error())
		return nil
	}
	obj := s.parseLayer(o, "model")
	obj.size = [2]float64{1, 1}
	md := &modelDef{}
	for _, m := range raw {
		var mat struct{ Passes []*material }
		if err := readJSON(s.assets, m.material, "", &mat); err != nil || len(mat.Passes) == 0 {
			s.missing("capas con archivos que faltan")
			continue
		}
		md.meshes = append(md.meshes, &meshDef{material: mat.Passes[0], verts: m.verts, index: m.index})
	}
	obj.model = md
	if has(o, "effects") {
		s.missing("efectos sobre modelos 3D")
	}
	return obj
}

// parseLight lee una luz: se guarda como capa (los scripts la pueden mover) y alumbra los modelos.
func (s *Scene) parseLight(o map[string]json.RawMessage) *object {
	obj := s.parseLayer(o, "light")
	obj.visible = false // no se dibuja
	l := &lightDef{intensity: 1, radius: 1000, exponent: 1}
	json.Unmarshal(o["light"], &l.kind)
	for k, p := range map[string]*float64{"intensity": &l.intensity, "radius": &l.radius, "exponent": &l.exponent} {
		if v := floats(jsonAny(o[k])); len(v) > 0 {
			*p = v[0]
		}
	}
	obj.light = l
	return obj
}

func jsonAny(raw json.RawMessage) any {
	var v any
	json.Unmarshal(raw, &v)
	return v
}

// ── Dibujo ──────────────────────────────────────────────────────────────────

type gpuMesh struct {
	vbo, ibo uint32
	count    int32
}

const modelVert = `#version 130
attribute vec3 a_Position;
attribute vec2 a_TexCoord;
attribute vec3 a_Normal;
uniform mat4 u_Model;
uniform mat4 u_Proj;
uniform vec2 u_UVScale;
varying vec3 v_Pos;
varying vec3 v_Normal;
varying vec2 v_UV;
void main() {
	vec4 w = u_Model * vec4(a_Position, 1.0);
	v_Pos = w.xyz;
	v_Normal = mat3(u_Model) * a_Normal;
	v_UV = a_TexCoord * u_UVScale;
	gl_Position = u_Proj * w;
}
`

const modelFrag = `#version 130
uniform sampler2D u_Tex;
uniform sampler2D u_Gradient;
uniform int u_Channels;
uniform int u_GradChannels;
uniform int u_Toon;
uniform int u_Lit;
uniform vec4 u_Tint;
uniform vec3 u_Ambient;
uniform vec3 u_Sky;
uniform int u_Lights;
uniform vec4 u_LightPos[4];   // xyz, radio (0 = sin caída)
uniform vec4 u_LightColor[4]; // color · intensidad, exponente
varying vec3 v_Pos;
varying vec3 v_Normal;
varying vec2 v_UV;
void main() {
	vec4 a = texture2D(u_Tex, v_UV);
	if (u_Channels == 1) a = vec4(a.rrr, 1.0);
	else if (u_Channels == 2) a = vec4(a.rrr, a.g);
	a *= u_Tint;
	if (a.a < 0.004) discard;
	vec3 c = a.rgb;
	if (u_Lit == 1) {
		vec3 n = normalize(v_Normal);
		vec3 light = vec3(0.0);
		for (int i = 0; i < 4; i++) {
			if (i >= u_Lights) break;
			vec3 L = u_LightPos[i].xyz - v_Pos;
			float d = max(length(L), 0.0001);
			L /= d;
			float fall = 1.0;
			if (u_LightPos[i].w > 0.0) fall = pow(clamp(1.0 - d / u_LightPos[i].w, 0.0, 1.0), u_LightColor[i].w);
			float nl = dot(n, L);
			vec3 NL = vec3(max(nl, 0.0));
			if (u_Toon == 1) {
				vec4 g = texture2D(u_Gradient, vec2(max(nl * 0.5 + 0.5, 0.0), 0.0));
				NL = u_GradChannels <= 2 ? g.rrr : g.rgb;
			}
			light += a.rgb / 3.14159265 * u_LightColor[i].rgb * fall * NL;
		}
		c = mix(u_Sky, u_Ambient, n.y * 0.5 + 0.5) * a.rgb + light;
	}
	gl_FragColor = vec4(c, a.a);
}
`

// mesh sube una malla a la gráfica (una vez).
func (r *renderer) mesh(m *meshDef) *gpuMesh {
	if g, ok := r.meshes[m]; ok {
		return g
	}
	g := &gpuMesh{count: int32(len(m.index))}
	gl.GenBuffers(1, &g.vbo)
	gl.BindBuffer(glArrayBuffer, g.vbo)
	gl.BufferData(glArrayBuffer, len(m.verts)*4, unsafe.Pointer(&m.verts[0]), glStaticDraw)
	gl.GenBuffers(1, &g.ibo)
	gl.BindBuffer(glElementArrayBuffer, g.ibo)
	gl.BufferData(glElementArrayBuffer, len(m.index)*4, unsafe.Pointer(&m.index[0]), glStaticDraw)
	gl.BindBuffer(glArrayBuffer, 0)
	gl.BindBuffer(glElementArrayBuffer, 0)
	r.meshes[m] = g
	return g
}

// modelMatrix es la posición del modelo en la escena: traslación · giro (x, luego y, luego z) · escala.
func (r *renderer) modelMatrix(o *object) [16]float32 {
	p, s, a := o.origin.at(r.time), o.scale.at(r.time), o.angles.at(r.time)
	px, py := r.parallaxed(o, p[0], p[1])
	pz := 0.0
	if len(p) > 2 {
		pz = p[2]
	}
	sx, cx := math.Sincos(a[0])
	sy, cy := math.Sincos(a[1])
	sz, cz := math.Sincos(a[2])
	// R = Rz · Ry · Rx (filas)
	rm := [3][3]float64{
		{cz * cy, cz*sy*sx - sz*cx, cz*sy*cx + sz*sx},
		{sz * cy, sz*sy*sx + cz*cx, sz*sy*cx - cz*sx},
		{-sy, cy * sx, cy * cx},
	}
	var m [16]float32
	for col := range 3 {
		for row := range 3 {
			m[col*4+row] = float32(rm[row][col] * s[col])
		}
	}
	m[12], m[13], m[14], m[15] = float32(px), float32(py), float32(pz), 1
	return m
}

// drawModel dibuja un modelo 3D sobre la escena, con su propia profundidad.
func (r *renderer) drawModel(o *object) error {
	if o.model == nil || len(o.model.meshes) == 0 {
		return nil
	}
	if r.modelProg == nil {
		id, err := link(modelVert, modelFrag)
		if err != nil {
			return err
		}
		r.modelProg = &program{id: id, loc: map[string]int32{}}
	}
	if err := r.frame.withDepth(); err != nil {
		return err
	}
	r.frame.bind()
	gl.Clear(glDepthBufferBit)
	gl.Enable(glDepthTest)
	gl.DepthFunc(glLequal)
	gl.DepthMask(1)
	gl.Enable(glBlend)
	gl.BlendFuncSeparate(glSrcAlpha, glOneMinusSrcAlpha, glOne, glOneMinusSrcAlpha)
	defer func() {
		gl.Disable(glDepthTest)
		gl.Disable(glBlend)
		gl.BindBuffer(glArrayBuffer, 0)
		gl.BindBuffer(glElementArrayBuffer, 0)
		gl.DisableVertexAttribArray(3)
	}()

	p := r.modelProg
	gl.UseProgram(p.id)
	model := r.modelMatrix(o)
	gl.UniformMatrix4fv(p.location("u_Model"), 1, 0, &model[0])
	// Proyección plana, como las capas; la profundidad solo ordena las partes del modelo.
	pr := r.projection()
	const far = 10000.0
	proj := [16]float32{float32(pr[0]), float32(pr[3]), 0, 0, float32(pr[1]), float32(pr[4]), 0, 0, 0, 0, -1 / far, 0,
		float32(pr[2]), float32(pr[5]), 0, 1}
	gl.UniformMatrix4fv(p.location("u_Proj"), 1, 0, &proj[0])
	amb, sky := r.s.ambient, r.s.skylight
	gl.Uniform3f(p.location("u_Ambient"), float32(amb[0]), float32(amb[1]), float32(amb[2]))
	gl.Uniform3f(p.location("u_Sky"), float32(sky[0]), float32(sky[1]), float32(sky[2]))
	n := 0
	for _, l := range r.s.lights {
		if n == 4 {
			break
		}
		lp, lc := l.origin.at(r.time), l.color.at(r.time)
		radius := l.light.radius
		if l.light.kind == "ldirectional" {
			radius = 0
		}
		lz := 0.0
		if len(lp) > 2 {
			lz = lp[2]
		}
		k := l.light.intensity
		gl.Uniform4f(p.location("u_LightPos["+strconv.Itoa(n)+"]"), float32(lp[0]), float32(lp[1]), float32(lz), float32(radius))
		gl.Uniform4f(p.location("u_LightColor["+strconv.Itoa(n)+"]"), float32(lc[0]*k), float32(lc[1]*k), float32(lc[2]*k),
			float32(l.light.exponent))
		n++
	}
	gl.Uniform1i(p.location("u_Lights"), int32(n))
	gl.Uniform1i(p.location("u_Tex"), 0)
	gl.Uniform1i(p.location("u_Gradient"), 1)
	alpha := o.alpha.at(r.time)[0]
	col := o.color.at(r.time)

	for _, m := range o.model.meshes {
		mat := m.material
		tex := r.white
		if len(mat.Textures) > 0 && mat.Textures[0] != nil && *mat.Textures[0] != "" {
			if t := r.texture(*mat.Textures[0], ""); t != nil {
				tex = t
			}
		}
		tint := floats(mat.Constants["Color"])
		if len(tint) < 3 {
			tint = []float64{1, 1, 1}
		}
		ta := 1.0
		if v := floats(mat.Constants["Alpha"]); len(v) > 0 {
			ta = v[0]
		}
		gl.Uniform4f(p.location("u_Tint"), float32(tint[0]*col[0]), float32(tint[1]*col[1]), float32(tint[2]*col[2]),
			float32(ta*alpha))
		combo := func(k string, def int) int {
			if v, ok := mat.Combos[k]; ok {
				return int(number(v))
			}
			return def
		}
		lit := combo("LIGHTING", 1)
		toon := combo("SHADINGGRADIENT", 0)
		gl.Uniform1i(p.location("u_Lit"), int32(lit))
		gl.Uniform1i(p.location("u_Toon"), int32(toon))
		gl.Uniform1i(p.location("u_Channels"), int32(tex.channels))
		gl.Uniform2f(p.location("u_UVScale"), tex.res[2]/tex.res[0], tex.res[3]/tex.res[1])
		grad := r.white
		if toon == 1 {
			name := "gradient/gradient_toon_smooth"
			if len(mat.Textures) > 4 && mat.Textures[4] != nil && *mat.Textures[4] != "" {
				name = *mat.Textures[4]
			}
			if t := r.texture(name, ""); t != nil {
				grad = t
			}
		}
		gl.Uniform1i(p.location("u_GradChannels"), int32(grad.channels))
		gl.ActiveTexture(glTexture0 + 1)
		gl.BindTexture(glTexture2D, grad.gl.id)
		gl.ActiveTexture(glTexture0)
		gl.BindTexture(glTexture2D, tex.gl.id)
		if strings.Contains(mat.Blending, "additive") {
			gl.BlendFuncSeparate(glSrcAlpha, glOne, glZero, glOne)
		} else {
			gl.BlendFuncSeparate(glSrcAlpha, glOneMinusSrcAlpha, glOne, glOneMinusSrcAlpha)
		}

		g := r.mesh(m)
		gl.BindBuffer(glArrayBuffer, g.vbo)
		gl.VertexAttribPointer(0, 3, glFloat, 0, 32, nil)
		gl.EnableVertexAttribArray(0)
		gl.VertexAttribPointer(3, 3, glFloat, 0, 32, unsafe.Add(nil, 12))
		gl.EnableVertexAttribArray(3)
		gl.VertexAttribPointer(1, 2, glFloat, 0, 32, unsafe.Add(nil, 24))
		gl.EnableVertexAttribArray(1)
		gl.BindBuffer(glElementArrayBuffer, g.ibo)
		gl.DrawElements(glTriangles, g.count, glUnsignedInt, 0)
	}
	return nil
}

// freeModels libera las mallas de la gráfica.
func (r *renderer) freeModels() {
	for _, g := range r.meshes {
		gl.DeleteBuffers(1, &g.vbo)
		gl.DeleteBuffers(1, &g.ibo)
	}
	if r.modelProg != nil {
		gl.DeleteProgram(r.modelProg.id)
	}
}
