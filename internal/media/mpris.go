// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package media dice qué suena en los reproductores del escritorio (Spotify, el navegador, Elisa, VLC…), para la
// «integración multimedia» de las escenas de Wallpaper Engine: el título, el artista, si suena o está en pausa, por
// dónde va y la portada con sus colores. Lo lee por D-Bus (MPRIS, el estándar de los escritorios de Linux), con un
// cliente propio (dbus.go). Solo lee: no controla los reproductores ni guarda nada.
package media

import (
	"image"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// Estados de reproducción, como MediaPlaybackEvent de Wallpaper Engine.
const (
	Stopped = 0
	Playing = 1
	Paused  = 2
)

// State es lo que suena ahora en el reproductor que se está usando.
type State struct {
	Enabled  bool   // hay conexión con el bus (la integración funciona, suene algo o no)
	Seq      uint64 // cambia con cualquier cambio (salvo el avance normal de la posición)
	Playback int    // Stopped, Playing o Paused
	Player   string // org.mpris.MediaPlayer2.spotify…

	Title, Artist, Album, AlbumArtist, Genres string
	Duration                                  float64 // segundos (0 si no se sabe)

	position float64   // segundos, en posAt
	posAt    time.Time // cuándo se supo
	rate     float64
	Seeked   uint64 // cambia cuando la posición salta (otra canción, o se movió la barra)

	// La portada (como mucho 512×512) y la anterior (las escenas fundan una en otra), con sus colores.
	ThumbSeq        uint64
	Thumb, Previous *image.RGBA
	Colors          Colors
}

// Position es por dónde va, en segundos (contando lo que avanzó desde que se supo).
func (s State) Position() float64 {
	p := s.position
	if s.Playback == Playing && !s.posAt.IsZero() {
		p += time.Since(s.posAt).Seconds() * s.rate
	}
	if s.Duration > 0 {
		p = min(p, s.Duration)
	}
	return max(p, 0)
}

// Watcher sigue los reproductores en otro hilo. Media se puede llamar desde cualquiera.
type Watcher struct {
	mu     sync.Mutex
	st     State
	thumbs bool
	stop   chan struct{}
	wg     sync.WaitGroup
	// del hilo que vigila
	players map[string]*player // por nombre (org.mpris.MediaPlayer2.x)
	owners  map[string]string  // nombre único (:1.42) → nombre
	art     string             // la portada que se pidió por última vez
}

type player struct {
	status  string // Playing, Paused, Stopped
	meta    map[string]any
	pos     float64
	posAt   time.Time
	rate    float64
	playing time.Time // cuándo empezó a sonar (el que empezó último es el que se usa)
	touched time.Time
}

// Watch empieza a vigilar. thumbnails: bajar y leer las portadas (solo si la escena las usa: algunas están en
// internet, p. ej. las de Spotify). Si no hay D-Bus, lo reintenta cada pocos segundos.
func Watch(thumbnails bool) *Watcher {
	w := &Watcher{thumbs: thumbnails, stop: make(chan struct{})}
	w.wg.Add(1)
	go w.run()
	return w
}

// Media da el estado de ahora.
func (w *Watcher) Media() State {
	if w == nil {
		return State{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.st
}

// Close deja de vigilar.
func (w *Watcher) Close() {
	if w == nil {
		return
	}
	select {
	case <-w.stop:
	default:
		close(w.stop)
	}
	w.wg.Wait()
}

func (w *Watcher) sleep(d time.Duration) bool {
	select {
	case <-w.stop:
		return false
	case <-time.After(d):
		return true
	}
}

const (
	mprisPrefix = "org.mpris.MediaPlayer2."
	mprisPath   = "/org/mpris/MediaPlayer2"
	playerIface = "org.mpris.MediaPlayer2.Player"
	propsIface  = "org.freedesktop.DBus.Properties"
	busName     = "org.freedesktop.DBus"
	busPath     = "/org/freedesktop/DBus"
)

func (w *Watcher) run() {
	defer w.wg.Done()
	for {
		c, err := dial(sessionAddress())
		if err == nil {
			w.watch(c)
			c.close()
		}
		w.mu.Lock()
		if w.st.Enabled || w.st.Player != "" {
			w.st = State{Seq: w.st.Seq + 1, ThumbSeq: w.st.ThumbSeq}
		}
		w.mu.Unlock()
		if !w.sleep(5 * time.Second) {
			return
		}
	}
}

// watch sigue los reproductores hasta que se cierra la conexión o se pide parar.
func (w *Watcher) watch(c *conn) {
	w.players, w.owners = map[string]*player{}, map[string]string{}
	for _, rule := range []string{
		"type='signal',interface='" + propsIface + "',member='PropertiesChanged',path='" + mprisPath + "'",
		"type='signal',interface='" + playerIface + "',member='Seeked',path='" + mprisPath + "'",
		"type='signal',sender='" + busName + "',interface='" + busName + "',member='NameOwnerChanged',arg0namespace='org.mpris.MediaPlayer2'",
	} {
		if _, err := c.call(busName, busPath, busName, "AddMatch", "s", rule); err != nil {
			return
		}
	}
	r, err := c.call(busName, busPath, busName, "ListNames", "")
	if err != nil || len(r.body) == 0 {
		return
	}
	names, _ := r.body[0].([]string)
	for _, n := range names {
		if strings.HasPrefix(n, mprisPrefix) {
			w.add(c, n)
		}
	}
	w.mu.Lock()
	w.st.Enabled = true
	w.st.Seq++
	w.mu.Unlock()
	w.publish(c)

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-c.done:
			return
		case <-c.notify:
			for _, m := range c.take() {
				w.signal(c, m)
			}
			w.publish(c)
		case <-tick.C:
			// la posición no se avisa sola: se pregunta al que suena (y se corrige lo que haya desviado)
			if n, p := w.activePlayer(); p != nil && p.status == "Playing" {
				w.refreshPosition(c, n, p)
				w.publish(c)
			}
		}
	}
}

// add lee un reproductor que apareció.
func (w *Watcher) add(c *conn, name string) {
	if r, err := c.call(busName, busPath, busName, "GetNameOwner", "s", name); err == nil && len(r.body) > 0 {
		if owner, ok := r.body[0].(string); ok {
			w.owners[owner] = name
		}
	}
	p := &player{rate: 1, touched: time.Now()}
	w.players[name] = p
	r, err := c.call(name, mprisPath, propsIface, "GetAll", "s", playerIface)
	if err != nil || len(r.body) == 0 {
		return
	}
	props, _ := r.body[0].(map[string]any)
	w.apply(p, props)
	if v, ok := props["Position"]; ok {
		p.pos, p.posAt = micros(v), time.Now()
	}
}

func (w *Watcher) remove(name string) {
	delete(w.players, name)
	for k, v := range w.owners {
		if v == name {
			delete(w.owners, k)
		}
	}
}

// apply aplica propiedades de un reproductor (de GetAll o de PropertiesChanged).
func (w *Watcher) apply(p *player, props map[string]any) {
	p.touched = time.Now()
	if v, ok := props["PlaybackStatus"].(string); ok {
		if v == "Playing" && p.status != "Playing" {
			p.playing = time.Now()
		}
		if p.status == "Playing" && v != "Playing" {
			p.pos += time.Since(p.posAt).Seconds() * p.rate // se queda donde iba
			p.posAt = time.Now()
		}
		p.status = v
	}
	if v, ok := props["Rate"]; ok {
		if f := number(v); f > 0 {
			p.rate = f
		}
	}
	if v, ok := props["Metadata"].(map[string]any); ok {
		if trackOf(v) != trackOf(p.meta) { // otra canción: empieza de cero (hasta que se pregunte)
			p.pos, p.posAt = 0, time.Now()
		}
		p.meta = v
	}
}

// signal atiende una señal del bus.
func (w *Watcher) signal(c *conn, m *message) {
	switch {
	case m.iface == busName && m.member == "NameOwnerChanged" && len(m.body) == 3:
		name, _ := m.body[0].(string)
		owner, _ := m.body[2].(string)
		if !strings.HasPrefix(name, mprisPrefix) {
			return
		}
		w.remove(name)
		if owner != "" {
			w.add(c, name)
		}
	case m.iface == propsIface && m.member == "PropertiesChanged" && len(m.body) >= 2:
		if iface, _ := m.body[0].(string); iface != playerIface {
			return
		}
		name := w.owners[m.sender]
		p := w.players[name]
		if p == nil {
			return
		}
		props, _ := m.body[1].(map[string]any)
		w.apply(p, props)
		if _, ok := props["Metadata"]; ok {
			w.refreshPosition(c, name, p)
		}
	case m.iface == playerIface && m.member == "Seeked" && len(m.body) == 1:
		if p := w.players[w.owners[m.sender]]; p != nil {
			p.pos, p.posAt = micros(m.body[0]), time.Now()
			w.mu.Lock()
			w.st.Seeked++
			w.mu.Unlock()
		}
	}
}

func (w *Watcher) refreshPosition(c *conn, name string, p *player) {
	r, err := c.call(name, mprisPath, propsIface, "Get", "ss", playerIface, "Position")
	if err != nil || len(r.body) == 0 {
		return
	}
	now := micros(r.body[0])
	if p.status == "Playing" {
		guess := p.pos + time.Since(p.posAt).Seconds()*p.rate
		if d := now - guess; d > 2 || d < -2 { // saltó (se movió la barra sin avisar)
			w.mu.Lock()
			w.st.Seeked++
			w.mu.Unlock()
		}
	}
	p.pos, p.posAt = now, time.Now()
}

// activePlayer elige el reproductor: el que empezó a sonar el último; si no suena ninguno, el último que se tocó y
// tiene algo puesto.
func (w *Watcher) activePlayer() (string, *player) {
	var best string
	var bp *player
	for _, n := range slices.Sorted(maps.Keys(w.players)) {
		p := w.players[n]
		switch {
		case p.status == "Playing":
			if bp == nil || bp.status != "Playing" || p.playing.After(bp.playing) {
				best, bp = n, p
			}
		case bp != nil && bp.status == "Playing":
		case p.status == "Paused" || (p.meta != nil && str(p.meta["xesam:title"]) != ""):
			if bp == nil || p.touched.After(bp.touched) {
				best, bp = n, p
			}
		}
	}
	return best, bp
}

// publish deja el estado al día con el reproductor elegido (y pide su portada si cambió).
func (w *Watcher) publish(c *conn) {
	name, p := w.activePlayer()
	next := State{Enabled: true, Player: name, rate: 1}
	art := ""
	if p != nil {
		switch p.status {
		case "Playing":
			next.Playback = Playing
		case "Paused":
			next.Playback = Paused
		}
		m := p.meta
		next.Title = str(m["xesam:title"])
		next.Artist = strings.Join(strs(m["xesam:artist"]), ", ")
		next.Album = str(m["xesam:album"])
		next.AlbumArtist = strings.Join(strs(m["xesam:albumArtist"]), ", ")
		next.Genres = strings.Join(strs(m["xesam:genre"]), ", ")
		next.Duration = micros(m["mpris:length"])
		next.position, next.posAt, next.rate = p.pos, p.posAt, p.rate
		art = str(m["mpris:artUrl"])
	}
	w.mu.Lock()
	cur := w.st
	same := cur.Enabled == next.Enabled && cur.Player == next.Player && cur.Playback == next.Playback &&
		cur.Title == next.Title && cur.Artist == next.Artist && cur.Album == next.Album &&
		cur.AlbumArtist == next.AlbumArtist && cur.Genres == next.Genres && cur.Duration == next.Duration
	next.Seq, next.Seeked = cur.Seq, cur.Seeked
	if !same {
		next.Seq++
	}
	next.ThumbSeq, next.Thumb, next.Previous, next.Colors = cur.ThumbSeq, cur.Thumb, cur.Previous, cur.Colors
	w.st = next
	w.mu.Unlock()
	if w.thumbs && art != w.art {
		w.art = art
		go w.fetchArt(art)
	}
}

// fetchArt baja y lee la portada; si sigue siendo la de lo que suena, la pone (la de antes pasa a «Previous»).
func (w *Watcher) fetchArt(url string) {
	var img *image.RGBA
	if url != "" {
		img = loadArt(url)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.art != url {
		return
	}
	if img == nil && w.st.Thumb == nil {
		return
	}
	w.st.Previous, w.st.Thumb = w.st.Thumb, img
	w.st.Colors = paletteOf(img)
	w.st.ThumbSeq++
	w.st.Seq++
}

// ── Valores de MPRIS ────────────────────────────────────────────────────────

func str(v any) string {
	s, _ := v.(string)
	return s
}

func strs(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case string:
		if x != "" {
			return []string{x}
		}
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func number(v any) float64 {
	switch x := v.(type) {
	case int64:
		return float64(x)
	case uint64:
		return float64(x)
	case int32:
		return float64(x)
	case uint32:
		return float64(x)
	case float64:
		return x
	case byte:
		return float64(x)
	}
	return 0
}

// micros pasa microsegundos (como da MPRIS la duración y la posición) a segundos.
func micros(v any) float64 { return max(number(v), 0) / 1e6 }

// trackOf identifica una canción (para saber si cambió).
func trackOf(m map[string]any) string {
	if m == nil {
		return ""
	}
	if id := str(m["mpris:trackid"]); id != "" && !strings.HasSuffix(id, "/NoTrack") {
		return id + "|" + str(m["xesam:title"])
	}
	return str(m["xesam:title"]) + "|" + strings.Join(strs(m["xesam:artist"]), ",") + "|" + str(m["xesam:url"])
}
