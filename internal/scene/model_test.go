// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// mdl arma un modelo de una malla (un triángulo) como los que guarda Wallpaper Engine.
func mdl(format uint32, perVertex int) []byte {
	var b bytes.Buffer
	le := binary.LittleEndian
	u32 := func(v uint32) { binary.Write(&b, le, v) }
	b.WriteString("MDLV0021\x00")
	u32(format)
	u32(1)
	u32(1)
	b.WriteString("materials/x.json\x00")
	u32(0)
	for range 6 {
		u32(0)
	}
	u32(format)
	u32(uint32(3 * perVertex * 4))
	for v := range 3 {
		for k := range perVertex {
			binary.Write(&b, le, float32(v*10+k))
		}
	}
	u32(6)
	for _, i := range []uint16{0, 1, 2} {
		binary.Write(&b, le, i)
	}
	b.Write([]byte{0, 0, 0})
	return b.Bytes()
}

func TestReadMDL(t *testing.T) {
	m, err := readMDL(mdl(15, 12))
	if err != nil || len(m) != 1 {
		t.Fatal(m, err)
	}
	if m[0].material != "materials/x.json" || len(m[0].index) != 3 || len(m[0].verts) != 24 {
		t.Fatalf("%+v", m[0])
	}
	// segundo vértice: posición 10 11 12, normal 13 14 15, (tangente 16..19), uv 20 21
	want := []float32{10, 11, 12, 13, 14, 15, 20, 21}
	for i, v := range want {
		if m[0].verts[8+i] != v {
			t.Fatalf("vértice 1: %v", m[0].verts[8:16])
		}
	}
	// sin normales ni tangentes: normal hacia arriba
	m, err = readMDL(mdl(9, 5))
	if err != nil || m[0].verts[4] != 1 || m[0].verts[6] != 3 {
		t.Fatal(m, err)
	}
	if _, err := readMDL(mdl(15, 12)[:60]); err == nil {
		t.Fatal("un modelo cortado debería fallar")
	}
	if _, err := readMDL([]byte("hola")); err == nil {
		t.Fatal("no es un modelo")
	}
}
