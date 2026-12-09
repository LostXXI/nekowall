// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import "math"

// Cámara que sigue al ratón (opción de WLSelector; Wallpaper Engine no la tiene): la escena se ve ampliada y la vista se
// desliza, suave, hacia donde va el ratón, sin salirse nunca de lo que se ve sin cámara (no aparecen bordes vacíos).
// Va en la proyección: todo se sigue dibujando a la resolución de la pantalla (nítido), y el ratón de los scripts, los
// efectos, las partículas y los clics se mide con la misma vista. Se suma al paralaje del autor, si lo hay.

// cameraDelay es lo que tarda la cámara en alcanzar al ratón (constante de tiempo, en segundos).
const cameraDelay = 0.35

// SetCamera pone la ampliación de la cámara que sigue al ratón (1,1 = 110 %); 1 la quita. Se puede cambiar mientras
// se dibuja, desde otra goroutine: la vista pasa a la nueva poco a poco.
func (s *Scene) SetCamera(zoom float64) {
	s.camera.Store(math.Float64bits(max(1, min(zoom, 2))))
}

func (s *Scene) cameraZoom() float64 {
	if b := s.camera.Load(); b != 0 {
		return math.Float64frombits(b)
	}
	return 1
}

// camera es la cámara del renderizador.
type camera struct {
	zoom float64    // ampliación de ahora (1 = sin cámara)
	at   [2]float64 // hacia dónde mira: de −1 a 1 en cada eje (de un borde de lo que se puede recorrer al otro)
	set  bool       // ya se colocó (la primera vez, sin transición)
}

// moveCamera lleva la cámara hacia el ratón, y hacia la ampliación pedida, en dt segundos. Sin ratón de verdad (la vista
// previa, el bucle grabado), mira al centro.
func (r *renderer) moveCamera(dt float64) {
	z := r.s.cameraZoom()
	var want [2]float64
	if z > 1 && r.mouseLive {
		want = [2]float64{max(-1, min(2*r.cursor[0]-1, 1)), max(-1, min(2*r.cursor[1]-1, 1))}
	}
	if !r.cam.set {
		r.cam = camera{zoom: z, at: want, set: true}
		return
	}
	k := 1 - math.Exp(-max(0, min(dt, 0.25))/cameraDelay)
	r.cam.zoom += (z - r.cam.zoom) * k
	r.cam.at[0] += (want[0] - r.cam.at[0]) * k
	r.cam.at[1] += (want[1] - r.cam.at[1]) * k
}

// view es la escala (píxeles de la salida por unidad de la escena) y el centro de lo que se ve, con la cámara. El centro
// se mueve como mucho lo que sobra de lo que se ve sin cámara: con el ratón en un borde, ese borde de la vista coincide
// con el de la vista sin cámara.
func (r *renderer) view() (k, cx, cy float64) {
	z := max(1, r.cam.zoom)
	mx := float64(r.w) / (2 * r.k) * (1 - 1/z)
	my := float64(r.h) / (2 * r.k) * (1 - 1/z)
	return r.k * z, r.s.Width/2 + r.cam.at[0]*mx, r.s.Height/2 - r.cam.at[1]*my
}
