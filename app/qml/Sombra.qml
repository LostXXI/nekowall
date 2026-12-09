// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Sombra de un rectángulo redondeado, como RectangularShadow. Ese tipo solo existe desde Qt 6.9 (Debian 13 trae Qt 6.8):
// con una versión anterior se dibuja una equivalente con MultiEffect (SombraMulti.qml).
import QtQuick

Loader {
    id: sombra

    property real radius: 0
    property real blur: 10
    property real spread: 0
    property real offsetY: 0
    property color color: "black"

    // QtVersion la pone puente.cpp (p. ej. «6.8.2»).
    readonly property bool nativa: {
        const v = String(typeof QtVersion === "undefined" ? "6.9" : QtVersion).split(".").map(Number)
        return v[0] > 6 || (v[0] === 6 && v[1] >= 9)
    }

    source: nativa ? "SombraNativa.qml" : "SombraMulti.qml"
    onLoaded: {
        for (const p of ["radius", "blur", "spread", "offsetY", "color"])
            item[p] = Qt.binding(() => sombra[p])
    }
}
