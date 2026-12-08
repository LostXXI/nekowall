// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

// Package scene dibuja las escenas de Wallpaper Engine sin Wallpaper Engine: lee el scene.json, monta las capas de
// imágenes con sus efectos (los shaders de la propia escena y de la instalación de WE, que no se distribuyen) y las
// dibuja con OpenGL sin ventana para grabar un vídeo en bucle.
//
// Por ahora entiende imágenes, capas sólidas y de composición, efectos de una o varias pasadas, hojas de sprites (GIF),
// propiedades animadas y partículas (particles.go). Lo que aún no sabe dibujar (textos, scripts, marionetas…) se avisa
// en Missing.
package scene

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Scene es una escena leída.
type Scene struct {
	Title          string
	Width, Height  float64 // tamaño del lienzo (proyección ortogonal)
	zoom           float64 // acercamiento de la cámara (1 = el lienzo entero)
	parallax       parallax
	lights         []*object  // luces (alumbran los modelos 3D)
	ambient        [3]float64 // luz ambiente y del cielo (para los modelos 3D)
	skylight       [3]float64
	clear          [3]float64
	objects        []*object
	byID           map[int]*object
	Missing        []string // piezas que no se dibujarán, en español («partículas», «textos y relojes»…)
	assets         *assets
	unsupportedSet map[string]bool
	problems       []string   // errores detallados (shaders que no compilan…), para depurar
	Properties     []Property // opciones de la escena (project.json)
	Values         Values     // los valores con que se dibuja: los del autor y, encima, los del usuario
	scripts        []*scriptDef
	others         []*object // capas que no se dibujan (grupos, sonidos…): solo para los scripts
}

// parallax es el paralaje de cámara: las capas se desplazan con el ratón según su profundidad.
type parallax struct {
	on                   bool
	amount, delay, mouse float64
}

// object es una capa de imagen.
type object struct {
	id, parent  int
	name        string
	origin      prop // x y z
	scale       prop
	angles      prop
	size        [2]float64
	alpha       prop
	color       prop
	brightness  prop
	visible     bool
	alignment   string
	effects     []*effectUse
	kind        string // "image", "solid", "fullscreen", "compose"
	blend       int    // modo de mezcla de color con lo de debajo (colorBlendMode; 0 = normal)
	material    *material
	solidColor  [3]float64
	textureName string     // textura 0 del material
	text        *textDef   // capas de texto (kind "text")
	depth       [2]float64 // profundidad para el paralaje de cámara (parallaxDepth; 0 = no se mueve)
	model       *modelDef  // capas «model» (modelos 3D)
	light       *lightDef  // luces
	// partículas (kind "particle")
	particles *particleDef
	override  overrides
	seed      uint64
}

// effectUse es un efecto aplicado a una capa, con los valores que le dio el autor.
type effectUse struct {
	file   string // effects/waterwaves/effect.json
	name   string // waterwaves
	passes []passValues
	def    *effectDef
}

type passValues struct {
	Constants map[string]any `json:"constantshadervalues"`
	Textures  []*string      `json:"textures"`
	Combos    map[string]any `json:"combos"`
}

type effectDef struct {
	Passes []struct {
		Material string `json:"material"`
		Target   string `json:"target"`
		Bind     []struct {
			Name  string `json:"name"`
			Index int    `json:"index"`
		} `json:"bind"`
	} `json:"passes"`
	FBOs []struct {
		Name  string  `json:"name"`
		Scale float64 `json:"scale"`
	} `json:"fbos"`
	materials []*material
}

// material es la primera pasada de un material de WE.
type material struct {
	Shader    string         `json:"shader"`
	Blending  string         `json:"blending"`
	Textures  []*string      `json:"textures"`
	Combos    map[string]any `json:"combos"`
	Constants map[string]any `json:"constantshadervalues"`
}

// Load lee la escena de una carpeta del Workshop (con scene.pkg o con los archivos sueltos). we es la carpeta assets
// de la instalación de Wallpaper Engine; sin ella solo se pueden dibujar escenas que traigan todo lo que usan.
func Load(dir, we string) (*Scene, error) { return LoadWith(dir, we, nil) }

// LoadWith es Load con los valores que eligió el usuario para las propiedades de la escena (los demás, los del autor).
func LoadWith(dir, we string, user Values) (*Scene, error) {
	a, err := openAssets(dir, we)
	if err != nil {
		return nil, err
	}
	props, _ := ReadProperties(dir) // sin project.json (o sin propiedades) se dibuja con lo que trae el scene.json
	vals := Merge(props, user)
	s, err := parse(a, readProjectFile(dir), vals)
	if err != nil {
		a.close()
		return nil, err
	}
	s.Properties, s.Values = props, vals
	return s, nil
}

// Close libera el paquete abierto.
func (s *Scene) Close() { s.assets.close() }

func readProjectFile(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if err != nil {
		return "scene.json"
	}
	var p struct {
		File string `json:"file"`
	}
	if json.Unmarshal(trimBOM(b), &p) != nil || p.File == "" {
		return "scene.json"
	}
	return p.File
}

func trimBOM(b []byte) []byte { return []byte(strings.TrimPrefix(string(b), "\ufeff")) }

func readJSON(a *assets, name, effect string, v any) error {
	b, err := a.read(name, effect)
	if err != nil {
		return fmt.Errorf("falta %s", name)
	}
	if err := json.Unmarshal(trimBOM(b), v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func parse(a *assets, file string, vals Values) (*Scene, error) {
	var raw struct {
		General struct {
			ClearColor any `json:"clearcolor"`
			Zoom       any `json:"zoom"`
			Ambient    any `json:"ambientcolor"`
			Skylight   any `json:"skylightcolor"`
			Parallax   any `json:"cameraparallax"`
			ParAmount  any `json:"cameraparallaxamount"`
			ParDelay   any `json:"cameraparallaxdelay"`
			ParMouse   any `json:"cameraparallaxmouseinfluence"`
			Ortho      *struct {
				Width  float64 `json:"width"`
				Height float64 `json:"height"`
			} `json:"orthogonalprojection"`
		} `json:"general"`
		Objects []map[string]json.RawMessage `json:"objects"`
	}
	var tree any
	if err := readJSON(a, file, "", &tree); err != nil {
		return nil, err
	}
	// Los valores ligados a propiedades ({"user": …}) se sustituyen antes de leer nada.
	resolved, _ := json.Marshal(resolveUser(tree, vals))
	if err := json.Unmarshal(resolved, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	s := &Scene{assets: a, byID: map[int]*object{}, unsupportedSet: map[string]bool{}, Width: 1920, Height: 1080}
	if o := raw.General.Ortho; o != nil && o.Width > 0 && o.Height > 0 {
		s.Width, s.Height = o.Width, o.Height
	} else {
		s.missing("cámara en perspectiva (se dibuja plana)")
	}
	s.zoom = 1
	s.ambient, s.skylight = [3]float64{0.2, 0.2, 0.2}, [3]float64{0.3, 0.3, 0.3}
	if c := floats(raw.General.Ambient); len(c) >= 3 {
		s.ambient = [3]float64{c[0], c[1], c[2]}
	}
	if c := floats(raw.General.Skylight); len(c) >= 3 {
		s.skylight = [3]float64{c[0], c[1], c[2]}
	}
	if z := floats(raw.General.Zoom); len(z) > 0 && z[0] > 0.05 && z[0] < 20 {
		s.zoom = z[0]
	}
	if b, ok := raw.General.Parallax.(bool); ok && b {
		s.parallax = parallax{on: true, amount: 0.5, delay: 0.1, mouse: 0.5}
		if v := floats(raw.General.ParAmount); len(v) > 0 {
			s.parallax.amount = v[0]
		}
		if v := floats(raw.General.ParDelay); len(v) > 0 {
			s.parallax.delay = max(v[0], 0.01)
		}
		if v := floats(raw.General.ParMouse); len(v) > 0 {
			s.parallax.mouse = v[0]
		}
	}
	if c := floats(raw.General.ClearColor); len(c) >= 3 {
		s.clear = [3]float64{c[0], c[1], c[2]}
	}
	for _, o := range raw.Objects {
		switch {
		case has(o, "image"):
			obj, err := s.parseImage(o)
			if err != nil {
				return nil, err
			}
			if obj != nil {
				s.objects = append(s.objects, obj)
				s.byID[obj.id] = obj
			}
		case has(o, "particle"):
			obj, err := s.parseParticle(o)
			if err != nil {
				return nil, err
			}
			if obj != nil {
				s.objects = append(s.objects, obj)
				s.byID[obj.id] = obj
			}
		case has(o, "text") || has(o, "font"): // un texto vacío (que rellena un script o una opción) sigue siendo texto
			if obj := s.parseText(o); obj != nil {
				s.objects = append(s.objects, obj)
				s.byID[obj.id] = obj
			}
		default:
			switch {
			case has(o, "sound"): // el vídeo no lleva sonido: no se avisa
			case has(o, "model"):
				if obj := s.parseModel(o); obj != nil {
					s.objects = append(s.objects, obj)
					s.byID[obj.id] = obj
				}
			case has(o, "light"):
				obj := s.parseLight(o)
				s.lights = append(s.lights, obj)
				s.byID[obj.id] = obj
				s.others = append(s.others, obj)
			case has(o, "shape"):
				s.missing("rayos de luz")
			}
		}
		// Lo que no se dibuja (grupos, anclas, sonidos, capas que no se pudieron leer…) se guarda igual: sus hijos
		// dependen de su posición y los scripts pueden buscarlo por su nombre.
		var id int
		json.Unmarshal(o["id"], &id)
		if _, ok := s.byID[id]; id != 0 && !ok {
			g := &object{id: id, visible: false, kind: "group"}
			json.Unmarshal(o["name"], &g.name)
			g.origin, g.scale, g.angles = parseProp(o["origin"], 0, 0, 0), parseProp(o["scale"], 1, 1, 1), parseProp(o["angles"], 0, 0, 0)
			g.alpha, g.color = parseProp(o["alpha"], 1), parseProp(o["color"], 1, 1, 1)
			json.Unmarshal(o["parent"], &g.parent)
			s.byID[id] = g
			s.others = append(s.others, g)
			// sus scripts (los grupos también llevan; a veces son los que preparan a los demás): si era una capa que no
			// se pudo leer, los que ya se apuntaron pasan a esta
			s.scripts = slices.DeleteFunc(s.scripts, func(d *scriptDef) bool { return d.obj.id == id })
			for _, k := range []string{"origin", "scale", "angles", "alpha", "color", "visible"} {
				s.addScript(g, k, o[k])
			}
		}
	}
	slices.Sort(s.Missing)
	return s, nil
}

func has(o map[string]json.RawMessage, key string) bool {
	v, ok := o[key]
	return ok && string(v) != "null" && string(v) != `""` && string(v) != "false"
}

func (s *Scene) missing(what string) {
	if !s.unsupportedSet[what] {
		s.unsupportedSet[what] = true
		s.Missing = append(s.Missing, what)
	}
}

func (s *Scene) parseImage(o map[string]json.RawMessage) (*object, error) {
	obj := s.parseLayer(o, "image")
	var image string
	json.Unmarshal(o["image"], &image)
	if raw, ok := o["puppet"]; ok && string(raw) != "null" {
		s.missing("marionetas animadas (.mdl)")
	}

	// modelo → material
	var model struct {
		Material    string  `json:"material"`
		Fullscreen  bool    `json:"fullscreen"`
		Passthrough bool    `json:"passthrough"`
		Solidlayer  bool    `json:"solidlayer"`
		Puppet      string  `json:"puppet"`
		Width       float64 `json:"width"`
		Height      float64 `json:"height"`
	}
	if err := readJSON(s.assets, image, "", &model); err != nil {
		s.missing("capas con archivos que faltan")
		return nil, nil
	}
	if model.Puppet != "" {
		s.missing("marionetas animadas (.mdl)")
	}
	var mat struct{ Passes []*material }
	if err := readJSON(s.assets, model.Material, "", &mat); err != nil || len(mat.Passes) == 0 {
		s.missing("capas con archivos que faltan")
		return nil, nil
	}
	obj.material = mat.Passes[0]
	switch {
	case model.Solidlayer || obj.material.Shader == "flat":
		obj.kind = "solid"
		if c := obj.color.at(0); len(c) >= 3 {
			obj.solidColor = [3]float64{c[0], c[1], c[2]}
		}
	case model.Fullscreen:
		obj.kind = "fullscreen"
	case model.Passthrough:
		obj.kind = "compose"
	}
	if len(obj.material.Textures) > 0 && obj.material.Textures[0] != nil {
		obj.textureName = *obj.material.Textures[0]
	}
	if obj.size == [2]float64{} {
		obj.size = [2]float64{model.Width, model.Height}
	}
	if obj.kind == "fullscreen" {
		obj.size = [2]float64{s.Width, s.Height}
		obj.origin = constProp(s.Width/2, s.Height/2, 0)
		obj.scale, obj.angles = constProp(1, 1, 1), constProp(0, 0, 0)
	}
	s.parseEffects(obj, o)
	return obj, nil
}

// parseLayer lee lo común a imágenes y textos: posición, escala, giro, opacidad, color, visibilidad, tamaño, modo de
// mezcla y los scripts de esas propiedades.
func (s *Scene) parseLayer(o map[string]json.RawMessage, kind string) *object {
	obj := &object{visible: true, kind: kind}
	json.Unmarshal(o["id"], &obj.id)
	json.Unmarshal(o["parent"], &obj.parent)
	json.Unmarshal(o["name"], &obj.name)
	json.Unmarshal(o["alignment"], &obj.alignment)
	obj.origin = parseProp(o["origin"], 0, 0, 0)
	obj.scale = parseProp(o["scale"], 1, 1, 1)
	obj.angles = parseProp(o["angles"], 0, 0, 0)
	obj.alpha = parseProp(o["alpha"], 1)
	obj.color = parseProp(o["color"], 1, 1, 1)
	obj.brightness = parseProp(o["brightness"], 1)
	if v, ok := o["visible"]; ok {
		obj.visible = parseProp(v, 1).at(0)[0] != 0
	}
	if v, ok := o["size"]; ok {
		sz := parseProp(v, 0, 0).at(0)
		obj.size = [2]float64{sz[0], sz[1]}
	}
	if v, ok := o["parallaxDepth"]; ok {
		d := parseProp(v, 0, 0).at(0)
		obj.depth = [2]float64{d[0], d[1]}
	}
	json.Unmarshal(o["colorBlendMode"], &obj.blend)
	if obj.blend < 0 || obj.blend > 32 {
		s.missing("modos de mezcla de color")
		obj.blend = 0
	}
	for _, k := range []string{"origin", "scale", "angles", "alpha", "color", "visible", "text"} {
		s.addScript(obj, k, o[k])
	}
	return obj
}

// parseEffects lee los efectos de una capa.
func (s *Scene) parseEffects(obj *object, o map[string]json.RawMessage) {
	var effects []struct {
		File    string          `json:"file"`
		Visible json.RawMessage `json:"visible"`
		Passes  []passValues    `json:"passes"`
	}
	json.Unmarshal(o["effects"], &effects)
	for _, e := range effects {
		if len(e.Visible) > 0 && parseProp(e.Visible, 1).at(0)[0] == 0 {
			continue
		}
		use := &effectUse{file: e.File, name: effectName(e.File), passes: e.Passes, def: &effectDef{}}
		if err := readJSON(s.assets, e.File, use.name, use.def); err != nil || len(use.def.Passes) == 0 {
			s.missing("efectos que faltan en la escena")
			continue
		}
		ok := true
		for _, p := range use.def.Passes {
			var m struct{ Passes []*material }
			if err := readJSON(s.assets, p.Material, use.name, &m); err != nil || len(m.Passes) == 0 {
				ok = false
				break
			}
			use.def.materials = append(use.def.materials, m.Passes[0])
		}
		if !ok {
			s.missing("efectos que faltan en la escena")
			continue
		}
		for _, pv := range e.Passes {
			for k, v := range pv.Constants {
				if m, ok := v.(map[string]any); ok {
					if src, _ := m["script"].(string); strings.TrimSpace(src) != "" {
						props, _ := json.Marshal(m["scriptproperties"])
						s.scripts = append(s.scripts, &scriptDef{obj: obj, prop: "const", src: src, props: props,
							consts: pv.Constants, key: k})
					}
				}
			}
		}
		obj.effects = append(obj.effects, use)
	}
}

// ── Propiedades animadas ────────────────────────────────────────────────────

// prop es un valor de 1 a 4 números que puede estar animado con fotogramas clave.
type prop struct {
	base []float64
	anim *animation
	over []float64 // el valor que le dio un script (manda sobre el resto)
}

type animation struct {
	channels [][]keyframe // c0, c1, c2…
	fps      float64
	length   float64 // en fotogramas
	mode     string  // loop, mirror, single
}

type keyframe struct {
	Frame float64 `json:"frame"`
	Value float64 `json:"value"`
}

func constProp(v ...float64) prop { return prop{base: v} }

// parseProp lee «1 2 3», 1, true o {"value": …, "animation": …}. def son los valores si falta.
func parseProp(raw json.RawMessage, def ...float64) prop {
	p := prop{base: def}
	if len(raw) == 0 || string(raw) == "null" {
		return p
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return p
	}
	return propOf(v, def...)
}

// propOf es parseProp con el JSON ya leído.
func propOf(v any, def ...float64) prop {
	p := prop{base: def}
	if f := floats(v); len(f) > 0 {
		p.base = fill(f, def)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return p
	}
	a, ok := m["animation"].(map[string]any)
	if !ok {
		return p
	}
	an := &animation{fps: 30, mode: "loop"}
	if o, ok := a["options"].(map[string]any); ok {
		if f := number(o["fps"]); f > 0 {
			an.fps = f
		}
		an.length = number(o["length"])
		if s, ok := o["mode"].(string); ok {
			an.mode = s
		}
	}
	for i := 0; ; i++ {
		list, ok := a[fmt.Sprintf("c%d", i)].([]any)
		if !ok {
			break
		}
		var ks []keyframe
		for _, k := range list {
			if km, ok := k.(map[string]any); ok {
				ks = append(ks, keyframe{Frame: number(km["frame"]), Value: number(km["value"])})
			}
		}
		slices.SortFunc(ks, func(a, b keyframe) int { return int(math.Copysign(1, a.Frame-b.Frame)) })
		an.channels = append(an.channels, ks)
	}
	if len(an.channels) > 0 && an.length > 0 {
		p.anim = an
	}
	return p
}

func fill(v, def []float64) []float64 {
	if len(v) >= len(def) {
		return v
	}
	out := slices.Clone(def)
	copy(out, v)
	return out
}

// at da el valor en el segundo t.
func (p prop) at(t float64) []float64 {
	if p.over != nil {
		return p.over
	}
	if p.anim == nil {
		return p.base
	}
	a := p.anim
	f := t * a.fps
	switch a.mode {
	case "mirror":
		f = math.Mod(f, 2*a.length)
		if f > a.length {
			f = 2*a.length - f
		}
	case "single":
		f = min(f, a.length)
	default:
		f = math.Mod(f, a.length)
	}
	out := slices.Clone(p.base)
	for i, ks := range a.channels {
		if i >= len(out) || len(ks) == 0 {
			continue
		}
		out[i] = interpolate(ks, f)
	}
	return out
}

// interpolate es lineal entre fotogramas clave (las curvas del editor se aproximan con rectas).
func interpolate(ks []keyframe, f float64) float64 {
	if f <= ks[0].Frame {
		return ks[0].Value
	}
	for i := 1; i < len(ks); i++ {
		if f <= ks[i].Frame {
			a, b := ks[i-1], ks[i]
			if b.Frame == a.Frame {
				return b.Value
			}
			return a.Value + (b.Value-a.Value)*(f-a.Frame)/(b.Frame-a.Frame)
		}
	}
	return ks[len(ks)-1].Value
}
