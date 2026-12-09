// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

// Partículas de Wallpaper Engine: se leen los sistemas (emisores, inicializadores, operadores, dibujo e hijos) y se
// simulan en la CPU a paso fijo, de forma determinista (misma semilla y mismos pasos → mismo resultado), para que el
// bucle grabado enlace sin saltos. Implementación propia a partir de la documentación pública del editor de partículas
// (docs.wallpaperengine.io) y de los archivos de las escenas; los valores por defecto que la documentación no da son
// estimaciones.
//
// No se simula lo interactivo: el ratón (puntos de control que lo siguen) y la reacción al sonido.

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"unsafe"

	"github.com/LostXXI/wlselector/internal/audio"
)

// ── Definición (lo que dice el JSON) ────────────────────────────────────────

type particleDef struct {
	texture     string
	additive    bool
	refract     bool    // deforma lo que hay detrás, según su textura de normales
	normal      string  // la textura de normales (la segunda del material)
	refractAmt  float64 // cuánto deforma (en fracciones de la pantalla)
	sound       bool    // él o un hijo reacciona al sonido
	overbright  float64
	maxCount    int
	startTime   float64
	randomFrame bool
	seqMult     float64
	emitters    []emitterDef
	inits       []paramSet
	ops         []paramSet
	render      string // sprite, spritetrail, rope
	trail       [3]float64
	children    []childDef
	mouseCP     [8]bool       // el punto de control sigue al ratón
	cpOffset    [8][3]float64 // posición de los puntos de control
	cpWorld     [8]bool       // su posición está en coordenadas de la escena, no de la capa (flags & 2)
	trailLen    float64       // ropetrail: segundos de recorrido que deja cada partícula
}

// paramSet es un componente (inicializador u operador) con sus parámetros.
type paramSet struct {
	name  string
	p     map[string]any
	audio audioResp
}

// audioResp es la reacción al sonido de un emisor, inicializador u operador (audioprocessingmode: 1 el canal
// izquierdo, 2 el derecho, 3 los dos): la media de las bandas elegidas (de 16), suavizada entre los límites y con el
// exponente, como CreateAudioResponse de los shaders de Wallpaper Engine. Modo 0: no reacciona.
type audioResp struct {
	mode     int
	from, to int
	lo, hi   float64
	exp      float64
}

func audioRespOf(ps paramSet) audioResp {
	a := audioResp{mode: int(ps.num("audioprocessingmode", 0))}
	if a.mode == 0 {
		return a
	}
	a.from = max(0, min(int(ps.num("audioprocessingfrequencystart", 0)), 15))
	a.to = max(0, min(int(ps.num("audioprocessingfrequencyend", 15)), 15))
	if a.to < a.from {
		a.from, a.to = a.to, a.from
	}
	b := ps.vec("audioprocessingbounds", [3]float64{0, 1, 0}, false)
	a.lo, a.hi = b[0], b[1]
	a.exp = ps.num("audioprocessingexponent", 1)
	return a
}

// at dice cuánto cuenta ahora (0 en silencio, ~1 con lo fuerte); 1 si no reacciona al sonido.
func (a audioResp) at(lv *audio.Levels) float64 {
	if a.mode == 0 {
		return 1
	}
	if lv == nil {
		return 0
	}
	l, r := lv.Left[0], lv.Right[0]
	sum := 0.0
	for i := a.from; i <= a.to; i++ {
		switch a.mode {
		case 1:
			sum += float64(l[i])
		case 2:
			sum += float64(r[i])
		default:
			sum += float64(l[i]+r[i]) / 2
		}
	}
	v := sum / float64(a.to-a.from+1)
	if a.hi > a.lo {
		t := math.Max(0, math.Min(1, (v-a.lo)/(a.hi-a.lo)))
		v = t * t * (3 - 2*t)
	} else if v < a.lo {
		v = 0
	}
	if a.exp > 0 && a.exp != 1 {
		v = math.Pow(math.Max(v, 0), a.exp)
	}
	return math.Max(v, 0)
}

func (s paramSet) num(key string, def float64) float64 {
	if v, ok := s.p[key]; ok && v != nil {
		if f := floats(v); len(f) > 0 {
			return f[0]
		}
	}
	return def
}

// vec lee «x y z» (un número solo vale para z si zOnly, si no para los tres).
func (s paramSet) vec(key string, def [3]float64, zOnly bool) [3]float64 {
	v, ok := s.p[key]
	if !ok || v == nil {
		return def
	}
	f := floats(v)
	switch len(f) {
	case 0:
		return def
	case 1:
		if zOnly {
			return [3]float64{0, 0, f[0]}
		}
		return [3]float64{f[0], f[0], f[0]}
	case 2:
		return [3]float64{f[0], f[1], 0}
	}
	return [3]float64{f[0], f[1], f[2]}
}

func (s paramSet) has(key string) bool { v, ok := s.p[key]; return ok && v != nil }

type emitterDef struct {
	box                bool
	rate, instant      float64
	dmin, dmax         [3]float64 // en la esfera solo cuenta [0]
	dirs, sign, origin [3]float64
	speedMin, speedMax float64
	duration, delay    float64
	onePerFrame        bool
	audio              audioResp
}

type childDef struct {
	def         *particleDef
	kind        string // static, eventfollow, eventspawn, eventdeath
	origin      [3]float64
	maxCount    int
	probability float64
}

// overrides son los cambios que la capa hace a su sistema (instanceoverride).
type overrides struct {
	count, rate, life, size, alpha, speed float64
	color                                 [3]float64
	brightness                            float64
	setColor                              bool           // la capa fija el color (sustituye al de las partículas)
	cp                                    [8]*[3]float64 // puntos de control que la capa mueve («controlpoint1»…)
}

func parseOverrides(raw json.RawMessage) overrides {
	var m map[string]any
	json.Unmarshal(raw, &m)
	return overridesFrom(m)
}

// overridesFrom lee los cambios de la capa (sus valores pueden ser números o {"value": …, "script": …}).
func overridesFrom(m map[string]any) overrides {
	o := overrides{count: 1, rate: 1, life: 1, size: 1, alpha: 1, speed: 1, color: [3]float64{1, 1, 1}, brightness: 1}
	if m == nil {
		return o
	}
	ps := paramSet{p: m}
	o.count, o.rate, o.life = ps.num("count", 1), ps.num("rate", 1), ps.num("lifetime", 1)
	o.size, o.alpha, o.speed = ps.num("size", 1), ps.num("alpha", 1), ps.num("speed", 1)
	b := ps.num("brightness", 1)
	c := ps.vec("colorn", [3]float64{1, 1, 1}, false)
	if ps.has("color") && !ps.has("colorn") {
		c = ps.vec("color", [3]float64{255, 255, 255}, false)
		c = [3]float64{c[0] / 255, c[1] / 255, c[2] / 255}
	}
	// Un color distinto del blanco sustituye al de las partículas (así se ve en las vistas previas de Wallpaper Engine:
	// unas brasas naranjas con color de capa celeste salen celestes, no verdosas).
	o.color, o.brightness = c, b
	o.setColor = c != [3]float64{1, 1, 1}
	for i := range o.cp {
		if k := fmt.Sprintf("controlpoint%d", i); ps.has(k) {
			v := ps.vec(k, [3]float64{}, false)
			o.cp[i] = &v
		}
	}
	return o
}

// loadParticle lee un sistema y sus hijos (hasta 4 niveles).
func (s *Scene) loadParticle(file string, depth int) (*particleDef, error) {
	var raw struct {
		Material      string           `json:"material"`
		MaxCount      any              `json:"maxcount"`
		StartTime     any              `json:"starttime"`
		AnimationMode string           `json:"animationmode"`
		SeqMult       any              `json:"sequencemultiplier"`
		Emitter       []map[string]any `json:"emitter"`
		Initializer   []map[string]any `json:"initializer"`
		Operator      []map[string]any `json:"operator"`
		Renderer      []map[string]any `json:"renderer"`
		Children      []map[string]any `json:"children"`
		ControlPoint  []map[string]any `json:"controlpoint"`
	}
	if err := readJSON(s.assets, file, "", &raw); err != nil {
		return nil, err
	}
	d := &particleDef{maxCount: 100, overbright: 1, seqMult: 1, render: "sprite", refractAmt: 0.05}
	if raw.MaxCount != nil {
		d.maxCount = int(number(raw.MaxCount))
	}
	d.maxCount = max(0, min(d.maxCount, 50000))
	d.startTime = math.Max(0, number(raw.StartTime))
	d.randomFrame = raw.AnimationMode == "randomframe"
	if raw.SeqMult != nil && number(raw.SeqMult) > 0 {
		d.seqMult = number(raw.SeqMult)
	}
	var m struct{ Passes []*material }
	if err := readJSON(s.assets, raw.Material, "", &m); err == nil && len(m.Passes) > 0 {
		p := m.Passes[0]
		d.additive = p.Blending == "additive"
		if len(p.Textures) > 0 && p.Textures[0] != nil {
			d.texture = *p.Textures[0]
		}
		for k, v := range p.Constants {
			if strings.Contains(k, "overbright") {
				d.overbright = number(v)
			}
			if strings.Contains(k, "refract_amount") {
				d.refractAmt = number(v)
			}
		}
		if p.Combos != nil && number(p.Combos["REFRACT"]) != 0 {
			d.refract = true
			if len(p.Textures) > 1 && p.Textures[1] != nil {
				d.normal = *p.Textures[1]
			}
		}
	}
	for _, e := range raw.Emitter {
		ps := paramSet{p: e}
		name, _ := e["name"].(string)
		ed := emitterDef{box: name == "boxrandom", rate: ps.num("rate", 5), instant: ps.num("instantaneous", 0),
			dirs: ps.vec("directions", [3]float64{1, 1, 0}, false), sign: ps.vec("sign", [3]float64{}, false),
			origin: ps.vec("origin", [3]float64{}, false), speedMin: ps.num("speedmin", 0), speedMax: ps.num("speedmax", 0),
			duration: ps.num("duration", 0), delay: ps.num("delay", 0), onePerFrame: int(ps.num("flags", 0))&2 != 0}
		if ed.box {
			ed.dmin = ps.vec("distancemin", [3]float64{}, false)
			ed.dmax = ps.vec("distancemax", [3]float64{256, 256, 0}, false)
		} else {
			ed.dmin[0] = ps.num("distancemin", 0)
			ed.dmax[0] = ps.num("distancemax", math.Max(ed.dmin[0], 256))
		}
		if name != "sphererandom" && name != "boxrandom" {
			s.missing("emisores de partículas sobre capas o caminos (se emiten en un círculo)")
		}
		ed.audio = audioRespOf(ps)
		d.sound = d.sound || ed.audio.mode != 0
		d.emitters = append(d.emitters, ed)
	}
	for _, e := range raw.Initializer {
		ps := paramSet{name: str(e["name"]), p: e}
		ps.audio = audioRespOf(ps)
		d.sound = d.sound || ps.audio.mode != 0
		d.inits = append(d.inits, ps)
	}
	for _, e := range raw.Operator {
		ps := paramSet{name: str(e["name"]), p: e}
		ps.audio = audioRespOf(ps)
		d.sound = d.sound || ps.audio.mode != 0
		d.ops = append(d.ops, ps)
	}
	for _, e := range raw.Renderer {
		ps := paramSet{p: e}
		switch str(e["name"]) {
		case "spritetrail":
			d.render = "spritetrail"
			d.trail = [3]float64{ps.num("length", 0.05), ps.num("maxlength", 10), ps.num("minlength", 0)}
		case "rope":
			d.render = "rope"
		case "ropetrail":
			d.render = "ropetrail"
			d.trailLen = max(ps.num("length", 0.5), 0.02)
		}
	}
	for _, c := range raw.ControlPoint {
		ps := paramSet{p: c}
		id := int(ps.num("id", -1))
		if id < 0 || id > 7 {
			continue
		}
		d.mouseCP[id] = int(ps.num("flags", 0))&1 != 0 || c["locktopointer"] == true
		d.cpWorld[id] = int(ps.num("flags", 0))&2 != 0
		d.cpOffset[id] = ps.vec("offset", [3]float64{}, false)
	}
	if depth < 4 {
		for _, c := range raw.Children {
			ps := paramSet{p: c}
			name := str(c["name"])
			if name == "" {
				continue
			}
			def, err := s.loadParticle(name, depth+1)
			if err != nil {
				continue
			}
			kind := str(c["type"])
			if kind == "" {
				kind = "static"
			}
			d.sound = d.sound || def.sound
			d.children = append(d.children, childDef{def: def, kind: kind, origin: ps.vec("origin", [3]float64{}, false),
				maxCount: int(ps.num("maxcount", 20)), probability: ps.num("probability", 1)})
		}
	}
	s.usesSound = s.usesSound || d.sound
	return d, nil
}

func str(v any) string { s, _ := v.(string); return s }

// warmup son los segundos que se simulan antes del principio del vídeo, para que no empiece vacío.
func (d *particleDef) warmup(ov overrides) float64 {
	w := d.startTime
	for _, in := range d.inits {
		if in.name == "lifetimerandom" {
			w = math.Max(w, math.Min(in.num("max", 1)*ov.life, 20))
		}
	}
	for _, c := range d.children {
		w = math.Max(w, c.def.warmup(ov))
	}
	return math.Min(w, 30)
}

// ── Simulación ──────────────────────────────────────────────────────────────

type particle struct {
	id          uint64
	pos, vel    [3]float64
	rot, angVel [3]float64
	size0       float64
	alpha0      float64
	color0      [3]float64
	age, life   float64
	frame       float64 // fotograma al azar (0…1)
	rnd         [8]float64
	trail       [][3]float64 // ropetrail: por dónde pasó (de la más vieja a la más nueva)
	// calculados en cada paso
	size, alpha float64
	color       [3]float64
	dead        bool
}

type particleSim struct {
	def      *particleDef
	ov       overrides
	rng      *rand.Rand
	time     float64 // segundos simulados desde el principio (incluido el calentamiento)
	parts    []particle
	acc      []float64 // acumulado de cada emisor
	fired    []bool
	nextID   uint64
	children []*childSim
	mouse    *[3]float64   // el ratón en coordenadas del sistema (solo en vivo, con el ratón sobre el escritorio)
	sound    *audio.Levels // lo que suena (nil: silencio)
	toLocal  *affine       // de la escena a la capa (para los puntos de control en coordenadas de la escena)
	seq      map[int]int   // mapsequence…: por inicializador, cuántas partículas lleva
}

// cp da dónde está el punto de control i, en las coordenadas del sistema.
func (p *particleSim) cp(i int) [3]float64 {
	d := p.def
	if p.mouse != nil && d.mouseCP[i] {
		return [3]float64{p.mouse[0] + d.cpOffset[i][0], p.mouse[1] + d.cpOffset[i][1], p.mouse[2] + d.cpOffset[i][2]}
	}
	v := d.cpOffset[i]
	if c := p.ov.cp[i]; c != nil {
		v = *c
	}
	if d.cpWorld[i] && p.toLocal != nil {
		v[0], v[1] = p.toLocal.apply(v[0], v[1])
	}
	return v
}

// sequence da dónde cae la siguiente partícula de un inicializador mapsequence…: de bounds[0] a bounds[1] en count
// pasos, y después vuelve a empezar («repeat») o vuelve hacia atrás («mirror»).
func (p *particleSim) sequence(k int, in paramSet) float64 {
	if p.seq == nil {
		p.seq = map[int]int{}
	}
	i := p.seq[k]
	p.seq[k] = i + 1
	n := max(int(in.num("count", 10)), 1)
	b := in.vec("bounds", [3]float64{0, 1, 0}, false)
	if n == 1 {
		return b[0]
	}
	j := i % n
	if str(in.p["limitbehavior"]) == "mirror" {
		j = i % (2*n - 2)
		if j >= n {
			j = 2*n - 2 - j
		}
	}
	t := float64(j) / float64(n-1)
	return b[0] + (b[1]-b[0])*t
}

// childSim es un sistema hijo: uno (static) o uno por cada partícula del padre (event*).
type childSim struct {
	c      childDef
	static *particleSim
	follow map[uint64]*particleSim // eventfollow: por partícula del padre
	bursts []*particleSim          // eventspawn/eventdeath: una ráfaga por evento
}

func newParticleSim(d *particleDef, ov overrides, seed uint64) *particleSim {
	p := &particleSim{def: d, ov: ov, rng: rand.New(rand.NewPCG(seed, 0x6e656b6f)), acc: make([]float64, len(d.emitters)),
		fired: make([]bool, len(d.emitters))}
	for i, c := range d.children {
		cs := &childSim{c: c}
		switch c.kind {
		case "static":
			cs.static = newParticleSim(c.def, ov, seed*31+uint64(i)+1)
		case "eventfollow":
			cs.follow = map[uint64]*particleSim{}
		}
		p.children = append(p.children, cs)
	}
	return p
}

// randExp: valor entre a y b; exponent > 1 favorece a, < 1 favorece b.
func (p *particleSim) randExp(a, b, exponent float64) float64 {
	u := p.rng.Float64()
	if exponent > 0 && exponent != 1 {
		u = math.Pow(u, exponent)
	}
	return a + (b-a)*u
}

func (p *particleSim) randVec(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + (b[0]-a[0])*p.rng.Float64(), a[1] + (b[1]-a[1])*p.rng.Float64(), a[2] + (b[2]-a[2])*p.rng.Float64()}
}

// step avanza dt segundos.
func (p *particleSim) step(dt float64) {
	p.time += dt
	d := p.def
	count := int(math.Round(float64(d.maxCount) * p.ov.count))
	for i, e := range d.emitters {
		t := p.time - e.delay
		if t < 0 || e.duration > 0 && t > e.duration {
			continue
		}
		n := 0
		if !p.fired[i] && e.instant > 0 {
			p.fired[i] = true
			n += int(e.instant * p.ov.count)
		}
		p.acc[i] += e.rate * p.ov.rate * p.ov.count * dt * e.audio.at(p.sound)
		k := math.Floor(p.acc[i])
		p.acc[i] -= k
		if e.onePerFrame {
			k = math.Min(k, 1)
		}
		n += int(k)
		var at [3]float64
		if p.mouse != nil && d.mouseCP[0] { // el punto de control 0 sigue al ratón: el emisor va con él
			for i := range 3 {
				at[i] = p.mouse[i] + d.cpOffset[0][i]
			}
		}
		for range n {
			if len(p.parts) >= count {
				break
			}
			p.spawn(e, at)
		}
	}
	p.update(dt)
	p.stepChildren(dt)
}

// spawn crea una partícula del emisor e, desplazada en at.
func (p *particleSim) spawn(e emitterDef, at [3]float64) {
	d, ov := p.def, p.ov
	pt := particle{id: p.nextID, life: 1, size0: 20, alpha0: 1, color0: [3]float64{1, 1, 1}}
	p.nextID++
	for i := range pt.rnd {
		pt.rnd[i] = p.rng.Float64()
	}
	pt.frame = p.rng.Float64()

	// posición y velocidad del emisor
	var dir [3]float64
	if e.box {
		for i := range 3 {
			s := 1.0
			switch {
			case e.sign[i] > 0:
			case e.sign[i] < 0:
				s = -1
			case p.rng.IntN(2) == 0:
				s = -1
			}
			v := s * (e.dmin[i] + (e.dmax[i]-e.dmin[i])*p.rng.Float64())
			pt.pos[i] = v * e.dirs[i]
			dir[i] = s * math.Abs(e.dirs[i])
		}
	} else {
		var l float64
		for range 8 { // dirección al azar en los ejes que no están aplanados
			for i := range 3 {
				dir[i] = 0
				if e.dirs[i] != 0 {
					dir[i] = p.rng.NormFloat64()
				}
				if e.sign[i] != 0 {
					dir[i] = math.Abs(dir[i]) * math.Copysign(1, e.sign[i])
				}
			}
			if l = math.Sqrt(dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2]); l > 1e-9 {
				break
			}
		}
		if l > 1e-9 {
			for i := range 3 {
				dir[i] /= l
			}
		}
		r := e.dmin[0] + (e.dmax[0]-e.dmin[0])*p.rng.Float64()
		for i := range 3 {
			pt.pos[i] = dir[i] * r * math.Abs(e.dirs[i])
		}
	}
	for i := range 3 {
		pt.pos[i] += e.origin[i] + at[i]
	}
	if e.speedMax > 0 || e.speedMin > 0 {
		sp := e.speedMin + (e.speedMax-e.speedMin)*p.rng.Float64()
		for i := range 3 {
			pt.vel[i] += dir[i] * sp
		}
	}

	for k, in := range d.inits {
		exp := in.num("exponent", 1)
		switch in.name {
		case "mapsequencebetweencontrolpoints": // en fila entre dos puntos de control (rayos, cadenas…)
			t := p.sequence(k, in)
			a, b := p.cp(int(in.num("controlpointstart", 0))&7), p.cp(int(in.num("controlpointend", 1))&7)
			for i := range 3 {
				pt.pos[i] = a[i] + (b[i]-a[i])*t
			}
		case "mapsequencearoundcontrolpoint": // en estrella alrededor de un punto de control
			a := 2 * math.Pi * p.sequence(k, in)
			v := p.randVec(in.vec("speedmin", [3]float64{}, false), in.vec("speedmax", [3]float64{}, false))
			sin, cos := math.Sincos(a)
			pt.vel[0] += v[0]*cos - v[1]*sin
			pt.vel[1] += v[0]*sin + v[1]*cos
			pt.vel[2] += v[2]
		case "lifetimerandom":
			pt.life = p.randExp(in.num("min", 1), in.num("max", 1), exp)
		case "sizerandom":
			pt.size0 = p.randExp(in.num("min", 20), in.num("max", 20), exp)
		case "alpharandom":
			pt.alpha0 = p.randExp(in.num("min", 1), in.num("max", 1), exp)
		case "colorrandom":
			a := in.vec("min", [3]float64{255, 255, 255}, false)
			b := in.vec("max", a, false)
			t := p.randExp(0, 1, exp)
			for i := range 3 {
				pt.color0[i] = (a[i] + (b[i]-a[i])*t) / 255
			}
		case "velocityrandom":
			v := p.randVec(in.vec("min", [3]float64{}, false), in.vec("max", [3]float64{}, false))
			k := in.audio.at(p.sound)
			for i := range 3 {
				pt.vel[i] += v[i] * k
			}
		case "rotationrandom":
			pt.rot = p.randVec(in.vec("min", [3]float64{}, true), in.vec("max", [3]float64{0, 0, 2 * math.Pi}, true))
		case "angularvelocityrandom":
			pt.angVel = p.randVec(in.vec("min", [3]float64{}, true), in.vec("max", [3]float64{}, true))
		case "turbulentvelocityrandom":
			// una dirección que va girando con el tiempo (ruido) alrededor de «forward»
			f := in.vec("forward", [3]float64{0, 1, 0}, false)
			base := math.Atan2(f[1], f[0])
			n := noise1(p.time*in.num("timescale", 1)*2 + pt.rnd[7]*in.num("phasemax", 0))
			a := base + in.num("offset", 0) + (n*2-1)*math.Pi*in.num("scale", 1)
			sp := in.num("speedmin", 100) + (in.num("speedmax", 250)-in.num("speedmin", 100))*p.rng.Float64()
			sp *= in.audio.at(p.sound)
			pt.vel[0] += math.Cos(a) * sp
			pt.vel[1] += math.Sin(a) * sp
		}
	}
	pt.life = math.Max(pt.life*ov.life, 0.01)
	pt.size0 *= ov.size
	pt.alpha0 *= ov.alpha
	if ov.setColor {
		pt.color0 = ov.color
	}
	for i := range 3 {
		pt.vel[i] *= ov.speed
		pt.color0[i] *= ov.brightness
	}
	pt.size, pt.alpha, pt.color = pt.size0, pt.alpha0, pt.color0
	p.parts = append(p.parts, pt)
	for _, c := range p.children {
		if c.c.kind == "eventspawn" {
			p.burst(c, pt.pos)
		}
	}
}

// burst lanza una copia del hijo en at (eventspawn/eventdeath).
func (p *particleSim) burst(c *childSim, at [3]float64) {
	if len(c.bursts) >= max(c.c.maxCount, 1) || p.rng.Float64() > c.c.probability {
		return
	}
	b := newParticleSim(c.c.def, p.ov, p.rng.Uint64())
	for i, e := range b.def.emitters {
		b.fired[i] = true
		n := int(e.instant)
		if n == 0 {
			n = 1
		}
		for range n {
			b.spawn(e, [3]float64{at[0] + c.c.origin[0], at[1] + c.c.origin[1], at[2] + c.c.origin[2]})
		}
	}
	once := *c.c.def // una ráfaga no vuelve a emitir, pero conserva los inicializadores y operadores
	once.emitters = nil
	b.def = &once
	c.bursts = append(c.bursts, b)
}

func (p *particleSim) update(dt float64) {
	d := p.def
	live := p.parts[:0]
	for _, pt := range p.parts {
		pt.age += dt
		if pt.age >= pt.life {
			for _, c := range p.children {
				if c.c.kind == "eventdeath" {
					p.burst(c, pt.pos)
				}
			}
			continue
		}
		frac := pt.age / pt.life
		pt.size, pt.alpha, pt.color = pt.size0, pt.alpha0, pt.color0
		for k, op := range d.ops {
			r := func(j int) float64 { return pt.rnd[(k*3+j)%len(pt.rnd)] }
			switch op.name {
			case "movement":
				g := op.vec("gravity", [3]float64{}, false)
				drag := op.num("drag", 0)
				for i := range 3 {
					pt.vel[i] += g[i] * dt
					pt.vel[i] *= math.Max(0, 1-drag*dt)
					pt.pos[i] += pt.vel[i] * dt
				}
			case "angularmovement":
				f := op.vec("force", [3]float64{}, true)
				drag := op.num("drag", 0)
				for i := range 3 {
					pt.angVel[i] += f[i] * dt
					pt.angVel[i] *= math.Max(0, 1-drag*dt)
					pt.rot[i] += pt.angVel[i] * dt
				}
			case "alphafade":
				in, out := op.num("fadeintime", 0.5), op.num("fadeouttime", 0.5)
				if in > 0 && frac < in {
					pt.alpha *= frac / in
				}
				if out < 1 && frac > out {
					pt.alpha *= math.Max(0, 1-(frac-out)/(1-out))
				}
			case "alphachange":
				pt.alpha *= change(op, frac, 1)
			case "sizechange":
				pt.size *= change(op, frac, 1)
			case "colorchange":
				a := op.vec("startvalue", [3]float64{1, 1, 1}, false)
				b := op.vec("endvalue", [3]float64{1, 1, 1}, false)
				t := ramp(op, frac)
				for i := range 3 {
					pt.color[i] *= a[i] + (b[i]-a[i])*t
				}
			case "oscillatealpha":
				pt.alpha *= oscillate(op, pt.age, r(0), r(1), 0, 1)
			case "oscillatesize":
				pt.size *= oscillate(op, pt.age, r(0), r(1), 0.8, 1.2)
			case "oscillateposition":
				mask := op.vec("mask", [3]float64{1, 1, 0}, false)
				f := lerp(op.num("frequencymin", 0), op.num("frequencymax", math.Max(op.num("frequencymin", 0), 1)), r(0))
				s := lerp(op.num("scalemin", 0), op.num("scalemax", math.Max(op.num("scalemin", 0), 10)), r(1))
				ph := lerp(op.num("phasemin", 0), op.num("phasemax", 2*math.Pi), r(2))
				dd := s * (math.Sin(f*pt.age+ph) - math.Sin(f*(pt.age-dt)+ph))
				for i := range 3 {
					pt.pos[i] += mask[i] * dd
				}
			case "turbulence":
				mask := op.vec("mask", [3]float64{1, 1, 0}, false)
				sc := op.num("scale", 0.005)
				ts := op.num("timescale", 1)
				sp := lerp(op.num("speedmin", 100), op.num("speedmax", 250), r(0)) * op.audio.at(p.sound)
				ph := lerp(op.num("phasemin", 0), op.num("phasemax", 0), r(1))
				t := p.time*ts*0.1 + ph
				for i := range 3 {
					n := noise3(pt.pos[0]*sc+float64(i)*31.7, pt.pos[1]*sc+float64(i)*17.3, t)
					pt.vel[i] += mask[i] * (n*2 - 1) * sp * dt
				}
			case "controlpointattract":
				cp := int(op.num("controlpoint", 0))
				if cp < 0 || cp > 7 || d.mouseCP[cp] && p.mouse == nil {
					continue // sigue al ratón: en un vídeo no hay ratón
				}
				o := op.vec("origin", [3]float64{}, false)
				var target [3]float64
				for i := range 3 {
					target[i] = d.cpOffset[cp][i] + o[i]
					if d.mouseCP[cp] {
						target[i] += p.mouse[i]
					}
				}
				var dv [3]float64
				dist := 0.0
				for i := range 3 {
					dv[i] = target[i] - pt.pos[i]
					dist += dv[i] * dv[i]
				}
				dist = math.Sqrt(dist)
				if dist > 1e-6 && dist < op.num("threshold", 128) {
					for i := range 3 {
						pt.vel[i] += dv[i] / dist * op.num("scale", 1) * op.audio.at(p.sound) * dt
					}
				}
			case "vortex":
				dist := math.Hypot(pt.pos[0], pt.pos[1])
				in, out := op.num("distanceinner", 0), op.num("distanceouter", 100)
				t := 0.0
				if out > in {
					t = math.Max(0, math.Min(1, (dist-in)/(out-in)))
				}
				sp := lerp(op.num("speedinner", 100), op.num("speedouter", 0), t) * op.audio.at(p.sound)
				if dist > 1e-6 {
					x, y := pt.pos[0], pt.pos[1]
					pt.pos[0] += -y / dist * sp * dt
					pt.pos[1] += x / dist * sp * dt
				}
			}
		}
		if d.render == "ropetrail" { // apunta por dónde pasa: lo que dure la estela
			keep := min(max(int(d.trailLen/dt)+1, 2), 240)
			if len(pt.trail) >= keep {
				pt.trail = append(pt.trail[:0:0], pt.trail[len(pt.trail)-keep+1:]...)
			}
			pt.trail = append(pt.trail, pt.pos)
		}
		live = append(live, pt)
	}
	p.parts = live
}

func (p *particleSim) stepChildren(dt float64) {
	for _, c := range p.children {
		switch {
		case c.static != nil:
			c.static.step(dt)
		case c.follow != nil:
			alive := map[uint64]bool{}
			for _, pt := range p.parts {
				alive[pt.id] = true
				f, ok := c.follow[pt.id]
				if !ok {
					if len(c.follow) >= max(c.c.maxCount, 1) {
						continue
					}
					f = newParticleSim(c.c.def, p.ov, p.rng.Uint64())
					c.follow[pt.id] = f
				}
				f.stepAt(dt, [3]float64{pt.pos[0] + c.c.origin[0], pt.pos[1] + c.c.origin[1], pt.pos[2] + c.c.origin[2]}, true)
			}
			for id, f := range c.follow {
				if !alive[id] { // el padre murió: deja de emitir y se acaba cuando mueren las suyas
					f.stepAt(dt, [3]float64{}, false)
					if len(f.parts) == 0 {
						delete(c.follow, id)
					}
				}
			}
		}
		live := c.bursts[:0]
		for _, b := range c.bursts {
			b.step(dt)
			if len(b.parts) > 0 {
				live = append(live, b)
			}
		}
		c.bursts = live
	}
}

// stepAt es step con el emisor en at (hijos que siguen a una partícula); emit = false solo mueve las que hay.
func (p *particleSim) stepAt(dt float64, at [3]float64, emit bool) {
	p.time += dt
	if emit {
		count := int(math.Round(float64(p.def.maxCount) * p.ov.count))
		for i, e := range p.def.emitters {
			n := 0
			if !p.fired[i] && e.instant > 0 {
				p.fired[i] = true
				n += int(e.instant)
			}
			p.acc[i] += e.rate * p.ov.rate * dt * e.audio.at(p.sound)
			k := math.Floor(p.acc[i])
			p.acc[i] -= k
			n += int(k)
			for range n {
				if len(p.parts) >= count {
					break
				}
				p.spawn(e, at)
			}
		}
	}
	p.update(dt)
	p.stepChildren(dt)
}

// each recorre este sistema y sus hijos (en orden de dibujo: primero el padre).
func (p *particleSim) each(f func(*particleSim)) {
	f(p)
	for _, c := range p.children {
		if c.static != nil {
			c.static.each(f)
		}
		for _, s := range sortedSims(c.follow) {
			s.each(f)
		}
		for _, b := range c.bursts {
			b.each(f)
		}
	}
}

func sortedSims(m map[uint64]*particleSim) []*particleSim {
	ids := make([]uint64, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	for i := 1; i < len(ids); i++ { // pocas: inserción
		for j := i; j > 0 && ids[j] < ids[j-1]; j-- {
			ids[j], ids[j-1] = ids[j-1], ids[j]
		}
	}
	out := make([]*particleSim, len(ids))
	for i, id := range ids {
		out[i] = m[id]
	}
	return out
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

// ramp es el avance (0…1) de un operador de cambio entre starttime y endtime (fracciones de la vida).
func ramp(op paramSet, frac float64) float64 {
	a, b := op.num("starttime", 0), op.num("endtime", 1)
	if b <= a {
		if frac >= a {
			return 1
		}
		return 0
	}
	return math.Max(0, math.Min(1, (frac-a)/(b-a)))
}

func change(op paramSet, frac, def float64) float64 {
	return lerp(op.num("startvalue", def), op.num("endvalue", def), ramp(op, frac))
}

// oscillate es un multiplicador que va y viene entre scalemin y scalemax (frecuencia en radianes por segundo).
func oscillate(op paramSet, age, r0, r1, smin, smax float64) float64 {
	fmin := op.num("frequencymin", 0)
	f := lerp(fmin, op.num("frequencymax", math.Max(fmin, 10)), r0)
	ph := lerp(op.num("phasemin", 0), op.num("phasemax", 2*math.Pi), r1)
	a, b := op.num("scalemin", smin), op.num("scalemax", smax)
	return lerp(a, b, 0.5+0.5*math.Sin(f*age+ph))
}

// ── Ruido (para la turbulencia) ─────────────────────────────────────────────

func hash3(x, y, z int64) float64 {
	h := uint64(x)*0x9E3779B185EBCA87 ^ uint64(y)*0xC2B2AE3D27D4EB4F ^ uint64(z)*0x165667B19E3779F9
	h ^= h >> 31
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 29
	return float64(h>>11) / float64(1<<53)
}

func smooth(t float64) float64 { return t * t * (3 - 2*t) }

// noise3 es ruido de valor suave entre 0 y 1.
func noise3(x, y, z float64) float64 {
	fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
	ix, iy, iz := int64(fx), int64(fy), int64(fz)
	tx, ty, tz := smooth(x-fx), smooth(y-fy), smooth(z-fz)
	c := func(dx, dy, dz int64) float64 { return hash3(ix+dx, iy+dy, iz+dz) }
	x00 := lerp(c(0, 0, 0), c(1, 0, 0), tx)
	x10 := lerp(c(0, 1, 0), c(1, 1, 0), tx)
	x01 := lerp(c(0, 0, 1), c(1, 0, 1), tx)
	x11 := lerp(c(0, 1, 1), c(1, 1, 1), tx)
	return lerp(lerp(x00, x10, ty), lerp(x01, x11, ty), tz)
}

func noise1(t float64) float64 { return noise3(t, 0.5, 0.5) }

// ── En la escena ────────────────────────────────────────────────────────────

func (s *Scene) parseParticle(o map[string]json.RawMessage) (*object, error) {
	obj := &object{visible: true, kind: "particle", alpha: constProp(1), color: constProp(1, 1, 1), brightness: constProp(1)}
	var file string
	json.Unmarshal(o["id"], &obj.id)
	json.Unmarshal(o["parent"], &obj.parent)
	json.Unmarshal(o["attachment"], &obj.attachment)
	json.Unmarshal(o["name"], &obj.name)
	json.Unmarshal(o["particle"], &file)
	obj.origin = parseProp(o["origin"], 0, 0, 0)
	obj.scale = parseProp(o["scale"], 1, 1, 1)
	obj.angles = parseProp(o["angles"], 0, 0, 0)
	if v, ok := o["visible"]; ok {
		obj.visible = parseProp(v, 1).at(0)[0] != 0
	}
	def, err := s.loadParticle(file, 0)
	if err != nil {
		s.missing("partículas con archivos que faltan")
		return nil, nil
	}
	obj.particles = def
	obj.override = parseOverrides(o["instanceoverride"])
	// scripts en los cambios de la capa (p. ej. el ritmo de emisión que sigue a la música): se vuelven a leer en cada
	// fotograma
	if strings.Contains(string(o["instanceoverride"]), `"script"`) {
		var m map[string]any
		json.Unmarshal(o["instanceoverride"], &m)
		for _, k := range slices.Sorted(maps.Keys(m)) {
			if v, ok := m[k].(map[string]any); ok {
				if src, _ := v["script"].(string); strings.TrimSpace(src) != "" {
					props, _ := json.Marshal(v["scriptproperties"])
					s.scripts = append(s.scripts, &scriptDef{obj: obj, prop: "const", src: src, props: props, consts: m, key: k})
					obj.overrideRaw = m
				}
			}
		}
	}
	h := fnv.New64a()
	h.Write([]byte(file))
	obj.seed = h.Sum64() ^ uint64(obj.id)*0x9E3779B97F4A7C15
	return obj, nil
}

// sim da la simulación de la capa en el segundo t del vídeo. Se guardan dos (la del bucle y la del fundido del final,
// que pide segundos del principio): cada una solo avanza, y si se pide un segundo anterior se empieza otra igual.
func (r *renderer) sim(o *object, t float64) *particleSim {
	dt := 1 / r.fps
	warm := o.particles.warmup(o.override)
	target := math.Round((t+warm)/dt) * dt
	var best *particleSim
	for _, s := range r.sims[o] {
		if s.time <= target+dt/2 && (best == nil || s.time > best.time) {
			best = s
		}
	}
	if best == nil {
		best = newParticleSim(o.particles, o.override, o.seed)
		list := append(r.sims[o], best)
		if len(list) > 2 {
			list = list[1:]
		}
		r.sims[o] = list
	}
	var snd *audio.Levels
	if o.particles.sound {
		snd = r.levels()
	}
	toLocal, ok := r.world(o, 0).inverse()
	ov := o.override
	if o.overrideRaw != nil {
		ov = overridesFrom(o.overrideRaw)
	}
	best.each(func(s *particleSim) {
		s.ov = ov
		s.sound = snd
		if ok {
			s.toLocal = &toLocal
		}
	})
	if r.mouseLive {
		// el ratón, en las coordenadas del sistema de partículas
		w := r.world(o, 0)
		cx, cy := r.cursorWorld()
		x, y := cx-w[2], cy-w[5]
		if det := w[0]*w[4] - w[1]*w[3]; math.Abs(det) > 1e-9 {
			m := [3]float64{(w[4]*x - w[1]*y) / det, (w[0]*y - w[3]*x) / det, 0}
			best.each(func(s *particleSim) { s.mouse = &m })
		}
	}
	for best.time < target-dt/2 {
		best.step(dt)
	}
	return best
}

const particleVert = `#version 130
attribute vec2 a_Position;
attribute vec2 a_TexCoord;
attribute vec4 a_Color;
varying vec2 v_UV;
varying vec4 v_Color;
void main() {
	gl_Position = vec4(a_Position, 0.0, 1.0);
	v_UV = a_TexCoord;
	v_Color = a_Color;
}
`

const particleFrag = `#version 130
uniform sampler2D u_Tex;
uniform int u_Channels; // 1: R8 → blanco con opacidad r; 2: RG88 → gris r con opacidad g (como Wallpaper Engine)
varying vec2 v_UV;
varying vec4 v_Color;
void main() {
	vec4 t = texture2D(u_Tex, v_UV);
	if (u_Channels == 1) t = vec4(1.0, 1.0, 1.0, t.r);
	else if (u_Channels == 2) t = vec4(t.rrr, t.g);
	gl_FragColor = t * v_Color;
}
`

// Refracción (como el combo REFRACT de Wallpaper Engine): la partícula toma lo que hay detrás, desplazado según su
// textura de normales (x en el alfa e y en el verde, con la máscara en el rojo; en las de dos canales, x en el verde e
// y en el rojo), por «refract_amount», su opacidad y la máscara, y lo tiñe con su color.
const refractVert = `#version 130
attribute vec2 a_Position;
attribute vec2 a_TexCoord;
attribute vec4 a_Color;
attribute vec4 a_Tangents;
uniform float u_Amount;
varying vec2 v_UV;
varying vec4 v_Color;
varying vec2 v_Screen;
varying vec4 v_Tangents;
void main() {
	gl_Position = vec4(a_Position, 0.0, 1.0);
	v_UV = a_TexCoord;
	v_Color = a_Color;
	v_Screen = a_Position * 0.5 + 0.5;
	v_Tangents = a_Tangents * u_Amount;
}
`

const refractFrag = `#version 130
uniform sampler2D u_Tex;
uniform sampler2D u_Normal;
uniform sampler2D u_Frame;
uniform int u_Channels;
uniform int u_NormalChannels; // 0: sin textura de normales (no desplaza)
varying vec2 v_UV;
varying vec4 v_Color;
varying vec2 v_Screen;
varying vec4 v_Tangents;
void main() {
	vec4 t = texture2D(u_Tex, v_UV);
	if (u_Channels == 1) t = vec4(1.0, 1.0, 1.0, t.r);
	else if (u_Channels == 2) t = vec4(t.rrr, t.g);
	vec4 c = t * v_Color;
	vec2 off = vec2(0.0);
	if (u_NormalChannels != 0) {
		vec4 n = texture2D(u_Normal, v_UV);
		vec2 xy = (u_NormalChannels == 2 ? n.gr : n.ag) * 2.0 - 1.0;
		float mask = u_NormalChannels == 2 ? 1.0 : n.r;
		off = v_Tangents.xy * xy.x + v_Tangents.zw * xy.y;
		off.y = -off.y;
		off *= mask * v_Color.a;
	}
	c.rgb *= texture2D(u_Frame, v_Screen + off).rgb;
	gl_FragColor = c;
}
`

// drawParticles dibuja las partículas de la capa sobre la escena.
func (r *renderer) drawParticles(o *object) error {
	if r.particleProg == nil {
		id, err := link(particleVert, particleFrag)
		if err != nil {
			return err
		}
		r.particleProg = &program{id: id, loc: map[string]int32{}}
	}
	m := r.projection().mul(r.world(o, 0))
	r.verts, r.ptans = r.verts[:0], r.ptans[:0]
	var draws []particleDraw
	r.sim(o, r.time).each(func(s *particleSim) {
		if len(s.parts) == 0 {
			return
		}
		tex := r.white
		if s.def.texture != "" {
			if t := r.texture(s.def.texture, ""); t != nil {
				tex = t
			} else if !r.broken["tex:"+s.def.texture] {
				r.broken["tex:"+s.def.texture] = true
				r.s.missing("texturas de partículas que faltan (se ven cuadradas)")
				r.s.problems = append(r.s.problems, "textura de partículas: "+s.def.texture)
			}
		}
		first := len(r.verts) / 8
		r.particleQuads(s, tex, m)
		if n := len(r.verts)/8 - first; n > 0 {
			d := particleDraw{tex: tex, additive: s.def.additive, first: first, count: n}
			if s.def.refract {
				d.refract, d.amount = true, s.def.refractAmt
				if s.def.normal != "" {
					d.normal = r.texture(s.def.normal, "")
				}
			}
			draws = append(draws, d)
		}
	})
	if len(draws) == 0 {
		return nil
	}
	r.frame.bind()
	gl.Enable(glBlend)
	p := r.particleProg
	gl.UseProgram(p.id)
	gl.Uniform1i(p.location("u_Tex"), 0)
	gl.ActiveTexture(glTexture0)
	ptr := unsafePointer(r.verts)
	gl.VertexAttribPointer(0, 2, glFloat, 0, 32, ptr)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(1, 2, glFloat, 0, 32, offsetPointer(ptr, 8))
	gl.EnableVertexAttribArray(1)
	gl.VertexAttribPointer(2, 4, glFloat, 0, 32, offsetPointer(ptr, 16))
	gl.EnableVertexAttribArray(2)
	refracts := false
	for _, d := range draws {
		if d.refract {
			refracts = true
			continue
		}
		particleBlend(d.additive)
		gl.BindTexture(glTexture2D, d.tex.gl.id)
		gl.Uniform1i(p.location("u_Channels"), int32(d.tex.channels))
		gl.DrawArrays(glTriangles, int32(d.first), int32(d.count))
	}
	gl.DisableVertexAttribArray(2)
	gl.Disable(glBlend)
	keepAlive(r.verts)
	if refracts {
		return r.drawRefraction(draws)
	}
	return nil
}

func particleBlend(additive bool) {
	if additive {
		gl.BlendFuncSeparate(glSrcAlpha, glOne, glZero, glOne)
	} else {
		gl.BlendFuncSeparate(glSrcAlpha, glOneMinusSrcAlpha, glOne, glOneMinusSrcAlpha)
	}
}

// drawRefraction dibuja las partículas que deforman lo de detrás, después de las demás de la capa: copia la escena
// una vez y la leen desplazada.
func (r *renderer) drawRefraction(draws []particleDraw) error {
	if r.refractProg == nil {
		id, err := link(refractVert, refractFrag)
		if err != nil {
			return err
		}
		r.refractProg = &program{id: id, loc: map[string]int32{}}
	}
	r.takeSnapshot()
	r.frame.bind()
	gl.Enable(glBlend)
	p := r.refractProg
	gl.UseProgram(p.id)
	gl.Uniform1i(p.location("u_Tex"), 0)
	gl.Uniform1i(p.location("u_Normal"), 1)
	gl.Uniform1i(p.location("u_Frame"), 2)
	gl.ActiveTexture(glTexture0 + 2)
	gl.BindTexture(glTexture2D, r.snapshot.tex.id)
	ptr := unsafePointer(r.verts)
	gl.VertexAttribPointer(0, 2, glFloat, 0, 32, ptr)
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(1, 2, glFloat, 0, 32, offsetPointer(ptr, 8))
	gl.EnableVertexAttribArray(1)
	gl.VertexAttribPointer(2, 4, glFloat, 0, 32, offsetPointer(ptr, 16))
	gl.EnableVertexAttribArray(2)
	gl.VertexAttribPointer(3, 4, glFloat, 0, 16, unsafePointer(r.ptans))
	gl.EnableVertexAttribArray(3)
	for _, d := range draws {
		if !d.refract {
			continue
		}
		particleBlend(d.additive)
		gl.Uniform1f(p.location("u_Amount"), float32(d.amount))
		gl.ActiveTexture(glTexture0)
		gl.BindTexture(glTexture2D, d.tex.gl.id)
		gl.Uniform1i(p.location("u_Channels"), int32(d.tex.channels))
		gl.ActiveTexture(glTexture0 + 1)
		if d.normal != nil {
			gl.BindTexture(glTexture2D, d.normal.gl.id)
			gl.Uniform1i(p.location("u_NormalChannels"), int32(max(d.normal.channels, 1)))
		} else {
			gl.BindTexture(glTexture2D, r.white.gl.id)
			gl.Uniform1i(p.location("u_NormalChannels"), 0)
		}
		gl.DrawArrays(glTriangles, int32(d.first), int32(d.count))
	}
	gl.DisableVertexAttribArray(3)
	gl.DisableVertexAttribArray(2)
	gl.ActiveTexture(glTexture0)
	gl.Disable(glBlend)
	keepAlive(r.verts)
	keepAlive(r.ptans)
	return nil
}

type particleDraw struct {
	tex          *texture
	additive     bool
	first, count int
	refract      bool
	normal       *texture
	amount       float64
}

// particleQuads añade los triángulos de las partículas de s (posición en el búfer, uv, color).
func (r *renderer) particleQuads(s *particleSim, tex *texture, m affine) {
	d := s.def
	ratio := float64(tex.res[3] / tex.res[2])
	nFrames := len(tex.frames)
	if nFrames > 0 {
		f := tex.frames[0]
		if f.Width > 0 {
			ratio = float64(f.Height / f.Width)
		}
	}
	uvOf := func(pt *particle) (u0, v0, du, dv float64) {
		if nFrames == 0 {
			return 0, 0, float64(tex.res[2] / tex.res[0]), float64(tex.res[3] / tex.res[1])
		}
		var k int
		if d.randomFrame {
			k = int(pt.frame * float64(nFrames))
		} else {
			x := pt.age / pt.life * d.seqMult
			k = int((x - math.Floor(x)) * float64(nFrames))
		}
		f := tex.frames[max(0, min(k, nFrames-1))]
		w, h := float64(tex.res[0]), float64(tex.res[1])
		return float64(f.X) / w, float64(f.Y) / h, float64(f.Width) / w, float64(f.Height) / h
	}
	ob := d.overbright
	var tan [4]float32 // los ejes de la partícula en la pantalla: derecha·(1,0), arriba·(1,0), derecha·(0,1), arriba·(0,1)
	vertex := func(x, y, u, v float64, c [4]float32) {
		cx, cy := m.apply(x, y)
		r.verts = append(r.verts, float32(cx), float32(cy), float32(u), float32(v), c[0], c[1], c[2], c[3])
		r.ptans = append(r.ptans, tan[0], tan[1], tan[2], tan[3])
	}
	colorOf := func(pt *particle) [4]float32 {
		return [4]float32{float32(pt.color[0] * ob), float32(pt.color[1] * ob), float32(pt.color[2] * ob),
			float32(math.Max(0, math.Min(1, pt.alpha)))}
	}
	if d.render == "ropetrail" {
		// cada partícula, con la estela de por dónde pasó: fina y transparente en la cola, entera en la cabeza
		for i := range s.parts {
			pt := &s.parts[i]
			c := colorOf(pt)
			n := len(pt.trail)
			if n < 2 || c[3] <= 0.002 || pt.size <= 0 {
				continue
			}
			u0, v0, du, dv := uvOf(pt)
			for j := 0; j+1 < n; j++ {
				a, b := pt.trail[j], pt.trail[j+1]
				dx, dy := b[0]-a[0], b[1]-a[1]
				l := math.Hypot(dx, dy)
				if l < 1e-6 {
					continue
				}
				nx, ny := -dy/l, dx/l
				tan = [4]float32{float32(dx / l), float32(nx), float32(dy / l), float32(ny)}
				fa, fb := float64(j)/float64(n-1), float64(j+1)/float64(n-1)
				ca, cb := c, c
				ca[3], cb[3] = c[3]*float32(fa), c[3]*float32(fb)
				ha, hb := pt.size/2*fa, pt.size/2*fb
				p := [4][2]float64{{a[0] + nx*ha, a[1] + ny*ha}, {a[0] - nx*ha, a[1] - ny*ha},
					{b[0] + nx*hb, b[1] + ny*hb}, {b[0] - nx*hb, b[1] - ny*hb}}
				ua, ub := u0+du*fa, u0+du*fb
				vertex(p[0][0], p[0][1], ua, v0, ca)
				vertex(p[1][0], p[1][1], ua, v0+dv, ca)
				vertex(p[2][0], p[2][1], ub, v0, cb)
				vertex(p[2][0], p[2][1], ub, v0, cb)
				vertex(p[1][0], p[1][1], ua, v0+dv, ca)
				vertex(p[3][0], p[3][1], ub, v0+dv, cb)
			}
		}
		return
	}
	if d.render == "rope" {
		for i := 0; i+1 < len(s.parts); i++ {
			a, b := &s.parts[i], &s.parts[i+1]
			dx, dy := b.pos[0]-a.pos[0], b.pos[1]-a.pos[1]
			l := math.Hypot(dx, dy)
			if l < 1e-6 {
				continue
			}
			nx, ny := -dy/l, dx/l
			tan = [4]float32{float32(dx / l), float32(nx), float32(dy / l), float32(ny)}
			ca, cb := colorOf(a), colorOf(b)
			ha, hb := a.size/2, b.size/2
			u0, v0, du, dv := uvOf(a)
			p := [4][2]float64{{a.pos[0] + nx*ha, a.pos[1] + ny*ha}, {a.pos[0] - nx*ha, a.pos[1] - ny*ha},
				{b.pos[0] + nx*hb, b.pos[1] + ny*hb}, {b.pos[0] - nx*hb, b.pos[1] - ny*hb}}
			vertex(p[0][0], p[0][1], u0, v0, ca)
			vertex(p[1][0], p[1][1], u0, v0+dv, ca)
			vertex(p[2][0], p[2][1], u0+du, v0, cb)
			vertex(p[2][0], p[2][1], u0+du, v0, cb)
			vertex(p[1][0], p[1][1], u0, v0+dv, ca)
			vertex(p[3][0], p[3][1], u0+du, v0+dv, cb)
		}
		return
	}
	for i := range s.parts {
		pt := &s.parts[i]
		c := colorOf(pt)
		if c[3] <= 0.002 || pt.size <= 0 {
			continue
		}
		var rx, ry, ux, uy float64
		if d.render == "spritetrail" {
			sp := math.Hypot(pt.vel[0], pt.vel[1])
			dx, dy := 0.0, 1.0
			if sp > 1e-6 {
				dx, dy = pt.vel[0]/sp, pt.vel[1]/sp
			}
			k := math.Max(d.trail[2], math.Min(sp*d.trail[0], d.trail[1]))
			rx, ry = dy, -dx
			ux, uy = dx*k, dy*k
		} else {
			sin, cos := math.Sincos(pt.rot[2])
			rx, ry, ux, uy = cos, -sin, sin, cos
		}
		ul := math.Max(math.Hypot(ux, uy), 1e-6) // (en las estelas, «arriba» va estirado)
		tan = [4]float32{float32(rx), float32(ux / ul), float32(ry), float32(uy / ul)}
		sz := pt.size
		h := sz * ratio
		u0, v0, du, dv := uvOf(pt)
		corner := func(u, v float64) {
			x := pt.pos[0] + sz*rx*(u-0.5) - h*ux*(v-0.5)
			y := pt.pos[1] + sz*ry*(u-0.5) - h*uy*(v-0.5)
			vertex(x, y, u0+u*du, v0+v*dv, c)
		}
		corner(0, 0)
		corner(0, 1)
		corner(1, 0)
		corner(1, 0)
		corner(0, 1)
		corner(1, 1)
	}
}

func unsafePointer(v []float32) unsafe.Pointer { return unsafe.Pointer(&v[0]) }

func offsetPointer(p unsafe.Pointer, bytes uintptr) unsafe.Pointer { return unsafe.Add(p, bytes) }

func keepAlive(v []float32) { runtime.KeepAlive(v) }
