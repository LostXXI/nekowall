// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall
// Iconos del escritorio de NekoWall en X11: ventana transparente (hace falta un compositor) de tipo escritorio
// que cubre la pantalla, ENCIMA del vídeo de fondo (xwinwrap) y debajo de las ventanas. En MATE imita al
// escritorio de Caja; en los demás, al de pcmanfm-qt (DesktopIconsContent.qml). cmd/nekowall-gui le da el tipo y la mantiene encima del vídeo.
import QtQuick

Window {
    id: win
    color: "transparent"
    title: "NekoWall · escritorio"
    flags: Qt.FramelessWindowHint
    required property var dm

    DesktopIconsContent { anchors.fill: parent; dm: win.dm }
}
