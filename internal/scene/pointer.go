// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"math"

	"github.com/dop251/goja"
)

// Eventos del ratón de SceneScript (documentación de Wallpaper Engine, «Cursor events»): llegan a las capas de imagen
// y de texto por su rectángulo (también las partes transparentes); un script recibe los de su capa. Con el botón
// pulsado sobre una capa, solo ella recibe cursorMove (aunque el ratón salga) hasta soltarlo; al soltar, cursorUp
// llega a la capa de debajo y a la pulsada, y cursorClick si son la misma.
var cursorEvents = []string{"cursorEnter", "cursorLeave", "cursorMove", "cursorDown", "cursorUp", "cursorClick"}

// pointerState es lo que recuerdan los eventos entre fotogramas.
type pointerState struct {
	hover, captured *object
	wasDown         bool
	presses         uint32
	world           [2]float64
	reported        bool
}

// handlers son las funciones de eventos del ratón de cada capa.
func (sc *scripting) handlers() map[*object][]*scriptRun {
	var out map[*object][]*scriptRun
	for _, run := range sc.runs {
		if run.failed || run.exports == nil {
			continue
		}
		for _, name := range cursorEvents {
			if _, ok := goja.AssertFunction(run.exports.Get(name)); ok {
				if out == nil {
					out = map[*object][]*scriptRun{}
				}
				out[run.def.obj] = append(out[run.def.obj], run)
				break
			}
		}
	}
	return out
}

// hitTest da la capa de más arriba bajo el punto (x, y) de la escena y dónde cae dentro de ella (desde su esquina de
// arriba a la izquierda, en sus unidades). Solo cuentan las que esperan eventos, aunque estén ocultas (hay botones
// que se muestran al pasar por encima): las demás no los tapan (en «Jane Doe V2» un marco decorativo queda encima del
// botón de ajustes y en Wallpaper Engine el botón funciona). Las que tienen los clics desactivados («solid»: false),
// tampoco.
func (sc *scripting) hitTest(x, y float64, handlers map[*object][]*scriptRun) (*object, [2]float64) {
	objs := sc.r.s.objects
	for i := len(objs) - 1; i >= 0; i-- {
		o := objs[i]
		if handlers[o] == nil || o.noClicks || o.kind != "image" && o.kind != "text" || o.size[0] <= 0 || o.size[1] <= 0 {
			continue
		}
		inv, ok := sc.r.world(o, 0).mul(o.quad()).inverse()
		if !ok {
			continue
		}
		u, v := inv.apply(x, y)
		if math.Abs(u) <= 1 && math.Abs(v) <= 1 {
			return o, [2]float64{(u + 1) / 2 * o.size[0], (v + 1) / 2 * o.size[1]}
		}
	}
	return nil, [2]float64{}
}

// local es dónde cae (x, y) dentro de la capa o (aunque esté fuera).
func (sc *scripting) local(o *object, x, y float64) [2]float64 {
	inv, ok := sc.r.world(o, 0).mul(o.quad()).inverse()
	if !ok {
		return [2]float64{}
	}
	u, v := inv.apply(x, y)
	return [2]float64{(u + 1) / 2 * o.size[0], (v + 1) / 2 * o.size[1]}
}

// pointerEvents manda los eventos del ratón de este fotograma.
func (sc *scripting) pointerEvents() {
	p := sc.r.ptr
	st := &sc.pointer
	pressed := p.Down && !st.wasDown || p.Presses != st.presses
	released := !p.Down && (st.wasDown || p.Presses != st.presses)
	if pressed && st.wasDown && p.Presses != st.presses {
		released = true // soltó y volvió a pulsar entre dos fotogramas
	}
	st.wasDown, st.presses = p.Down, p.Presses
	sc.input.Set("cursorLeftDown", p.Down && (p.Free || st.captured != nil))

	handlers := sc.handlers()
	if handlers == nil {
		st.hover, st.captured = nil, nil
		return
	}
	x, y := sc.r.cursorWorld()
	moved := x != st.world[0] || y != st.world[1]
	st.world = [2]float64{x, y}
	var hit *object
	var at [2]float64
	if p.Free {
		hit, at = sc.hitTest(x, y, handlers)
	}
	send := func(o *object, name string, local [2]float64) {
		for _, run := range handlers[o] {
			fn, ok := goja.AssertFunction(run.exports.Get(name))
			if !ok {
				continue
			}
			ev := sc.vm.NewObject()
			ev.Set("worldPosition", sc.newVec(sc.vec3, x, y, 0))
			ev.Set("localPosition", sc.newVec(sc.vec3, local[0], local[1], 0))
			sc.current = run
			if err := sc.guard(func() error { _, err := fn(goja.Undefined(), ev); return err }); err != nil && !st.reported {
				st.reported = true
				sc.problem(run.def, err)
			}
			sc.current = nil
		}
	}
	// con el botón pulsado sobre una capa, todo es de ella
	if c := st.captured; c != nil {
		if moved {
			send(c, "cursorMove", sc.local(c, x, y))
		}
		if !released && p.Free {
			return
		}
		if hit != nil && hit != c {
			send(hit, "cursorUp", at)
		}
		send(c, "cursorUp", sc.local(c, x, y))
		if hit == c {
			send(c, "cursorClick", at)
		}
		st.captured = nil
		released, pressed = false, pressed && p.Down // si volvió a pulsar, sigue abajo
	}
	if hit != st.hover {
		if st.hover != nil {
			send(st.hover, "cursorLeave", sc.local(st.hover, x, y))
		}
		if hit != nil {
			send(hit, "cursorEnter", at)
		}
		st.hover = hit
	} else if moved && hit != nil {
		send(hit, "cursorMove", at)
	}
	if pressed && hit != nil {
		send(hit, "cursorDown", at)
		st.captured = hit
		if released { // clic más rápido que un fotograma
			send(hit, "cursorUp", at)
			send(hit, "cursorClick", at)
			st.captured = nil
		}
	}
}
