// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package sys

import (
	"os"
	"strings"
	"testing"
)

func TestExternalEnvHidesOwnVariables(t *testing.T) {
	t.Setenv("NEKOWALL_PRUEBA_PROPIA", "")
	t.Setenv("NEKOWALL_PRUEBA_AJENA", "sí")
	SetOwnEnv("NEKOWALL_PRUEBA_PROPIA", "/usb/datos/cache")
	defer func() { ownEnv = ownEnv[:len(ownEnv)-1] }()
	env := strings.Join(ExternalEnv(), "\n")
	if strings.Contains(env, "NEKOWALL_PRUEBA_PROPIA") || !strings.Contains(env, "NEKOWALL_PRUEBA_AJENA=sí") {
		t.Error(env)
	}
	if os.Getenv("NEKOWALL_PRUEBA_PROPIA") != "/usb/datos/cache" {
		t.Error("NekoWall sí la ve")
	}
}
