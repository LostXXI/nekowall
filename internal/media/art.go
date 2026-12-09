// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package media

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/draw"
	_ "image/gif" // portadas en GIF
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

// maxArt es el lado más largo con que se guarda una portada.
const maxArt = 512

// loadArt lee la portada de mpris:artUrl: un archivo (file://, lo normal en los navegadores y reproductores locales),
// una dirección de internet (https://, p. ej. Spotify) o datos en la propia dirección (data:). nil si no se pudo.
func loadArt(u string) *image.RGBA {
	var data []byte
	switch {
	case strings.HasPrefix(u, "file://"):
		p, err := url.Parse(u)
		if err != nil {
			return nil
		}
		f, err := os.Open(p.Path)
		if err != nil {
			return nil
		}
		data, _ = io.ReadAll(io.LimitReader(f, 20<<20))
		f.Close()
	case strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://"):
		client := &http.Client{Timeout: 10 * time.Second}
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return nil
		}
		req.Header.Set("User-Agent", "WLSelector")
		resp, err := client.Do(req)
		if err != nil {
			return nil
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil
		}
		data, _ = io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	case strings.HasPrefix(u, "data:"):
		_, b64, ok := strings.Cut(u, ";base64,")
		if !ok {
			return nil
		}
		data, _ = base64.StdEncoding.DecodeString(b64)
	case strings.HasPrefix(u, "/"):
		data, _ = os.ReadFile(u)
	}
	if len(data) == 0 {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return shrink(img, maxArt)
}

// shrink pasa la imagen a RGBA con el lado más largo como mucho de n píxeles (media de los píxeles que caen en cada
// uno: sin dientes de sierra).
func shrink(img image.Image, n int) *image.RGBA {
	b := img.Bounds()
	src := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	w, h := b.Dx(), b.Dy()
	if w <= n && h <= n {
		return src
	}
	k := float64(n) / float64(max(w, h))
	dw, dh := max(1, int(math.Round(float64(w)*k))), max(1, int(math.Round(float64(h)*k)))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		y0, y1 := y*h/dh, max((y+1)*h/dh, y*h/dh+1)
		for x := range dw {
			x0, x1 := x*w/dw, max((x+1)*w/dw, x*w/dw+1)
			var s [4]int
			for yy := y0; yy < y1; yy++ {
				row := src.Pix[yy*src.Stride:]
				for xx := x0; xx < x1; xx++ {
					p := row[xx*4 : xx*4+4]
					s[0] += int(p[0])
					s[1] += int(p[1])
					s[2] += int(p[2])
					s[3] += int(p[3])
				}
			}
			c := (y1 - y0) * (x1 - x0)
			o := dst.Pix[y*dst.Stride+x*4:]
			o[0], o[1], o[2], o[3] = uint8(s[0]/c), uint8(s[1]/c), uint8(s[2]/c), uint8(s[3]/c)
		}
	}
	return dst
}

// Colors son los colores de la portada que Wallpaper Engine da a las escenas (mediaThumbnailChanged): el principal,
// el segundo y el tercero más presentes (distintos entre sí), uno para escribir encima del principal y el que más
// contrasta con él. De 0 a 1.
type Colors struct {
	Primary, Secondary, Tertiary, Text, HighContrast [3]float64
}

// noArt son los colores sin portada (grises).
var noArt = Colors{
	Primary: [3]float64{0.15, 0.15, 0.15}, Secondary: [3]float64{0.3, 0.3, 0.3}, Tertiary: [3]float64{0.5, 0.5, 0.5},
	Text: [3]float64{1, 1, 1}, HighContrast: [3]float64{1, 1, 1},
}

// NoArt da los colores que se usan cuando no hay portada.
func NoArt() Colors { return noArt }

// paletteOf saca los colores de una portada: cuenta los colores (agrupados en 16 niveles por canal) y se queda con
// los más presentes que se distingan entre sí.
func paletteOf(img *image.RGBA) Colors {
	if img == nil {
		return noArt
	}
	small := shrink(img, 64)
	type bucket struct {
		n       int
		r, g, b float64
	}
	buckets := map[int]*bucket{}
	for i := 0; i+3 < len(small.Pix); i += 4 {
		p := small.Pix[i : i+4]
		if p[3] < 128 {
			continue
		}
		k := int(p[0]>>4)<<8 | int(p[1]>>4)<<4 | int(p[2]>>4)
		bk := buckets[k]
		if bk == nil {
			bk = &bucket{}
			buckets[k] = bk
		}
		bk.n++
		bk.r += float64(p[0]) / 255
		bk.g += float64(p[1]) / 255
		bk.b += float64(p[2]) / 255
	}
	if len(buckets) == 0 {
		return noArt
	}
	keys := make([]int, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b int) int {
		if buckets[a].n != buckets[b].n {
			return buckets[b].n - buckets[a].n
		}
		return a - b
	})
	var picked [][3]float64
	for _, k := range keys {
		bk := buckets[k]
		c := [3]float64{bk.r / float64(bk.n), bk.g / float64(bk.n), bk.b / float64(bk.n)}
		far := true
		for _, p := range picked {
			if dist(c, p) < 0.25 {
				far = false
				break
			}
		}
		if far {
			picked = append(picked, c)
			if len(picked) == 3 {
				break
			}
		}
	}
	for len(picked) < 3 { // portada de pocos colores: variantes más claras u oscuras del principal
		p := picked[0]
		f := 0.6
		if luminance(p) < 0.5 {
			f = 1.6
		}
		picked = append(picked, [3]float64{min(p[0]*f+0.05, 1), min(p[1]*f+0.05, 1), min(p[2]*f+0.05, 1)})
	}
	out := Colors{Primary: picked[0], Secondary: picked[1], Tertiary: picked[2]}
	white, dark := [3]float64{1, 1, 1}, [3]float64{0.08, 0.08, 0.08}
	out.Text = white
	if contrast(dark, out.Primary) > contrast(white, out.Primary) {
		out.Text = dark
	}
	out.HighContrast = out.Text
	best := contrast(out.Text, out.Primary)
	for _, c := range picked[1:] {
		if r := contrast(c, out.Primary); r > best && r >= 4.5 {
			out.HighContrast, best = c, r
		}
	}
	return out
}

func dist(a, b [3]float64) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}

// luminance es la luminancia relativa (WCAG) de un color sRGB.
func luminance(c [3]float64) float64 {
	l := func(v float64) float64 {
		if v <= 0.04045 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*l(c[0]) + 0.7152*l(c[1]) + 0.0722*l(c[2])
}

// contrast es la razón de contraste (WCAG) entre dos colores: de 1 a 21.
func contrast(a, b [3]float64) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}
