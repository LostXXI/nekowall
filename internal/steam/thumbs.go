// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package steam

import (
	"bytes"
	"crypto/sha1"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/sys"
)

// Miniaturas fijas para la cuadrícula. Muchas vistas previas de Wallpaper Engine son GIF animados, y muchos empiezan con
// un fundido desde negro: enseñar el primer fotograma deja el recuadro negro, y animarlos todos gasta mucha memoria (Qt
// guarda todos los fotogramas: ~7 MB por GIF). Aquí se descarga la vista previa una vez y, si es un GIF, se guarda un
// fotograma del medio que no sea oscuro como JPG pequeña. La animación se ve al elegir el fondo, en «Descargar con enlace».

func thumbsDir() string { return filepath.Join(sys.CacheDir(), "steam-miniaturas") }

// ThumbCached es la miniatura fija ya guardada de esa vista previa ("" si todavía no está).
func ThumbCached(preview string) string {
	for _, ext := range []string{".jpg", ".png", ".webp"} {
		if p := thumbPath(preview, ext); sys.IsFile(p) {
			if i, err := os.Stat(p); err == nil && time.Since(i.ModTime()) > 24*time.Hour {
				now := time.Now()
				os.Chtimes(p, now, now) // en uso: que PruneThumbs no la borre
			}
			return p
		}
	}
	return ""
}

func thumbPath(preview, ext string) string {
	return filepath.Join(thumbsDir(), fmt.Sprintf("%x%s", sha1.Sum([]byte(preview)), ext))
}

// steamImageHost dice si la dirección es de las imágenes de Steam (solo de ahí se descargan miniaturas).
func steamImageHost(u string) bool {
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" {
		return false
	}
	h := strings.ToLower(p.Hostname())
	for _, ok := range []string{"steamusercontent.com", "steamstatic.com", "akamaihd.net", "steampowered.com"} {
		if h == ok || strings.HasSuffix(h, "."+ok) {
			return true
		}
	}
	return false
}

// Thumb descarga la vista previa y guarda su miniatura fija. Devuelve la ruta del archivo.
func Thumb(preview string) (string, error) {
	if p := ThumbCached(preview); p != "" {
		return p, nil
	}
	if !steamImageHost(preview) {
		return "", errors.New("no es una imagen de Steam")
	}
	data, err := fetch(preview, 24<<20)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(thumbsDir(), 0o755); err != nil {
		return "", err
	}
	var out []byte
	ext := ".jpg"
	switch {
	case bytes.HasPrefix(data, []byte("GIF8")):
		img, err := gifStill(data)
		if err != nil {
			return "", err
		}
		var b bytes.Buffer
		if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}); err != nil {
			return "", err
		}
		out = b.Bytes()
	case bytes.HasPrefix(data, []byte("\x89PNG")):
		out, ext = data, ".png"
	case len(data) > 12 && string(data[8:12]) == "WEBP":
		out, ext = data, ".webp"
	default: // JPG (o algo que Qt reconocerá por su contenido)
		out = data
	}
	path := thumbPath(preview, ext)
	if err := sys.WriteAtomic(path, string(out)); err != nil {
		return "", err
	}
	return path, nil
}

// gifStill es un fotograma del GIF que no sea oscuro: el del medio o, si es oscuro, otro (el más claro de unos pocos).
func gifStill(data []byte) (image.Image, error) {
	cfg, err := gif.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	w, h := cfg.Width, cfg.Height
	if w <= 0 || h <= 0 || w*h > 4096*4096 {
		return nil, errors.New("GIF con un tamaño no válido")
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil || len(g.Image) == 0 {
		return gif.Decode(bytes.NewReader(data)) // al menos el primero
	}
	n := len(g.Image)
	candidates := []int{n / 2, n / 3, 2 * n / 3, n / 4, 3 * n / 4, n - 1, 0}
	wanted := map[int]bool{}
	for _, i := range candidates {
		wanted[i] = true
	}
	// Los fotogramas de un GIF suelen ser solo lo que cambia: hay que irlos pintando unos encima de otros.
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
	shots := map[int]*image.RGBA{}
	for i, fr := range g.Image {
		disposal := byte(0)
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}
		var before *image.RGBA
		if disposal == gif.DisposalPrevious {
			before = clone(canvas)
		}
		draw.Draw(canvas, fr.Bounds(), fr, fr.Bounds().Min, draw.Over)
		if wanted[i] {
			shots[i] = clone(canvas)
		}
		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, fr.Bounds(), image.NewUniform(color.Black), image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			canvas = before
		}
	}
	var best *image.RGBA
	bestLight := -1.0
	for _, i := range candidates {
		s := shots[i]
		if s == nil {
			continue
		}
		l := lightness(s)
		if l >= 24 {
			return s, nil
		}
		if l > bestLight {
			best, bestLight = s, l
		}
	}
	return best, nil
}

func clone(src *image.RGBA) *image.RGBA {
	c := image.NewRGBA(src.Bounds())
	copy(c.Pix, src.Pix)
	return c
}

// lightness es el brillo medio (0-255), mirando uno de cada 16 píxeles.
func lightness(img *image.RGBA) float64 {
	var sum, n float64
	for i := 0; i+3 < len(img.Pix); i += 16 * 4 {
		r, g, b := float64(img.Pix[i]), float64(img.Pix[i+1]), float64(img.Pix[i+2])
		sum += 0.299*r + 0.587*g + 0.114*b
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / n
}

// PruneThumbs borra las miniaturas que no se han usado en 30 días (se llama una vez por sesión).
func PruneThumbs() {
	ents, _ := os.ReadDir(thumbsDir())
	old := time.Now().AddDate(0, 0, -30)
	for _, e := range ents {
		if i, err := e.Info(); err == nil && i.ModTime().Before(old) {
			os.Remove(filepath.Join(thumbsDir(), e.Name()))
		}
	}
}
