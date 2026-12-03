//go:build caja

// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package caja

import (
	"encoding/binary"
	"slices"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

func atom(c *xgb.Conn, name string) xproto.Atom {
	if r, err := xproto.InternAtom(c, false, uint16(len(name)), name).Reply(); err == nil {
		return r.Atom
	}
	return 0
}

func property(c *xgb.Conn, w xproto.Window, a xproto.Atom) []byte {
	if r, err := xproto.GetProperty(c, false, w, a, xproto.GetPropertyTypeAny, 0, 1<<20).Reply(); err == nil {
		return r.Value
	}
	return nil
}

// xsettingsDpi es Xft/DPI de XSETTINGS, la resolución exacta que usa GTK (p. ej. 96,246; con 96 los nombres saldrían 1-3 píxeles
// más estrechos). 0 si no hay.
func xsettingsDpi() float64 {
	c, err := xgb.NewConn()
	if err != nil {
		return 0
	}
	defer c.Close()
	owner, err := xproto.GetSelectionOwner(c, atom(c, "_XSETTINGS_S0")).Reply()
	if err != nil || owner.Owner == 0 {
		return 0
	}
	return parseDpi(property(c, owner.Owner, atom(c, "_XSETTINGS_SETTINGS")))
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

// KeepAbove mantiene esa ventana encima de las demás de tipo «escritorio» (el vídeo de fondo).
func KeepAbove(window uint32) {
	c, err := xgb.NewConn()
	if err != nil {
		return
	}
	mine, root := xproto.Window(window), xproto.Setup(c).DefaultScreen(c).Root
	stacking, kind, desktop := atom(c, "_NET_CLIENT_LIST_STACKING"), atom(c, "_NET_WM_WINDOW_TYPE"), atom(c, "_NET_WM_WINDOW_TYPE_DESKTOP")
	list := func(w xproto.Window, a xproto.Atom) (out []uint32) {
		for b := property(c, w, a); len(b) >= 4; b = b[4:] {
			out = append(out, xgb.Get32(b))
		}
		return
	}
	check := func() {
		windows := list(root, stacking)
		i := slices.Index(windows, window)
		if i >= 0 && slices.ContainsFunc(windows[i+1:], func(w uint32) bool {
			return slices.Contains(list(xproto.Window(w), kind), uint32(desktop))
		}) {
			xproto.ConfigureWindow(c, mine, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
		}
	}
	xproto.ChangeWindowAttributes(c, root, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})
	changed := make(chan struct{}, 1)
	go func() {
		for {
			e, err := c.WaitForEvent()
			if e == nil && err == nil { // se cerró la sesión
				close(changed)
				return
			}
			if p, ok := e.(xproto.PropertyNotifyEvent); ok && p.Atom == stacking {
				select {
				case changed <- struct{}{}:
				default:
				}
			}
		}
	}()
	go func() {
		for {
			check()
			select {
			case _, ok := <-changed:
				if !ok {
					return
				}
				time.Sleep(60 * time.Millisecond) // los cambios vienen en grupos
			case <-time.After(3 * time.Second): // por si se pierde algún aviso
			}
		}
	}()
}
