// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package backend

import "testing"

func TestDetectsKinds(t *testing.T) {
	for path, want := range map[string]Kind{"a.PNG": Static, "a.mp4": Video, "a.txt": "", "sin_ext": "", "/x/.png": ""} {
		if got := KindOf(path); got != want {
			t.Errorf("KindOf(%q) = %q, quería %q", path, got, want)
		}
	}
}

func TestIDIsStable(t *testing.T) {
	// Calculado con la versión en Rust: si cambia, las bibliotecas existentes pierden miniaturas y favoritos.
	if got := IDForPath("/tmp/nekowall-id/Año ñandú 1.png"); got != "6e6c5b8c91324be6" {
		t.Errorf("id = %s", got)
	}
	if IDForPath("/a/b.png") == IDForPath("/a/c.png") {
		t.Error("dos rutas con el mismo id")
	}
}
