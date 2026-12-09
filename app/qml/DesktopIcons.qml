// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Iconos del escritorio de WLSelector en Wayland (wlselector-gui --desktop): una capa transparente de layer-shell
// en la capa «bottom», ENCIMA del vídeo de fondo (mpvpaper en «background») y debajo de las ventanas.
// Imita al escritorio de pcmanfm-qt (ver DesktopIconsContent.qml).
import QtQuick
import org.kde.layershell 1.0 as LayerShell

Window {
    id: win
    color: "transparent"
    title: "WLSelector · escritorio"
    required property var dm             // los iconos de esa pantalla (Escritorio.qml)

    LayerShell.Window.layer: LayerShell.Window.LayerBottom
    LayerShell.Window.anchors: LayerShell.Window.AnchorTop | LayerShell.Window.AnchorBottom
                               | LayerShell.Window.AnchorLeft | LayerShell.Window.AnchorRight
    LayerShell.Window.exclusionZone: -1
    LayerShell.Window.keyboardInteractivity: LayerShell.Window.KeyboardInteractivityOnDemand
    LayerShell.Window.scope: "wlselector-desktop"

    DesktopIconsContent { anchors.fill: parent; dm: win.dm }
}
