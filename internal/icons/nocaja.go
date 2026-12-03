//go:build !caja

// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package icons

import "github.com/LostXXI/nekowall/internal/qml"

// NewCaja imita al escritorio de Caja (MATE). Esta versión se compiló sin esa parte (go build -tags caja).
func NewCaja() *Model { return nil }

// Draw dibuja los nombres como Caja.
func (m *Model) Draw(string) *qml.Bitmap { return nil }

// CaptureCaja guarda dónde tiene Caja ahora cada icono.
func CaptureCaja() int { return 0 }

// KeepAboveVideo mantiene la ventana de los iconos encima del vídeo de fondo.
func (m *Model) KeepAboveVideo(*qml.Window) {}
