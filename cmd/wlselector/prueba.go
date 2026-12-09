// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"fmt"
	"strings"

	"github.com/LostXXI/wlselector/internal/core"
)

// cmdTrial es `wlselector trial [status|keep on|keep off|end]`: el modo prueba de la versión portable (los fondos son
// solo para esta sesión; ver sys.Trial).
func (a *app) cmdTrial(o options) error {
	args := o.args()
	switch {
	case len(args) == 0 || args[0] == "status":
	case args[0] == "keep" && len(args) == 2 && (args[1] == "on" || args[1] == "off"):
		if !core.TrialInfo().Portable {
			return fmt.Errorf("solo tiene sentido en la versión portable: la instalada siempre mantiene el fondo")
		}
		if err := a.SetTrialKeep(args[1] == "on"); err != nil {
			return err
		}
	case args[0] == "end":
		if err := a.EndTrial(); err != nil {
			return err
		}
	default:
		return fmt.Errorf("uso: wlselector trial [status|keep on|keep off|end]")
	}
	s := core.TrialInfo()
	if a.json {
		printJSON(s)
		return nil
	}
	if !s.Portable {
		fmt.Println("WLSelector está instalado: los fondos se quedan al iniciar sesión (el modo prueba es de la versión portable).")
	} else if s.Trial {
		fmt.Println("Modo prueba: los fondos son solo para esta sesión (al iniciar la próxima, el escritorio queda como estaba).")
	} else {
		fmt.Println("Versión portable: los fondos se quedan al iniciar sesión.")
	}
	if s.Active {
		fmt.Println("Hay un fondo de prueba puesto: «wlselector trial end» lo quita ya.")
	}
	if len(s.Others) > 0 {
		fmt.Println("Otros programas de fondos en marcha:", strings.Join(s.Others, ", "))
	}
	return nil
}
