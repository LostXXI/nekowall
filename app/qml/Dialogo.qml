// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Ventana de pregunta: nunca es más grande que la principal. Si el contenido no cabe, se desplaza.
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

Dialog {
    id: dialog
    default property alias body: column.data
    property real wanted: 520                // ancho con la letra normal, si cabe
    readonly property real room: wanted * Math.max(1, win.em / 18)

    parent: Overlay.overlay
    anchors.centerIn: parent
    modal: true
    width: parent ? Math.min(room, parent.width - 32) : room
    height: parent ? Math.min(implicitHeight, parent.height - 32) : implicitHeight
    leftPadding: 16                          // el estilo de KDE las quita si dentro hay algo que se desplaza
    rightPadding: 16
    Component.onCompleted: if (header && header.wrapMode !== undefined) header.wrapMode = Text.Wrap

    contentItem: ScrollView {
        id: scroll
        clip: true
        contentWidth: availableWidth
        ScrollBar.horizontal.policy: ScrollBar.AlwaysOff
        ColumnLayout {
            id: column
            width: scroll.availableWidth
            spacing: 10
        }
    }
}
