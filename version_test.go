// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package wlselector

import (
	"strings"
	"testing"
)

func TestCompose(t *testing.T) {
	for _, c := range []struct {
		main, rev string
		modified  bool
		want      string
	}{
		{"(devel)", "", false, "0.1.0"},                                            // sin git (código descargado de una versión)
		{"v0.1.0", "3a1b2c4d5e6f", false, "0.1.0"},                                 // justo la etiqueta v0.1.0
		{"v0.1.1-0.20261207-3a1b2c4d5e6f", "3a1b2c4d5e6f", false, "0.1.0+3a1b2c4"}, // después de la versión
		{"v0.1.0+dirty", "3a1b2c4d5e6f", true, "0.1.0+3a1b2c4.modificado"},
	} {
		if got := compose("0.1.0", c.main, c.rev, c.modified); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
	if !strings.HasPrefix(Version(), strings.TrimSpace(number)) {
		t.Error(Version())
	}
}
