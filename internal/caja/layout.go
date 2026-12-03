// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

// Package caja sabe lo que hace falta para imitar al escritorio de Caja (MATE): dónde coloca cada icono, cómo mide y dibuja los
// nombres, sus ajustes y sus posiciones guardadas. Se compila con «-tags caja», que necesita Pango, cairo, GIO y AT-SPI.
package caja

import (
	"image"
	"math"
)

// Colocación de iconos: traducción de caja-icon-container.c y caja-icon-canvas-item.c (Caja 1.28), con sus constantes.
const (
	pad           = 10 // DESKTOP_PAD_HORIZONTAL y _VERTICAL
	snapX         = 78
	snapY         = 20
	maxTextWidth  = 135
	labelOffset   = 1
	TextPadding   = 4 // TEXT_BACK_PADDING_X
	TextPaddingUp = 1 // TEXT_BACK_PADDING_Y
)

// Label son las medidas de un nombre: las del texto que se dibuja (recortado con «…»), su alto entero y el que cuenta al colocar.
type Label struct {
	Width, Height, Editable int // Editable: solo el nombre, sin los pies de icono
	forLayout, entire       int
}

// Icon es un icono en el lienzo de Caja (unidades de lienzo: píxeles divididos por Scale).
type Icon struct {
	Name, Captions string
	Size           int // píxeles
	Placed         bool
	X, Y           float64
	Start          *image.Point // nuevo: buscarle el primer hueco libre desde aquí
	Label          Label
	layout, entire image.Rectangle // recuadros relativos a su origen
}

// Layout coloca los iconos en una pantalla.
type Layout struct {
	Text          func(name, captions string) Label
	Scale         float64 // tamaño del icono / 48
	Width, Height int     // pantalla menos los paneles, en unidades de lienzo
}

func clamp(x, lo, hi float64) float64 { // CLAMP de GLib
	if x > hi {
		return hi
	}
	return max(x, lo)
}

func clampInt(x, lo, hi int) int { return int(clamp(float64(x), float64(lo), float64(hi))) }

func round(v float64) float64 { return math.Floor(v + .5) } // eel_round

// snap ajusta v a la rejilla con esa función de redondeo.
func snap(f func(float64) float64, v float64, step int) float64 {
	return f((v-pad)/float64(step))*float64(step) + pad
}

// Measure calcula el tamaño del icono con su nombre (caja_icon_canvas_item_ensure_bounds_up_to_date).
func (l *Layout) Measure(i *Icon) {
	i.Label = l.Text(i.Name, i.Captions)
	icon := image.Rect(0, 0, int(float64(i.Size)/l.Scale), int(float64(i.Size)/l.Scale))
	// compute_text_rectangle: el nombre va centrado debajo.
	with := func(height int) image.Rectangle {
		w := float64(i.Label.Width) / l.Scale
		x := icon.Max.X/2 - int(w)/2
		y := icon.Max.Y
		return icon.Union(image.Rectangle{Min: image.Pt(x, y),
			Max: image.Pt(int(float64(x)+w), int(float64(y)+float64(height)/l.Scale+labelOffset/l.Scale))})
	}
	i.layout, i.entire = with(i.Label.forLayout), with(i.Label.entire)
}

// Left es cuánto sobresale el nombre por la izquierda del icono (negativo).
func (i *Icon) Left() int { return i.layout.Min.X }

func (i *Icon) bounds(r image.Rectangle) image.Rectangle {
	r.Max = r.Max.Add(image.Pt(1, 1))
	return r.Add(image.Pt(int(i.X), int(i.Y)))
}

// SetPosition lo pone ahí, pero siempre entero dentro de la pantalla (icon_set_position_full).
func (l *Layout) SetPosition(i *Icon, x, y float64) {
	b := i.bounds(i.entire)
	left, above := i.X-float64(b.Min.X), i.Y-float64(b.Min.Y)
	i.X = clamp(x, pad+left, float64(l.Width-pad-b.Dx())+left)
	i.Y = clamp(y, pad+above, float64(l.Height-pad-b.Dy())+above)
}

// Snap ajusta una posición a la rejilla (snap_position).
func (l *Layout) Snap(i *Icon, x, y int) (int, int) {
	size := int(float64(i.Size) / l.Scale)
	if x+size/2 < pad+snapX {
		x = pad + snapX - size/2
	}
	if x+size/2 > l.Width-(pad+snapX) {
		x = l.Width - (pad + snapX + size/2)
	}
	if y+size < pad+snapY {
		y = pad + snapY - size
	}
	if y+size > l.Height-(pad+snapY) {
		y = l.Height - (pad + snapY + size/2)
	}
	return int(snap(round, float64(x+size/2), snapX)) - size/2, int(snap(round, float64(y+size), snapY)) - size
}

// grid es la PlacementGrid de Caja: qué casillas están ocupadas.
type grid struct {
	cols, rows int
	used       map[image.Point]bool
}

// cells son las casillas que toca un recuadro, las dos esquinas incluidas.
func (g *grid) cells(r image.Rectangle) image.Rectangle {
	cell := func(v, step int) int { return int(math.Floor(float64(v-pad) / float64(step))) }
	x, y := clampInt(cell(r.Min.X, snapX), 0, g.cols-1), clampInt(cell(r.Min.Y, snapY), 0, g.rows-1)
	return image.Rect(x, y, clampInt(cell(r.Max.X, snapX), x, g.cols-1)+1, clampInt(cell(r.Max.Y, snapY), y, g.rows-1)+1)
}

func (g *grid) each(r image.Rectangle, f func(image.Point)) {
	for x := r.Min.X; x < r.Max.X; x++ {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			f(image.Pt(x, y))
		}
	}
}

func (g *grid) free(r image.Rectangle) bool {
	ok := true
	g.each(r, func(p image.Point) { ok = ok && !g.used[p] })
	return ok
}

// FindEmpty es el primer hueco libre desde (x, y) (find_empty_location).
func (l *Layout) FindEmpty(placed []*Icon, i *Icon, x, y int) (int, int) {
	g := grid{l.Width / snapX, l.Height / snapY, map[image.Point]bool{}}
	if g.cols <= 0 || g.rows <= 0 {
		return x, y
	}
	for _, p := range placed {
		g.each(g.cells(p.bounds(p.layout)), func(c image.Point) { g.used[c] = true })
	}
	size, height := i.bounds(i.layout).Size(), i.bounds(i.entire).Dy()
	x, y = l.Snap(i, x, y)
	for {
		newColumn := y+height+pad > l.Height
		if !newColumn && g.free(g.cells(image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y).Add(size)})) {
			return x, y
		}
		y += snapY
		if newColumn {
			for y = int(pad + snapY - float64(i.Size)/l.Scale); y < pad; y += snapY {
			}
			x += snapX
		}
		if x+size.X >= l.Width {
			return x, y
		}
	}
}

// Place coloca los nuevos. Comprobado contra Caja 1.28: al arrancar añade los iconos en varias tandas, así que en la práctica
// todos van al primer hueco libre desde la primera columna, no por columnas.
func (l *Layout) Place(icons []*Icon) {
	var placed []*Icon
	for _, i := range icons {
		l.Measure(i)
		if i.Placed {
			x, y := i.X, i.Y
			i.X, i.Y = 0, 0
			l.SetPosition(i, x, y)
			placed = append(placed, i)
		}
	}
	for _, i := range icons {
		if i.Placed {
			continue
		}
		i.X, i.Y = 0, 0
		size := float64(i.Size) / l.Scale
		x, y := int(pad+snapX/2-size/2), int(pad+snapY-size)
		if i.Start != nil {
			x, y = i.Start.X, i.Start.Y
		}
		x, y = l.FindEmpty(placed, i, x, y)
		l.SetPosition(i, float64(x), float64(y))
		i.Placed = true
		placed = append(placed, i)
	}
}

// Columns los recoloca todos en columnas de arriba abajo (lay_down_icons_vertical_desktop): «Organizar por nombre».
func (l *Layout) Columns(icons []*Icon) {
	for _, i := range icons {
		l.Measure(i)
		i.X, i.Y = 0, 0
	}
	down := func(i *Icon, y int) int { // la base del icono, en la rejilla
		size := float64(i.Size) / l.Scale
		return int(snap(math.Ceil, float64(int(float64(y)+size)), snapY) - size)
	}
	for x, start := pad, 0; start < len(icons); {
		y, width := pad, 0
		for _, i := range icons[start:] {
			b := i.bounds(i.layout)
			y = down(i, y)
			if y != pad && y+i.bounds(i.entire).Dy() > l.Height {
				break
			}
			width = max(width, b.Dx())
			y += b.Dy() + pad
		}
		center := int(snap(math.Ceil, float64(x+width/2), snapX))
		column := center - x + width/2
		y = pad
		p := start
		for ; p < len(icons); p++ {
			i := icons[p]
			height := i.bounds(i.layout).Dy()
			y = down(i, y)
			if y != pad && y > l.Height-i.bounds(i.entire).Dy() && p != start {
				x += column + pad
				break
			}
			l.SetPosition(i, float64(center)-float64(i.Size)/l.Scale/2, float64(y))
			i.Placed = true
			y += height + pad
		}
		start = p
	}
}
