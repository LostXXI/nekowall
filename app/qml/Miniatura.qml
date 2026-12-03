// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall
// Imagen con las esquinas redondeadas. Con una gráfica antigua (nekoSimple) va sin redondear: la máscara es un efecto que
// esas gráficas no soportan bien.
import QtQuick
import QtQuick.Effects

Item {
    id: root
    property alias source: img.source
    property alias status: img.status
    property alias sourceSize: img.sourceSize
    property real radius: 8

    Image {
        id: img
        anchors.fill: parent
        fillMode: Image.PreserveAspectCrop
        asynchronous: true
        visible: nekoSimple
    }
    Loader {
        anchors.fill: parent
        active: !nekoSimple
        sourceComponent: Item {
            Rectangle { id: mask; anchors.fill: parent; radius: root.radius; visible: false; layer.enabled: true }
            MultiEffect {
                anchors.fill: parent
                source: img
                visible: img.status === Image.Ready
                maskEnabled: true
                maskSource: mask
                maskThresholdMin: 0.5
                maskSpreadAtMin: 1.0
            }
        }
    }
}
