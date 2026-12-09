// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package audio

import (
	"math"
	"testing"
	"time"
)

// feed llena el analizador con una onda (sin escuchar nada de verdad).
func feed(a *Analyzer, f func(i int) (l, r float32)) {
	a.mu.Lock()
	a.closed = true // que no arranque pw-record en las pruebas
	for i := range window {
		a.ring[0][i], a.ring[1][i] = f(i)
	}
	a.pos = 0
	a.fresh = time.Now()
	a.mu.Unlock()
}

// frame analiza como si hubiera pasado un fotograma (1/30 s) desde el anterior.
func frame(a *Analyzer) *Levels {
	a.last = time.Now().Add(-time.Second / 30)
	a.mu.Lock()
	a.fresh = time.Now()
	a.mu.Unlock()
	return a.Levels()
}

func loudest(v []float32) int {
	best := 0
	for i := range v {
		if v[i] > v[best] {
			best = i
		}
	}
	return best
}

func TestToneLandsInItsBand(t *testing.T) {
	a := New()
	sine := func(hz float64) func(int) (float32, float32) {
		return func(i int) (float32, float32) {
			v := float32(0.3 * math.Sin(2*math.Pi*hz*float64(i)/rate))
			return v, v / 10 // a la derecha, más bajo
		}
	}
	for _, hz := range []float64{80, 1000, 8000} {
		a := New()
		feed(a, sine(hz))
		var lv *Levels
		for range 90 {
			lv = frame(a)
		}
		for r, n := range Resolutions {
			want := int(math.Log(hz/lowHz) / math.Log(highHz/lowHz) * float64(n))
			if got := loudest(lv.Left[r]); got < want-1 || got > want+1 {
				t.Errorf("%v Hz, %d bandas: la más alta es la %d, se esperaba la %d", hz, n, got, want)
			}
			if lv.Left[r][loudest(lv.Left[r])] < 0.8 {
				t.Errorf("%v Hz, %d bandas: un tono fuerte debería llegar a ~1 (%v)", hz, n, lv.Left[r])
			}
			if lv.Right[r][loudest(lv.Right[r])] >= lv.Left[r][loudest(lv.Left[r])] {
				t.Errorf("%v Hz: la derecha (más baja) no debería igualar a la izquierda", hz)
			}
		}
	}
	// en silencio, todo baja a 0
	feed(a, func(int) (float32, float32) { return 0, 0 })
	var lv *Levels
	for range 60 {
		lv = frame(a)
	}
	for r := range Resolutions {
		for _, v := range append(lv.Left[r], lv.Right[r]...) {
			if v != 0 {
				t.Fatalf("en silencio debería ser 0: %v", lv.Left[r])
			}
		}
	}
}

func TestFFT(t *testing.T) {
	n := 64
	re, im := make([]float64, n), make([]float64, n)
	for i := range re {
		re[i] = math.Cos(2 * math.Pi * 5 * float64(i) / float64(n))
	}
	fft(re, im)
	for k := range n {
		mag := math.Hypot(re[k], im[k])
		want := 0.0
		if k == 5 || k == n-5 {
			want = float64(n) / 2
		}
		if math.Abs(mag-want) > 1e-9 {
			t.Fatalf("franja %d: %v, se esperaba %v", k, mag, want)
		}
	}
}
