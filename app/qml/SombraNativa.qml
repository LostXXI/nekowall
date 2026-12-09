// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Sombra con RectangularShadow (Qt 6.9 o posterior). Se usa a través de Sombra.qml.
import QtQuick
import QtQuick.Effects

RectangularShadow {
    property real offsetY: 0
    offset.y: offsetY
}
