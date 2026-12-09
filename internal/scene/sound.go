// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"encoding/json"
	"math/rand/v2"

	"github.com/LostXXI/wlselector/internal/audio"
)

// soundLayer es una capa de sonido: música o ambiente que trae la escena. Formato aprendido de las escenas:
// "sound": [archivos], "playbackmode": "loop" (en orden y vuelta a empezar), "random" (uno al azar cada
// mintime–maxtime segundos) o "single" (una vez), "volume" (0–1), "startsilent" (espera a que un script la ponga).
type soundLayer struct {
	files      []string
	mode       string
	volume     float64
	silent     bool
	minT, maxT float64

	decided bool    // ya arrancó sola (o un script decidió por ella)
	playing bool    // para los scripts: está sonando o en pausa
	paused  bool    // la pausó un script
	cur     int     // el archivo que suena
	waitTo  float64 // al azar: segundo de la escena en que suena el siguiente (0 = ninguno pendiente)
	track   *audio.Track
}

// parseSound lee una capa de sonido (o nil si no trae archivos).
func parseSound(o map[string]json.RawMessage) *soundLayer {
	var files []string
	if json.Unmarshal(o["sound"], &files) != nil || len(files) == 0 {
		return nil
	}
	sl := &soundLayer{files: files, mode: "loop", volume: 1, minT: 1, maxT: 5}
	json.Unmarshal(o["playbackmode"], &sl.mode)
	if v, ok := o["volume"]; ok {
		sl.volume = parseProp(v, 1).at(0)[0]
	}
	if v, ok := o["startsilent"]; ok {
		sl.silent = parseProp(v, 0).at(0)[0] != 0
	}
	if v, ok := o["mintime"]; ok {
		sl.minT = parseProp(v, 1).at(0)[0]
	}
	if v, ok := o["maxtime"]; ok {
		sl.maxT = max(parseProp(v, 5).at(0)[0], sl.minT)
	}
	return sl
}

// HasSounds dice si la escena trae música o sonidos propios.
func (s *Scene) HasSounds() bool {
	for _, o := range s.others {
		if o.sound != nil {
			return true
		}
	}
	return false
}

// sounds avanza los sonidos de la escena hasta el segundo t: arranca los que no esperan a un script, encadena los
// de la lista y programa los que suenan al azar.
func (r *renderer) sounds(t float64) {
	p := r.s.Player
	if p != nil {
		p.Tick()
	}
	for _, o := range r.s.others {
		sl := o.sound
		if sl == nil {
			continue
		}
		if !sl.decided {
			sl.decided = true
			if !sl.silent {
				r.playSound(sl, t)
			}
			continue
		}
		if !sl.playing || sl.paused {
			continue
		}
		if sl.track == nil {
			if sl.waitTo > 0 && t >= sl.waitTo {
				r.startFile(sl, rand.IntN(len(sl.files)))
			}
			continue
		}
		if p == nil || !p.Ended(sl.track) {
			continue
		}
		sl.track = nil
		switch sl.mode {
		case "random":
			sl.waitTo = t + sl.minT + rand.Float64()*(sl.maxT-sl.minT)
		case "single":
			sl.playing = false
		default: // en bucle: el siguiente de la lista
			r.startFile(sl, (sl.cur+1)%len(sl.files))
		}
	}
}

// playSound la pone a sonar desde el principio (o la reanuda si estaba en pausa).
func (r *renderer) playSound(sl *soundLayer, t float64) {
	sl.decided = true
	if sl.paused {
		sl.paused = false
		if sl.track != nil && r.s.Player != nil {
			r.s.Player.Pause(sl.track, false)
		}
		return
	}
	if sl.playing {
		return
	}
	sl.playing = true
	i := 0
	if sl.mode == "random" {
		i = rand.IntN(len(sl.files))
	}
	r.startFile(sl, i)
}

func (r *renderer) startFile(sl *soundLayer, i int) {
	sl.cur, sl.waitTo = i, 0
	if r.s.Player == nil {
		return
	}
	name := sl.files[i]
	// en bucle y con un solo archivo, lo repite mpv (sin hueco entre vuelta y vuelta)
	loop := sl.mode != "random" && sl.mode != "single" && len(sl.files) == 1
	sl.track = r.s.Player.Play(name, func() ([]byte, error) { return r.s.assets.read(name, "") }, loop, sl.volume)
}

func (r *renderer) stopSound(sl *soundLayer) {
	sl.decided = true
	if sl.track != nil && r.s.Player != nil {
		r.s.Player.Stop(sl.track)
	}
	sl.track, sl.playing, sl.paused, sl.waitTo = nil, false, false, 0
}

func (r *renderer) pauseSound(sl *soundLayer) {
	sl.decided = true
	if !sl.playing || sl.paused {
		return
	}
	sl.paused = true
	if sl.track != nil && r.s.Player != nil {
		r.s.Player.Pause(sl.track, true)
	}
}

func (r *renderer) soundVolume(sl *soundLayer, v float64) {
	sl.volume = min(max(v, 0), 1)
	if sl.track != nil && r.s.Player != nil {
		r.s.Player.SetVolume(sl.track, sl.volume)
	}
}

// stopSounds lo calla todo (al dejar de dibujar la escena).
func (r *renderer) stopSounds() {
	for _, o := range r.s.others {
		if o.sound != nil {
			r.stopSound(o.sound)
		}
	}
}
