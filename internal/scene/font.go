// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

// Textos: FreeType del sistema cargado con purego (sin cgo, como OpenGL). Las fuentes salen de la escena, de la
// instalación de Wallpaper Engine (assets/fonts) o, para «systemfont_x», de las del sistema (fc-match). Los caracteres
// que la fuente no tiene (japonés, emojis…) se buscan en otra fuente del sistema que sí los tenga.

import (
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unicode"
	"unsafe"

	"github.com/ebitengine/purego"
)

var ft struct {
	once sync.Once
	err  error
	lib  unsafe.Pointer

	Init          func(lib *unsafe.Pointer) int32
	NewMemoryFace func(lib unsafe.Pointer, data unsafe.Pointer, size int64, index int64, face *unsafe.Pointer) int32
	DoneFace      func(face unsafe.Pointer) int32
	SetPixelSizes func(face unsafe.Pointer, w, h uint32) int32
	SelectSize    func(face unsafe.Pointer, index int32) int32
	GetCharIndex  func(face unsafe.Pointer, code uint64) uint32
	LoadGlyph     func(face unsafe.Pointer, index uint32, flags int32) int32
	GetKerning    func(face unsafe.Pointer, left, right, mode uint32, out *[2]int64) int32
}

// Posiciones dentro de las estructuras de FreeType (ABI estable desde hace años; medidas con sus cabeceras en
// x86_64, iguales en cualquier sistema de 64 bits).
const (
	ftFaceFlags     = 16
	ftFaceNumSizes  = 56
	ftFaceSizes     = 64 // FT_Bitmap_Size*: {short height, width; long size, x_ppem, y_ppem} = 32 bytes
	ftFaceGlyph     = 152
	ftFaceSize      = 160
	ftSizeAscender  = 48 // FT_Size → metrics.ascender (26.6)
	ftSizeDescender = 56
	ftSizeHeight    = 64
	ftGlyphAdvance  = 128
	ftGlyphBitmap   = 152 // FT_Bitmap: rows 0, width 4, pitch 8, buffer 16, pixel_mode 26
	ftGlyphLeft     = 192
	ftGlyphTop      = 196

	ftLoadRender  = 4
	ftLoadColor   = 1 << 20
	ftFlagScaled  = 1
	ftFlagKerning = 64
	ftPixelGray   = 2
	ftPixelBGRA   = 7
)

func loadFreeType() error {
	ft.once.Do(func() {
		lib, err := purego.Dlopen("libfreetype.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			ft.err = fmt.Errorf("falta FreeType (libfreetype.so.6): %w", err)
			return
		}
		for name, fn := range map[string]any{
			"FT_Init_FreeType": &ft.Init, "FT_New_Memory_Face": &ft.NewMemoryFace, "FT_Done_Face": &ft.DoneFace,
			"FT_Set_Pixel_Sizes": &ft.SetPixelSizes, "FT_Select_Size": &ft.SelectSize, "FT_Get_Char_Index": &ft.GetCharIndex,
			"FT_Load_Glyph": &ft.LoadGlyph, "FT_Get_Kerning": &ft.GetKerning,
		} {
			purego.RegisterLibFunc(fn, lib, name)
		}
		if ft.Init(&ft.lib) != 0 {
			ft.err = errors.New("FreeType no arrancó")
		}
	})
	return ft.err
}

func peek[T any](p unsafe.Pointer, off uintptr) T { return *(*T)(unsafe.Add(p, off)) }

// face es una fuente abierta. FreeType lee de la memoria que se le da mientras la fuente esté abierta: por eso los
// datos van en memoria propia (mmap), fuera del Go que el recolector podría liberar.
type face struct {
	p      unsafe.Pointer
	mem    []byte
	px     int
	scaled bool // vectorial (si no, solo trae tamaños fijos: emojis en mapa de bits)
	fixed  int  // tamaño fijo elegido (fuentes de mapa de bits)
}

func openFace(data []byte) (*face, error) {
	if err := loadFreeType(); err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, errors.New("fuente vacía")
	}
	mem, err := syscall.Mmap(-1, 0, len(data), syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_PRIVATE|syscall.MAP_ANON)
	if err != nil {
		return nil, err
	}
	copy(mem, data)
	f := &face{mem: mem}
	if ft.NewMemoryFace(ft.lib, unsafe.Pointer(&mem[0]), int64(len(mem)), 0, &f.p) != 0 || f.p == nil {
		syscall.Munmap(mem)
		return nil, errors.New("fuente que FreeType no entiende")
	}
	f.scaled = peek[int64](f.p, ftFaceFlags)&ftFlagScaled != 0
	return f, nil
}

func (f *face) close() {
	if f.p != nil {
		ft.DoneFace(f.p)
		f.p = nil
	}
	if f.mem != nil {
		syscall.Munmap(f.mem)
		f.mem = nil
	}
}

// size pone el tamaño en píxeles (el «em»). En fuentes de mapa de bits elige el tamaño fijo más cercano.
func (f *face) size(px int) {
	if f.px == px {
		return
	}
	f.px = px
	if f.scaled {
		ft.SetPixelSizes(f.p, 0, uint32(px))
		return
	}
	n := peek[int32](f.p, ftFaceNumSizes)
	sizes := peek[unsafe.Pointer](f.p, ftFaceSizes)
	best, bestD := 0, math.MaxInt
	for i := range int(n) {
		h := int(peek[int64](sizes, uintptr(i)*32+24) >> 6) // y_ppem
		if d := abs(h - px); d < bestD {
			best, bestD, f.fixed = i, d, h
		}
	}
	if n > 0 {
		ft.SelectSize(f.p, int32(best))
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// scale es cuánto hay que ampliar los glifos (1 en las vectoriales; en las de mapa de bits, de su tamaño fijo al pedido).
func (f *face) scale() float64 {
	if f.scaled || f.fixed <= 0 {
		return 1
	}
	return float64(f.px) / float64(f.fixed)
}

// metrics: subida, bajada (positiva) y alto de línea en píxeles.
func (f *face) metrics() (asc, desc, line float64) {
	s := peek[unsafe.Pointer](f.p, ftFaceSize)
	k := f.scale() / 64
	return float64(peek[int64](s, ftSizeAscender)) * k, -float64(peek[int64](s, ftSizeDescender)) * k,
		float64(peek[int64](s, ftSizeHeight)) * k
}

// glyph es un carácter dibujado: su opacidad (o su color, en los emojis) y dónde va respecto a la línea base.
type glyph struct {
	w, h       int
	left, top  float64 // de la línea base al borde izquierdo y al de arriba
	advance    float64
	alpha      []byte // w×h (gris)
	bgra       []byte // w×h×4 premultiplicado (emojis en color), o nil
	index      uint32
	scaleImage float64 // 1 salvo en fuentes de mapa de bits
}

func (f *face) has(r rune) uint32 { return ft.GetCharIndex(f.p, uint64(r)) }

func (f *face) render(index uint32) *glyph {
	if ft.LoadGlyph(f.p, index, ftLoadRender|ftLoadColor) != 0 {
		return nil
	}
	slot := peek[unsafe.Pointer](f.p, ftFaceGlyph)
	bm := unsafe.Add(slot, ftGlyphBitmap)
	rows, width := int(peek[uint32](bm, 0)), int(peek[uint32](bm, 4))
	pitch := int(peek[int32](bm, 8))
	buf := peek[unsafe.Pointer](bm, 16)
	mode := peek[uint8](bm, 26)
	k := f.scale()
	g := &glyph{w: width, h: rows, index: index, scaleImage: k,
		left: float64(peek[int32](slot, ftGlyphLeft)) * k, top: float64(peek[int32](slot, ftGlyphTop)) * k,
		advance: float64(peek[int64](slot, ftGlyphAdvance)) / 64 * k}
	if width == 0 || rows == 0 || buf == nil {
		return g
	}
	row := func(y int) unsafe.Pointer {
		if pitch < 0 {
			return unsafe.Add(buf, (rows-1-y)*-pitch)
		}
		return unsafe.Add(buf, y*pitch)
	}
	switch mode {
	case ftPixelGray:
		g.alpha = make([]byte, width*rows)
		for y := range rows {
			copy(g.alpha[y*width:], unsafe.Slice((*byte)(row(y)), width))
		}
	case ftPixelBGRA:
		g.bgra = make([]byte, width*rows*4)
		for y := range rows {
			copy(g.bgra[y*width*4:], unsafe.Slice((*byte)(row(y)), width*4))
		}
	default: // mono u otros: sin dibujar
		g.w, g.h = 0, 0
	}
	return g
}

func (f *face) kerning(a, b uint32) float64 {
	if a == 0 || b == 0 || peek[int64](f.p, ftFaceFlags)&ftFlagKerning == 0 {
		return 0
	}
	var v [2]int64
	if ft.GetKerning(f.p, a, b, 0, &v) != 0 {
		return 0
	}
	return float64(v[0]) / 64 * f.scale()
}

// ── Fuentes del sistema ─────────────────────────────────────────────────────

var systemFonts = struct {
	sync.Mutex
	byName map[string]string // nombre o «:charset=x» → archivo
}{byName: map[string]string{}}

// fcMatch pide a fontconfig el archivo de la fuente que mejor encaja con el patrón ("" si no hay).
func fcMatch(pattern string) string {
	systemFonts.Lock()
	defer systemFonts.Unlock()
	if f, ok := systemFonts.byName[pattern]; ok {
		return f
	}
	out, err := exec.Command("fc-match", "-f", "%{file}", pattern).Output()
	f := ""
	if err == nil {
		f = strings.TrimSpace(string(out))
	}
	systemFonts.byName[pattern] = f
	return f
}

// systemFontName traduce «systemfont_segoeui» a un nombre que fontconfig entiende.
func systemFontName(name string) string {
	n := strings.ToLower(strings.TrimPrefix(name, "systemfont_"))
	known := map[string]string{
		"arial": "Arial", "segoeui": "Segoe UI", "consolas": "Consolas:monospace", "couriernew": "Courier New:monospace",
		"timesnewroman": "Times New Roman:serif", "verdana": "Verdana", "tahoma": "Tahoma", "calibri": "Calibri",
		"comicsansms": "Comic Sans MS", "georgia": "Georgia:serif", "impact": "Impact", "trebuchetms": "Trebuchet MS",
		"lucidaconsole": "Lucida Console:monospace", "segoeuiemoji": "emoji", "msgothic": "MS Gothic:lang=ja",
		"yugothic": "Yu Gothic:lang=ja", "meiryo": "Meiryo:lang=ja", "malgungothic": "Malgun Gothic:lang=ko",
		"microsoftyahei": "Microsoft YaHei:lang=zh-cn",
	}
	if k, ok := known[n]; ok {
		return k
	}
	return n
}

// fallbackPattern es lo que se le pide a fontconfig para un carácter que la fuente no tiene.
func fallbackPattern(r rune) string {
	if unicode.Is(unicode.So, r) || r >= 0x1F000 {
		return fmt.Sprintf("emoji:charset=%x", r)
	}
	return fmt.Sprintf(":charset=%x", r)
}
