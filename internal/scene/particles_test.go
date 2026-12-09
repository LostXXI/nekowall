// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// fakeScene arma una escena en una carpeta temporal con un sistema de partículas (JSON) y su material.
func fakeScene(t *testing.T, system string, override string) *Scene {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "particles"), 0o755)
	os.MkdirAll(filepath.Join(dir, "materials"), 0o755)
	os.WriteFile(filepath.Join(dir, "materials", "p.json"), []byte(`{"passes":[{"shader":"genericparticle","blending":"additive","textures":["nada"]}]}`), 0o644)
	os.WriteFile(filepath.Join(dir, "particles", "p.json"), []byte(system), 0o644)
	scene := `{"general":{"clearcolor":"0 0 0","orthogonalprojection":{"width":1920,"height":1080}},
		"objects":[{"id":1,"name":"p","particle":"particles/p.json","origin":"960 540 0","instanceoverride":` + override + `}]}`
	os.WriteFile(filepath.Join(dir, "scene.json"), []byte(scene), 0o644)
	os.WriteFile(filepath.Join(dir, "project.json"), []byte(`{"file":"scene.json","type":"scene"}`), 0o644)
	s, err := Load(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const lluvia = `{"material":"materials/p.json","maxcount":500,"starttime":0,
	"emitter":[{"name":"boxrandom","rate":50,"distancemax":"900 0 0","origin":"0 500 0"}],
	"initializer":[{"name":"lifetimerandom","min":4,"max":4},{"name":"sizerandom","min":10,"max":10},
		{"name":"velocityrandom","min":"0 -100 0","max":"0 -100 0"},{"name":"colorrandom","min":"255 0 0","max":"255 0 0"}],
	"operator":[{"name":"movement","gravity":"0 -10 0"},{"name":"alphafade","fadeintime":0.1,"fadeouttime":0.9}]}`

func TestParticleSimulation(t *testing.T) {
	s := fakeScene(t, lluvia, `{"rate":2,"size":3}`)
	defer s.Close()
	if len(s.objects) != 1 || s.objects[0].kind != "particle" {
		t.Fatalf("la capa de partículas no se leyó: %+v", s.objects)
	}
	o := s.objects[0]
	sim := newParticleSim(o.particles, o.override, o.seed)
	for range 30 * 10 { // 10 s a 30 fps
		sim.step(1.0 / 30)
	}
	// 50/s × 2 (override) × 4 s de vida ≈ 400 vivas
	if n := len(sim.parts); n < 360 || n > 420 {
		t.Errorf("%d partículas vivas, esperaba ~400", n)
	}
	for _, p := range sim.parts {
		if p.size0 != 30 {
			t.Fatalf("tamaño %v, esperaba 30 (10 × override 3)", p.size0)
		}
		if math.Abs(p.pos[0]) > 900.001 || p.color0[1] != 0 {
			t.Fatalf("partícula fuera del emisor o con otro color: %+v", p)
		}
		frac := p.age / p.life
		if frac < 0.05 && p.alpha > frac/0.1+1e-9 {
			t.Fatalf("no aparece con fundido: edad %.2f opacidad %.2f", frac, p.alpha)
		}
	}
	// Determinista: otra simulación con la misma semilla da lo mismo.
	other := newParticleSim(o.particles, o.override, o.seed)
	for range 30 * 10 {
		other.step(1.0 / 30)
	}
	if len(other.parts) != len(sim.parts) || other.parts[7].pos != sim.parts[7].pos {
		t.Error("la simulación no es determinista: el bucle no enlazaría")
	}
}

func TestParticleChildren(t *testing.T) {
	sys := `{"material":"materials/p.json","maxcount":10,"emitter":[{"name":"sphererandom","rate":5,"distancemax":10}],
		"initializer":[{"name":"lifetimerandom","min":2,"max":2}],"operator":[{"name":"movement"}],
		"children":[{"type":"eventfollow","name":"particles/hijo.json","maxcount":3}]}`
	s := fakeScene(t, sys, `{}`)
	defer s.Close()
	os.WriteFile(filepath.Join(s.assets.dir, "particles", "hijo.json"), []byte(`{"material":"materials/p.json","maxcount":5,
		"emitter":[{"name":"sphererandom","rate":10,"distancemax":0}],"initializer":[{"name":"lifetimerandom","min":0.3,"max":0.3}]}`), 0o644)
	def, err := s.loadParticle("particles/p.json", 0)
	if err != nil || len(def.children) != 1 {
		t.Fatal("no se leyó el hijo", err)
	}
	sim := newParticleSim(def, parseOverrides(nil), 1)
	for range 60 {
		sim.step(1.0 / 30)
	}
	n := 0
	sim.each(func(p *particleSim) { n++ })
	if n != 1+3 {
		t.Errorf("%d sistemas, esperaba el padre y 3 que siguen a sus partículas", n)
	}
}

// TestParticlesRender dibuja la lluvia de prueba: tiene que haber puntos rojos en la mitad de arriba.
func TestParticlesRender(t *testing.T) {
	s := fakeScene(t, lluvia, `{}`)
	defer s.Close()
	pix, err := s.Still(Options{Width: 480, Height: 270, FPS: 30}, 0)
	if err != nil {
		t.Skip("sin OpenGL:", err)
	}
	red := 0
	for i := 0; i < len(pix); i += 4 {
		if pix[i] > 60 && pix[i+1] < 20 {
			red++
		}
	}
	if red < 100 {
		t.Errorf("solo %d píxeles rojos: no se ven las partículas", red)
	}
	if out := os.Getenv("WLSELECTOR_PARTICLES_OUT"); out != "" {
		img := &image.NRGBA{Pix: pix, Stride: 480 * 4, Rect: image.Rect(0, 0, 480, 270)}
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
		f, _ := os.Create(out)
		png.Encode(f, img)
		f.Close()
	}
}
