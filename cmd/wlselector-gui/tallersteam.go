// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"slices"

	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/steam"
)

// Workshop de Steam (solo Wallpaper Engine): buscar en la página pública del Workshop y ver las suscripciones que
// SteamCMD ya tiene en el equipo. Las descargas van por «Descargar con enlace» (link-download --format steam), que ya
// sabe de formatos, conversiones, sesión de Steam y contenido para adultos.
type steamShop struct {
	o    *qml.Object
	rows *qml.Model

	q          steam.Query
	mine       bool // viendo «Mis suscripciones»
	page       int  // última página cargada
	pages      int
	loading    bool
	generation int // descarta respuestas de búsquedas anteriores
	seen       map[string]bool
	library    []string

	thumbing map[string]bool // miniaturas que se están preparando
	slots    chan struct{}   // como mucho 6 a la vez
}

func connectSteamShop() bool {
	o := qml.NewObject("TallerSteam.qml")
	if o == nil {
		return false
	}
	s := &steamShop{o: o, rows: o.Model("model", "wp"), thumbing: map[string]bool{}, slots: make(chan struct{}, 6)}
	go steam.PruneThumbs()
	o.Do("search", func(a qml.Args) {
		s.start(steam.Query{Text: a.Str(0), Sort: a.Str(1), Type: a.Str(2), Genres: a.Strs(3), Resolution: a.Str(4), Page: 1}, false)
	})
	o.Do("subscribed", func(qml.Args) { s.start(steam.Query{}, true) })
	o.Do("loadMore", func(qml.Args) { s.loadMore() })
	o.Do("setLibraryPaths", func(a qml.Args) { s.library = a.Strs(0); s.markDownloaded() })
	o.Handle("fileFor", func(a qml.Args) any { return steam.Downloaded()[a.Str(0)] })
	o.Handle("thumb", func(a qml.Args) any { return s.thumb(a.Str(0)) })
	o.Expose("SteamWorkshop")
	return true
}

// start empieza una búsqueda nueva (o la lista de suscripciones).
func (s *steamShop) start(q steam.Query, mine bool) {
	s.generation++
	s.q, s.mine, s.page, s.pages, s.seen = q, mine, 0, 1, map[string]bool{}
	s.rows.Reset(nil)
	s.o.Set(map[string]any{"count": 0, "total": 0, "error": "", "searched": false, "mine": mine})
	s.loading = false
	s.loadMore()
}

// loadMore pide la página siguiente (no hace nada si ya está pidiendo o no hay más).
func (s *steamShop) loadMore() {
	if s.loading || s.page >= s.pages {
		return
	}
	s.loading = true
	s.o.Set(map[string]any{"loading": true})
	gen, q, mine := s.generation, s.q, s.mine
	q.Page = s.page + 1
	go func() {
		var r steam.Results
		var err error
		if mine {
			r.Items, err = steam.Subscribed()
			r.Page, r.Pages, r.Total = 1, 1, len(r.Items)
		} else {
			r, err = steam.Browse(q)
		}
		qml.Post(func() { s.received(gen, q.Page, r, err) })
	}()
}

func (s *steamShop) received(gen, page int, r steam.Results, err error) {
	if gen != s.generation {
		return
	}
	s.loading = false
	if err != nil {
		s.o.Set(map[string]any{"loading": false, "error": err.Error(), "searched": true})
		return
	}
	s.page, s.pages = page, max(page, min(r.Pages, 1000))
	var rows []map[string]any
	for _, it := range r.Items {
		if !s.seen[it.ID] { // entre páginas pueden repetirse (los populares cambian mientras se baja)
			s.seen[it.ID] = true
			rows = append(rows, map[string]any{"wp": it})
		}
	}
	s.rows.Append(rows)
	s.o.Set(map[string]any{"loading": false, "error": "", "searched": true, "count": len(s.seen), "total": r.Total,
		"more": s.page < s.pages})
	s.markDownloaded()
}

// thumb es la miniatura fija de una vista previa (file://…) si ya está; si no, la prepara y avisa con thumbReady. Si no
// se puede preparar, thumbReady trae la vista previa tal cual.
func (s *steamShop) thumb(preview string) string {
	if p := steam.ThumbCached(preview); p != "" {
		return "file://" + p
	}
	if preview == "" || s.thumbing[preview] {
		return ""
	}
	s.thumbing[preview] = true
	go func() {
		s.slots <- struct{}{}
		p, err := steam.Thumb(preview)
		<-s.slots
		source := preview
		if err == nil {
			source = "file://" + p
		}
		qml.Post(func() {
			delete(s.thumbing, preview)
			s.o.Emit("thumbReady", preview, source)
		})
	}()
	return ""
}

// markDownloaded dice qué fondos de Steam ya están en la biblioteca.
func (s *steamShop) markDownloaded() {
	ids := []string{}
	for id, path := range steam.Downloaded() {
		if slices.Contains(s.library, path) {
			ids = append(ids, id)
		}
	}
	s.o.Set(map[string]any{"downloaded": ids})
}
