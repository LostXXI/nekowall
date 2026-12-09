// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Texto normal: sigue la letra del sistema (size = cuántas veces más grande) y salta de línea si no cabe.
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

Label {
    property real size: 1
    readonly property real systemSize: Qt.application.font.pointSize > 0 ? Qt.application.font.pointSize : 10
    font.pointSize: systemSize * size
    wrapMode: Text.Wrap
    Layout.fillWidth: true
}
