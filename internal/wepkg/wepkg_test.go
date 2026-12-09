// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package wepkg

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type builder struct{ bytes.Buffer }

func (b *builder) i32(v int32)   { binary.Write(&b.Buffer, binary.LittleEndian, v) }
func (b *builder) f32(v float32) { binary.Write(&b.Buffer, binary.LittleEndian, v) }
func (b *builder) cstr(s string) { b.WriteString(s); b.WriteByte(0) }
func (b *builder) str32(s string) {
	b.i32(int32(len(s)))
	b.WriteString(s)
}

func makePkg(t *testing.T, files map[string]string, order []string) string {
	var idx, data builder
	idx.str32("PKGV0024")
	idx.i32(int32(len(order)))
	for _, name := range order {
		idx.str32(name)
		idx.i32(int32(data.Len()))
		idx.i32(int32(len(files[name])))
		data.WriteString(files[name])
	}
	path := filepath.Join(t.TempDir(), "scene.pkg")
	os.WriteFile(path, append(idx.Bytes(), data.Bytes()...), 0o644)
	return path
}

func TestPackage(t *testing.T) {
	files := map[string]string{"scene.json": `{"objects":[]}`, "materials/a.tex": "TEX", `shaders\x.frag`: "void main(){}"}
	p, err := Open(makePkg(t, files, []string{"scene.json", "materials/a.tex", `shaders\x.frag`}))
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.Version != "PKGV0024" || len(p.Names()) != 3 || !p.Has("shaders/x.frag") {
		t.Fatal(p.Version, p.Names())
	}
	if b, err := p.Read("scene.json"); err != nil || string(b) != files["scene.json"] {
		t.Fatal(string(b), err)
	}
	if _, err := p.Read("nada"); err == nil {
		t.Fatal("un archivo que no está debe dar error")
	}
	bad := filepath.Join(t.TempDir(), "x.pkg")
	os.WriteFile(bad, []byte("hola"), 0o644)
	if _, err := Open(bad); err == nil {
		t.Fatal("un archivo cualquiera no es un paquete")
	}
}

func TestLZ4(t *testing.T) {
	// «abcabcabcabcX»: 3 literales, copia de 9 desde 3 atrás (solapada), 1 literal final.
	src := []byte{0x35, 'a', 'b', 'c', 3, 0, 0x10, 'X'}
	out, err := lz4Block(src, 13)
	if err != nil || string(out) != "abcabcabcabcX" {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := lz4Block(src, 12); err == nil {
		t.Fatal("el tamaño debe coincidir")
	}
	if _, err := lz4Block([]byte{0x05, 'a', 9, 0}, 20); err == nil {
		t.Fatal("una copia desde antes del principio es un error")
	}
}

// tex arma una textura: cabecera, contenedor y las imágenes (un mipmap cada una).
func tex(format Format, flags int32, w, h int, container string, fileFormat int32, mips [][]byte, lz4Sizes []int) []byte {
	var b builder
	b.cstr("TEXV0005")
	b.cstr("TEXI0001")
	for _, v := range []int32{int32(format), flags, int32(w), int32(h), int32(w), int32(h), 0} {
		b.i32(v)
	}
	b.cstr(container)
	b.i32(int32(len(mips)))
	if container >= "TEXB0003" {
		b.i32(fileFormat)
	}
	if container == "TEXB0004" {
		b.i32(0) // no es MP4
	}
	for i, m := range mips {
		b.i32(1)
		b.i32(int32(w))
		b.i32(int32(h))
		if container >= "TEXB0002" {
			if lz4Sizes != nil {
				b.i32(1)
				b.i32(int32(lz4Sizes[i]))
			} else {
				b.i32(0)
				b.i32(int32(len(m)))
			}
		}
		b.i32(int32(len(m)))
		b.Write(m)
	}
	return b.Bytes()
}

func TestTexRaw(t *testing.T) {
	// 2×2 RGBA comprimido con LZ4: 4 bytes literales y una copia de 12 desde 4 atrás.
	lz := []byte{0x48, 10, 20, 30, 255, 4, 0}
	data := tex(RGBA8888, ClampUVs, 2, 2, "TEXB0002", -1, [][]byte{lz}, []int{16})
	tx, err := DecodeTex(data)
	if err != nil {
		t.Fatal(err)
	}
	pix, w, h, ch, err := tx.RGBA(0)
	if err != nil || w != 2 || h != 2 || ch != 4 || !bytes.Equal(pix[12:], []byte{10, 20, 30, 255}) || !tx.Clamp() || !tx.Interpolate() {
		t.Fatal(pix, w, h, ch, err)
	}
	mask := tex(R8, NoInterpolation, 2, 1, "TEXB0004", -1, [][]byte{{0, 255}}, nil)
	tx, err = DecodeTex(mask)
	if err != nil {
		t.Fatal(err)
	}
	if pix, _, _, ch, _ := tx.RGBA(0); ch != 1 || pix[1] != 255 || tx.Interpolate() {
		t.Fatal(pix, ch)
	}
}

func TestTexPNG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Set(2, 1, color.NRGBA{1, 2, 3, 255})
	var b bytes.Buffer
	png.Encode(&b, img)
	tx, err := DecodeTex(tex(RGBA8888, 0, 3, 2, "TEXB0003", 13, [][]byte{b.Bytes()}, nil))
	if err != nil {
		t.Fatal(err)
	}
	pix, w, h, _, err := tx.RGBA(0)
	if err != nil || w != 3 || h != 2 || !bytes.Equal(pix[(1*3+2)*4:], []byte{1, 2, 3, 255}) {
		t.Fatal(w, h, err)
	}
}

func TestTexFrames(t *testing.T) {
	data := tex(RGBA8888, IsGIF, 1, 1, "TEXB0003", -1, [][]byte{{1, 2, 3, 4}}, nil)
	var b builder
	b.Write(data)
	b.cstr("TEXS0003")
	b.i32(2)
	b.i32(64)
	b.i32(32)
	for i := range 2 {
		b.i32(0)
		b.f32(0.1)
		for _, v := range []float32{float32(i * 64), 0, 64, 0, 0, 32} {
			b.f32(v)
		}
	}
	tx, err := DecodeTex(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(tx.Frames) != 2 || tx.Frames[1].X != 64 || tx.Frames[1].Height != 32 || tx.SheetWidth != 64 {
		t.Fatalf("%+v", tx.Frames)
	}
}

func TestDXT1(t *testing.T) {
	// Bloque con color0 = rojo puro y color1 = azul puro; todos los píxeles usan el índice 0 (rojo) salvo el primero (1, azul).
	block := []byte{0x00, 0xF8, 0x1F, 0x00, 0x01, 0, 0, 0}
	pix, err := decodeDXT(DXT1, Mip{Width: 4, Height: 4, Data: block})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pix[:4], []byte{0, 0, 255, 255}) || !bytes.Equal(pix[4:8], []byte{255, 0, 0, 255}) {
		t.Fatal(pix[:8])
	}
}

// TestRealScenes abre todas las escenas de una carpeta del Workshop y decodifica todas sus texturas. Solo se ejecuta con
// WLSELECTOR_WE_CONTENT=<…/workshop/content/431960>.
func TestRealScenes(t *testing.T) {
	root := os.Getenv("WLSELECTOR_WE_CONTENT")
	if root == "" {
		t.Skip("sin WLSELECTOR_WE_CONTENT")
	}
	dirs, _ := os.ReadDir(root)
	pkgs, texs, frames := 0, 0, 0
	for _, d := range dirs {
		path := filepath.Join(root, d.Name(), "scene.pkg")
		p, err := Open(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", d.Name(), err)
			continue
		}
		pkgs++
		for _, name := range p.Names() {
			if !strings.HasSuffix(name, ".tex") {
				continue
			}
			data, _ := p.Read(name)
			tx, err := DecodeTex(data)
			if err != nil {
				t.Errorf("%s/%s: %v", d.Name(), name, err)
				continue
			}
			texs++
			if tx.Video() {
				continue
			}
			if _, w, h, _, err := tx.RGBA(0); err != nil || w <= 0 || h <= 0 {
				t.Errorf("%s/%s: %dx%d %v", d.Name(), name, w, h, err)
			}
			for _, f := range tx.Frames {
				frames++
				if f.Image >= len(tx.Images) || f.Seconds < 0 || f.Seconds > 60 {
					t.Errorf("%s/%s: fotograma raro %+v", d.Name(), name, f)
					break
				}
			}
		}
		p.Close()
	}
	t.Logf("%d paquetes, %d texturas, %d fotogramas de hojas de sprites", pkgs, texs, frames)
}
