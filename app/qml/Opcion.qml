// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall
// Opción de un grupo cuyo texto salta de línea si no cabe (en los estilos de Qt se corta).
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

RadioButton {
    Layout.fillWidth: true
    Component.onCompleted: contentItem.wrapMode = Text.Wrap
}
