// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package appimage saca el icono de un AppImage sin ejecutarlo. Un AppImage (tipo 2) es un programa ELF pequeño con un
// sistema de archivos squashfs pegado detrás; el icono es el archivo «.DirIcon» de su raíz (a menudo un enlace a otro
// archivo). Se lee como datos: el archivo puede venir de cualquier sitio, así que se comprueban todos los tamaños y
// posiciones.
//
// Formato squashfs 4.0 según la documentación del kernel (Documentation/filesystems/squashfs.rst) y el «squashfs binary
// format» de AgentD (squashfs-tools-ng). Código propio.
package appimage

import (
	"bytes"
	"compress/zlib"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

var le = binary.LittleEndian

// MaxIcon es el tamaño máximo del icono que se acepta.
const MaxIcon = 8 << 20

var errFormat = errors.New("no es un AppImage que se pueda leer")

// Icon devuelve el icono del AppImage y su tipo («png», «svg» o «xpm»).
func Icon(file string) (data []byte, kind string, err error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	defer func() { // última red: un archivo mal formado no debe tumbar el programa
		if r := recover(); r != nil {
			data, kind, err = nil, "", errFormat
		}
	}()
	off, err := squashOffset(f)
	if err != nil {
		return nil, "", err
	}
	fs, err := openSquash(f, off)
	if err != nil {
		return nil, "", err
	}
	if data, err = fs.readPath(".DirIcon"); err != nil {
		return nil, "", err
	}
	if kind = imageKind(data); kind == "" {
		return nil, "", errors.New("el icono del AppImage no es una imagen conocida")
	}
	return data, kind, nil
}

func imageKind(b []byte) string {
	head := strings.TrimSpace(string(b[:min(len(b), 512)]))
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case strings.HasPrefix(head, "/* XPM */"):
		return "xpm"
	case strings.Contains(head, "<svg"):
		return "svg"
	}
	return ""
}

// squashOffset es dónde empieza el squashfs: justo después del ELF (fin de su tabla de secciones).
func squashOffset(f *os.File) (int64, error) {
	h := make([]byte, 64)
	if _, err := io.ReadFull(f, h); err != nil || string(h[:4]) != "\x7fELF" || h[5] != 1 {
		return 0, errFormat
	}
	var off int64
	switch h[4] {
	case 2: // 64 bits
		off = int64(le.Uint64(h[0x28:])) + int64(le.Uint16(h[0x3A:]))*int64(le.Uint16(h[0x3C:]))
	case 1:
		off = int64(le.Uint32(h[0x20:])) + int64(le.Uint16(h[0x2E:]))*int64(le.Uint16(h[0x30:]))
	default:
		return 0, errFormat
	}
	if off <= 0 || off > 1<<30 {
		return 0, errFormat
	}
	return off, nil
}

// ── squashfs ────────────────────────────────────────────────────────────────

type squash struct {
	r                       io.ReaderAt
	base, size              int64 // inicio del squashfs en el archivo y bytes que ocupa
	blockSize               uint32
	compression             uint16
	root                    uint64
	inodeTable, dirTable    int64
	fragTable, fragmentsNum int64
}

func openSquash(r io.ReaderAt, base int64) (*squash, error) {
	sb := make([]byte, 96)
	if _, err := r.ReadAt(sb, base); err != nil || string(sb[:4]) != "hsqs" || le.Uint16(sb[28:]) != 4 {
		return nil, errFormat
	}
	s := &squash{r: r, base: base, blockSize: le.Uint32(sb[12:]), fragmentsNum: int64(le.Uint32(sb[16:])),
		compression: le.Uint16(sb[20:]), root: le.Uint64(sb[32:]), size: int64(le.Uint64(sb[40:])),
		inodeTable: int64(le.Uint64(sb[64:])), dirTable: int64(le.Uint64(sb[72:])), fragTable: int64(le.Uint64(sb[80:]))}
	if s.blockSize < 4096 || s.blockSize > 1<<20 || s.size <= 0 {
		return nil, errFormat
	}
	if s.compression != 1 && s.compression != 6 {
		return nil, fmt.Errorf("AppImage con compresión squashfs %d: solo se leen gzip y zstd", s.compression)
	}
	return s, nil
}

// read lee n bytes en la posición off del squashfs (sin salirse de él).
func (s *squash) read(off, n int64) ([]byte, error) {
	if off < 0 || n < 0 || n > 4<<20 || off+n > s.size {
		return nil, errFormat
	}
	b := make([]byte, n)
	if _, err := s.r.ReadAt(b, s.base+off); err != nil {
		return nil, errFormat
	}
	return b, nil
}

func (s *squash) decompress(b []byte, max int) ([]byte, error) {
	var out []byte
	var err error
	if s.compression == 6 {
		out, err = unzstd(b, max)
	} else {
		var z io.ReadCloser
		if z, err = zlib.NewReader(bytes.NewReader(b)); err == nil {
			out, err = io.ReadAll(io.LimitReader(z, int64(max)+1))
		}
	}
	if err != nil || len(out) > max {
		return nil, errFormat
	}
	return out, nil
}

// metaBlock lee un bloque de metadatos (2 bytes de cabecera + hasta 8 KiB) y dice dónde empieza el siguiente.
func (s *squash) metaBlock(off int64) ([]byte, int64, error) {
	h, err := s.read(off, 2)
	if err != nil {
		return nil, 0, err
	}
	n := int64(le.Uint16(h) & 0x7fff)
	b, err := s.read(off+2, n)
	if err != nil {
		return nil, 0, err
	}
	if le.Uint16(h)&0x8000 == 0 {
		if b, err = s.decompress(b, 8192); err != nil {
			return nil, 0, err
		}
	}
	return b, off + 2 + n, nil
}

// meta lee n bytes seguidos de una tabla de metadatos, desde el bloque block (relativo a table) y offset dentro de él.
func (s *squash) meta(table, block int64, offset int, n int) ([]byte, error) {
	if n < 0 || n > 4<<20 {
		return nil, errFormat
	}
	var out []byte
	pos := table + block
	for len(out) < offset+n {
		b, next, err := s.metaBlock(pos)
		if err != nil || len(b) == 0 {
			return nil, errFormat
		}
		out, pos = append(out, b...), next
	}
	return out[offset : offset+n], nil
}

type inode struct {
	kind uint16
	// directorio
	dirBlock  int64
	dirOffset int
	dirSize   int
	// archivo
	start    int64
	fileSize int64
	fragment uint32
	fragOff  uint32
	blocks   []uint32
	// enlace
	target string
}

func (s *squash) inode(ref uint64) (*inode, error) {
	block, offset := int64(ref>>16), int(ref&0xffff)
	h, err := s.meta(s.inodeTable, block, offset, 16)
	if err != nil {
		return nil, err
	}
	in := &inode{kind: le.Uint16(h)}
	at := func(n int) ([]byte, error) {
		b, err := s.meta(s.inodeTable, block, offset, 16+n)
		return b[min(16, len(b)):], err
	}
	switch in.kind {
	case 1: // directorio
		b, err := at(16)
		if err != nil {
			return nil, err
		}
		in.dirBlock, in.dirSize, in.dirOffset = int64(le.Uint32(b)), int(le.Uint16(b[8:])), int(le.Uint16(b[10:]))
	case 8: // directorio extendido
		b, err := at(24)
		if err != nil {
			return nil, err
		}
		in.dirSize, in.dirBlock, in.dirOffset = int(le.Uint32(b[4:])), int64(le.Uint32(b[8:])), int(le.Uint16(b[18:]))
	case 2, 9: // archivo (normal y extendido)
		head := 16
		if in.kind == 9 {
			head = 40
		}
		b, err := at(head)
		if err != nil {
			return nil, err
		}
		if in.kind == 2 {
			in.start, in.fragment, in.fragOff, in.fileSize = int64(le.Uint32(b)), le.Uint32(b[4:]), le.Uint32(b[8:]), int64(le.Uint32(b[12:]))
		} else {
			in.start, in.fileSize, in.fragment, in.fragOff = int64(le.Uint64(b)), int64(le.Uint64(b[8:])), le.Uint32(b[28:]), le.Uint32(b[32:])
		}
		if in.fileSize < 0 || in.fileSize > MaxIcon {
			return nil, errors.New("el icono del AppImage es demasiado grande")
		}
		n := in.fileSize / int64(s.blockSize)
		if in.fragment == 0xffffffff && in.fileSize%int64(s.blockSize) != 0 {
			n++
		}
		b, err = at(head + int(n)*4)
		if err != nil {
			return nil, err
		}
		for i := range int(n) {
			in.blocks = append(in.blocks, le.Uint32(b[head+i*4:]))
		}
	case 3, 10: // enlace simbólico
		b, err := at(8)
		if err != nil {
			return nil, err
		}
		n := int(le.Uint32(b[4:]))
		if n > 4096 {
			return nil, errFormat
		}
		if b, err = at(8 + n); err != nil {
			return nil, err
		}
		in.target = string(b[8 : 8+n])
	default:
		return nil, errFormat
	}
	return in, nil
}

// lookup busca un nombre en un directorio y devuelve la referencia de su inodo.
func (s *squash) lookup(dir *inode, name string) (uint64, error) {
	size := dir.dirSize - 3 // el tamaño cuenta también «.» y «..»
	if size <= 0 {
		return 0, os.ErrNotExist
	}
	b, err := s.meta(s.dirTable, dir.dirBlock, dir.dirOffset, size)
	if err != nil {
		return 0, err
	}
	for p := 0; p+12 <= len(b); {
		count, start := int(le.Uint32(b[p:]))+1, le.Uint32(b[p+4:])
		p += 12
		for range count {
			if p+8 > len(b) {
				return 0, errFormat
			}
			off, n := le.Uint16(b[p:]), int(le.Uint16(b[p+6:]))+1
			if p+8+n > len(b) {
				return 0, errFormat
			}
			if string(b[p+8:p+8+n]) == name {
				return uint64(start)<<16 | uint64(off), nil
			}
			p += 8 + n
		}
	}
	return 0, os.ErrNotExist
}

// readPath lee un archivo siguiendo los enlaces (relativos a su carpeta o desde la raíz del AppImage).
func (s *squash) readPath(name string) ([]byte, error) {
	for range 8 {
		in, err := s.walk(name)
		if err != nil {
			return nil, err
		}
		switch in.kind {
		case 2, 9:
			return s.readFile(in)
		case 3, 10:
			if strings.HasPrefix(in.target, "/") {
				name = in.target
			} else {
				name = path.Join(path.Dir(name), in.target)
			}
		default:
			return nil, errFormat
		}
	}
	return nil, errors.New("demasiados enlaces en el icono del AppImage")
}

func (s *squash) walk(name string) (*inode, error) {
	in, err := s.inode(s.root)
	if err != nil {
		return nil, err
	}
	for _, part := range strings.Split(strings.Trim(path.Clean("/"+name), "/"), "/") {
		if in.kind != 1 && in.kind != 8 {
			return nil, os.ErrNotExist
		}
		ref, err := s.lookup(in, part)
		if err != nil {
			return nil, err
		}
		if in, err = s.inode(ref); err != nil {
			return nil, err
		}
	}
	return in, nil
}

func (s *squash) readFile(in *inode) ([]byte, error) {
	out := make([]byte, 0, in.fileSize)
	pos := in.start
	for _, sz := range in.blocks {
		n := int64(sz &^ (1 << 24))
		want := int(min(int64(s.blockSize), in.fileSize-int64(len(out))))
		switch {
		case n == 0: // bloque vacío (archivo disperso)
			out = append(out, make([]byte, want)...)
		case sz&(1<<24) != 0: // sin comprimir
			b, err := s.read(pos, n)
			if err != nil {
				return nil, err
			}
			out = append(out, b...)
		default:
			b, err := s.read(pos, n)
			if err == nil {
				b, err = s.decompress(b, int(s.blockSize))
			}
			if err != nil {
				return nil, err
			}
			out = append(out, b...)
		}
		pos += n
	}
	if in.fragment != 0xffffffff {
		frag, err := s.fragment(in.fragment)
		if err != nil {
			return nil, err
		}
		rest := int(in.fileSize) - len(out)
		if rest < 0 || int(in.fragOff)+rest > len(frag) {
			return nil, errFormat
		}
		out = append(out, frag[in.fragOff:int(in.fragOff)+rest]...)
	}
	if int64(len(out)) < in.fileSize {
		return nil, errFormat
	}
	return out[:in.fileSize], nil
}

// fragment lee el bloque de fragmentos i (las colas de archivos pequeños van juntas en estos bloques).
func (s *squash) fragment(i uint32) ([]byte, error) {
	if int64(i) >= s.fragmentsNum {
		return nil, errFormat
	}
	ptr, err := s.read(s.fragTable+int64(i/512)*8, 8)
	if err != nil {
		return nil, err
	}
	e, err := s.meta(int64(le.Uint64(ptr)), 0, int(i%512)*16, 16)
	if err != nil {
		return nil, err
	}
	start, sz := int64(le.Uint64(e)), le.Uint32(e[8:])
	b, err := s.read(start, int64(sz&^(1<<24)))
	if err != nil || sz&(1<<24) != 0 {
		return b, err
	}
	return s.decompress(b, int(s.blockSize))
}

// unzstd descomprime una trama zstd con el descompresor que trae Go para las secciones comprimidas de los ELF
// (debug/elf, desde Go 1.21): se envuelve en un ELF mínimo en memoria con una sección SHF_COMPRESSED. Así no hace falta
// otra librería.
func unzstd(frame []byte, max int) ([]byte, error) {
	data := make([]byte, 24, 24+len(frame))
	le.PutUint32(data[0:], uint32(elf.COMPRESS_ZSTD))
	le.PutUint64(data[8:], uint64(max))
	le.PutUint64(data[16:], 1)
	data = append(data, frame...)
	b := make([]byte, 64, 64+len(data)+128)
	copy(b, "\x7fELF\x02\x01\x01")
	le.PutUint16(b[16:], uint16(elf.ET_REL))
	le.PutUint16(b[18:], uint16(elf.EM_X86_64))
	le.PutUint32(b[20:], uint32(elf.EV_CURRENT))
	le.PutUint64(b[40:], uint64(64+len(data))) // tabla de secciones, al final
	le.PutUint16(b[52:], 64)
	le.PutUint16(b[58:], 64)
	le.PutUint16(b[60:], 2) // la nula y la nuestra
	b = append(b, data...)
	sh := make([]byte, 128)
	le.PutUint32(sh[64+4:], uint32(elf.SHT_PROGBITS))
	le.PutUint64(sh[64+8:], uint64(elf.SHF_COMPRESSED))
	le.PutUint64(sh[64+24:], 64)
	le.PutUint64(sh[64+32:], uint64(len(data)))
	le.PutUint64(sh[64+48:], 1)
	b = append(b, sh...)
	f, err := elf.NewFile(bytes.NewReader(b))
	if err != nil || len(f.Sections) < 2 {
		return nil, errFormat
	}
	return io.ReadAll(io.LimitReader(f.Sections[1].Open(), int64(max)+1))
}
