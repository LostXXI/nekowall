// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package wepkg

import (
	"errors"
	"math"
)

func mathFloat32(bits uint32) float32 { return math.Float32frombits(bits) }

var errLZ4 = errors.New("datos LZ4 dañados")

// lz4Block descomprime un bloque LZ4 (sin la cabecera de marco), que debe ocupar exactamente size bytes.
func lz4Block(src []byte, size int) ([]byte, error) {
	if size < 0 || size > 1<<30 {
		return nil, errLZ4
	}
	dst := make([]byte, 0, size)
	i := 0
	length := func(n int) (int, bool) { // 15 y luego bytes que se suman hasta uno que no sea 255
		if n != 15 {
			return n, true
		}
		for {
			if i >= len(src) {
				return 0, false
			}
			b := src[i]
			i++
			n += int(b)
			if b != 255 {
				return n, true
			}
		}
	}
	for i < len(src) {
		token := src[i]
		i++
		lit, ok := length(int(token >> 4))
		if !ok || i+lit > len(src) || len(dst)+lit > size {
			return nil, errLZ4
		}
		dst = append(dst, src[i:i+lit]...)
		i += lit
		if i >= len(src) { // la última secuencia solo trae literales
			break
		}
		if i+2 > len(src) {
			return nil, errLZ4
		}
		offset := int(src[i]) | int(src[i+1])<<8
		i += 2
		match, ok := length(int(token & 15))
		match += 4
		if !ok || offset == 0 || offset > len(dst) || len(dst)+match > size {
			return nil, errLZ4
		}
		start := len(dst) - offset
		for k := range match { // puede solaparse consigo misma: byte a byte
			dst = append(dst, dst[start+k])
		}
	}
	if len(dst) != size {
		return nil, errLZ4
	}
	return dst, nil
}
