// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package caja

import (
	"fmt"
	"testing"
)

func TestPlaceAndColumns(t *testing.T) {
	// Nombres de una línea de 100×20.
	l := &Layout{Scale: 1, Width: 800, Height: 300, Text: func(string, string) Label {
		return Label{Width: 100, Height: 20, Editable: 20, forLayout: 20, entire: 20}
	}}
	icons := func(n int) (out []*Icon) {
		for i := range n {
			out = append(out, &Icon{Name: fmt.Sprint(i), Size: 48})
		}
		return
	}
	at := func(l []*Icon) (s string) {
		for _, i := range l {
			s += fmt.Sprintf("%g,%g ", i.X, i.Y)
		}
		return
	}
	a := icons(4)
	a[3].Placed, a[3].X, a[3].Y = true, 5000, -80 // guardado en una pantalla más grande: entra en esta
	l.Place(a)
	for i, p := range a {
		b := p.bounds(p.entire)
		if b.Min.X < 0 || b.Min.Y < 0 || b.Max.X > l.Width || b.Max.Y > l.Height {
			t.Errorf("%d fuera de la pantalla: %v", i, b)
		}
		for _, q := range a[:i] {
			if b.Overlaps(q.bounds(q.entire)) {
				t.Errorf("se tapan: %s", at(a))
			}
		}
	}
	c := icons(5)
	l.Columns(c)
	if c[0].X != c[1].X || c[0].Y >= c[1].Y || c[4].X <= c[0].X {
		t.Errorf("columnas: %s", at(c))
	}
}
