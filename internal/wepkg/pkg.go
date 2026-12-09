// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package wepkg lee los paquetes de Wallpaper Engine: el contenedor .pkg (scene.pkg) y las texturas .tex. El formato
// es el que documentó RePKG (github.com/notscuffed/repkg, licencia MIT, © 2019 notscuffed); el código es propio.
//
// Solo lee: no hace falta Wallpaper Engine para abrir un paquete, aunque sí para dibujar una escena (sus shaders base).
package wepkg

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// Package es un scene.pkg abierto. Los archivos se leen al pedirlos.
type Package struct {
	Version string // PKGV0001…PKGV0024
	f       *os.File
	entries map[string]entry
	names   []string
}

type entry struct{ off, size int64 }

// Open abre un .pkg.
func Open(path string) (*Package, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	p, err := readIndex(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

func readIndex(f *os.File) (*Package, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	r := &reader{r: io.NewSectionReader(f, 0, st.Size())}
	version := r.string32(32)
	n := r.int32()
	if r.err != nil || !strings.HasPrefix(version, "PKGV") {
		return nil, errors.New("no es un paquete de Wallpaper Engine")
	}
	if n < 0 || n > 200000 {
		return nil, errors.New("paquete dañado (número de archivos)")
	}
	type raw struct {
		name      string
		off, size int64
	}
	list := make([]raw, 0, n)
	for range n {
		name := r.string32(4096)
		off, size := int64(r.int32()), int64(r.int32())
		list = append(list, raw{name, off, size})
	}
	if r.err != nil {
		return nil, errors.New("paquete dañado (índice)")
	}
	base := r.pos
	p := &Package{Version: version, f: f, entries: map[string]entry{}}
	for _, e := range list {
		if e.off < 0 || e.size < 0 || base+e.off+e.size > st.Size() {
			return nil, fmt.Errorf("paquete dañado (%s)", e.name)
		}
		name := clean(e.name)
		p.entries[name] = entry{base + e.off, e.size}
		p.names = append(p.names, name)
	}
	slices.Sort(p.names)
	return p, nil
}

// clean normaliza una ruta de dentro del paquete (barras normales, sin «./»).
func clean(name string) string {
	return strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "./")
}

// Names son los archivos del paquete, en orden.
func (p *Package) Names() []string { return p.names }

// Has dice si el paquete trae ese archivo.
func (p *Package) Has(name string) bool { _, ok := p.entries[clean(name)]; return ok }

// Read lee un archivo del paquete.
func (p *Package) Read(name string) ([]byte, error) {
	e, ok := p.entries[clean(name)]
	if !ok {
		return nil, os.ErrNotExist
	}
	buf := make([]byte, e.size)
	if _, err := p.f.ReadAt(buf, e.off); err != nil {
		return nil, err
	}
	return buf, nil
}

// Close cierra el paquete.
func (p *Package) Close() error { return p.f.Close() }

// ── Lectura de datos binarios (little-endian) ───────────────────────────────

// reader lee enteros, decimales y textos; al primer error deja de leer y lo guarda.
type reader struct {
	r   io.ReaderAt
	pos int64
	err error
}

func (r *reader) bytes(n int) []byte {
	if r.err != nil || n < 0 {
		if r.err == nil {
			r.err = errors.New("longitud no válida")
		}
		return nil
	}
	b := make([]byte, n)
	if _, err := r.r.ReadAt(b, r.pos); err != nil {
		r.err = err
		return nil
	}
	r.pos += int64(n)
	return b
}

func (r *reader) int32() int32 {
	b := r.bytes(4)
	if b == nil {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(b))
}

func (r *reader) float32() float32 {
	b := r.bytes(4)
	if b == nil {
		return 0
	}
	return mathFloat32(binary.LittleEndian.Uint32(b))
}

// string32 es un texto precedido de su longitud (int32).
func (r *reader) string32(max int) string {
	n := r.int32()
	if n < 0 || int(n) > max {
		if r.err == nil {
			r.err = errors.New("texto demasiado largo")
		}
		return ""
	}
	return string(r.bytes(int(n)))
}

// cstring es un texto terminado en un byte 0.
func (r *reader) cstring(max int) string {
	var b []byte
	for len(b) <= max {
		c := r.bytes(1)
		if c == nil {
			return ""
		}
		if c[0] == 0 {
			return string(b)
		}
		b = append(b, c[0])
	}
	r.err = errors.New("texto sin terminar")
	return ""
}
