// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Sombra para Qt anterior a 6.9, con MultiEffect: un rectángulo del color de la sombra (agrandado «spread» y desplazado
// «offsetY») y difuminado, que es lo que dibuja RectangularShadow. Se usa a través de Sombra.qml.
import QtQuick
import QtQuick.Effects

Item {
    id: raiz

    property real radius: 0
    property real blur: 10
    property real spread: 0
    property real offsetY: 0
    property color color: "black"

    Rectangle {
        id: forma
        anchors.fill: parent
        anchors.leftMargin: -raiz.spread
        anchors.rightMargin: -raiz.spread
        anchors.topMargin: -raiz.spread + raiz.offsetY
        anchors.bottomMargin: -raiz.spread - raiz.offsetY
        radius: raiz.radius + raiz.spread
        color: raiz.color
        visible: false
    }
    MultiEffect {                            // difumina el rectángulo: el borde queda suave hacia dentro y hacia fuera
        anchors.fill: forma
        source: forma
        blurEnabled: true
        blur: 1
        blurMax: Math.max(1, Math.round(raiz.blur * 1.5))   // 1,5: a ojo, lo que más se parece a RectangularShadow
        autoPaddingEnabled: true
    }
}
