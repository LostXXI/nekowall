// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package sys

import (
	"os"
	"strings"
	"testing"
)

func TestExternalEnvHidesOwnVariables(t *testing.T) {
	t.Setenv("WLSELECTOR_PRUEBA_PROPIA", "")
	t.Setenv("WLSELECTOR_PRUEBA_AJENA", "sí")
	SetOwnEnv("WLSELECTOR_PRUEBA_PROPIA", "/usb/datos/cache")
	defer func() { ownEnv = ownEnv[:len(ownEnv)-1] }()
	env := strings.Join(ExternalEnv(), "\n")
	if strings.Contains(env, "WLSELECTOR_PRUEBA_PROPIA") || !strings.Contains(env, "WLSELECTOR_PRUEBA_AJENA=sí") {
		t.Error(env)
	}
	if os.Getenv("WLSELECTOR_PRUEBA_PROPIA") != "/usb/datos/cache" {
		t.Error("WLSelector sí la ve")
	}
}
