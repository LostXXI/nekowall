// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

// SceneScript: los scripts de JavaScript que las escenas ponen en propiedades de sus capas (el texto de un reloj, la
// posición o la visibilidad de una capa…). Se ejecutan con goja. Las clases base (Vec2, Vec3, createScriptProperties…)
// y los módulos (WEMath, WEColor, WEVector) son los de la instalación de Wallpaper Engine del usuario, como los
// shaders: WLSelector no los distribuye.
//
// Cada script es un módulo con `export function update(value)` (y quizá `init`): en cada fotograma recibe el valor de
// su propiedad y devuelve el nuevo. Aquí cada módulo se envuelve en una función con su propio ámbito.

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dop251/goja"

	"github.com/LostXXI/wlselector/internal/audio"
)

// scriptDef es un script de una propiedad de una capa, tal como viene en la escena.
type scriptDef struct {
	obj   *object
	prop  string // text, origin, scale, angles, alpha, color, visible; "const": un valor de un efecto
	src   string
	props json.RawMessage // scriptproperties: los valores de sus opciones
	// valores de efectos (constantshadervalues)
	consts map[string]any
	key    string
	effect *effectUse // si va en un efecto (su visibilidad o uno de sus valores): es su thisObject
}

func (s *Scene) addScript(obj *object, prop string, raw json.RawMessage) {
	if !strings.Contains(string(raw), `"script"`) {
		return
	}
	var v struct {
		Script string          `json:"script"`
		Props  json.RawMessage `json:"scriptproperties"`
	}
	if json.Unmarshal(raw, &v) != nil || strings.TrimSpace(v.Script) == "" {
		return
	}
	s.scripts = append(s.scripts, &scriptDef{obj: obj, prop: prop, src: v.Script, props: v.Props})
}

type scripting struct {
	r        *renderer
	vm       *goja.Runtime
	runs     []*scriptRun
	layers   map[*object]*goja.Object
	modules  map[string]goja.Value
	vec2     goja.Value
	vec3     goja.Value
	engine   *goja.Object
	input    *goja.Object
	last     float64
	timers   []*timer
	nextID   int64
	logged   int
	current  *scriptRun // el script que se está ejecutando (para sus rutas)
	audio    []audioBuffers
	pointer  pointerState
	media    mediaSeen
	animRefs map[*goja.Object]*animLayer // las capas de animación que tienen los scripts
	// localStorage
	storage    map[string]goja.Value
	storeDirty bool
	storedAt   time.Time
}

// audioBuffers son los Float32Array que dio engine.registerAudioBuffers: se escriben en su memoria en cada fotograma.
type audioBuffers struct {
	band                 int // índice en audio.Resolutions
	left, right, average []byte
}

type scriptRun struct {
	def      *scriptDef
	update   goja.Callable
	exports  *goja.Object
	failed   bool // no arrancó, o falla sin parar: ya no se llama
	errors   int  // fallos seguidos de update
	reported bool
}

type timer struct {
	id       int64
	fn       goja.Callable
	at, each float64 // segundos de la escena; each > 0 = se repite
}

// scriptsOf arranca los scripts de la escena la primera vez (nil si no hay o no se pueden ejecutar).
func (r *renderer) scriptsOf() *scripting {
	if r.scripts != nil || len(r.s.scripts) == 0 || r.noScripts {
		return r.scripts
	}
	sc, err := newScripting(r)
	if err != nil {
		r.noScripts = true
		r.s.missing("scripts (SceneScript)")
		r.s.problems = append(r.s.problems, "scripts: "+err.Error())
		return nil
	}
	r.scripts = sc
	return sc
}

func newScripting(r *renderer) (*scripting, error) {
	base, err := r.s.assets.read("scripts/jsclasses/baseclasses.js", "")
	if err != nil {
		return nil, fmt.Errorf("faltan las clases de SceneScript de Wallpaper Engine (scripts/jsclasses)")
	}
	sc := &scripting{r: r, vm: goja.New(), layers: map[*object]*goja.Object{}, modules: map[string]goja.Value{}}
	vm := sc.vm
	if _, err := vm.RunScript("baseclasses.js", string(trimBOM(base))); err != nil {
		return nil, fmt.Errorf("clases de SceneScript: %w", err)
	}
	if sc.vec2, err = vm.RunString("Vec2"); err != nil {
		return nil, err
	}
	if sc.vec3, err = vm.RunString("Vec3"); err != nil {
		return nil, err
	}
	sc.globals()

	for _, d := range r.s.scripts {
		run := &scriptRun{def: d}
		sc.runs = append(sc.runs, run)
		if err := sc.start(run); err != nil {
			run.failed = true
			sc.problem(d, err)
		}
	}
	sc.mediaEvents()
	return sc, nil
}

func (sc *scripting) problem(d *scriptDef, err error) {
	// Solo se avisa si falla por algo que WLSelector aún no tiene (una función o un objeto de Wallpaper Engine que no
	// existe aquí). Los errores de la propia escena (una capa que el autor borró…) también fallan en Wallpaper Engine.
	msg := err.Error()
	if strings.Contains(msg, "has no member") || strings.Contains(msg, "is not defined") ||
		strings.Contains(msg, "is not a function") || strings.Contains(msg, "tardó demasiado") || strings.Contains(msg, "SyntaxError") {
		sc.r.s.missing("scripts que usan algo que WLSelector aún no tiene")
	}
	if len(sc.r.s.problems) < 200 {
		sc.r.s.problems = append(sc.r.s.problems, fmt.Sprintf("script de %s.%s: %v", d.obj.name, d.prop, err))
	}
}

// ── Lo que ven los scripts ──────────────────────────────────────────────────

func (sc *scripting) fn(f func(goja.FunctionCall) goja.Value) goja.Value { return sc.vm.ToValue(f) }

func (sc *scripting) newVec(c goja.Value, v ...float64) goja.Value {
	args := make([]goja.Value, len(v))
	for i, x := range v {
		args[i] = sc.vm.ToValue(x)
	}
	o, err := sc.vm.New(c, args...)
	if err != nil {
		return goja.Undefined()
	}
	return o
}

func (sc *scripting) globals() {
	vm, s := sc.vm, sc.r.s
	g := vm.GlobalObject()

	sc.engine = vm.NewObject()
	e := sc.engine
	e.Set("canvasSize", sc.newVec(sc.vec2, s.Width, s.Height))
	e.Set("screenResolution", sc.newVec(sc.vec2, float64(sc.r.w), float64(sc.r.h)))
	e.Set("userProperties", sc.userProperties())
	for name, v := range map[string]bool{"isDesktopDevice": true, "isMobileDevice": false, "isWallpaper": true,
		"isScreensaver": false, "isRunningInEditor": false, "isPortrait": s.Height > s.Width, "isLandscape": s.Width >= s.Height} {
		e.Set(name, sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue(v) }))
	}
	for i, n := range audio.Resolutions {
		e.Set(fmt.Sprintf("AUDIO_RESOLUTION_%d", n), audio.Resolutions[i])
	}
	e.Set("registerAudioBuffers", sc.fn(func(c goja.FunctionCall) goja.Value {
		// left, right y average: Float32Array de 16, 32 o 64 bandas (de graves a agudos), al día en cada fotograma
		b := audioBuffers{band: audio.Band(int(c.Argument(0).ToInteger()))}
		n := audio.Resolutions[b.band]
		ctor := vm.Get("Float32Array")
		array := func(mem *[]byte) goja.Value {
			*mem = make([]byte, 4*n)
			v, err := vm.New(ctor, vm.ToValue(vm.NewArrayBuffer(*mem)))
			if err != nil {
				panic(err)
			}
			return v
		}
		o := vm.NewObject()
		o.Set("left", array(&b.left))
		o.Set("right", array(&b.right))
		o.Set("average", array(&b.average))
		sc.audio = append(sc.audio, b)
		return o
	}))
	e.Set("setTimeout", sc.fn(func(c goja.FunctionCall) goja.Value { return sc.addTimer(c, false) }))
	e.Set("setInterval", sc.fn(func(c goja.FunctionCall) goja.Value { return sc.addTimer(c, true) }))
	clearT := sc.fn(func(c goja.FunctionCall) goja.Value {
		id := c.Argument(0).ToInteger()
		for i, t := range sc.timers {
			if t.id == id {
				sc.timers = append(sc.timers[:i], sc.timers[i+1:]...)
				break
			}
		}
		return goja.Undefined()
	})
	e.Set("clearTimeout", clearT)
	e.Set("clearInterval", clearT)
	e.Set("openUserShortcut", sc.fn(func(goja.FunctionCall) goja.Value { return goja.Undefined() }))
	g.Set("engine", e)
	g.Set("setTimeout", e.Get("setTimeout"))
	g.Set("setInterval", e.Get("setInterval"))
	g.Set("clearTimeout", clearT)
	g.Set("clearInterval", clearT)

	sc.input = vm.NewObject()
	sc.input.Set("cursorLeftDown", false)
	g.Set("input", sc.input)
	g.Set("shared", vm.NewObject())

	// localStorage: lo que guardan los scripts (dónde se arrastró algo, qué botón se pulsó…). Con s.Storage se
	// recuerda entre sesiones (ver storage.go).
	store := sc.loadStorage()
	ls := vm.NewObject()
	ls.Set("get", sc.fn(func(c goja.FunctionCall) goja.Value {
		if v, ok := store[c.Argument(0).String()]; ok {
			return v
		}
		return goja.Undefined()
	}))
	ls.Set("set", sc.fn(func(c goja.FunctionCall) goja.Value {
		store[c.Argument(0).String()] = c.Argument(1)
		sc.storeDirty = true
		return goja.Undefined()
	}))
	ls.Set("delete", sc.fn(func(c goja.FunctionCall) goja.Value {
		delete(store, c.Argument(0).String())
		sc.storeDirty = true
		return goja.Undefined()
	}))
	ls.Set("clear", sc.fn(func(goja.FunctionCall) goja.Value { clear(store); sc.storeDirty = true; return goja.Undefined() }))
	sc.storage = store
	ls.Set("LOCATION_GLOBAL", 0)
	ls.Set("LOCATION_SCREEN", 1)
	g.Set("localStorage", ls)

	console := vm.NewObject()
	log := sc.fn(func(c goja.FunctionCall) goja.Value {
		if sc.logged < 20 {
			sc.logged++
			parts := make([]string, len(c.Arguments))
			for i, a := range c.Arguments {
				parts[i] = a.String()
			}
			sc.r.s.problems = append(sc.r.s.problems, "console: "+strings.Join(parts, " "))
		}
		return goja.Undefined()
	})
	for _, n := range []string{"log", "info", "warn", "error", "debug"} {
		console.Set(n, log)
	}
	g.Set("console", console)

	scene := vm.NewObject()
	scene.Set("getLayer", sc.fn(func(c goja.FunctionCall) goja.Value {
		a := c.Argument(0)
		if n, ok := a.Export().(int64); ok {
			if n >= 0 && int(n) < len(s.objects) {
				return sc.layer(s.objects[n])
			}
			return goja.Null()
		}
		name := a.String()
		for _, list := range [][]*object{s.objects, s.others} {
			for _, o := range list {
				if o.name == name {
					return sc.layer(o)
				}
			}
		}
		return goja.Null()
	}))
	scene.Set("getLayerCount", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue(len(s.objects)) }))
	scene.Set("enumerateLayers", sc.fn(func(goja.FunctionCall) goja.Value {
		// todas, también las que no se dibujan (los reproductores buscan así sus canciones)
		out := make([]any, 0, len(s.objects)+len(s.others))
		for _, list := range [][]*object{s.objects, s.others} {
			for _, o := range list {
				out = append(out, sc.layer(o))
			}
		}
		return vm.ToValue(out)
	}))
	scene.Set("getLayerIndex", sc.fn(func(c goja.FunctionCall) goja.Value {
		for i, o := range s.objects {
			if l, ok := sc.layers[o]; ok && l == c.Argument(0) {
				return vm.ToValue(i)
			}
		}
		return vm.ToValue(-1)
	}))
	scene.Set("createLayer", sc.fn(func(c goja.FunctionCall) goja.Value { return sc.createLayer(c.Argument(0)) }))
	scene.Set("destroyLayer", sc.fn(func(c goja.FunctionCall) goja.Value {
		if o := sc.objectOf(c.Argument(0)); o != nil {
			s.objects = slices.DeleteFunc(s.objects, func(x *object) bool { return x == o })
		}
		return goja.Undefined()
	}))
	scene.Set("sortLayer", sc.fn(func(c goja.FunctionCall) goja.Value {
		o := sc.objectOf(c.Argument(0))
		i := int(c.Argument(1).ToInteger())
		if o == nil {
			return goja.Undefined()
		}
		s.objects = slices.DeleteFunc(s.objects, func(x *object) bool { return x == o })
		i = max(0, min(i, len(s.objects)))
		s.objects = slices.Insert(s.objects, i, o)
		return goja.Undefined()
	}))
	cam := func() goja.Value {
		o := vm.NewObject()
		o.Set("eye", sc.newVec(sc.vec3, s.Width/2, s.Height/2, 1))
		o.Set("center", sc.newVec(sc.vec3, s.Width/2, s.Height/2, 0))
		o.Set("up", sc.newVec(sc.vec3, 0, 1, 0))
		return o
	}
	scene.Set("getCameraTransforms", sc.fn(func(goja.FunctionCall) goja.Value { return cam() }))
	scene.Set("setCameraTransforms", sc.fn(func(goja.FunctionCall) goja.Value { return goja.Undefined() }))
	scene.Set("getInitialCameraTransforms", sc.fn(func(goja.FunctionCall) goja.Value { return cam() }))
	g.Set("thisScene", scene)
	g.Set("event", vm.NewObject()) // algunos scripts escriben en un «event» global que Wallpaper Engine tolera
}

// objectOf da la capa de un objeto de script (nil si no es una capa).
func (sc *scripting) objectOf(v goja.Value) *object {
	for o, l := range sc.layers {
		if l == v {
			return o
		}
	}
	return nil
}

// createLayer crea una capa nueva desde un script: thisScene.createLayer('models/bar.json') o con sus propiedades
// ({image: …, origin: …}). Los visualizadores de audio duplican así sus barras.
func (sc *scripting) createLayer(arg goja.Value) goja.Value {
	s := sc.r.s
	o := map[string]json.RawMessage{}
	if obj, ok := arg.(*goja.Object); ok {
		b, err := json.Marshal(obj.Export())
		if err != nil || json.Unmarshal(b, &o) != nil {
			return goja.Null()
		}
	} else {
		b, _ := json.Marshal(arg.String())
		o["image"] = b
	}
	if has(o, "text") || has(o, "font") {
		sc.nextID++
		id, _ := json.Marshal(1_000_000 + sc.nextID)
		o["id"] = id
		if f, ok := o["font"]; ok {
			var name string
			if json.Unmarshal(f, &name) == nil && !strings.HasPrefix(name, "systemfont") {
				o["font"], _ = json.Marshal(sc.asset(name))
			}
		}
		obj := s.parseText(o)
		s.objects = append(s.objects, obj)
		s.byID[obj.id] = obj
		return sc.layer(obj)
	}
	if !has(o, "image") {
		return goja.Null()
	}
	var image string
	json.Unmarshal(o["image"], &image)
	if b, err := json.Marshal(sc.asset(image)); err == nil {
		o["image"] = b
	}
	sc.nextID++
	id, _ := json.Marshal(1_000_000 + sc.nextID)
	o["id"] = id
	obj, err := s.parseImage(o)
	if err != nil || obj == nil {
		return goja.Null()
	}
	s.objects = append(s.objects, obj)
	s.byID[obj.id] = obj
	return sc.layer(obj)
}

var reWorkshopID = regexp.MustCompile(`__workshopId\s*=\s*['"](\d+)['"]`)

// asset da la ruta real de un archivo que nombra un script. Los scripts de recursos del Workshop dicen «models/x.json»
// y Wallpaper Engine lo busca en «models/workshop/<su __workshopId>/x.json» (por eso piden no borrar esa línea).
func (sc *scripting) asset(name string) string {
	if _, err := sc.r.s.assets.read(name, ""); err == nil {
		return name
	}
	dir, file, ok := strings.Cut(name, "/")
	if !ok {
		return name
	}
	var ids []string
	if sc.current != nil {
		if m := reWorkshopID.FindStringSubmatch(sc.current.def.src); m != nil {
			ids = append(ids, m[1])
		}
	}
	for _, d := range sc.r.s.scripts {
		if m := reWorkshopID.FindStringSubmatch(d.src); m != nil {
			ids = append(ids, m[1])
		}
	}
	for _, id := range ids {
		try := dir + "/workshop/" + id + "/" + file
		if _, err := sc.r.s.assets.read(try, ""); err == nil {
			return try
		}
	}
	return name
}

// userProperties son las opciones de la escena como las ven los scripts (los colores, como Vec3).
func (sc *scripting) userProperties() goja.Value {
	o := sc.vm.NewObject()
	types := map[string]string{}
	for _, p := range sc.r.s.Properties {
		types[p.Name] = p.Type
	}
	for k, v := range sc.r.s.Values {
		if types[k] == "color" {
			o.Set(k, sc.newVecText(valueText(v)))
			continue
		}
		o.Set(k, v)
	}
	return o
}

func (sc *scripting) newVecText(s string) goja.Value {
	o, err := sc.vm.New(sc.vec3, sc.vm.ToValue(s))
	if err != nil {
		return goja.Undefined()
	}
	return o
}

func (sc *scripting) addTimer(c goja.FunctionCall, repeat bool) goja.Value {
	fn, ok := goja.AssertFunction(c.Argument(0))
	if !ok {
		return goja.Undefined()
	}
	ms := c.Argument(1).ToFloat()
	if math.IsNaN(ms) || ms < 0 {
		ms = 0
	}
	sc.nextID++
	t := &timer{id: sc.nextID, fn: fn, at: sc.r.time + ms/1000}
	if repeat {
		t.each = math.Max(ms/1000, 1.0/240)
	}
	sc.timers = append(sc.timers, t)
	return sc.vm.ToValue(t.id)
}

// layer es la capa como la ve un script (thisLayer, thisScene.getLayer…).
func (sc *scripting) layer(o *object) goja.Value {
	if l, ok := sc.layers[o]; ok {
		return l
	}
	vm := sc.vm
	l := vm.NewObject()
	sc.layers[o] = l
	acc := func(name string, get func() goja.Value, set func(goja.Value)) {
		var setter goja.Value
		if set != nil {
			setter = sc.fn(func(c goja.FunctionCall) goja.Value { set(c.Argument(0)); return goja.Undefined() })
		}
		l.DefineAccessorProperty(name, sc.fn(func(goja.FunctionCall) goja.Value { return get() }), setter, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	for _, p := range []string{"text", "origin", "scale", "angles", "alpha", "color", "visible"} {
		acc(p, func() goja.Value { return sc.get(o, p) }, func(v goja.Value) { sc.set(o, p, v) })
	}
	acc("name", func() goja.Value { return vm.ToValue(o.name) }, nil)
	acc("id", func() goja.Value { return vm.ToValue(o.id) }, nil)
	acc("size", func() goja.Value { return sc.newVec(sc.vec2, o.size[0], o.size[1]) }, nil)
	acc("debug", func() goja.Value { return vm.ToValue(false) }, nil)
	if o.text != nil {
		t := o.text
		acc("pointsize", func() goja.Value { return vm.ToValue(t.pointsize) }, func(v goja.Value) {
			if f := v.ToFloat(); f > 0 {
				t.pointsize = f
			}
		})
		acc("horizontalalign", func() goja.Value { return vm.ToValue(t.halign) }, func(v goja.Value) { t.halign = v.String() })
		acc("verticalalign", func() goja.Value { return vm.ToValue(t.valign) }, func(v goja.Value) { t.valign = v.String() })
		acc("padding", func() goja.Value { return vm.ToValue(t.padding) }, func(v goja.Value) { t.padding = v.ToFloat() })
		acc("font", func() goja.Value { return vm.ToValue(t.font) }, nil) // p. ej. para crear una sombra con la misma letra
	}
	l.Set("getParent", sc.fn(func(goja.FunctionCall) goja.Value {
		if p := sc.r.s.byID[o.parent]; p != nil && o.parent != 0 {
			return sc.layer(p)
		}
		return goja.Null()
	}))
	l.Set("setParent", sc.fn(func(c goja.FunctionCall) goja.Value {
		if p := sc.objectOf(c.Argument(0)); p != nil && p != o {
			o.parent = p.id
		} else if goja.IsNull(c.Argument(0)) || goja.IsUndefined(c.Argument(0)) {
			o.parent = 0
		}
		return goja.Undefined()
	}))
	l.Set("getChildren", sc.fn(func(goja.FunctionCall) goja.Value {
		var out []any
		for _, c := range sc.r.s.objects {
			if c.parent == o.id && c != o {
				out = append(out, sc.layer(c))
			}
		}
		return vm.ToValue(out)
	}))
	// Lo que aún no se simula: devuelve objetos que no hacen nada (el script sigue en vez de fallar).
	stub := func() goja.Value {
		s := vm.NewObject()
		for _, n := range []string{"play", "stop", "pause", "setFrame", "setVisible", "setValue", "execute"} {
			s.Set(n, sc.fn(func(goja.FunctionCall) goja.Value { return goja.Undefined() }))
		}
		s.Set("isPlaying", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue(true) }))
		s.Set("getFrame", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue(0) }))
		s.Set("frameCount", 1)
		s.Set("visible", true)
		return s
	}
	for _, n := range []string{"getTextureAnimation", "getEffect", "getAnimationLayer", "getParticleSystem", "getMaterial"} {
		l.Set(n, sc.fn(func(goja.FunctionCall) goja.Value { return stub() }))
	}
	l.Set("getAnimation", sc.fn(func(c goja.FunctionCall) goja.Value {
		if a := sc.animation(o, c.Argument(0)); a != nil {
			return a
		}
		return stub()
	}))
	if sl := o.sound; sl != nil { // capa de sonido: play, pause, stop, isPlaying y volume
		r := sc.r
		do := func(f func()) goja.Value {
			return sc.fn(func(goja.FunctionCall) goja.Value { f(); return goja.Undefined() })
		}
		l.Set("play", do(func() { r.playSound(sl, r.time) }))
		l.Set("pause", do(func() { r.pauseSound(sl) }))
		l.Set("stop", do(func() { r.stopSound(sl) }))
		l.Set("isPlaying", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue(sl.playing && !sl.paused) }))
		acc("volume", func() goja.Value { return vm.ToValue(sl.volume) }, func(v goja.Value) { r.soundVolume(sl, v.ToFloat()) })
	}
	l.Set("getEffectCount", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue(len(o.effects)) }))
	l.Set("getTransformMatrix", sc.fn(func(goja.FunctionCall) goja.Value {
		w := sc.r.world(o, 0)
		m := []any{w[0], w[3], 0.0, 0.0, w[1], w[4], 0.0, 0.0, 0.0, 0.0, 1.0, 0.0, w[2], w[5], 0.0, 1.0}
		mat4, err := vm.RunString("Mat4")
		if err != nil {
			return goja.Null()
		}
		r, err := vm.New(mat4, vm.ToValue(m))
		if err != nil {
			return goja.Null()
		}
		return r
	}))
	// solid: si recibe los clics (los reproductores los quitan a lo que ocultan)
	acc("solid", func() goja.Value { return vm.ToValue(!o.noClicks) }, func(v goja.Value) { o.noClicks = !v.ToBoolean() })
	for _, n := range []string{"alignment", "parallaxDepth", "perspective"} {
		l.Set(n, goja.Undefined()) // se pueden escribir; no cambian nada (aún)
	}
	if o.puppet != nil {
		sc.puppetAPI(l, o)
	}
	return l
}

// value es el valor actual de lo que maneja un script; store guarda el que devuelve.
func (sc *scripting) value(d *scriptDef) goja.Value {
	if d.prop != "const" {
		return sc.get(d.obj, d.prop)
	}
	v := floats(d.consts[d.key])
	switch len(v) {
	case 0:
		return goja.Undefined()
	case 1:
		return sc.vm.ToValue(v[0])
	case 2:
		return sc.newVec(sc.vec2, v...)
	case 3:
		return sc.newVec(sc.vec3, v...)
	}
	if c, err := sc.vm.RunString("Vec4"); err == nil {
		return sc.newVec(c, v[:4]...)
	}
	return goja.Undefined()
}

func (sc *scripting) store(d *scriptDef, v goja.Value) {
	if d.prop != "const" {
		sc.set(d.obj, d.prop, v)
		return
	}
	sc.setConst(d.consts, d.key, v)
}

// setConst guarda en un valor de efecto lo que le dio un script (un número, un booleano o un Vec).
func (sc *scripting) setConst(consts map[string]any, key string, v goja.Value) {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return
	}
	if obj, ok := v.(*goja.Object); ok {
		var parts []string
		for _, k := range []string{"x", "y", "z", "w"} {
			c := obj.Get(k)
			if c == nil || goja.IsUndefined(c) {
				break
			}
			parts = append(parts, strconv.FormatFloat(c.ToFloat(), 'g', -1, 64))
		}
		if len(parts) > 0 {
			consts[key] = strings.Join(parts, " ")
		}
		return
	}
	if f := v.ToFloat(); !math.IsNaN(f) {
		consts[key] = f
	} else if v.ExportType() != nil && v.ExportType().Kind().String() == "bool" {
		consts[key] = map[bool]float64{true: 1, false: 0}[v.ToBoolean()]
	}
}

func (sc *scripting) vecProp(o *object, p string) *prop {
	switch p {
	case "origin":
		return &o.origin
	case "scale":
		return &o.scale
	case "angles":
		return &o.angles
	case "color":
		return &o.color
	case "alpha":
		return &o.alpha
	}
	return nil
}

func (sc *scripting) get(o *object, p string) goja.Value {
	switch p {
	case "text":
		if o.text == nil {
			return sc.vm.ToValue("")
		}
		return sc.vm.ToValue(o.text.value)
	case "visible":
		return sc.vm.ToValue(o.visible)
	case "alpha":
		return sc.vm.ToValue(o.alpha.at(sc.r.time)[0])
	}
	v := slices.Clone(sc.vecProp(o, p).at(sc.r.time))
	for len(v) < 3 {
		v = append(v, 0)
	}
	if p == "angles" { // la escena los guarda en radianes; SceneScript los usa en grados
		for i := range v {
			v[i] *= 180 / math.Pi
		}
	}
	return sc.newVec(sc.vec3, v[0], v[1], v[2])
}

func (sc *scripting) set(o *object, p string, v goja.Value) {
	if v == nil || goja.IsUndefined(v) || goja.IsNull(v) {
		return
	}
	switch p {
	case "text":
		if o.text != nil {
			o.text.value = v.String()
		}
		return
	case "visible":
		o.visible = v.ToBoolean()
		return
	case "alpha":
		if f := v.ToFloat(); !math.IsNaN(f) {
			o.alpha.over = []float64{f}
		}
		return
	}
	pr := sc.vecProp(o, p)
	if pr == nil {
		return
	}
	if obj, ok := v.(*goja.Object); ok {
		x, y, z := obj.Get("x"), obj.Get("y"), obj.Get("z")
		f := func(v goja.Value, def float64) float64 {
			if v == nil || goja.IsUndefined(v) {
				return def
			}
			if n := v.ToFloat(); !math.IsNaN(n) && !math.IsInf(n, 0) {
				return n
			}
			return def
		}
		cur := slices.Clone(pr.at(sc.r.time))
		for len(cur) < 3 {
			cur = append(cur, 0)
		}
		k := 1.0
		if p == "angles" { // grados → radianes
			k = math.Pi / 180
		}
		pr.over = []float64{f(x, cur[0]/k) * k, f(y, cur[1]/k) * k, f(z, cur[2]/k) * k}
		if p == "color" && o.kind == "solid" {
			o.solidColor = [3]float64{pr.over[0], pr.over[1], pr.over[2]}
		}
		return
	}
	if n := v.ToFloat(); !math.IsNaN(n) {
		if p == "angles" {
			n *= math.Pi / 180
		}
		pr.over = []float64{n, n, n}
	}
}

// ── Módulos ─────────────────────────────────────────────────────────────────

var (
	reImport    = regexp.MustCompile(`(?m)^[ \t]*import\s+(.+?)\s+from\s+['"]([^'"]+)['"]\s*;?`)
	reExportDef = regexp.MustCompile(`\bexport\s+(?:default\s+)?((?:async\s+)?function\*?|let|var|const|class)\s+([A-Za-z_$][\w$]*)`)
	reExportSet = regexp.MustCompile(`(?m)^[ \t]*export\s*\{([^}]*)\}\s*;?`)
)

// module convierte un módulo de JavaScript en el cuerpo de una función que devuelve lo que exporta.
func module(src string) (body string, exports []string) {
	src = string(trimBOM([]byte(src)))
	src = reImport.ReplaceAllStringFunc(src, func(m string) string {
		p := reImport.FindStringSubmatch(m)
		what, from := strings.TrimSpace(p[1]), fmt.Sprintf("__mod(%q)", p[2])
		switch {
		case strings.HasPrefix(what, "*"):
			return "const " + strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(what, "*")), "as")) + " = " + from + ";"
		case strings.HasPrefix(what, "{"):
			return "const " + strings.ReplaceAll(what, " as ", ": ") + " = " + from + ";"
		default:
			return "const " + what + " = " + from + ".default;"
		}
	})
	src = reExportSet.ReplaceAllStringFunc(src, func(m string) string {
		for _, n := range strings.Split(reExportSet.FindStringSubmatch(m)[1], ",") {
			if f := strings.Fields(n); len(f) > 0 {
				exports = append(exports, f[0])
			}
		}
		return ""
	})
	src = reExportDef.ReplaceAllStringFunc(src, func(m string) string {
		p := reExportDef.FindStringSubmatch(m)
		exports = append(exports, p[2])
		return p[1] + " " + p[2]
	})
	return src, exports
}

func exportsObject(names []string) string {
	var b strings.Builder
	b.WriteString("\n;return {")
	for _, n := range names {
		fmt.Fprintf(&b, "%q: (typeof %s !== 'undefined' ? %s : undefined), ", n, n, n)
	}
	b.WriteString("};\n")
	return b.String()
}

// mod da un módulo de Wallpaper Engine (WEMath, WEColor, WEVector) por su nombre.
func (sc *scripting) mod(name string) goja.Value {
	key := strings.ToLower(strings.TrimSuffix(name, ".js"))
	if v, ok := sc.modules[key]; ok {
		return v
	}
	sc.modules[key] = sc.vm.NewObject()
	src, err := sc.r.s.assets.read("scripts/jsmodules/"+key+".js", "")
	if err != nil {
		return sc.modules[key]
	}
	body, names := module(string(src))
	fnv, err := sc.vm.RunScript(key+".js", "(function(__mod){\n"+body+exportsObject(names)+"})")
	if err != nil {
		return sc.modules[key]
	}
	fn, _ := goja.AssertFunction(fnv)
	v, err := fn(goja.Undefined(), sc.vm.ToValue(sc.mod))
	if err == nil {
		sc.modules[key] = v
	}
	return sc.modules[key]
}

// ── Ejecutar ────────────────────────────────────────────────────────────────

// guard corta un script que no termina (un bucle infinito no debe colgar el fondo).
func (sc *scripting) guard(f func() error) error {
	t := time.AfterFunc(250*time.Millisecond, func() { sc.vm.Interrupt("el script tardó demasiado") })
	defer func() {
		t.Stop()
		sc.vm.ClearInterrupt()
	}()
	return f()
}

func (sc *scripting) start(run *scriptRun) error {
	sc.current = run
	defer func() { sc.current = nil }()
	d := run.def
	body, names := module(d.src)
	names = append(names, "update", "init", "scriptProperties", "mediaStatusChanged", "mediaPropertiesChanged",
		"mediaThumbnailChanged", "mediaPlaybackChanged", "mediaTimelineChanged")
	names = append(names, cursorEvents...)
	wrapper := "(function(thisLayer, thisObject, __mod){\n" + body + exportsObject(names) + "})"
	return sc.guard(func() error {
		fnv, err := sc.vm.RunScript(d.obj.name+"."+d.prop+".js", wrapper)
		if err != nil {
			return err
		}
		fn, _ := goja.AssertFunction(fnv)
		layer, this := sc.layer(d.obj), sc.layer(d.obj)
		if d.effect != nil {
			this = sc.effectObject(d)
		}
		exp, err := fn(goja.Undefined(), layer, this, sc.vm.ToValue(sc.mod))
		if err != nil {
			return err
		}
		ex := exp.ToObject(sc.vm)
		// las opciones del script con los valores de la escena (_Internal.updateScriptProperties, de Wallpaper Engine)
		if sp := ex.Get("scriptProperties"); sp != nil && !goja.IsUndefined(sp) && len(d.props) > 0 && string(d.props) != "null" {
			if upd, ok := goja.AssertFunction(sc.vm.Get("_Internal").ToObject(sc.vm).Get("updateScriptProperties")); ok {
				holder := sc.vm.NewObject()
				holder.Set("scriptProperties", sp)
				if _, err := upd(goja.Undefined(), holder, sc.vm.ToValue(string(d.props))); err != nil {
					return err
				}
			}
		}
		if init, ok := goja.AssertFunction(ex.Get("init")); ok {
			v, err := init(goja.Undefined(), sc.value(d))
			if err != nil {
				return err
			}
			sc.store(d, v)
		}
		run.update, _ = goja.AssertFunction(ex.Get("update"))
		run.exports = ex
		return nil
	})
}

// frame ejecuta los scripts para el segundo t (antes de dibujarlo).
func (sc *scripting) frame(t float64) {
	dt := t - sc.last
	if dt <= 0 || dt > 1 {
		dt = 1 / math.Max(sc.r.fps, 1)
	}
	sc.last = t
	now := time.Now()
	day := float64(now.Hour()*3600+now.Minute()*60+now.Second()) + float64(now.Nanosecond())/1e9
	e := sc.engine
	e.Set("runtime", t)
	e.Set("frametime", dt)
	e.Set("timeOfDay", day/86400)
	mx, my := sc.r.cursorWorld()
	sc.input.Set("cursorWorldPosition", sc.newVec(sc.vec3, mx, my, 0))
	sc.input.Set("cursorScreenPosition", sc.newVec(sc.vec2, sc.r.cursor[0]*float64(sc.r.w), sc.r.cursor[1]*float64(sc.r.h)))
	sc.fillAudio()
	sc.pointerEvents()
	sc.mediaEvents()
	sc.saveStorage(false)

	// temporizadores
	for i := 0; i < len(sc.timers); i++ {
		tm := sc.timers[i]
		if tm.at > t {
			continue
		}
		if tm.each > 0 {
			tm.at += tm.each * math.Ceil((t-tm.at+1e-9)/tm.each)
		} else {
			sc.timers = append(sc.timers[:i], sc.timers[i+1:]...)
			i--
		}
		sc.guard(func() error { _, err := tm.fn(goja.Undefined()); return err })
	}

	for _, run := range sc.runs {
		if run.failed || run.update == nil {
			continue
		}
		d := run.def
		sc.current = run
		err := sc.guard(func() error {
			v, err := run.update(goja.Undefined(), sc.value(d))
			if err != nil {
				return err
			}
			sc.store(d, v)
			return nil
		})
		// Como en Wallpaper Engine, un fallo no lo desactiva: en el primer fotograma otro script puede no haber
		// preparado aún lo que este usa. Solo se deja de llamar si falla sin parar unos segundos.
		if err != nil {
			run.errors++
			if !run.reported && run.errors >= 30 { // falla de verdad (no solo mientras otro script se prepara)
				run.reported = true
				sc.problem(d, err)
			}
			if run.errors > 300 {
				run.failed = true
			}
		} else {
			run.errors = 0
		}
	}
}

// fillAudio escribe el sonido de este fotograma en los Float32Array de los scripts (en silencio, ceros).
func (sc *scripting) fillAudio() {
	if len(sc.audio) == 0 {
		return
	}
	lv := sc.r.levels()
	for _, b := range sc.audio {
		var l, r []float32
		if lv != nil {
			l, r = lv.Left[b.band], lv.Right[b.band]
		}
		for i := range len(b.left) / 4 {
			var vl, vr float32
			if l != nil {
				vl, vr = l[i], r[i]
			}
			binary.NativeEndian.PutUint32(b.left[4*i:], math.Float32bits(vl))
			binary.NativeEndian.PutUint32(b.right[4*i:], math.Float32bits(vr))
			binary.NativeEndian.PutUint32(b.average[4*i:], math.Float32bits((vl+vr)/2))
		}
	}
}

// animation da a un script el control de una animación con fotogramas clave de la capa (getAnimation): la que se
// llama así, o, sin nombre, la de la propiedad a la que va el script (o la primera que haya). nil si no tiene.
func (sc *scripting) animation(o *object, name goja.Value) goja.Value {
	props := o.animatedProps()
	var a *animation
	if name != nil && !goja.IsUndefined(name) && !goja.IsNull(name) {
		for _, k := range []string{"origin", "scale", "angles", "alpha", "color", "brightness"} {
			if p := props[k]; p.anim != nil && p.anim.name == name.String() {
				a = p.anim
				break
			}
		}
	} else {
		if run := sc.current; run != nil && run.def.obj == o {
			if p := props[run.def.prop]; p != nil {
				a = p.anim
			}
		}
		for _, k := range []string{"origin", "scale", "angles", "alpha", "color", "brightness"} {
			if a == nil {
				a = props[k].anim
			}
		}
	}
	if a == nil {
		return nil
	}
	if p := props[a.parent]; p != nil && p.anim != nil { // va con otra: la manda esa
		a = p.anim
	}
	// lo que un script le dio a la propiedad deja de mandar cuando la animación se mueve
	return sc.animControl(a, func() {
		for _, p := range props {
			if p.anim != nil && p.anim.clock == a.clock {
				p.over = nil
			}
		}
	})
}

// animControl es el IAnimation de SceneScript de una animación con fotogramas clave. release se llama cuando la
// animación vuelve a mandar (se pone en marcha o cambia de fotograma).
func (sc *scripting) animControl(a *animation, release func()) goja.Value {
	vm := sc.vm
	do := func(f func()) goja.Value {
		return sc.fn(func(goja.FunctionCall) goja.Value { f(); return goja.Undefined() })
	}
	obj := vm.NewObject()
	obj.Set("play", do(func() { a.play(sc.r.time); release() }))
	obj.Set("stop", do(func() { a.stop(); release() }))
	obj.Set("pause", do(func() { a.pause(sc.r.time) }))
	obj.Set("isPlaying", sc.fn(func(goja.FunctionCall) goja.Value {
		return vm.ToValue(a.clock.playing && !a.finished(sc.r.time))
	}))
	obj.Set("getFrame", sc.fn(func(goja.FunctionCall) goja.Value { return vm.ToValue(a.frame(sc.r.time)) }))
	obj.Set("setFrame", sc.fn(func(c goja.FunctionCall) goja.Value {
		if f := c.Argument(0).ToFloat(); !math.IsNaN(f) {
			a.setFrame(sc.r.time, f)
			release()
		}
		return goja.Undefined()
	}))
	obj.Set("frameCount", a.length)
	obj.Set("fps", a.fps)
	obj.Set("name", a.name)
	obj.Set("rate", 1)
	return obj
}

// effectObject es el thisObject de los scripts que van en un efecto: su visibilidad, sus valores (los de la pasada
// del script, por su nombre) y getAnimation (la animación del valor del script).
func (sc *scripting) effectObject(d *scriptDef) goja.Value {
	vm, e := sc.vm, d.effect
	obj := vm.NewObject()
	acc := func(name string, get func() goja.Value, set func(goja.Value)) {
		setter := sc.fn(func(c goja.FunctionCall) goja.Value { set(c.Argument(0)); return goja.Undefined() })
		obj.DefineAccessorProperty(name, sc.fn(func(goja.FunctionCall) goja.Value { return get() }), setter, goja.FLAG_FALSE, goja.FLAG_TRUE)
	}
	acc("visible", func() goja.Value { return vm.ToValue(e.on()) }, func(v goja.Value) {
		if v == nil || goja.IsUndefined(v) {
			return
		}
		if e.shown == nil {
			e.shown = map[string]any{}
		}
		e.shown["visible"] = map[bool]float64{true: 1, false: 0}[v.ToBoolean()]
	})
	obj.Set("name", e.name)
	if d.key != "visible" {
		for k := range d.consts {
			if k == "visible" || k == "name" {
				continue
			}
			acc(k, func() goja.Value {
				v := sc.r.constant(d.consts[k])
				switch len(v) {
				case 0:
					return goja.Undefined()
				case 1:
					return vm.ToValue(v[0])
				case 2:
					return sc.newVec(sc.vec2, v[0], v[1])
				}
				return sc.newVec(sc.vec3, v[0], v[1], v[2])
			}, func(v goja.Value) { sc.setConst(d.consts, k, v) })
		}
	}
	obj.Set("getAnimation", sc.fn(func(goja.FunctionCall) goja.Value {
		if p := sc.r.constantProp(d.consts[d.key]); p != nil && p.anim != nil {
			return sc.animControl(p.anim, func() {})
		}
		return goja.Undefined()
	}))
	return obj
}
