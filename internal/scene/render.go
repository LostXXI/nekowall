// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"unsafe"

	"github.com/LostXXI/wlselector/internal/audio"
	"github.com/LostXXI/wlselector/internal/wepkg"
)

// Convención: en todos los búferes y texturas la fila 0 de memoria es la parte de ARRIBA de la imagen, y la
// coordenada de textura v = 0 también (como en DirectX, para el que se escribieron los shaders). Así los efectos ven
// las imágenes igual que en Wallpaper Engine y glReadPixels entrega el fotograma ya derecho.

var (
	quadPos = [...]float32{-1, -1, 0, 1, -1, 0, -1, 1, 0, 1, 1, 0}
	quadUV  = [...]float32{0, 0, 1, 0, 0, 1, 1, 1}
)

// drawQuad dibuja el rectángulo que cubre todo el búfer activo (o lo que diga la matriz del shader).
func drawQuad() {
	gl.VertexAttribPointer(0, 3, glFloat, 0, 0, unsafe.Pointer(&quadPos[0]))
	gl.EnableVertexAttribArray(0)
	gl.VertexAttribPointer(1, 2, glFloat, 0, 0, unsafe.Pointer(&quadUV[0]))
	gl.EnableVertexAttribArray(1)
	gl.DrawArrays(glTriangleStrip, 0, 4)
}

// ── Programas ───────────────────────────────────────────────────────────────

type program struct {
	id       uint32
	uniforms map[string]uniform // de los dos shaders
	loc      map[string]int32
}

func (p *program) location(name string) int32 {
	if l, ok := p.loc[name]; ok {
		return l
	}
	l := gl.GetUniformLocation(p.id, cstr(name))
	p.loc[name] = l
	return l
}

func compile(kind uint32, src string) (uint32, error) {
	s := gl.CreateShader(kind)
	csrc := cstr(src)
	n := int32(len(src))
	gl.ShaderSource(s, 1, &csrc, &n)
	gl.CompileShader(s)
	var ok int32
	gl.GetShaderiv(s, glCompileStatus, &ok)
	if ok == 0 {
		log := make([]byte, 4096)
		var l int32
		gl.GetShaderInfoLog(s, int32(len(log)), &l, &log[0])
		gl.DeleteShader(s)
		return 0, errors.New(strings.TrimSpace(string(log[:l])))
	}
	return s, nil
}

func link(vert, frag string) (uint32, error) {
	vs, err := compile(glVertexShader, vert)
	if err != nil {
		return 0, fmt.Errorf("vértices: %w", err)
	}
	defer gl.DeleteShader(vs)
	fs, err := compile(glFragmentShader, frag)
	if err != nil {
		return 0, fmt.Errorf("píxeles: %w", err)
	}
	defer gl.DeleteShader(fs)
	p := gl.CreateProgram()
	gl.AttachShader(p, vs)
	gl.AttachShader(p, fs)
	gl.BindAttribLocation(p, 0, cstr("a_Position"))
	gl.BindAttribLocation(p, 1, cstr("a_TexCoord"))
	gl.BindAttribLocation(p, 2, cstr("a_Color"))    // partículas
	gl.BindAttribLocation(p, 3, cstr("a_Normal"))   // modelos 3D
	gl.BindAttribLocation(p, 3, cstr("a_Tangents")) // partículas que deforman lo de detrás
	gl.LinkProgram(p)
	var ok int32
	gl.GetProgramiv(p, glLinkStatus, &ok)
	if ok == 0 {
		log := make([]byte, 4096)
		var l int32
		gl.GetProgramInfoLog(p, int32(len(log)), &l, &log[0])
		gl.DeleteProgram(p)
		return 0, errors.New(strings.TrimSpace(string(log[:l])))
	}
	return p, nil
}

// basicVert/basicFrag dibujan una textura (o un color) con una matriz y una transformación de coordenadas de
// textura: v = u_T + a.x·u_R.xy + a.y·u_R.zw (sirve para recortes, fotogramas de sprites y copiar la escena).
const basicVert = `#version 130
attribute vec3 a_Position;
attribute vec2 a_TexCoord;
uniform mat4 u_MVP;
uniform vec2 u_T;
uniform vec4 u_R;
varying vec2 v_UV;
void main() {
	gl_Position = u_MVP * vec4(a_Position, 1.0);
	v_UV = u_T + a_TexCoord.x * u_R.xy + a_TexCoord.y * u_R.zw;
}
`

const basicFrag = `#version 130
uniform sampler2D u_Tex;
uniform vec4 u_Color;
uniform float u_Solid;
varying vec2 v_UV;
void main() {
	vec4 c = mix(texture2D(u_Tex, v_UV), vec4(1.0), u_Solid);
	gl_FragColor = c * u_Color;
}
`

// ── Texturas de la escena ───────────────────────────────────────────────────

type texture struct {
	gl       *glTex
	res      [4]float32 // ancho y alto de la textura, ancho y alto de la imagen dentro
	frames   []wepkg.Frame
	total    float64 // duración de la animación (hojas de sprites)
	channels int     // 1 (R8) y 2 (RG88): máscaras; las partículas las leen como opacidad
}

// uv da la parte de la textura que se ve en el segundo t: origen y ejes (ver basicVert).
func (t *texture) uv(at float64) (tx, ty float32, r [4]float32) {
	if len(t.frames) == 0 || t.total <= 0 {
		return 0, 0, [4]float32{t.res[2] / t.res[0], 0, 0, t.res[3] / t.res[1]}
	}
	at = math.Mod(at, t.total)
	f := t.frames[len(t.frames)-1]
	for _, fr := range t.frames {
		if at < float64(fr.Seconds) {
			f = fr
			break
		}
		at -= float64(fr.Seconds)
	}
	w, h := t.res[0], t.res[1]
	return f.X / w, f.Y / h, [4]float32{f.Width / w, f.WidthY / h, f.HeightX / w, f.Height / h}
}

// ── Dibujado ────────────────────────────────────────────────────────────────

type renderer struct {
	animated  map[unsafe.Pointer]prop // valores de efectos animados con fotogramas clave, ya leídos
	meshes    map[*meshDef]*gpuMesh   // mallas de los modelos 3D ya subidas a la gráfica
	modelProg *program
	s         *Scene
	w, h      int
	k         float64            // píxeles de salida por unidad de la escena
	frame     *target            // la escena
	hdr       bool               // los búferes son de coma flotante (escenas con «hdr»)
	snapshot  *target            // copia de la escena para las capas de composición
	pool      map[string]*pooled // búferes de trabajo por nombre y tamaño
	frameNo   int                // fotogramas dibujados (para soltar los búferes que ya no se usan)
	textures  map[string]*texture
	puppets   map[*puppetDef]*gpuPuppet // mallas de las marionetas ya subidas
	mediaTex  map[string]*texture       // las portadas de lo que suena ($mediaThumbnail…), con su número de cambio
	mediaSeq  uint64
	videos    map[string]*videoTex // texturas con un vídeo dentro
	live      bool                 // se dibuja en vivo (no se espera a lo que va lento, como los vídeos)
	sources   map[string]*source
	programs  map[string]*program
	broken    map[string]bool
	basic     *program
	white     *texture
	time      float64
	fps       float64
	// partículas
	sims         map[*object][]*particleSim
	particleProg *program
	refractProg  *program
	verts        []float32
	ptans        []float32 // por vértice de partícula: sus ejes en pantalla (para la refracción)
	// modos de mezcla de color (uno por modo; nil = no se pudo)
	blends map[int]*program
	// textos
	fontSet *fontSet
	glyphs  map[glyphKey]*glyph
	texts   map[*object]*textCache
	// scripts
	scripts   *scripting
	noScripts bool
	cursor    [2]float64 // el ratón (0-1, desde arriba a la izquierda)
	mouseLive bool       // hay ratón de verdad (en vivo): las partículas que lo siguen van con él
	ptr       Pointer    // el ratón de este fotograma (botón y si está sobre el escritorio; ver Pointer)
	cursorWas [2]float64 // donde estaba en el fotograma anterior (para los efectos que siguen su movimiento)
	eased     [2]float64 // el ratón suavizado con el retardo del paralaje (0-1)
	easedAt   float64    // segundo de la escena en que se suavizó por última vez
	cam       camera     // la cámara que sigue al ratón (camera.go)
	// sonido: el de este fotograma (nil = silencio), pedido la primera vez que algo lo usa (ver levels)
	sound   *audio.Levels
	soundAt int
}

func newRenderer(s *Scene, w, h int, fps float64) (*renderer, error) {
	r := &renderer{s: s, w: w, h: h, fps: fps, k: math.Max(float64(w)/s.Width, float64(h)/s.Height) * cmp.Or(s.zoom, 1),
		pool: map[string]*pooled{}, textures: map[string]*texture{}, videos: map[string]*videoTex{}, sources: map[string]*source{},
		animated: map[unsafe.Pointer]prop{}, meshes: map[*meshDef]*gpuMesh{}, puppets: map[*puppetDef]*gpuPuppet{}, programs: map[string]*program{}, broken: map[string]bool{}, sims: map[*object][]*particleSim{}, blends: map[int]*program{},
		cursor: [2]float64{0.5, 0.5}, cursorWas: [2]float64{0.5, 0.5}, eased: [2]float64{0.5, 0.5}}
	id, err := link(basicVert, basicFrag)
	if err != nil {
		return nil, fmt.Errorf("shader básico: %w", err)
	}
	r.basic = &program{id: id, loc: map[string]int32{}}
	r.white = &texture{gl: upload([]byte{255, 255, 255, 255}, 1, 1, 4, true, false, false), res: [4]float32{1, 1, 1, 1}}
	r.hdr = s.hdr
	if r.frame, err = newTargetOf(w, h, r.hdr); err != nil {
		return nil, err
	}
	if r.snapshot, err = newTargetOf(w, h, r.hdr); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *renderer) free() {
	r.stopSounds()
	r.freePuppets()
	for _, v := range r.videos {
		v.close()
	}
	for _, p := range r.pool {
		p.t.free()
	}
	for _, t := range r.textures {
		if t != nil {
			t.gl.free()
		}
	}
	for _, t := range r.mediaTex {
		if t != nil {
			t.gl.free()
		}
	}
	for _, p := range r.programs {
		if p != nil {
			gl.DeleteProgram(p.id)
		}
	}
	if r.particleProg != nil {
		gl.DeleteProgram(r.particleProg.id)
	}
	if r.refractProg != nil {
		gl.DeleteProgram(r.refractProg.id)
	}
	r.freeModels()
	for _, c := range r.texts {
		c.tex.gl.free()
	}
	if r.fontSet != nil {
		r.fontSet.free()
	}
	r.white.gl.free()
	r.frame.free()
	r.snapshot.free()
	gl.DeleteProgram(r.basic.id)
}

// buffer da un búfer de trabajo con nombre y tamaño (se reutiliza entre capas y fotogramas).
func (r *renderer) buffer(name string, w, h int) (*target, error) {
	key := name + "@" + strconv.Itoa(w) + "x" + strconv.Itoa(h)
	if p, ok := r.pool[key]; ok {
		p.used = r.frameNo
		return p.t, nil
	}
	t, err := newTargetOf(w, h, r.hdr)
	if err != nil {
		return nil, err
	}
	r.pool[key] = &pooled{t: t, used: r.frameNo}
	return t, nil
}

// pooled es un búfer de trabajo y el último fotograma que lo usó.
type pooled struct {
	t    *target
	used int
}

// dropUnused suelta los búferes que no se usaron ni en este fotograma ni en el anterior. Las capas que cambian de
// tamaño (escalas animadas, giros, scripts que siguen al ratón) piden un tamaño nuevo en cada fotograma: sin esto se
// acumulaban sin fin (gigas de memoria de la gráfica tras un rato en vivo).
func (r *renderer) dropUnused() {
	for k, p := range r.pool {
		if p.used < r.frameNo-1 {
			p.t.free()
			delete(r.pool, k)
		}
	}
}

// texture carga «util/noise», «masks/x» o «nombre» desde materials/<nombre>.tex. nil si no está.
func (r *renderer) texture(name, effect string) *texture {
	if strings.HasPrefix(name, "$media") {
		return r.mediaTexture(name, effect)
	}
	key := effect + "|" + name
	if t, ok := r.textures[key]; ok {
		if v := r.videos[key]; v != nil {
			v.update(r)
		}
		return t
	}
	r.textures[key] = nil
	data, err := r.s.assets.read("materials/"+name+".tex", effect)
	if err != nil {
		return nil
	}
	tx, err := wepkg.DecodeTex(data)
	if err != nil {
		return nil
	}
	if tx.Video() {
		v := r.openVideo(tx)
		if v == nil {
			r.s.missing("vídeos dentro de la escena (falta ffmpeg)")
			return nil
		}
		r.textures[key], r.videos[key] = v.tex, v
		v.update(r)
		return v.tex
	}
	pix, w, h, ch, err := tx.RGBA(0)
	if err != nil {
		return nil
	}
	t := &texture{gl: upload(pix, w, h, ch, tx.Interpolate(), tx.Clamp(), true), channels: ch}
	tw, th := float32(tx.TexWidth), float32(tx.TexHeight)
	if tw <= 0 || th <= 0 || len(tx.Frames) > 0 || tx.FileFormat >= 0 && (int(tw) != w || int(th) != h) {
		// hojas de sprites (la cabecera dice el tamaño de un fotograma y la imagen es la hoja entera) e
		// imágenes incrustadas (PNG/JPG) de otro tamaño que el declarado: se usa la imagen entera
		tw, th = float32(w), float32(h)
		t.res = [4]float32{tw, th, tw, th}
	} else {
		t.res = [4]float32{tw, th, float32(min(tx.ImageWidth, int(tw))), float32(min(tx.ImageHeight, int(th)))}
	}
	if t.res[2] <= 0 || t.res[3] <= 0 {
		t.res[2], t.res[3] = t.res[0], t.res[1]
	}
	t.frames = tx.Frames
	for _, f := range tx.Frames {
		t.total += float64(f.Seconds)
	}
	r.textures[key] = t
	return t
}

// render dibuja la escena en el segundo t.
func (r *renderer) render(t float64) {
	r.time = t
	// el paralaje sigue al ratón con el retardo que eligió el autor
	if dt := t - r.easedAt; dt > 0 {
		k := 1 - math.Exp(-min(dt, 0.25)/max(r.s.parallax.delay, 0.01))
		r.eased[0] += (r.cursor[0] - r.eased[0]) * k
		r.eased[1] += (r.cursor[1] - r.eased[1]) * k
	}
	r.moveCamera(t - r.easedAt)
	r.easedAt = t
	r.frameNo++
	defer func() { r.cursorWas = r.cursor; r.dropUnused() }()
	if sc := r.scriptsOf(); sc != nil {
		sc.frame(t)
	}
	r.sounds(t)
	r.frame.bind()
	c := r.s.clear
	gl.ClearColor(float32(c[0]), float32(c[1]), float32(c[2]), 1)
	gl.Clear(glColorBufferBit)
	for _, o := range r.s.objects {
		if !o.visible || r.hidden(o) {
			continue
		}
		draw := r.drawObject
		switch o.kind {
		case "particle":
			draw = r.drawParticles
		case "model":
			draw = r.drawModel
		}
		if err := draw(o); err != nil {
			r.s.missing("capas que no se pudieron dibujar")
			r.s.problems = append(r.s.problems, o.name+": "+err.Error())
		}
	}
	r.bloom()
}

// hidden dice si la capa o alguna de sus capas padre es invisible por su opacidad o su escala.
func (r *renderer) hidden(o *object) bool {
	if o.kind == "particle" {
		return false
	}
	if o.size == [2]float64{} && o.kind == "image" && o.textureName != "" && !strings.HasPrefix(o.textureName, "_rt_") {
		// sin tamaño (capas que crea un script con un modelo «autosize»): el de su imagen, como Wallpaper Engine
		if t := r.texture(authorTexture(o.textureName), ""); t != nil {
			o.size = [2]float64{float64(t.res[2]), float64(t.res[3])}
		}
	}
	return o.alpha.at(r.time)[0] <= 0.001 || o.size[0] <= 0 || o.size[1] <= 0
}

// affine es una transformación 2D: x' = a·x + b·y + c, y' = d·x + e·y + f.
type affine [6]float64

func (m affine) mul(n affine) affine {
	return affine{
		m[0]*n[0] + m[1]*n[3], m[0]*n[1] + m[1]*n[4], m[0]*n[2] + m[1]*n[5] + m[2],
		m[3]*n[0] + m[4]*n[3], m[3]*n[1] + m[4]*n[4], m[3]*n[2] + m[4]*n[5] + m[5],
	}
}

func (m affine) apply(x, y float64) (float64, float64) {
	return m[0]*x + m[1]*y + m[2], m[3]*x + m[4]*y + m[5]
}

// parallaxed desplaza la posición de una capa con el paralaje de cámara: al contrario que el ratón (la cámara lo
// sigue), más cuanto más «cerca» está la capa. Con el ratón en un borde de la pantalla la capa se mueve
// profundidad × cantidad × influencia del ratón × media escena: así encajan las escenas más altas que la pantalla
// (Yoimiya, 3840×5120 con profundidad 2,3, llega justo arriba y abajo) y los márgenes que dejan los autores en las
// capas (Yixuan: 6 px a la izquierda para 6 px de paralaje).
func (r *renderer) parallaxed(o *object, x, y float64) (float64, float64) {
	if pa := r.s.parallax; pa.on && o.parent == 0 && (o.depth[0] != 0 || o.depth[1] != 0) {
		k := pa.amount * pa.mouse
		x -= (r.eased[0] - 0.5) * o.depth[0] * k * r.s.Width
		y += (r.eased[1] - 0.5) * o.depth[1] * k * r.s.Height
	}
	return x, y
}

// world es la posición de la capa en la escena (con las de sus padres).
func (r *renderer) world(o *object, depth int) affine {
	p, s, a := o.origin.at(r.time), o.scale.at(r.time), o.angles.at(r.time)
	px, py := r.parallaxed(o, p[0], p[1])
	// giro en 3D (x, luego y, luego z) visto de frente: lo que se ve de una capa inclinada sin perspectiva
	sx, cx := math.Sincos(a[0])
	sy, cy := math.Sincos(a[1])
	sz, cz := math.Sincos(a[2])
	m := affine{cz * cy * s[0], (cz*sy*sx - sz*cx) * s[1], px, sz * cy * s[0], (sz*sy*sx + cz*cx) * s[1], py}
	if parent, ok := r.s.byID[o.parent]; ok && o.parent != 0 && parent != o && depth < 16 {
		if bone, ok := r.attachedTo(parent, o.attachment); ok { // enganchada a un hueso: lo sigue
			m = parent.quad().mul(affine{2 / parent.size[0], 0, 0, 0, -2 / parent.size[1], 0}).mul(bone).mul(m)
		}
		m = r.world(parent, depth+1).mul(m)
	}
	return m
}

// quad lleva el rectángulo unidad (−1…1, v = 0 arriba) al tamaño de la capa, según su alineación.
func (o *object) quad() affine {
	w, h := o.size[0]/2, o.size[1]/2
	dx, dy := 0.0, 0.0
	a := o.alignment
	switch {
	case strings.Contains(a, "left"):
		dx = w
	case strings.Contains(a, "right"):
		dx = -w
	}
	switch {
	case strings.HasPrefix(a, "top"):
		dy = -h
	case strings.HasPrefix(a, "bottom"):
		dy = h
	}
	return affine{w, 0, dx, 0, -h, dy}
}

// cursorWorld es el ratón en las coordenadas de la escena (x a la derecha, y hacia arriba, desde abajo a la
// izquierda): la inversa de projection, que recorta lo que no cabe si la pantalla tiene otra forma que la escena (y lo
// que deja fuera la cámara que sigue al ratón).
func (r *renderer) cursorWorld() (x, y float64) {
	k, cx, cy := r.view()
	return cx + (r.cursor[0]-0.5)*float64(r.w)/k, cy - (r.cursor[1]-0.5)*float64(r.h)/k
}

// inverse da la transformación contraria (false si aplasta el plano).
func (m affine) inverse() (affine, bool) {
	det := m[0]*m[4] - m[1]*m[3]
	if math.Abs(det) < 1e-12 {
		return affine{}, false
	}
	a, b, d, e := m[4]/det, -m[1]/det, -m[3]/det, m[0]/det
	return affine{a, b, -(a*m[2] + b*m[5]), d, e, -(d*m[2] + e*m[5])}, true
}

// projection lleva la escena (y hacia arriba) al búfer de salida, cubriéndolo entero como hace Wallpaper Engine.
func (r *renderer) projection() affine {
	k, cx, cy := r.view()
	sx, sy := 2*k/float64(r.w), 2*k/float64(r.h)
	return affine{sx, 0, -sx * cx, 0, -sy, sy * cy}
}

func mat4(m affine) [16]float32 {
	return [16]float32{
		float32(m[0]), float32(m[3]), 0, 0,
		float32(m[1]), float32(m[4]), 0, 0,
		0, 0, 1, 0,
		float32(m[2]), float32(m[5]), 0, 1,
	}
}

var identity = mat4(affine{1, 0, 0, 0, 1, 0})

// useBasic prepara el shader básico.
func (r *renderer) useBasic(mvp [16]float32, tx, ty float32, rot [4]float32, color [4]float32, tex *glTex, solid bool) {
	p := r.basic
	gl.UseProgram(p.id)
	gl.UniformMatrix4fv(p.location("u_MVP"), 1, 0, &mvp[0])
	gl.Uniform2f(p.location("u_T"), tx, ty)
	gl.Uniform4f(p.location("u_R"), rot[0], rot[1], rot[2], rot[3])
	gl.Uniform4f(p.location("u_Color"), color[0], color[1], color[2], color[3])
	s := float32(0)
	if solid {
		s = 1
	}
	gl.Uniform1f(p.location("u_Solid"), s)
	gl.ActiveTexture(glTexture0)
	if tex == nil {
		tex = r.white.gl
	}
	gl.BindTexture(glTexture2D, tex.id)
	gl.Uniform1i(p.location("u_Tex"), 0)
}

func (r *renderer) drawObject(o *object) error {
	if o.kind == "text" {
		r.fitText(o)
	}
	world := r.world(o, 0)
	full := r.projection().mul(world).mul(o.quad())
	// tamaño en píxeles de la capa ya colocada (sin girar; con la cámara, ampliada: así se ve nítida)
	k, _, _ := r.view()
	pw := math.Hypot(world[0], world[3]) * o.size[0] * k
	ph := math.Hypot(world[1], world[4]) * o.size[1] * k
	if pw < 1 || ph < 1 {
		return nil
	}
	if f := 4096 / math.Max(pw, ph); f < 1 {
		pw, ph = pw*f, ph*f
	}
	w, h := int(math.Ceil(pw)), int(math.Ceil(ph))
	a, err := r.buffer("capaA", w, h)
	if err != nil {
		return err
	}
	b, err := r.buffer("capaB", w, h)
	if err != nil {
		return err
	}

	// 1. la imagen de la capa en su búfer
	a.bind()
	gl.ClearColor(0, 0, 0, 0)
	gl.Clear(glColorBufferBit)
	gl.Disable(glBlend)
	needSnapshot := o.kind == "fullscreen" || o.kind == "compose" || strings.HasPrefix(o.textureName, "_rt_")
	if needSnapshot || r.wantsFrameBuffer(o) {
		r.takeSnapshot()
		a.bind()
	}
	switch {
	case o.kind == "solid":
		c := o.solidColor
		r.useBasic(identity, 0, 0, [4]float32{1, 0, 0, 1}, [4]float32{float32(c[0]), float32(c[1]), float32(c[2]), 1}, nil, true)
		drawQuad()
	case o.shape: // transparente: lo dibujan sus efectos
	case needSnapshot:
		// la parte de la escena que hay debajo de la capa
		corner := func(x, y float64) (float32, float32) {
			cx, cy := full.apply(x, y)
			return float32((cx + 1) / 2), float32((cy + 1) / 2)
		}
		x0, y0 := corner(-1, -1)
		x1, y1 := corner(1, -1)
		x2, y2 := corner(-1, 1)
		r.useBasic(identity, x0, y0, [4]float32{x1 - x0, y1 - y0, x2 - x0, y2 - y0}, [4]float32{1, 1, 1, 1}, r.snapshot.tex, false)
		drawQuad()
	case o.kind == "text":
		tex := r.textTexture(o, w, h)
		r.useBasic(identity, 0, 0, [4]float32{1, 0, 0, 1}, [4]float32{1, 1, 1, 1}, tex.gl, false)
		drawQuad()
	default:
		tex := r.texture(o.textureName, "")
		if tex == nil {
			r.s.missing("capas con archivos que faltan")
			return nil
		}
		tx, ty, rot := tex.uv(r.time)
		r.useBasic(identity, tx, ty, rot, [4]float32{1, 1, 1, 1}, tex.gl, false)
		drawQuad()
	}

	// 2. los efectos, uno tras otro
	prev, out := a, b
	for _, e := range o.effects {
		if r.broken[e.file] || !e.on() {
			continue
		}
		wrote, err := r.applyEffect(e, prev, out, w, h)
		if err != nil {
			r.broken[e.file] = true
			r.s.missing("el efecto «" + e.name + "»")
			r.s.problems = append(r.s.problems, e.file+": "+err.Error())
			continue
		}
		if wrote {
			prev, out = out, prev
		}
	}

	// 3. la capa sobre la escena
	r.frame.bind()
	gl.Enable(glBlend)
	col, br, al := o.color.at(r.time), o.brightness.at(r.time)[0], o.alpha.at(r.time)[0]
	color := [4]float32{float32(col[0] * br), float32(col[1] * br), float32(col[2] * br), float32(al)}
	switch {
	case o.shape:
		// los rayos de luz de una capa de forma (DIRECTDRAW) salen con su opacidad ya puesta en el color (el modo 31,
		// «añadir», sobre nada): son luz que se suma a la escena, como el mismo efecto sobre una imagen
		gl.BlendFuncSeparate(glOne, glOne, glZero, glOne)
		color = [4]float32{color[0] * float32(al), color[1] * float32(al), color[2] * float32(al), float32(al)}
	case o.material != nil && o.material.Blending == "additive":
		gl.BlendFuncSeparate(glSrcAlpha, glOne, glZero, glOne)
	default:
		gl.BlendFuncSeparate(glSrcAlpha, glOneMinusSrcAlpha, glOne, glOneMinusSrcAlpha)
	}
	if o.kind == "solid" {
		color = [4]float32{1, 1, 1, float32(al)}
	}
	if o.blend != 0 {
		if p := r.blendProgram(o.blend); p != nil {
			// como genericimage2 con BLENDMODE: se mezcla con la escena de debajo (una copia) y se escribe sin más
			gl.Disable(glBlend)
			r.takeSnapshot()
			r.frame.bind()
			mvp := mat4(full)
			gl.UseProgram(p.id)
			gl.UniformMatrix4fv(p.location("u_MVP"), 1, 0, &mvp[0])
			gl.Uniform4f(p.location("u_Color"), color[0], color[1], color[2], color[3])
			gl.ActiveTexture(glTexture0)
			gl.BindTexture(glTexture2D, prev.tex.id)
			gl.Uniform1i(p.location("u_Tex"), 0)
			gl.ActiveTexture(glTexture0 + 1)
			gl.BindTexture(glTexture2D, r.snapshot.tex.id)
			gl.Uniform1i(p.location("u_Screen"), 1)
			if o.puppet != nil {
				r.drawPuppet(o)
			} else {
				drawQuad()
			}
			gl.ActiveTexture(glTexture0)
			return nil
		}
	}
	r.useBasic(mat4(full), 0, 0, [4]float32{1, 0, 0, 1}, color, prev.tex, false)
	if o.puppet != nil {
		r.drawPuppet(o)
	} else {
		drawQuad()
	}
	gl.Disable(glBlend)
	return nil
}

// blendVert/blendFrag mezclan una capa con la escena de debajo con un modo de color (multiplicar, trama…). Las fórmulas
// son las de la instalación de Wallpaper Engine del usuario (shaders/common_blending.h), como en sus escenas.
const blendVert = `attribute vec3 a_Position;
attribute vec2 a_TexCoord;
uniform mat4 u_MVP;
varying vec2 v_UV;
varying vec2 v_Screen;
void main() {
	gl_Position = u_MVP * vec4(a_Position, 1.0);
	v_UV = a_TexCoord;
	v_Screen = gl_Position.xy / gl_Position.w * 0.5 + 0.5;
}
`

const blendFrag = `
uniform sampler2D u_Tex;
uniform sampler2D u_Screen;
uniform vec4 u_Color;
varying vec2 v_UV;
varying vec2 v_Screen;
void main() {
	vec4 c = texture2D(u_Tex, v_UV) * u_Color;
	vec4 s = texture2D(u_Screen, v_Screen);
	gl_FragColor = vec4(ApplyBlending(BLENDMODE, s.rgb, c.rgb, c.a), s.a);
}
`

// blendProgram es el programa de ese modo de mezcla (nil si no se pudo armar: la capa se pone normal y se avisa).
func (r *renderer) blendProgram(mode int) *program {
	if p, ok := r.blends[mode]; ok {
		return p
	}
	r.blends[mode] = nil
	src, err := r.source("common_blending.h", "")
	if err == nil {
		var id uint32
		defs := fmt.Sprintf("#define BLENDMODE %d\n", mode)
		if id, err = link(header+blendVert, header+defs+overloads+src.text+blendFrag); err == nil {
			r.blends[mode] = &program{id: id, loc: map[string]int32{}}
			return r.blends[mode]
		}
	}
	r.s.missing("modos de mezcla de color")
	r.s.problems = append(r.s.problems, fmt.Sprintf("modo de mezcla %d: %v", mode, err))
	return nil
}

// wantsFrameBuffer dice si algún efecto de la capa lee la escena (_rt_FullFrameBuffer).
func (r *renderer) wantsFrameBuffer(o *object) bool {
	for _, e := range o.effects {
		if !e.on() {
			continue
		}
		for _, m := range e.def.materials {
			if m == nil {
				continue
			}
			for _, t := range m.Textures {
				if t != nil && strings.HasPrefix(*t, "_rt_Full") {
					return true
				}
			}
		}
	}
	return false
}

func (r *renderer) takeSnapshot() {
	r.snapshot.bind()
	gl.Disable(glBlend)
	r.useBasic(identity, 0, 0, [4]float32{1, 0, 0, 1}, [4]float32{1, 1, 1, 1}, r.frame.tex, false)
	drawQuad()
}

// source carga (una vez) un shader.
func (r *renderer) source(name, effect string) (*source, error) {
	key := effect + "|" + name
	if s, ok := r.sources[key]; ok {
		if s == nil {
			return nil, errors.New("shader roto")
		}
		return s, nil
	}
	s, err := loadSource(r.s.assets, name, effect)
	r.sources[key] = s
	return s, err
}

// applyEffect dibuja las pasadas de un efecto. Devuelve si la última escribió en out.
func (r *renderer) applyEffect(e *effectUse, in, out *target, w, h int) (bool, error) {
	fbos := map[string]*target{}
	for _, f := range e.def.FBOs {
		scale := math.Max(f.Scale, 1)
		t, err := r.buffer(f.Name, max(1, int(float64(w)/scale)), max(1, int(float64(h)/scale)))
		if err != nil {
			return false, err
		}
		fbos[f.Name] = t
	}
	wrote := false
	k := -1 // las pasadas con material (las de la escena cuentan solo esas)
	for i, p := range e.def.Passes {
		mat := e.def.materials[i]
		if mat == nil { // «copy»: un búfer a otro (p. ej. lo acumulado para el fotograma siguiente)
			src, dst := fbos[p.Source], fbos[p.Target]
			if p.Source == "previous" {
				src = in
			}
			if src != nil && dst != nil && src != dst {
				dst.bind()
				gl.Disable(glBlend)
				r.useBasic(identity, 0, 0, [4]float32{1, 0, 0, 1}, [4]float32{1, 1, 1, 1}, src.tex, false)
				drawQuad()
			}
			continue
		}
		k++
		var vals passValues
		if k < len(e.passes) {
			vals = e.passes[k]
		}
		vs, err := r.source(mat.Shader+".vert", e.name)
		if err != nil {
			return false, err
		}
		fs, err := r.source(mat.Shader+".frag", e.name)
		if err != nil {
			return false, err
		}

		// texturas de cada ranura: el material, lo que puso el autor y los valores por defecto del shader
		var names [8]string
		for j := range names {
			if j < len(mat.Textures) && mat.Textures[j] != nil {
				names[j] = *mat.Textures[j]
			}
			if j < len(vals.Textures) && vals.Textures[j] != nil {
				names[j] = *vals.Textures[j]
			}
		}
		combos := map[string]int{}
		for _, src := range []*source{vs, fs} {
			for k, v := range src.combos {
				combos[k] = v
			}
		}
		for _, src := range []*source{vs, fs} {
			for _, u := range src.uniforms {
				n, ok := samplerIndex(u.Name)
				if !ok || n >= len(names) {
					continue
				}
				if u.Combo != "" && names[n] != "" {
					combos[u.Combo] = 1
				}
				if names[n] == "" {
					if d, ok := u.Default.(string); ok && d != "" {
						names[n] = d
					}
				}
			}
		}
		for _, m := range []map[string]any{mat.Combos, vals.Combos} {
			for k, v := range m {
				combos[strings.ToUpper(k)] = int(number(v))
			}
		}
		if e.direct {
			combos["DIRECTDRAW"] = 1
		}
		if len(p.Bind) == 0 && names[0] == "" {
			names[0] = "previous"
		}
		for _, b := range p.Bind {
			if b.Index >= 0 && b.Index < len(names) {
				names[b.Index] = b.Name
			}
		}

		prog, err := r.program(mat.Shader, e.name, vs, fs, combos)
		if err != nil {
			return false, err
		}

		dest := out
		if p.Target != "" {
			if t, ok := fbos[p.Target]; ok {
				dest = t
			}
		}
		dest.bind()
		gl.Disable(glBlend)
		gl.ClearColor(0, 0, 0, 0)
		gl.Clear(glColorBufferBit)
		gl.UseProgram(prog.id)

		// primero se cargan todas (subir una textura cambia la de la unidad activa) y luego se enlazan
		var res [8][4]float32
		var texs [8]*glTex
		for j, name := range names {
			switch {
			case name == "":
				continue
			case name == "previous":
				texs[j] = in.tex
			case fbos[name] != nil:
				texs[j] = fbos[name].tex
			case strings.HasPrefix(name, "_rt_"):
				texs[j] = r.snapshot.tex
			default:
				if t := r.texture(name, e.name); t != nil {
					texs[j], res[j] = t.gl, t.res
				} else {
					texs[j] = r.white.gl
				}
			}
			if res[j] == [4]float32{} {
				res[j] = [4]float32{float32(texs[j].width), float32(texs[j].height), float32(texs[j].width), float32(texs[j].height)}
			}
		}
		dest.bind()
		gl.UseProgram(prog.id)
		for j, tex := range texs {
			if tex == nil {
				continue
			}
			gl.ActiveTexture(glTexture0 + uint32(j))
			gl.BindTexture(glTexture2D, tex.id)
			if l := prog.location("g_Texture" + strconv.Itoa(j)); l >= 0 {
				gl.Uniform1i(l, int32(j))
			}
		}
		r.setUniforms(prog, vals, mat, res, float32(dest.tex.width), float32(dest.tex.height))
		drawQuad()
		gl.ActiveTexture(glTexture0)
		if dest == out {
			wrote = true
		}
	}
	return wrote, nil
}

func samplerIndex(name string) (int, bool) {
	rest, ok := strings.CutPrefix(name, "g_Texture")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil && n >= 0
}

// program compila (una vez por combinación de combos) los shaders de una pasada.
func (r *renderer) program(shader, effect string, vs, fs *source, combos map[string]int) (*program, error) {
	var key strings.Builder
	key.WriteString(effect + "|" + shader)
	for _, k := range sortedKeys(combos) {
		fmt.Fprintf(&key, "|%s=%d", k, combos[k])
	}
	if p, ok := r.programs[key.String()]; ok {
		if p == nil {
			return nil, errors.New("shader roto")
		}
		return p, nil
	}
	vsrc, fsrc := vs.build(combos), fs.build(combos)
	id, err := link(vsrc, fsrc)
	if err != nil {
		// Lo que HLSL perdona y GLSL no: se reescribe y se prueba otra vez (con GLSL 4.00 si la gráfica lo tiene).
		vary := varyingTypes(vsrc)
		var relaxed error
		for _, v400 := range []bool{true, false} {
			rid, rerr := link(relaxShader(vsrc, false, nil, v400), relaxShader(fsrc, true, vary, v400))
			if rerr == nil {
				id, err = rid, nil
				break
			}
			if relaxed == nil {
				relaxed = rerr
			}
		}
		if err != nil {
			err = fmt.Errorf("%w\ncon los arreglos de HLSL: %v", err, relaxed)
		}
	}
	if err != nil {
		r.programs[key.String()] = nil
		return nil, fmt.Errorf("%s: %w", shader, err)
	}
	p := &program{id: id, loc: map[string]int32{}, uniforms: map[string]uniform{}}
	for _, src := range []*source{vs, fs} {
		for k, u := range src.uniforms {
			p.uniforms[k] = u
		}
	}
	r.programs[key.String()] = p
	return p, nil
}

// setUniforms da valor a las variables del shader: las internas de Wallpaper Engine y las que ajustó el autor.
func (r *renderer) setUniforms(p *program, vals passValues, mat *material, res [8][4]float32, w, h float32) {
	for name, u := range p.uniforms {
		l := p.location(name)
		if l < 0 || strings.HasPrefix(u.Type, "sampler") {
			continue
		}
		var v []float64
		switch {
		case name == "g_Time":
			v = []float64{r.time}
		case name == "g_Frametime":
			v = []float64{1 / r.fps}
		case name == "g_Screen":
			v = []float64{float64(r.w), float64(r.h), float64(r.w) / float64(r.h)}
		case name == "g_PointerPosition":
			v = r.cursor[:]
		case name == "g_PointerPositionLast":
			v = r.cursorWas[:]
		case name == "g_ParallaxPosition":
			v = r.eased[:]
		case strings.HasPrefix(name, "g_AudioSpectrum"):
			// g_AudioSpectrum16Left, …32Right, …64Left: un arreglo de floats
			band := r.spectrum(name)
			gl.Uniform1fv(l, int32(len(band)), &band[0])
			continue
		case name == "g_TextureReductionScale":
			v = []float64{1}
		case name == "g_TexelSize":
			v = []float64{1 / float64(w), 1 / float64(h)}
		case name == "g_TexelSizeHalf":
			v = []float64{0.5 / float64(w), 0.5 / float64(h)}
		case name == "g_Texture0Rotation":
			v = []float64{1, 0, 0, 1}
		case strings.HasPrefix(name, "g_Texture") && strings.HasSuffix(name, "Resolution"):
			n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "g_Texture"), "Resolution"))
			if err == nil && n >= 0 && n < len(res) {
				rr := res[n]
				v = []float64{float64(rr[0]), float64(rr[1]), float64(rr[2]), float64(rr[3])}
			}
		case u.Type == "mat4":
			gl.UniformMatrix4fv(l, 1, 0, &identity[0])
			continue
		case u.Material != "":
			if c, ok := vals.Constants[u.Material]; ok {
				v = r.constant(c)
			} else if c, ok := mat.Constants[u.Material]; ok {
				v = r.constant(c)
			} else {
				v = floats(u.Default)
			}
		default:
			v = floats(u.Default)
		}
		if len(v) == 0 {
			continue
		}
		setUniform(l, u.Type, v)
	}
}

// silence son las bandas cuando no suena nada (o no se escucha).
var silence [64]float32

// spectrum da las bandas que pide un uniform g_AudioSpectrum<n><Left|Right>.
func (r *renderer) spectrum(name string) []float32 {
	rest := strings.TrimPrefix(name, "g_AudioSpectrum")
	n, _ := strconv.Atoi(strings.TrimRight(rest, "LeftRigh"))
	n = audio.Resolutions[audio.Band(n)]
	lv := r.levels()
	if lv == nil {
		return silence[:n]
	}
	if strings.HasSuffix(rest, "Right") {
		return lv.Right[audio.Band(n)]
	}
	return lv.Left[audio.Band(n)]
}

// levels da lo que suena en este fotograma (nil: silencio). Solo se escucha si algo de la escena lo usa: el
// analizador empieza a capturar con la primera llamada y lo deja si pasan unos segundos sin ninguna.
func (r *renderer) levels() *audio.Levels {
	if r.soundAt != r.frameNo {
		r.soundAt, r.sound = r.frameNo, nil
		if r.s.Sound != nil {
			r.sound = r.s.Sound.Levels()
		}
	}
	return r.sound
}

// constant da el valor de un ajuste de efecto en este momento (puede estar animado con fotogramas clave).
func (r *renderer) constant(c any) []float64 {
	if p := r.constantProp(c); p != nil {
		return p.at(r.time)
	}
	return floats(c)
}

// constantProp da la propiedad animada de un ajuste de efecto con fotogramas clave (nil si no está animado).
func (r *renderer) constantProp(c any) *prop {
	m, ok := c.(map[string]any)
	if !ok || m["animation"] == nil {
		return nil
	}
	key := reflect.ValueOf(m).UnsafePointer()
	p, ok := r.animated[key]
	if !ok {
		p = propOf(m, floats(m)...)
		r.animated[key] = p
	}
	return &p
}

func setUniform(l int32, typ string, v []float64) {
	at := func(i int) float32 {
		if i < len(v) {
			return float32(v[i])
		}
		return float32(v[len(v)-1])
	}
	switch typ {
	case "float":
		gl.Uniform1f(l, at(0))
	case "vec2":
		gl.Uniform2f(l, at(0), at(1))
	case "vec3":
		gl.Uniform3f(l, at(0), at(1), at(2))
	case "vec4":
		gl.Uniform4f(l, at(0), at(1), at(2), at(3))
	case "int", "bool":
		gl.Uniform1i(l, int32(v[0]))
	}
}
