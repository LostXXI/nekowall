// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package caja

import (
	"encoding/binary"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	"github.com/LostXXI/wlselector/internal/xwin"
)

// xsettingsDpi es Xft/DPI de XSETTINGS, la resolución exacta que usa GTK (p. ej. 96,246; con 96 los nombres saldrían 1-3 píxeles
// más estrechos). 0 si no hay.
func xsettingsDpi() float64 {
	c, err := xgb.NewConn()
	if err != nil {
		return 0
	}
	defer c.Close()
	owner, err := xproto.GetSelectionOwner(c, xwin.Atom(c, "_XSETTINGS_S0")).Reply()
	if err != nil || owner.Owner == 0 {
		return 0
	}
	return parseDpi(xwin.Property(c, owner.Owner, xwin.Atom(c, "_XSETTINGS_SETTINGS")))
}

func parseDpi(b []byte) (dpi float64) {
	defer func() { recover() }() // datos cortados: lo leído hasta ahí
	var order binary.ByteOrder = binary.LittleEndian
	if len(b) > 0 && b[0] == 1 {
		order = binary.BigEndian
	}
	pad4 := func(n int) int { return (n + 3) &^ 3 }
	for n, o := order.Uint32(b[8:]), 12; n > 0; n-- {
		kind, length := b[o], int(order.Uint16(b[o+2:]))
		name := string(b[o+4 : o+4+length])
		o += 4 + pad4(length) + 4 // y cuándo cambió
		switch kind {
		case 0: // número
			if name == "Xft/DPI" { // en 1024avos
				dpi = float64(int32(order.Uint32(b[o:]))) / 1024
			}
			o += 4
		case 1: // texto
			o += 4 + pad4(int(order.Uint32(b[o:])))
		default: // color
			o += 8
		}
	}
	return
}
