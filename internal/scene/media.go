// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

// La «integración multimedia» de Wallpaper Engine: los scripts se enteran de qué suena en los reproductores (título,
// artista, pausa, por dónde va, los colores de la portada) y las capas pueden mostrar la portada ($mediaThumbnail).

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/dop251/goja"

	"github.com/LostXXI/wlselector/internal/media"
)

// MediaSource dice qué suena (internal/media).
type MediaSource interface{ Media() media.State }

// Los eventos de SceneScript de la integración multimedia.
var mediaEventNames = []string{"mediaStatusChanged", "mediaPropertiesChanged", "mediaThumbnailChanged",
	"mediaPlaybackChanged", "mediaTimelineChanged"}

// UsesMedia dice si la escena usa lo que suena en los reproductores; art, si usa la portada (para mostrarla o por
// sus colores). Sirve para no vigilar los reproductores, ni bajar portadas, en las escenas que no los usan.
func (s *Scene) UsesMedia() (uses, art bool) {
	art = s.assets.mediaArt
	for _, d := range s.scripts {
		for _, e := range mediaEventNames {
			if strings.Contains(d.src, e) {
				uses = true
				art = art || e == "mediaThumbnailChanged"
			}
		}
	}
	return uses || art, art
}

// userTexture es una textura que pone el programa en vez de la del autor («usertextures» de los materiales).
type userTexture struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// withUserTextures pone las portadas de lo que suena en sus ranuras. El nombre lleva detrás, tras un salto de línea,
// la imagen del autor: es la que se ve mientras no hay portada (en el editor de Wallpaper Engine, el «hueco»). Las
// demás (null, o el nombre de una opción con la que el usuario elige su imagen) dejan la del autor.
func withUserTextures(textures []*string, user []json.RawMessage) []*string {
	for i, raw := range user {
		var u userTexture
		if json.Unmarshal(raw, &u) != nil || u.Type != "system" || !strings.HasPrefix(u.Name, "$media") {
			continue
		}
		for len(textures) <= i {
			textures = append(textures, nil)
		}
		fallback := ""
		if textures[i] != nil {
			fallback = *textures[i]
		}
		name := u.Name + "\n" + fallback
		textures[i] = &name
	}
	return textures
}

// authorTexture da la imagen del autor de una ranura con portada (para medir la capa: la portada puede tener otra
// forma, y se estira al tamaño que tenía la del autor, como en Wallpaper Engine).
func authorTexture(name string) string {
	if sys, fallback, ok := strings.Cut(name, "\n"); ok && strings.HasPrefix(sys, "$media") {
		return fallback
	}
	return name
}

// mediaTexture da la textura de una ranura con portada: la de lo que suena ($mediaThumbnail) o la anterior
// ($mediaPreviousThumbnail); si no hay, la imagen del autor.
func (r *renderer) mediaTexture(name, effect string) *texture {
	sys, fallback, _ := strings.Cut(name, "\n")
	if r.s.Media != nil {
		st := r.s.Media.Media()
		if st.ThumbSeq != r.mediaSeq || r.mediaTex == nil {
			for _, t := range r.mediaTex {
				if t != nil {
					t.gl.free()
				}
			}
			r.mediaTex, r.mediaSeq = map[string]*texture{}, st.ThumbSeq
		}
		t, ok := r.mediaTex[sys]
		if !ok {
			img := st.Thumb
			if sys == "$mediaPreviousThumbnail" {
				img = st.Previous
			}
			if img != nil {
				w, h := img.Rect.Dx(), img.Rect.Dy()
				t = &texture{gl: upload(img.Pix, w, h, 4, true, true, true), channels: 4,
					res: [4]float32{float32(w), float32(h), float32(w), float32(h)}}
			}
			r.mediaTex[sys] = t
		}
		if t != nil {
			return t
		}
	}
	if fallback == "" {
		return nil
	}
	return r.texture(fallback, effect)
}

// mediaSeen es lo último que se avisó a los scripts.
type mediaSeen struct {
	sent                  bool
	seq, thumbSeq, seeked uint64
	enabled               bool
	playback              int
	props                 [5]string
	duration              float64
	timelineAt            time.Time
}

// mediaEvents avisa a los scripts de lo que cambió en los reproductores (la primera vez, de todo: sin reproductores,
// de que no suena nada, como Wallpaper Engine sin música; muchos guardan ahí los colores o los textos que usan).
// Mientras suena, la posición se avisa una vez por segundo.
func (sc *scripting) mediaEvents() {
	var st media.State
	if sc.r.s.Media != nil {
		st = sc.r.s.Media.Media()
	}
	m := &sc.media
	first := !m.sent
	ticking := st.Playback == media.Playing && time.Since(m.timelineAt) >= time.Second
	if !first && st.Seq == m.seq && st.ThumbSeq == m.thumbSeq && st.Seeked == m.seeked && !ticking {
		return
	}
	vm := sc.vm
	ev := func(kv map[string]any) goja.Value {
		o := vm.NewObject()
		for k, v := range kv {
			o.Set(k, v)
		}
		return o
	}
	color := func(c [3]float64) goja.Value { return sc.newVec(sc.vec3, c[0], c[1], c[2]) }
	// cada script recibe su propio evento (alguno guarda el color y luego lo cambia)
	type call struct {
		name string
		arg  func() goja.Value
	}
	var calls []call
	if first || st.Enabled != m.enabled {
		calls = append(calls, call{"mediaStatusChanged", func() goja.Value { return ev(map[string]any{"enabled": st.Enabled}) }})
	}
	props := [5]string{st.Title, st.Artist, st.Album, st.AlbumArtist, st.Genres}
	newTrack := first || props != m.props
	if newTrack {
		calls = append(calls, call{"mediaPropertiesChanged", func() goja.Value {
			return ev(map[string]any{"title": st.Title, "artist": st.Artist, "subTitle": "", "albumTitle": st.Album,
				"albumArtist": st.AlbumArtist, "genres": st.Genres, "contentType": "music"})
		}})
	}
	if first || st.ThumbSeq != m.thumbSeq {
		c := st.Colors
		if st.Thumb == nil {
			c = media.NoArt()
		}
		calls = append(calls, call{"mediaThumbnailChanged", func() goja.Value {
			return ev(map[string]any{"hasThumbnail": st.Thumb != nil, "primaryColor": color(c.Primary),
				"secondaryColor": color(c.Secondary), "tertiaryColor": color(c.Tertiary), "textColor": color(c.Text),
				"highContrastColor": color(c.HighContrast)})
		}})
	}
	if first || st.Playback != m.playback {
		calls = append(calls, call{"mediaPlaybackChanged", func() goja.Value { return ev(map[string]any{"state": st.Playback}) }})
	}
	if newTrack || ticking || st.Seeked != m.seeked || st.Playback != m.playback || st.Duration != m.duration {
		pos := st.Position()
		calls = append(calls, call{"mediaTimelineChanged", func() goja.Value {
			return ev(map[string]any{"position": pos, "duration": st.Duration})
		}})
		m.timelineAt = time.Now()
	}
	m.sent, m.seq, m.thumbSeq, m.seeked = true, st.Seq, st.ThumbSeq, st.Seeked
	m.enabled, m.playback, m.props, m.duration = st.Enabled, st.Playback, props, st.Duration

	for _, run := range sc.runs {
		if run.failed || run.exports == nil {
			continue
		}
		sc.current = run
		for _, c := range calls {
			f, ok := goja.AssertFunction(run.exports.Get(c.name))
			if !ok {
				continue
			}
			if err := sc.guard(func() error { _, err := f(goja.Undefined(), c.arg()); return err }); err != nil {
				if first { // los fallos de después (con lo que suena) se ven en el script y no se repiten aquí
					sc.problem(run.def, err)
				}
				break
			}
		}
	}
	sc.current = nil
}
