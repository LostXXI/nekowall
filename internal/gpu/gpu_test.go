// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package gpu

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestOldCards(t *testing.T) {
	for c, want := range map[card]bool{
		{0x8086, 0x2a02}: true,  // GM965 (Acer Aspire 5315)
		{0x8086, 0x0046}: true,  // Ironlake
		{0x8086, 0x0116}: false, // Sandy Bridge
		{0x8086, 0x5917}: false, // UHD 620
		{0x1002, 0x7145}: true,  // Radeon X1400
		{0x1002, 0x9440}: false, // Radeon HD 4870
		{0x1002, 0x73df}: false, // RX 6700
		{0x1002, 0x15d8}: false, // Picasso
		{0x10de, 0x01d8}: true,  // GeForce Go 7400
		{0x10de, 0x0191}: false, // GeForce 8800
		{0x10de, 0x2684}: false, // RTX 4090
		{0x1af4, 0x1050}: false, // máquina virtual
	} {
		if c.old() != want {
			t.Errorf("%04x:%04x → %v", c.vendor, c.device, !want)
		}
	}
}

func TestReadsCardsAndSetting(t *testing.T) {
	root := t.TempDir()
	add := func(n int, vendor, device string) {
		d := filepath.Join(root, fmt.Sprint("card", n), "device")
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "vendor"), []byte(vendor+"\n"), 0o644)
		os.WriteFile(filepath.Join(d, "device"), []byte(device+"\n"), 0o644)
	}
	if allOld(cards(root)) {
		t.Error("sin tarjetas")
	}
	add(0, "0x8086", "0x2a02")
	if !allOld(cards(root)) {
		t.Error("no reconoce la antigua")
	}
	add(1, "0x10de", "0x2684")
	if allOld(cards(root)) {
		t.Error("con una moderna al lado no es un equipo antiguo")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("WLSELECTOR_GPU", "")
	for _, v := range []string{"old", "normal", "auto"} {
		if err := Force(v); err != nil {
			t.Fatal(err)
		}
		if f := Forced(); f != v && !(v == "auto" && f == "") {
			t.Errorf("%s → %q", v, f)
		}
	}
	Force("old")
	t.Setenv("WLSELECTOR_GPU", "normal")
	if Old() {
		t.Error("la variable manda")
	}
}
