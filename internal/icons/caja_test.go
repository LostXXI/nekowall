// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package icons

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/LostXXI/wlselector/internal/caja"
)

func cajaDesk(t *testing.T, files ...string) (*Model, *cajaDesktop) {
	t.Helper()
	if err := caja.Open(); err != nil {
		t.Skip("sin las bibliotecas de MATE: ", err)
	}
	dir := desktopDir()
	os.RemoveAll(dir)
	os.RemoveAll(filepath.Dir(caja.MetadataFile()))
	os.MkdirAll(dir, 0o755)
	for _, f := range files {
		os.WriteFile(filepath.Join(dir, f), []byte("hola"), 0o644)
	}
	var m *Model
	on(func() {
		m = newModel()
		m.f = &cajaDesktop{m: m, readOnly: true} // sin GVfs en las pruebas
		m.start()
		m.ui.Emit("setViewSize", 800, 800)
	})
	return m, m.f.(*cajaDesktop)
}

func TestCajaPlacesOnItsGridWithoutOverlaps(t *testing.T) {
	var files []string
	for i := range 15 {
		files = append(files, fmt.Sprintf("informe número %d con un nombre largo.txt", i))
	}
	m, _ := cajaDesk(t, files...)
	on(func() {
		if len(m.items) < len(files) {
			t.Fatal("faltan iconos:", m.names())
		}
		for i, a := range m.items {
			if a.caja.box.Empty() || a.caja.label.Width == 0 {
				t.Errorf("%s sin tamaño", a.name)
			}
			for _, b := range m.items[:i] {
				if a.caja.icon.Add(a.caja.box.Min).Overlaps(b.caja.icon.Add(b.caja.box.Min)) {
					t.Errorf("%s y %s se tapan", a.name, b.name)
				}
			}
			if img := m.Draw(fmt.Sprintf("%d/0/x", i)); img == nil || img.Width != a.caja.text.Dx() || img.Height != a.caja.text.Dy() {
				t.Errorf("%s no se dibuja bien", a.name)
			}
		}
		if m.Draw("99/0/x") != nil || m.Draw("no") != nil {
			t.Error("dibuja lo que no existe")
		}
	})
}

func TestCajaMovesAndOrganizes(t *testing.T) {
	m, c := cajaDesk(t, "a.txt", "b.txt")
	on(func() {
		i := m.row("a.txt")
		before := m.items[i].caja.box.Min
		m.selectRow(i, only)
		c.s.LockPositions = true
		m.ui.Emit("moveSelection", 200, 200)
		if m.items[i].caja.box.Min != before {
			t.Error("bloqueado, pero se mueve")
		}
		c.s.LockPositions = false
		m.ui.Emit("moveSelection", 200, 200)
		d := m.items[i].caja.box.Min.Sub(before)
		if d.X < 150 || d.X > 250 || d.Y < 180 || d.Y > 220 {
			t.Error("se movió", d)
		}
		g := m.items[i].caja
		if p := g.box.Min.Add(g.icon.Min).Add(image.Pt(5, 5)); m.rowAt(float64(p.X), float64(p.Y)) != i {
			t.Error("no está bajo el ratón")
		}
		m.ui.Emit("organizeByName")
		if a, b := m.items[m.row("a.txt")].caja, m.items[m.row("b.txt")].caja; a.x != b.x || a.y >= b.y {
			t.Errorf("sin organizar: %v %v", a.box, b.box)
		}
		m.ui.Emit("setKeepAligned", false)
		if caja.Flag("keep-aligned", true) {
			t.Error("no se guardó «Mantener alineado»")
		}
	})
}
