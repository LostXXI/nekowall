// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package jsonv lee JSON de otros programas (niri, kscreen-doctor, yt-dlp…) sin definir sus tipos: lo que
// falte o tenga otro tipo da el valor por defecto en lugar de un error.
package jsonv

import (
	"bytes"
	"encoding/json"
)

// V es un valor JSON cualquiera (también «no existe»).
type V struct{ Any any }

// Parse devuelve false si el texto no es JSON.
func Parse(text []byte) (V, bool) {
	var v any
	if json.Unmarshal(text, &v) != nil {
		return V{}, false
	}
	return V{v}, true
}

// Get entra en un objeto por sus claves.
func (v V) Get(keys ...string) V {
	for _, k := range keys {
		m, _ := v.Any.(map[string]any)
		v = V{m[k]}
	}
	return v
}

// At es el elemento i de una lista.
func (v V) At(i int) V {
	if l, ok := v.Any.([]any); ok && i >= 0 && i < len(l) {
		return V{l[i]}
	}
	return V{}
}

func (v V) List() []V {
	l, _ := v.Any.([]any)
	out := make([]V, len(l))
	for i := range l {
		out[i] = V{l[i]}
	}
	return out
}

func (v V) IsList() bool { _, ok := v.Any.([]any); return ok }

func (v V) Map() map[string]any { m, _ := v.Any.(map[string]any); return m }

func (v V) Str() (string, bool) { s, ok := v.Any.(string); return s, ok }

func (v V) StrOr(d string) string {
	if s, ok := v.Str(); ok {
		return s
	}
	return d
}

func (v V) Num() (float64, bool) { f, ok := v.Any.(float64); return f, ok }

func (v V) NumOr(d float64) float64 {
	if f, ok := v.Num(); ok {
		return f
	}
	return d
}

func (v V) Int() int { return int(v.NumOr(0)) }

// BoolOr devuelve el booleano, o d si no lo es.
func (v V) BoolOr(d bool) bool {
	if b, ok := v.Any.(bool); ok {
		return b
	}
	return d
}

// Text convierte a JSON en una línea, sin escapar < > & (las rutas y enlaces quedan legibles, y Plasma y mpv
// reciben la ruta tal cual).
func Text(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return "null"
	}
	return string(bytes.TrimRight(b.Bytes(), "\n"))
}
