// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"errors"

	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/steam"
)

// Cuenta de Steam (para descargar fondos del Workshop de Wallpaper Engine). El inicio de sesión se hace aquí mismo,
// hablando con SteamCMD: la contraseña llega de la ventana, se le pasa a SteamCMD cuando la pide y se olvida. No se
// guarda en ningún sitio ni pasa por la línea de órdenes.

func (b *bridge) connectSteam() {
	b.Do("loadSteam", func(qml.Args) { b.loadSteam() })
	b.Do("openSteamPage", func(a qml.Args) {
		if id, ok := steam.IDFromURL(a.Str(0)); ok {
			openURL(steam.PageURL(id, steam.HasClient()))
		}
	})
	b.Do("steamLogin", func(a qml.Args) { b.steamLogin(a.Str(0), a.Str(1)) })
	b.Do("steamAnswer", func(a qml.Args) { b.steamAnswer(a.Str(0)) })
	b.Do("steamCancelLogin", func(qml.Args) { b.steamCancel() })
	b.Do("steamLogout", func(qml.Args) {
		b.run(func(r result) {
			if r.err != nil {
				b.problem("No se pudo cerrar la sesión de Steam: %v", r.err)
			} else {
				b.notice("Sesión de Steam cerrada")
			}
			b.loadSteam()
		}, "steam", "logout")
	})
	b.Do("setSteamAdult", func(a qml.Args) {
		on := map[bool]string{true: "on", false: "off"}[a.Bool(0)]
		b.run(func(r result) {
			if r.err != nil {
				b.problem("No se pudo cambiar: %v", r.err)
			}
			b.loadSteam()
		}, "steam", "adult", on)
	})
	b.loadSteam()
}

// loadSteam lee el estado: si SteamCMD está, con qué cuenta y si hay sesión guardada.
func (b *bridge) loadSteam() {
	b.run(func(r result) {
		if r.err == nil {
			b.Set(map[string]any{"steam": r.json().Any})
		}
	}, "steam", "status", "--json")
}

// steamStep avisa a la ventana: password, emailCode, appCode, working (con el texto), done o failed (con el motivo).
func (b *bridge) steamStep(step, message string) { b.Emit("steamLoginStep", step, message) }

func (b *bridge) steamLogin(user, password string) {
	if b.login != nil {
		b.login.Cancel()
	}
	go func() {
		if !steam.Installed() {
			if err := steam.Install(func(s string) { qml.Post(func() { b.steamStep("working", s) }) }); err != nil {
				qml.Post(func() { b.steamStep("failed", err.Error()) })
				return
			}
		}
		qml.Post(func() { b.steamStep("working", "Iniciando sesión…") })
		l, err := steam.StartLogin(user)
		if err != nil {
			qml.Post(func() { b.steamStep("failed", err.Error()) })
			return
		}
		qml.Post(func() { b.login = l })
		for ev := range l.Events {
			switch ev.Step {
			case steam.NeedPassword:
				if password == "" { // ya se usó: Steam la pide otra vez
					l.Cancel()
					break
				}
				l.Answer(password)
				password = "" // no se guarda más de lo necesario
			case steam.NeedEmailCode:
				qml.Post(func() { b.steamStep("emailCode", "") })
			case steam.NeedAppCode:
				qml.Post(func() { b.steamStep("appCode", "") })
			case steam.LoggedInOK:
				qml.Post(func() {
					b.login = nil
					b.steamStep("done", steam.Account())
					b.loadSteam()
				})
			case steam.LoginFailed:
				err := ev.Err
				if err == nil {
					err = errors.New("no se pudo iniciar sesión")
				}
				qml.Post(func() {
					b.login = nil
					b.steamStep("failed", err.Error())
					b.loadSteam()
				})
			}
		}
	}()
}

func (b *bridge) steamAnswer(code string) {
	if b.login == nil {
		b.steamStep("failed", "el inicio de sesión ya terminó: vuelve a empezar")
		return
	}
	b.steamStep("working", "Comprobando el código…")
	if err := b.login.Answer(code); err != nil {
		b.steamStep("failed", err.Error())
	}
}

func (b *bridge) steamCancel() {
	if b.login != nil {
		b.login.Cancel()
		b.login = nil
	}
}
