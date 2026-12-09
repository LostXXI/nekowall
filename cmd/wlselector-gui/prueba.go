// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import "github.com/LostXXI/wlselector/internal/qml"

// Modo prueba de la versión portable (ver sys.Trial y `wlselector trial`): el interruptor «Mantener el fondo al iniciar
// sesión», el aviso de otros programas de fondos y la pregunta al cerrar la ventana con un fondo de prueba puesto.

func (b *bridge) connectTrial() {
	b.Do("loadTrial", func(qml.Args) { b.loadTrial() })
	b.Do("setTrialKeep", func(a qml.Args) {
		on := "off"
		if a.Bool(0) {
			on = "on"
		}
		b.run(func(r result) {
			if r.err != nil {
				b.problem("No se pudo cambiar: %v", r.err)
			}
			b.gotTrial(r)
		}, "trial", "keep", on, "--json")
	})
	// endTrial quita el fondo de prueba; thenQuit: después se cierra la ventana (al elegir «Quitar el fondo» al cerrar).
	b.Do("endTrial", func(a qml.Args) {
		thenQuit := a.Bool(0)
		b.setBusy(true)
		b.run(func(r result) {
			b.setBusy(false)
			if r.err != nil {
				b.problem("No se pudo quitar el fondo de prueba: %v", r.err)
				b.Emit("trialEnded", false)
				return
			}
			b.gotTrial(r)
			b.Emit("trialEnded", thenQuit)
			if !thenQuit {
				b.notice("Listo: el escritorio está como antes de probar WLSelector")
				b.loadStatus()
			}
		}, "trial", "end", "--json")
	})
}

// loadTrial pregunta a la CLI por el modo prueba.
func (b *bridge) loadTrial() { b.run(b.gotTrial, "trial", "status", "--json") }

func (b *bridge) gotTrial(r result) {
	if r.err != nil {
		return
	}
	o := r.json()
	others := []any{}
	for _, v := range o.Get("others").List() {
		others = append(others, v.StrOr(""))
	}
	b.Set(map[string]any{
		"portable": o.Get("portable").BoolOr(false), "trialMode": o.Get("trial").BoolOr(false),
		"trialKeep": o.Get("keep").BoolOr(false), "trialActive": o.Get("active").BoolOr(false),
		"otherManagers": others,
	})
}
