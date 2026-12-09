// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

// Marionetas: capas de imagen que se deforman con un esqueleto animado (el «puppet warp» de Wallpaper Engine). El
// .mdl no está documentado; esto es lo medido en 40 marionetas de 12 escenas (MDLV0013 a MDLV0023):
//
//	«MDLVnnnn» 0 · u32 formato de vértice · u32 (1) · u32 número de mallas (1)
//	malla: material (texto acabado en 0) · u32 (0) · [v ≥ 21: caja, 6 f32] · [v ≥ 16: u32 formato] ·
//	       u32 bytes de vértices · vértices · u32 bytes de índices · índices (u16)
//	vértice: posición (3 f32) · [normal (3)] · [tangente (4)] · [4 huesos (u32), bit 23] · [4 pesos (f32), bit 24] ·
//	         coordenadas de textura (2). La posición está en píxeles de la capa, desde su centro y con y hacia
//	         arriba: x = ancho·(u − ½), y = alto·(½ − v).
//	(v ≥ 21: datos de deformaciones por vértice hasta el esqueleto; no se usan)
//	«MDLSnnnn» 0 · u32 dónde acaba · u32 huesos · por hueso: nombre 0 · u32 (1) · i32 padre (−1: ninguno) ·
//	       u32 (64) · matriz 4×4 (f32, por columnas) respecto al padre · texto 0 (v ≥ 3: JSON de físicas)
//	«MDLAnnnn» 0 · u32 dónde acaba · u32 animaciones · por animación: u32 id · u32 (0) · nombre 0 ·
//	       modo 0 (loop, mirror, single) · f32 fotogramas por segundo · u32 fotogramas · u32 (0) · u32 huesos ·
//	       por hueso (en orden): u32 (0) · u32 bytes · (fotogramas + 1) × [posición 3 f32, giro 3 f32 (radianes),
//	       escala 3 f32], respecto al padre · después, unos bytes que cambian con la versión (se salta hasta la
//	       animación siguiente).
//
// Cada capa de animación de la escena («animationlayers») pone una animación a su ritmo («rate») con su peso
// («blend»): las normales mezclan la pose con la suya y las «additive» le suman lo que se aparta de la pose de reposo.
// La deformación se calcula en la CPU (huesos × inversa del reposo, con los pesos de cada vértice).

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"unsafe"

	"github.com/dop251/goja"
)

type puppetDef struct {
	pos     []float32 // x, y de cada vértice en reposo (píxeles de la capa desde su centro, y hacia arriba)
	uv      []float32
	joints  [][4]uint16
	weights [][4]float32
	index   []uint32
	bones   []puppetBone
	invBind []mat4d // inversa de la posición de reposo de cada hueso en la capa
	anims   map[int]*puppetAnim
	attach  map[string]attachPoint // puntos de enganche (MDAT): donde se cuelgan otras capas
}

// attachPoint es un punto de enganche: un hueso y la posición respecto a él.
type attachPoint struct {
	bone int
	m    mat4d
}

type puppetBone struct {
	name   string
	parent int
	rest   trs          // respecto al padre
	phys   *bonePhysics // nil: sin físicas
}

// bonePhysics son las físicas de un hueso (el JSON que guarda el esqueleto desde MDLS0002): un muelle que lleva la
// punta del hueso hacia donde la ponen la animación y su padre, con su masa («m»), rigidez («ts», «rs») y
// rozamiento («tf», «rf»), para el movimiento («t») y el giro («r»).
type bonePhysics struct {
	move, turn                                     bool
	mass, moveStiff, moveFric, turnStiff, turnFric float64
}

func parseBonePhysics(text string) *bonePhysics {
	var m map[string]any
	if json.Unmarshal([]byte(text), &m) != nil {
		return nil
	}
	ph := &bonePhysics{move: m["t"] == true, turn: m["r"] == true, mass: max(numOr(m["m"], 1), 0.01),
		moveStiff: numOr(m["ts"], 200), moveFric: numOr(m["tf"], 5), turnStiff: numOr(m["rs"], 200), turnFric: numOr(m["rf"], 20)}
	if !ph.move && !ph.turn {
		return nil
	}
	return ph
}

// trs es posición, giro (radianes) y escala de un hueso.
type trs [9]float64

type puppetAnim struct {
	name, mode string
	fps        float64
	frames     int
	tracks     [][]trs // por hueso: fotogramas + 1
}

// animLayer es una capa de animación de una marioneta: la de la escena («animationlayers») o la que crea un script.
type animLayer struct {
	name     string
	anim     int
	rate     float64
	blend    float64
	visible  bool
	additive bool
	playing  bool
	once     bool    // playSingleAnimation: se quita sola al acabar
	pos      float64 // segundos de la animación (ya con su ritmo)
	lastT    float64
	started  bool
}

// advance lleva la capa al segundo t de la escena: avanza si está en marcha y visible (invisible no avanza).
func (l *animLayer) advance(t float64) {
	switch {
	case !l.started || t < l.lastT: // la primera vez, o la escena volvió a empezar (el bucle grabado)
		if l.playing && l.visible {
			l.pos = t * l.rate
		}
	case l.playing && l.visible:
		l.pos += (t - l.lastT) * l.rate
	}
	l.lastT, l.started = t, true
}

type mat4d [16]float64

func (a mat4d) mul(b mat4d) mat4d {
	var o mat4d
	for c := range 4 {
		for r := range 4 {
			var s float64
			for k := range 4 {
				s += a[k*4+r] * b[c*4+k]
			}
			o[c*4+r] = s
		}
	}
	return o
}

// inverse de una matriz afín (giro, escala y traslación).
func (a mat4d) inverse() mat4d {
	// 3×3 de arriba
	m := [9]float64{a[0], a[1], a[2], a[4], a[5], a[6], a[8], a[9], a[10]}
	det := m[0]*(m[4]*m[8]-m[7]*m[5]) - m[3]*(m[1]*m[8]-m[7]*m[2]) + m[6]*(m[1]*m[5]-m[4]*m[2])
	if math.Abs(det) < 1e-12 {
		return identity4()
	}
	inv := [9]float64{
		(m[4]*m[8] - m[5]*m[7]) / det, (m[2]*m[7] - m[1]*m[8]) / det, (m[1]*m[5] - m[2]*m[4]) / det,
		(m[5]*m[6] - m[3]*m[8]) / det, (m[0]*m[8] - m[2]*m[6]) / det, (m[2]*m[3] - m[0]*m[5]) / det,
		(m[3]*m[7] - m[4]*m[6]) / det, (m[1]*m[6] - m[0]*m[7]) / det, (m[0]*m[4] - m[1]*m[3]) / det,
	}
	t := [3]float64{a[12], a[13], a[14]}
	var o mat4d
	o[0], o[1], o[2] = inv[0], inv[1], inv[2]
	o[4], o[5], o[6] = inv[3], inv[4], inv[5]
	o[8], o[9], o[10] = inv[6], inv[7], inv[8]
	o[12] = -(inv[0]*t[0] + inv[3]*t[1] + inv[6]*t[2])
	o[13] = -(inv[1]*t[0] + inv[4]*t[1] + inv[7]*t[2])
	o[14] = -(inv[2]*t[0] + inv[5]*t[1] + inv[8]*t[2])
	o[15] = 1
	return o
}

func identity4() mat4d { return mat4d{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1} }

// matrix es traslación · giro (x, luego y, luego z) · escala.
func (p trs) matrix() mat4d {
	sx, cx := math.Sincos(p[3])
	sy, cy := math.Sincos(p[4])
	sz, cz := math.Sincos(p[5])
	// R = Rz · Ry · Rx, por columnas
	r := [9]float64{
		cz * cy, sz * cy, -sy,
		cz*sy*sx - sz*cx, sz*sy*sx + cz*cx, cy * sx,
		cz*sy*cx + sz*sx, sz*sy*cx - cz*sx, cy * cx,
	}
	return mat4d{
		r[0] * p[6], r[1] * p[6], r[2] * p[6], 0,
		r[3] * p[7], r[4] * p[7], r[5] * p[7], 0,
		r[6] * p[8], r[7] * p[8], r[8] * p[8], 0,
		p[0], p[1], p[2], 1,
	}
}

// trsOf descompone la matriz de reposo de un hueso (los giros de las marionetas son en el plano: solo z).
func trsOf(m mat4d) trs {
	sx := math.Hypot(m[0], m[1])
	sy := math.Hypot(m[4], m[5])
	sz := math.Hypot(m[8], m[9]) + math.Abs(m[10])
	if m[0]*m[5]-m[1]*m[4] < 0 { // reflejado
		sy = -sy
	}
	if sz == 0 {
		sz = 1
	}
	return trs{m[12], m[13], m[14], 0, 0, math.Atan2(m[1], m[0]), sx, sy, sz}
}

// ── Lectura ─────────────────────────────────────────────────────────────────

type mdlReader struct {
	b []byte
	o int
}

var errShortMDL = errors.New("marioneta cortada")

func (r *mdlReader) u32() (uint32, error) {
	if r.o < 0 || r.o+4 > len(r.b) {
		return 0, errShortMDL
	}
	v := binary.LittleEndian.Uint32(r.b[r.o:])
	r.o += 4
	return v, nil
}

func (r *mdlReader) f32() (float32, error) {
	v, err := r.u32()
	return math.Float32frombits(v), err
}

func (r *mdlReader) str() (string, error) {
	if r.o < 0 || r.o >= len(r.b) {
		return "", errShortMDL
	}
	end := bytes.IndexByte(r.b[r.o:], 0)
	if end < 0 || end > 1<<16 {
		return "", errShortMDL
	}
	s := string(r.b[r.o : r.o+end])
	r.o += end + 1
	return s, nil
}

// readPuppet lee una marioneta (o una malla sin esqueleto, que se dibuja quieta).
func readPuppet(b []byte) (*puppetDef, error) {
	if len(b) < 21 || !bytes.HasPrefix(b, []byte("MDLV")) || b[8] != 0 {
		return nil, errors.New("no es un modelo .mdl")
	}
	var version int
	fmt.Sscanf(string(b[4:8]), "%d", &version)
	r := &mdlReader{b: b, o: 9}
	format, err := r.u32()
	if err != nil {
		return nil, err
	}
	r.o = 21
	for r.o < len(b) && b[r.o] == 0 {
		r.o++
	}
	if _, err := r.str(); err != nil { // material (el de la capa manda)
		return nil, err
	}
	r.o += 4
	if version >= 21 {
		r.o += 24
	}
	if version >= 16 {
		if format, err = r.u32(); err != nil {
			return nil, err
		}
	}
	type field struct {
		bit, size int
	}
	offs := map[int]int{}
	stride := 0
	for _, f := range []field{{0, 12}, {1, 12}, {2, 16}, {23, 16}, {24, 16}, {3, 8}} {
		if format&(1<<f.bit) != 0 {
			offs[f.bit] = stride
			stride += f.size
		}
	}
	if format&1 == 0 || format&8 == 0 {
		return nil, fmt.Errorf("formato de vértice de marioneta desconocido (%#x)", format)
	}
	vb, err := r.u32()
	if err != nil || int(vb)%stride != 0 || r.o+int(vb) > len(b) {
		return nil, errors.New("vértices de la marioneta cortados")
	}
	n := int(vb) / stride
	p := &puppetDef{pos: make([]float32, 0, 2*n), uv: make([]float32, 0, 2*n), anims: map[int]*puppetAnim{}}
	le := binary.LittleEndian
	f := func(o int) float32 { return math.Float32frombits(le.Uint32(b[o:])) }
	skinned := format&(1<<23) != 0 && format&(1<<24) != 0
	for i := range n {
		v := r.o + i*stride
		p.pos = append(p.pos, f(v), f(v+4))
		p.uv = append(p.uv, f(v+offs[3]), f(v+offs[3]+4))
		if skinned {
			var j [4]uint16
			var w [4]float32
			for k := range 4 {
				j[k] = uint16(min(le.Uint32(b[v+offs[23]+4*k:]), 0xffff))
				w[k] = f(v + offs[24] + 4*k)
			}
			p.joints = append(p.joints, j)
			p.weights = append(p.weights, w)
		}
	}
	r.o += int(vb)
	ib, err := r.u32()
	if err != nil || ib%2 != 0 || r.o+int(ib) > len(b) {
		return nil, errors.New("índices de la marioneta cortados")
	}
	p.index = make([]uint32, ib/2)
	for i := range p.index {
		p.index[i] = uint32(le.Uint16(b[r.o+2*i:]))
		if int(p.index[i]) >= n {
			return nil, errors.New("índice fuera de la marioneta")
		}
	}
	r.o += int(ib)
	if !skinned {
		return p, nil
	}

	// esqueleto
	s := bytes.Index(b[r.o:], []byte("MDLS"))
	if s < 0 {
		p.joints, p.weights = nil, nil
		return p, nil
	}
	r.o += s + 9
	skelEnd, err := r.u32()
	if err != nil {
		return nil, err
	}
	count, err := r.u32()
	if err != nil || count == 0 || count > 1024 {
		return nil, errors.New("esqueleto raro")
	}
	world := make([]mat4d, count)
	for i := range int(count) {
		name, err := r.str()
		if err != nil {
			return nil, err
		}
		r.o += 4
		parent, err := r.u32()
		if err != nil {
			return nil, err
		}
		size, err := r.u32()
		if err != nil || size < 64 || r.o+int(size) > len(b) {
			return nil, errors.New("hueso cortado")
		}
		var m mat4d
		for k := range 16 {
			m[k] = float64(f(r.o + 4*k))
		}
		r.o += int(size)
		phys, err := r.str()
		if err != nil {
			return nil, err
		}
		par := int(int32(parent))
		if par >= i { // los padres van antes que sus hijos
			par = -1
		}
		p.bones = append(p.bones, puppetBone{name: name, parent: par, rest: trsOf(m), phys: parseBonePhysics(phys)})
		world[i] = m
		if par >= 0 {
			world[i] = world[par].mul(m)
		}
	}
	for _, w := range world {
		p.invBind = append(p.invBind, w.inverse())
	}
	for i, j := range p.joints {
		for k := range 4 {
			if int(j[k]) >= len(p.bones) {
				p.joints[i][k], p.weights[i][k] = 0, 0
			}
		}
	}

	if int(skelEnd) > r.o && int(skelEnd) < len(b) {
		r.o = int(skelEnd)
	}
	p.readAttachments(b, r.o)

	// animaciones
	a := bytes.Index(b[r.o:], []byte("MDLA"))
	if a < 0 {
		return p, nil
	}
	r.o += a + 9
	animEnd, err := r.u32()
	if err != nil {
		return p, nil
	}
	if int(animEnd) <= r.o || int(animEnd) > len(b) {
		animEnd = uint32(len(b))
	}
	na, err := r.u32()
	if err != nil {
		return p, nil
	}
	for i := 0; i < int(na) && i < 256; i++ {
		start, an, id := p.findAnim(b, r.o, int(animEnd))
		if an == nil {
			break
		}
		p.anims[id] = an
		r.o = start
	}
	return p, nil
}

// readAttachments lee los puntos de enganche, si los hay: «MDATnnnn» 0 · u32 dónde acaba · u16 puntos · por punto:
// u16 hueso · nombre 0 · matriz 4×4 (f32, por columnas) respecto al hueso.
func (p *puppetDef) readAttachments(b []byte, from int) {
	a := bytes.Index(b[from:], []byte("MDAT"))
	if a < 0 || from+a+15 > len(b) {
		return
	}
	o := from + a + 13
	le := binary.LittleEndian
	n := int(le.Uint16(b[o:]))
	o += 2
	for range n {
		if o+2 > len(b) {
			return
		}
		bone := int(le.Uint16(b[o:]))
		o += 2
		end := bytes.IndexByte(b[o:], 0)
		if end < 0 || o+end+1+64 > len(b) {
			return
		}
		name := string(b[o : o+end])
		o += end + 1
		var m mat4d
		for k := range 16 {
			m[k] = float64(math.Float32frombits(le.Uint32(b[o+4*k:])))
		}
		o += 64
		if bone < len(p.bones) {
			if p.attach == nil {
				p.attach = map[string]attachPoint{}
			}
			p.attach[name] = attachPoint{bone, m}
		}
	}
}

// findAnim busca desde o la animación siguiente (entre una y otra hay unos bytes que cambian con la versión) y la
// lee. Devuelve dónde acaba.
func (p *puppetDef) findAnim(b []byte, o, end int) (int, *puppetAnim, int) {
	for start := o; start+24 < end && start < o+1<<16; start++ {
		if end, an, id := p.readAnim(b, start, end); an != nil {
			return end, an, id
		}
	}
	return 0, nil, 0
}

func (p *puppetDef) readAnim(b []byte, o, end int) (int, *puppetAnim, int) {
	r := &mdlReader{b: b[:end], o: o}
	id, err := r.u32()
	if err != nil {
		return 0, nil, 0
	}
	if z, err := r.u32(); err != nil || z != 0 {
		return 0, nil, 0
	}
	name, err := r.str()
	if err != nil || len(name) > 256 {
		return 0, nil, 0
	}
	mode, err := r.str()
	if err != nil || mode != "loop" && mode != "mirror" && mode != "single" {
		return 0, nil, 0
	}
	fps, err := r.f32()
	if err != nil || !(fps > 0 && fps < 1000) {
		return 0, nil, 0
	}
	frames, err := r.u32()
	if err != nil || frames == 0 || frames > 1<<20 {
		return 0, nil, 0
	}
	r.o += 4
	nb, err := r.u32()
	if err != nil || int(nb) != len(p.bones) {
		return 0, nil, 0
	}
	an := &puppetAnim{name: name, mode: mode, fps: float64(fps), frames: int(frames)}
	for range nb {
		r.o += 4
		size, err := r.u32()
		if err != nil || size%36 != 0 || r.o+int(size) > end {
			return 0, nil, 0
		}
		track := make([]trs, size/36)
		for i := range track {
			for k := range 9 {
				track[i][k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(b[r.o+36*i+4*k:])))
			}
		}
		r.o += int(size)
		an.tracks = append(an.tracks, track)
	}
	return r.o, an, int(id)
}

// parseAnimLayers lee las capas de animación de una capa con marioneta.
func parseAnimLayers(raw json.RawMessage) []*animLayer {
	var list []map[string]any
	json.Unmarshal(raw, &list)
	var out []*animLayer
	for _, m := range list {
		vis := m["visible"]
		if v, ok := vis.(map[string]any); ok { // ligada a una propiedad: ya trae el valor elegido
			vis = v["value"]
		}
		l := &animLayer{anim: int(number(m["animation"])), rate: numOr(m["rate"], 1), blend: numOr(m["blend"], 1),
			visible: vis == nil || truthy(vis), additive: truthy(m["additive"]), playing: true}
		l.name, _ = m["name"].(string)
		out = append(out, l)
	}
	return out
}

// ── Pose ────────────────────────────────────────────────────────────────────

// sample da la pose de un hueso en el segundo t de la animación (con su modo; entre fotogramas, en línea recta).
func (a *puppetAnim) sample(bone int, t float64) trs {
	track := a.tracks[bone]
	if len(track) == 0 {
		return trs{0, 0, 0, 0, 0, 0, 1, 1, 1}
	}
	last := float64(len(track) - 1)
	f := t * a.fps
	switch a.mode {
	case "mirror":
		f = math.Mod(f, 2*last)
		if f < 0 {
			f += 2 * last
		}
		if f > last {
			f = 2*last - f
		}
	case "single":
		f = max(0, min(f, last))
	default:
		f = math.Mod(f, last)
		if f < 0 {
			f += last
		}
	}
	if last == 0 {
		return track[0]
	}
	i := int(f)
	if i >= len(track)-1 {
		return track[len(track)-1]
	}
	k := f - float64(i)
	var out trs
	for c := range 9 {
		out[c] = track[i][c] + (track[i+1][c]-track[i][c])*k
	}
	return out
}

// puppetPose es la pose de los huesos de una capa en un fotograma (en el espacio de su malla: píxeles desde el centro
// de la capa, y hacia arriba), con lo que le piden los scripts para ese fotograma y el estado de las físicas.
type puppetPose struct {
	t        float64
	done     bool
	local    []trs
	world    []mat4d
	phys     []physState
	setWorld map[int]mat4d // setBoneTransform: solo para el fotograma siguiente
	setLocal map[int]localSet
}

type localSet struct {
	origin, angles *[3]float64
	whole          *trs
}

type physState struct {
	init bool
	p, v [2]float64 // posición y velocidad de la punta
	a, w float64    // giro y velocidad de giro
}

func (o *object) poseState() *puppetPose {
	if o.pose == nil {
		n := len(o.puppet.bones)
		o.pose = &puppetPose{phys: make([]physState, n), setWorld: map[int]mat4d{}, setLocal: map[int]localSet{}}
	}
	return o.pose
}

// bonePose calcula (una vez por fotograma) la pose de los huesos: capas de animación, lo que fijan los scripts
// y las físicas.
func (r *renderer) bonePose(o *object) *puppetPose {
	p, st := o.puppet, o.poseState()
	if st.done && st.t == r.time {
		return st
	}
	dt := r.time - st.t
	if st.world == nil || dt < 0 || dt > 0.25 { // primera vez o salto: las físicas empiezan quietas
		dt = 0
	}
	local := make([]trs, len(p.bones))
	for i, b := range p.bones {
		local[i] = b.rest
	}
	layers := o.animLayers[:0]
	for _, l := range o.animLayers {
		l.advance(r.time)
		an := p.anims[l.anim]
		if an == nil {
			layers = append(layers, l)
			continue
		}
		if l.once && l.pos*an.fps >= float64(an.frames) {
			continue // playSingleAnimation acabada: se quita
		}
		layers = append(layers, l)
		if !l.visible || l.blend == 0 {
			continue
		}
		for i := range local {
			s := an.sample(i, l.pos)
			for c := range 9 {
				if l.additive {
					local[i][c] += (s[c] - p.bones[i].rest[c]) * l.blend
				} else {
					local[i][c] += (s[c] - local[i][c]) * l.blend
				}
			}
		}
	}
	o.animLayers = layers
	for i, ls := range st.setLocal {
		switch {
		case ls.whole != nil:
			local[i] = *ls.whole
		default:
			if ls.origin != nil {
				local[i][0], local[i][1], local[i][2] = ls.origin[0], ls.origin[1], ls.origin[2]
			}
			if ls.angles != nil {
				local[i][3], local[i][4], local[i][5] = ls.angles[0], ls.angles[1], ls.angles[2]
			}
		}
	}
	world := make([]mat4d, len(p.bones))
	for i, b := range p.bones {
		w := local[i].matrix()
		if b.parent >= 0 {
			w = world[b.parent].mul(w)
		}
		set, fixed := st.setWorld[i]
		if fixed {
			w = set
		}
		if ph := b.phys; ph != nil {
			w = st.phys[i].step(ph, w, fixed, dt)
		}
		world[i] = w
	}
	clear(st.setWorld)
	clear(st.setLocal)
	st.local, st.world, st.t, st.done = local, world, r.time, true
	return st
}

// step mueve un hueso con físicas hacia donde lo pone su pose (target) y devuelve dónde queda. Si un script lo
// fijó (fixed), va ahí y guarda la velocidad que lleva, para que al soltarlo rebote.
func (s *physState) step(ph *bonePhysics, target mat4d, fixed bool, dt float64) mat4d {
	tx, ty := target[12], target[13]
	ta := math.Atan2(target[1], target[0])
	if !s.init {
		s.p, s.v, s.a, s.w, s.init = [2]float64{tx, ty}, [2]float64{}, ta, 0, true
		return target
	}
	switch {
	case fixed:
		if dt > 0 {
			s.v = [2]float64{(tx - s.p[0]) / dt, (ty - s.p[1]) / dt}
			s.w = angleDiff(ta, s.a) / dt
		}
		s.p, s.a = [2]float64{tx, ty}, ta
		return target
	case dt > 0:
		n := int(math.Ceil(dt * 240)) // pasos cortos: el muelle no se dispara con pocos fotogramas por segundo
		h := dt / float64(n)
		for range n {
			if ph.move {
				for k, tk := range [2]float64{tx, ty} {
					acc := (ph.moveStiff*(tk-s.p[k]) - ph.moveFric*s.v[k]) / ph.mass
					s.v[k] += acc * h
					s.p[k] += s.v[k] * h
				}
			}
			if ph.turn {
				acc := (ph.turnStiff*angleDiff(ta, s.a) - ph.turnFric*s.w) / ph.mass
				s.w += acc * h
				s.a += s.w * h
			}
		}
	}
	out := target
	if ph.move {
		out[12], out[13] = s.p[0], s.p[1]
	} else {
		s.p = [2]float64{tx, ty}
	}
	if ph.turn {
		// gira el hueso lo que se aparta de su pose
		sn, cs := math.Sincos(angleDiff(s.a, ta))
		for c := 0; c < 2; c++ {
			x, y := out[4*c], out[4*c+1]
			out[4*c], out[4*c+1] = cs*x-sn*y, sn*x+cs*y
		}
	} else {
		s.a = ta
	}
	return out
}

func angleDiff(a, b float64) float64 { return math.Remainder(a-b, 2*math.Pi) }

// impulse empuja un hueso con físicas (velocidad = impulso / masa; el giro, en grados).
func (s *physState) impulse(ph *bonePhysics, dx, dy, turn float64) {
	if ph == nil || !s.init {
		return
	}
	s.v[0] += dx / ph.mass
	s.v[1] += dy / ph.mass
	s.w += turn * math.Pi / 180 / ph.mass
}

// skin deforma la marioneta con la pose de sus huesos y deja las posiciones en out (x, y, 0 por vértice).
func (p *puppetDef) skin(world []mat4d, out []float32) {
	if len(p.bones) == 0 || len(p.joints) == 0 || len(world) != len(p.bones) {
		for i := 0; i < len(p.pos)/2; i++ {
			out[3*i], out[3*i+1], out[3*i+2] = p.pos[2*i], p.pos[2*i+1], 0
		}
		return
	}
	skin := make([]mat4d, len(p.bones))
	for i := range p.bones {
		skin[i] = world[i].mul(p.invBind[i])
	}
	for i := 0; i < len(p.pos)/2; i++ {
		x, y := float64(p.pos[2*i]), float64(p.pos[2*i+1])
		var ox, oy, sum float64
		for k := range 4 {
			w := float64(p.weights[i][k])
			if w == 0 {
				continue
			}
			m := &skin[p.joints[i][k]]
			ox += w * (m[0]*x + m[4]*y + m[12])
			oy += w * (m[1]*x + m[5]*y + m[13])
			sum += w
		}
		if sum <= 0 {
			ox, oy = x, y
		} else if math.Abs(sum-1) > 1e-3 {
			ox, oy = ox/sum, oy/sum
		}
		out[3*i], out[3*i+1], out[3*i+2] = float32(ox), float32(oy), 0
	}
}

// meshToScene lleva el espacio de la malla de una capa (y sus huesos) a la escena.
func (r *renderer) meshToScene(o *object) affine {
	return r.world(o, 0).mul(o.quad()).mul(affine{2 / o.size[0], 0, 0, 0, -2 / o.size[1], 0})
}

// boneIndex es el hueso que nombra un script (por número o por nombre; −1 si no está).
func (p *puppetDef) boneIndex(name string) int {
	if n, err := strconv.Atoi(name); err == nil {
		if n >= 0 && n < len(p.bones) {
			return n
		}
		return -1
	}
	for i, b := range p.bones {
		if b.name == name {
			return i
		}
	}
	return -1
}

// attachedTo es la transformación del hueso al que va enganchada una capa (attachment), en el espacio de la capa
// madre; ok false si no hay tal hueso.
func (r *renderer) attachedTo(parent *object, bone string) (affine, bool) {
	if parent.puppet == nil || bone == "" {
		return affine{}, false
	}
	var w mat4d
	if ap, ok := parent.puppet.attach[bone]; ok {
		w = r.bonePose(parent).world[ap.bone].mul(ap.m)
	} else if i := parent.puppet.boneIndex(bone); i >= 0 {
		w = r.bonePose(parent).world[i]
	} else {
		return affine{}, false
	}
	return affine{w[0], w[4], w[12], w[1], w[5], w[13]}, true
}

// ── Dibujo ──────────────────────────────────────────────────────────────────

type gpuPuppet struct {
	pos, uv, ibo uint32
	count        int32
	scratch      []float32
}

// drawPuppet pega en la escena la capa ya hecha (su imagen con los efectos, en el búfer activo como textura) con la
// malla de su marioneta deformada en lugar del rectángulo: el programa en uso ya tiene la matriz de la capa (la que
// lleva el rectángulo −1…1 a la pantalla). Como en Wallpaper Engine, los efectos se aplican a la imagen sin deformar
// (sus máscaras están pintadas sobre ella) y la malla puede salirse del rectángulo de la capa: en las marionetas
// hechas como atlas, las piezas (cara, flequillo, mano…) están repartidas por la imagen y la malla las monta.
func (r *renderer) drawPuppet(o *object) {
	p := o.puppet
	g := r.puppets[p]
	if g == nil {
		g = &gpuPuppet{count: int32(len(p.index)), scratch: make([]float32, len(p.pos)/2*3)}
		gl.GenBuffers(1, &g.pos)
		gl.GenBuffers(1, &g.uv)
		gl.BindBuffer(glArrayBuffer, g.uv)
		gl.BufferData(glArrayBuffer, len(p.uv)*4, unsafe.Pointer(&p.uv[0]), glStaticDraw)
		gl.GenBuffers(1, &g.ibo)
		gl.BindBuffer(glElementArrayBuffer, g.ibo)
		gl.BufferData(glElementArrayBuffer, len(p.index)*4, unsafe.Pointer(&p.index[0]), glStaticDraw)
		r.puppets[p] = g
	}
	p.skin(r.bonePose(o).world, g.scratch)
	// al rectángulo de la capa: x de −1 a 1 de izquierda a derecha; y = −1 es arriba (la convención de render.go)
	hx, hy := float32(o.size[0]/2), float32(o.size[1]/2)
	for i := 0; i < len(g.scratch); i += 3 {
		g.scratch[i] /= hx
		g.scratch[i+1] /= -hy
	}
	gl.BindBuffer(glArrayBuffer, g.pos)
	gl.BufferData(glArrayBuffer, len(g.scratch)*4, unsafe.Pointer(&g.scratch[0]), glStreamDraw)
	gl.VertexAttribPointer(0, 3, glFloat, 0, 0, nil)
	gl.EnableVertexAttribArray(0)
	gl.BindBuffer(glArrayBuffer, g.uv)
	gl.VertexAttribPointer(1, 2, glFloat, 0, 0, nil)
	gl.EnableVertexAttribArray(1)
	gl.BindBuffer(glElementArrayBuffer, g.ibo)
	gl.DrawElements(glTriangles, g.count, glUnsignedInt, 0)
	gl.BindBuffer(glArrayBuffer, 0)
	gl.BindBuffer(glElementArrayBuffer, 0)
}

// freePuppets libera las mallas de las marionetas.
func (r *renderer) freePuppets() {
	for _, g := range r.puppets {
		gl.DeleteBuffers(1, &g.pos)
		gl.DeleteBuffers(1, &g.uv)
		gl.DeleteBuffers(1, &g.ibo)
	}
}

// ── Scripts ─────────────────────────────────────────────────────────────────

func toMat4(a affine) mat4d {
	return mat4d{a[0], a[3], 0, 0, a[1], a[4], 0, 0, 0, 0, 1, 0, a[2], a[5], 0, 1}
}

// lastPose es la pose que ven los scripts: la del último fotograma dibujado (lo que fijen vale para el siguiente).
func (r *renderer) lastPose(o *object) *puppetPose {
	st := o.poseState()
	if st.world == nil {
		st = r.bonePose(o)
		st.done = false // se vuelve a calcular al dibujar, con lo que fijen los scripts
	}
	return st
}

// puppetAPI añade a la capa de un script lo de su marioneta: huesos (en coordenadas de la escena, como el ratón),
// físicas y capas de animación.
func (sc *scripting) puppetAPI(l *goja.Object, o *object) {
	vm, r, p := sc.vm, sc.r, o.puppet
	undef := goja.Undefined()
	bone := func(v goja.Value) int {
		if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
			return -1
		}
		return p.boneIndex(v.String())
	}
	readMat := func(v goja.Value) (mat4d, bool) {
		var m mat4d
		obj, ok := v.(*goja.Object)
		if !ok {
			return m, false
		}
		list, ok := obj.Get("m").(*goja.Object)
		if !ok || list.Get("length").ToInteger() != 16 {
			return m, false
		}
		for i := range m {
			m[i] = list.Get(strconv.Itoa(i)).ToFloat() // los enteros de JavaScript llegan como int64
		}
		return m, true
	}
	readVec := func(v goja.Value) [3]float64 {
		obj, ok := v.(*goja.Object)
		if !ok {
			return [3]float64{}
		}
		return [3]float64{obj.Get("x").ToFloat(), obj.Get("y").ToFloat(), obj.Get("z").ToFloat()}
	}
	newMat := func(m mat4d) goja.Value {
		c, err := vm.RunString("Mat4")
		if err != nil {
			return goja.Null()
		}
		out, err := vm.New(c, vm.ToValue(m[:]))
		if err != nil {
			return goja.Null()
		}
		return out
	}
	fn := func(name string, f func(c goja.FunctionCall) goja.Value) { l.Set(name, sc.fn(f)) }

	fn("getBoneCount", func(goja.FunctionCall) goja.Value { return vm.ToValue(len(p.bones)) })
	fn("getBoneIndex", func(c goja.FunctionCall) goja.Value { return vm.ToValue(bone(c.Argument(0))) })
	fn("getBoneParentIndex", func(c goja.FunctionCall) goja.Value {
		if i := bone(c.Argument(0)); i >= 0 {
			return vm.ToValue(p.bones[i].parent)
		}
		return vm.ToValue(-1)
	})
	fn("getBoneTransform", func(c goja.FunctionCall) goja.Value {
		i := bone(c.Argument(0))
		if i < 0 {
			return goja.Null()
		}
		return newMat(toMat4(r.meshToScene(o)).mul(r.lastPose(o).world[i]))
	})
	fn("setBoneTransform", func(c goja.FunctionCall) goja.Value {
		if i := bone(c.Argument(0)); i >= 0 {
			if m, ok := readMat(c.Argument(1)); ok {
				o.poseState().setWorld[i] = toMat4(r.meshToScene(o)).inverse().mul(m)
			}
		}
		return undef
	})
	setLocal := func(i int, f func(*localSet)) {
		st := o.poseState()
		ls := st.setLocal[i]
		f(&ls)
		st.setLocal[i] = ls
	}
	fn("getLocalBoneTransform", func(c goja.FunctionCall) goja.Value {
		if i := bone(c.Argument(0)); i >= 0 {
			return newMat(r.lastPose(o).local[i].matrix())
		}
		return goja.Null()
	})
	fn("setLocalBoneTransform", func(c goja.FunctionCall) goja.Value {
		if i := bone(c.Argument(0)); i >= 0 {
			if m, ok := readMat(c.Argument(1)); ok {
				t := trsOf(m)
				setLocal(i, func(ls *localSet) { ls.whole = &t })
			}
		}
		return undef
	})
	fn("getLocalBoneAngles", func(c goja.FunctionCall) goja.Value {
		if i := bone(c.Argument(0)); i >= 0 {
			t := r.lastPose(o).local[i]
			return sc.newVec(sc.vec3, t[3], t[4], t[5])
		}
		return goja.Null()
	})
	fn("setLocalBoneAngles", func(c goja.FunctionCall) goja.Value {
		if i := bone(c.Argument(0)); i >= 0 {
			v := readVec(c.Argument(1))
			setLocal(i, func(ls *localSet) { ls.angles = &v })
		}
		return undef
	})
	fn("getLocalBoneOrigin", func(c goja.FunctionCall) goja.Value {
		if i := bone(c.Argument(0)); i >= 0 {
			t := r.lastPose(o).local[i]
			return sc.newVec(sc.vec3, t[0], t[1], t[2])
		}
		return goja.Null()
	})
	fn("setLocalBoneOrigin", func(c goja.FunctionCall) goja.Value {
		if i := bone(c.Argument(0)); i >= 0 {
			v := readVec(c.Argument(1))
			setLocal(i, func(ls *localSet) { ls.origin = &v })
		}
		return undef
	})
	fn("applyBonePhysicsImpulse", func(c goja.FunctionCall) goja.Value {
		d, a := readVec(c.Argument(1)), readVec(c.Argument(2))
		// la dirección viene en la escena: a la malla (sin la traslación)
		inv := toMat4(r.meshToScene(o)).inverse()
		dx, dy := inv[0]*d[0]+inv[4]*d[1], inv[1]*d[0]+inv[5]*d[1]
		st := o.poseState()
		for i, b := range p.bones {
			if arg := c.Argument(0); arg.String() == "" || bone(arg) == i {
				st.phys[i].impulse(b.phys, dx, dy, a[2])
			}
		}
		return undef
	})
	fn("resetBonePhysicsSimulation", func(c goja.FunctionCall) goja.Value {
		st, which := o.poseState(), bone(c.Argument(0))
		for i := range st.phys {
			if which < 0 || which == i {
				st.phys[i] = physState{}
			}
		}
		return undef
	})
	// formas de mezcla (morphs): aún no se dibujan
	fn("getBlendShapeIndex", func(goja.FunctionCall) goja.Value { return vm.ToValue(-1) })
	fn("getBlendShapeWeight", func(goja.FunctionCall) goja.Value { return vm.ToValue(0) })
	fn("setBlendShapeWeight", func(goja.FunctionCall) goja.Value { return undef })

	// capas de animación
	if sc.animRefs == nil {
		sc.animRefs = map[*goja.Object]*animLayer{}
	}
	layerOf := func(v goja.Value) int {
		if obj, ok := v.(*goja.Object); ok {
			if al := sc.animRefs[obj]; al != nil {
				for i, x := range o.animLayers {
					if x == al {
						return i
					}
				}
				return -1
			}
		}
		if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
			return -1
		}
		if n, err := strconv.Atoi(v.String()); err == nil {
			if n >= 0 && n < len(o.animLayers) {
				return n
			}
			return -1
		}
		for i, x := range o.animLayers {
			if x.name == v.String() {
				return i
			}
		}
		return -1
	}
	fn("getAnimationLayerCount", func(goja.FunctionCall) goja.Value { return vm.ToValue(len(o.animLayers)) })
	fn("getAnimationLayer", func(c goja.FunctionCall) goja.Value {
		if i := layerOf(c.Argument(0)); i >= 0 {
			return sc.animLayerObject(o, o.animLayers[i])
		}
		return goja.Null()
	})
	create := func(c goja.FunctionCall, once bool) goja.Value {
		arg := c.Argument(0)
		al := &animLayer{rate: 1, blend: 1, visible: true, playing: true, once: once, started: true, lastT: r.time}
		key := arg.String()
		if obj, ok := arg.(*goja.Object); ok {
			m, _ := obj.Export().(map[string]any)
			key = valueText(m["animation"])
			if key == "" {
				key = valueText(m["name"])
			}
			al.rate, al.blend = numOr(m["rate"], 1), numOr(m["blend"], 1)
		}
		al.anim = -1
		for id, an := range p.anims {
			if an.name == key || strconv.Itoa(id) == key {
				al.anim, al.name = id, an.name
				break
			}
		}
		if al.anim < 0 {
			return goja.Null()
		}
		o.animLayers = append(o.animLayers, al)
		return sc.animLayerObject(o, al)
	}
	fn("createAnimationLayer", func(c goja.FunctionCall) goja.Value { return create(c, false) })
	fn("playSingleAnimation", func(c goja.FunctionCall) goja.Value { return create(c, true) })
	fn("destroyAnimationLayer", func(c goja.FunctionCall) goja.Value {
		i := layerOf(c.Argument(0))
		if i < 0 {
			return vm.ToValue(false)
		}
		o.animLayers = append(o.animLayers[:i:i], o.animLayers[i+1:]...)
		return vm.ToValue(true)
	})
}

// animLayerObject es el IAnimationLayer de SceneScript de una capa de animación.
func (sc *scripting) animLayerObject(o *object, al *animLayer) goja.Value {
	vm := sc.vm
	obj := vm.NewObject()
	sc.animRefs[obj] = al
	an := o.puppet.anims[al.anim]
	fps, frames := 30.0, 1.0
	if an != nil {
		fps, frames = an.fps, float64(an.frames)
	}
	acc := func(name string, get func() goja.Value, set func(goja.Value)) {
		var setter goja.Value
		if set != nil {
			setter = sc.fn(func(c goja.FunctionCall) goja.Value { set(c.Argument(0)); return goja.Undefined() })
		}
		obj.DefineAccessorProperty(name, sc.fn(func(goja.FunctionCall) goja.Value { return get() }), setter, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	acc("rate", func() goja.Value { return vm.ToValue(al.rate) }, func(v goja.Value) { al.rate = v.ToFloat() })
	acc("blend", func() goja.Value { return vm.ToValue(al.blend) }, func(v goja.Value) { al.blend = max(0, min(1, v.ToFloat())) })
	acc("visible", func() goja.Value { return vm.ToValue(al.visible) }, func(v goja.Value) { al.visible = v.ToBoolean() })
	acc("name", func() goja.Value { return vm.ToValue(al.name) }, func(v goja.Value) { al.name = v.String() })
	acc("fps", func() goja.Value { return vm.ToValue(fps) }, nil)
	acc("frameCount", func() goja.Value { return vm.ToValue(frames) }, nil)
	acc("duration", func() goja.Value { return vm.ToValue(frames / fps) }, nil)
	do := func(f func()) goja.Value {
		return sc.fn(func(goja.FunctionCall) goja.Value { f(); return goja.Undefined() })
	}
	obj.Set("play", do(func() { al.playing = true }))
	obj.Set("pause", do(func() { al.playing = false }))
	obj.Set("stop", do(func() { al.playing, al.pos = false, 0 }))
	obj.Set("isPlaying", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue(al.playing) }))
	obj.Set("getFrame", sc.fn(func(goja.FunctionCall) goja.Value {
		f := al.pos * fps
		if an != nil && an.mode == "loop" && frames > 0 {
			f = math.Mod(f, frames)
		}
		return vm.ToValue(f)
	}))
	obj.Set("setFrame", sc.fn(func(c goja.FunctionCall) goja.Value {
		if f := c.Argument(0).ToFloat(); !math.IsNaN(f) {
			al.pos = f / fps
		}
		return goja.Undefined()
	}))
	// estados y objetivos (máquinas de estados de animación): no los hay en las marionetas que leemos
	for _, n := range []string{"addEndedCallback", "resetBlendParameters"} {
		obj.Set(n, do(func() {}))
	}
	for _, n := range []string{"requestTarget", "setBlendParameter", "resetBlendParameter"} {
		obj.Set(n, sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue(false) }))
	}
	obj.Set("getTarget", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue("") }))
	obj.Set("getState", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue("") }))
	obj.Set("getAvailableTargetRequests", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue([]string{}) }))
	obj.Set("getBlendParameter", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue(0) }))
	return obj
}
