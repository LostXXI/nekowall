// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package ui lleva dentro del programa los archivos QML de las ventanas.
package ui

import "embed"

//go:embed *.qml
var Files embed.FS
