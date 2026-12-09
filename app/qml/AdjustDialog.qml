// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Ventana «Ajustar»: encuadrar una imagen o un vídeo en la pantalla con vista previa (de un vídeo, un fotograma).
// La vista previa (izquierda) queda fija; las opciones van a la derecha en un panel con su propia barra.
// Arrastrar = mover · rueda = zoom (sobre el punto del ratón) · flechas = mover · +/− = zoom.
// Todo se calcula en píxeles de la pantalla real: zoomX/zoomY = píxeles de pantalla por píxel de la
// imagen en horizontal y en vertical (distintos = estirada); (ox, oy) = esquina de la imagen en la pantalla.
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import QtQuick.Effects

Popup {
    id: dlg

    property string target: ""     // archivo de la biblioteca (puede ser una copia ya ajustada)
    property string source: ""     // original del que se parte siempre
    property string preview: ""    // lo que se ve en la vista previa: la imagen, o un fotograma del vídeo
    property bool video: false
    readonly property string what: video ? "el vídeo" : "la imagen"     // para los textos
    readonly property string whatCap: video ? "El vídeo" : "La imagen"
    property string name: ""
    property int iw: 1
    property int ih: 1
    readonly property int sw: Math.max(1, Bridge.fitWidth())
    readonly property int sh: Math.max(1, Bridge.fitHeight())

    property real zoomX: 1
    property real zoomY: 1
    property bool keepRatio: true
    property real ox: 0
    property real oy: 0
    property string fill: "blur"   // blur | black

    readonly property real coverZoom: Math.max(sw / iw, sh / ih)
    readonly property real containZoom: Math.min(sw / iw, sh / ih)
    readonly property real minZoom: Math.min(containZoom * 0.5, 1)
    readonly property real maxZoom: Math.max(coverZoom * 4, 2)
    readonly property real shownW: iw * zoomX
    readonly property real shownH: ih * zoomY
    readonly property bool stretched: Math.abs(zoomX / zoomY - 1) > 0.005
    readonly property bool covers: ox <= 0.5 && oy <= 0.5 && ox + shownW >= sw - 0.5 && oy + shownH >= sh - 0.5

    function openFor(info) {
        target = info.target
        source = info.source
        preview = info.preview || info.source
        video = !!info.video
        name = info.name
        iw = Math.max(1, info.width)
        ih = Math.max(1, info.height)
        fill = "blur"
        keepRatio = true
        setCover()
        open()
        frameArea.forceActiveFocus()
    }
    function clampZoom(z) { return Math.max(minZoom, Math.min(maxZoom, z)) }
    // Agranda o achica ancho y alto a la vez (misma proporción), dejando fijo el punto (cx, cy) de la
    // pantalla (por defecto, el centro).
    function scaleBy(f, cx, cy) {
        f = Math.min(f, maxZoom / Math.max(zoomX, zoomY))
        f = Math.max(f, minZoom / Math.min(zoomX, zoomY))
        if (cx === undefined) { cx = sw / 2; cy = sh / 2 }
        ox = cx - (cx - ox) * f
        oy = cy - (cy - oy) * f
        zoomX *= f
        zoomY *= f
    }
    // Ancho (o alto) a un valor; con «Mantener proporción» el otro le sigue.
    function setZoomX(z) {
        z = clampZoom(z)
        if (keepRatio) { scaleBy(z / zoomX); return }
        ox = sw / 2 - (sw / 2 - ox) * z / zoomX
        zoomX = z
    }
    function setZoomY(z) {
        z = clampZoom(z)
        if (keepRatio) { scaleBy(z / zoomY); return }
        oy = sh / 2 - (sh / 2 - oy) * z / zoomY
        zoomY = z
    }
    function setBoth(z) { zoomX = z; zoomY = z; center() }
    function center() { ox = (sw - shownW) / 2; oy = (sh - shownH) / 2 }
    function setCover() { setBoth(coverZoom) }
    function setContain() { setBoth(containZoom) }
    function setOriginal() { setBoth(1) }
    // Estirar: la imagen entera ocupa justo la pantalla (se deforma si las proporciones no coinciden).
    function setStretch() { keepRatio = false; zoomX = sw / iw; zoomY = sh / ih; ox = 0; oy = 0 }
    function save(applyNow) {
        Bridge.adjustImage(target, name, zoomX, zoomY, ox, oy, fill, applyNow)
        close()
    }

    parent: Overlay.overlay
    anchors.centerIn: parent
    width: parent ? parent.width - 40 : 900
    height: parent ? parent.height - 40 : 600
    modal: true
    padding: 16
    Overlay.modal: Rectangle { color: Qt.rgba(0, 0, 0, 0.6) }

    contentItem: ColumnLayout {
        spacing: 12

        Texto {
            text: "Ajustar fondo · " + dlg.name
            size: 1.35
            font.weight: Font.DemiBold
            wrapMode: Text.NoWrap
            elide: Text.ElideRight
        }

        GridLayout {                 // con poco ancho, la vista previa va arriba y las opciones debajo
            id: split
            Layout.fillWidth: true
            Layout.fillHeight: true
            columns: win.narrow ? 1 : 2
            columnSpacing: 16
            rowSpacing: 10

            // ── Vista previa (fija) ─────────────────────────────────────────────
            Item {
                id: area
                Layout.fillWidth: true
                Layout.fillHeight: !win.narrow
                Layout.preferredHeight: win.narrow ? dlg.height * 0.32 : -1

                Rectangle {
                    id: frame
                    // Misma forma que la pantalla, lo más grande posible.
                    width: Math.max(1, Math.min(area.width, (area.height - caption.room) * dlg.sw / dlg.sh))
                    height: width * dlg.sh / dlg.sw
                    anchors.centerIn: parent
                    anchors.verticalCenterOffset: -caption.room / 2
                    color: "black"
                    clip: true
                    readonly property real k: width / dlg.sw   // píxeles de la vista por píxel de pantalla

                    // Relleno desenfocado (solo se ve donde la imagen no llega).
                    Image {
                        id: bgImg
                        anchors.fill: parent
                        source: dlg.preview ? "file://" + dlg.preview : ""
                        fillMode: Image.PreserveAspectCrop
                        sourceSize.width: 480
                        asynchronous: true
                        visible: wlSimple && dlg.fill === "blur"   // sin efectos se ve nítido; la copia sí sale desenfocada
                        opacity: 0.6
                    }
                    Loader {
                        anchors.fill: parent
                        active: !wlSimple
                        sourceComponent: MultiEffect {
                            source: bgImg
                            visible: dlg.fill === "blur" && bgImg.status === Image.Ready
                            blurEnabled: true
                            blur: 1.0
                            blurMax: 64
                            brightness: -0.06
                        }
                    }

                    Image {
                        id: img
                        x: dlg.ox * frame.k
                        y: dlg.oy * frame.k
                        width: dlg.shownW * frame.k
                        height: dlg.shownH * frame.k
                        source: dlg.preview ? "file://" + dlg.preview : ""
                        sourceSize.width: Math.min(dlg.iw, 2560)
                        asynchronous: true
                        smooth: true
                        mipmap: true
                    }
                    BusyIndicator {
                        anchors.centerIn: parent
                        running: img.status === Image.Loading
                        visible: running
                    }

                    MouseArea {
                        id: frameArea
                        anchors.fill: parent
                        focus: true
                        cursorShape: pressed ? Qt.ClosedHandCursor : Qt.OpenHandCursor
                        property real px: 0
                        property real py: 0
                        property real sx: 0
                        property real sy: 0
                        onPressed: (m) => { px = m.x; py = m.y; sx = dlg.ox; sy = dlg.oy }
                        onPositionChanged: (m) => {
                            if (!pressed) return
                            dlg.ox = sx + (m.x - px) / frame.k
                            dlg.oy = sy + (m.y - py) / frame.k
                        }
                        onWheel: (w) => dlg.scaleBy(Math.pow(1.0015, w.angleDelta.y), w.x / frame.k, w.y / frame.k)
                        Keys.onLeftPressed: dlg.ox -= 10
                        Keys.onRightPressed: dlg.ox += 10
                        Keys.onUpPressed: dlg.oy -= 10
                        Keys.onDownPressed: dlg.oy += 10
                        Keys.onPressed: (e) => {
                            if (e.key === Qt.Key_Plus || e.key === Qt.Key_Equal) { dlg.scaleBy(1.1); e.accepted = true }
                            else if (e.key === Qt.Key_Minus) { dlg.scaleBy(1 / 1.1); e.accepted = true }
                        }
                    }
                }
                // Borde de la pantalla
                Rectangle {
                    anchors.fill: frame
                    color: "transparent"
                    border.width: 2
                    border.color: dlg.palette.highlight
                }
                Texto {
                    id: caption                    // debajo de la vista previa, sin taparla ni salirse
                    readonly property real room: text === "" ? 0 : implicitHeight + 8
                    anchors.top: frame.bottom
                    anchors.topMargin: 6
                    anchors.horizontalCenter: frame.horizontalCenter
                    width: area.width
                    horizontalAlignment: Text.AlignHCenter
                    text: "Tu pantalla · " + dlg.sw + "×" + dlg.sh + "   (arrastra para mover · rueda para acercar)"
                    opacity: 0.7
                    size: 0.9
                }
            }

            // ── Opciones (panel con su propia barra) ────────────────────────────
            ScrollView {
                id: rail
                Layout.fillWidth: win.narrow
                Layout.preferredWidth: Math.max(300, win.em * 17)
                Layout.fillHeight: true
                clip: true
                contentWidth: availableWidth
                ScrollBar.horizontal.policy: ScrollBar.AlwaysOff

                ColumnLayout {
                    width: rail.availableWidth
                    spacing: 10

                    Texto { text: "Encajar"; font.weight: Font.DemiBold }
                    GridLayout {
                        Layout.fillWidth: true
                        columns: 2
                        columnSpacing: 6
                        rowSpacing: 6
                        Button {
                            Layout.fillWidth: true; text: "Rellenar"; onClicked: dlg.setCover()
                            ToolTip.visible: hovered; ToolTip.text: "Cubre toda la pantalla (lo que hace el escritorio)"
                        }
                        Button {
                            Layout.fillWidth: true; text: "Entera"; onClicked: dlg.setContain()
                            ToolTip.visible: hovered; ToolTip.text: dlg.video ? "Se ve el vídeo completo; el resto se rellena" : "Se ve la imagen completa; el resto se rellena"
                        }
                        Button {
                            Layout.fillWidth: true; text: "Original"; onClicked: dlg.setOriginal()
                            ToolTip.visible: hovered; ToolTip.text: "Tamaño real: un píxel de " + dlg.what + " = un píxel de la pantalla"
                        }
                        Button { Layout.fillWidth: true; text: "Centrar"; onClicked: dlg.center() }
                        Button {
                            Layout.fillWidth: true; text: "Estirar"; onClicked: dlg.setStretch()
                            ToolTip.visible: hovered; ToolTip.text: dlg.video ? "El vídeo entero ocupa justo la pantalla (puede deformarse)"
                                                                   : "La imagen entera ocupa justo la pantalla (puede deformarse)"
                        }
                    }

                    Texto { text: "Tamaño"; font.weight: Font.DemiBold; Layout.topMargin: 6 }
                    Casilla {
                        text: "Mantener proporción"
                        checked: dlg.keepRatio
                        onToggled: {
                            dlg.keepRatio = checked
                            // Al volver a activarla, el alto se iguala al ancho (sin deformar).
                            if (checked && dlg.stretched) dlg.setZoomY(dlg.zoomX)
                        }
                        ToolTip.visible: hovered
                        ToolTip.text: "Desmárcala para cambiar el ancho y el alto por separado (" + dlg.what + " se estira)"
                    }
                    Texto { text: "Ancho · " + Math.round(dlg.zoomX * 100) + " %"; size: 0.9; opacity: 0.75 }
                    RowLayout {
                        Layout.fillWidth: true
                        ToolButton { text: "−"; onClicked: dlg.setZoomX(dlg.zoomX / 1.05) }
                        Slider {
                            Layout.fillWidth: true
                            from: 0; to: 1
                            // Escala logarítmica: el mismo recorrido para agrandar que para achicar.
                            value: Math.log(dlg.zoomX / dlg.minZoom) / Math.log(dlg.maxZoom / dlg.minZoom)
                            onMoved: dlg.setZoomX(dlg.minZoom * Math.pow(dlg.maxZoom / dlg.minZoom, value))
                        }
                        ToolButton { text: "+"; onClicked: dlg.setZoomX(dlg.zoomX * 1.05) }
                    }
                    Texto { text: "Alto · " + Math.round(dlg.zoomY * 100) + " %"; size: 0.9; opacity: 0.75 }
                    RowLayout {
                        Layout.fillWidth: true
                        ToolButton { text: "−"; onClicked: dlg.setZoomY(dlg.zoomY / 1.05) }
                        Slider {
                            Layout.fillWidth: true
                            from: 0; to: 1
                            value: Math.log(dlg.zoomY / dlg.minZoom) / Math.log(dlg.maxZoom / dlg.minZoom)
                            onMoved: dlg.setZoomY(dlg.minZoom * Math.pow(dlg.maxZoom / dlg.minZoom, value))
                        }
                        ToolButton { text: "+"; onClicked: dlg.setZoomY(dlg.zoomY * 1.05) }
                    }
                    Texto {
                        Layout.fillWidth: true
                        wrapMode: Text.Wrap
                        size: 0.9
                        opacity: 0.75
                        text: "En pantalla ocupa " + Math.round(dlg.shownW) + "×" + Math.round(dlg.shownH) + " píxeles"
                              + (dlg.stretched ? "\n" + dlg.whatCap + (dlg.video ? " está estirado" : " está estirada") + " (ancho y alto distintos)." : "")
                              + (Math.max(dlg.zoomX, dlg.zoomY) > 1.01 ? (dlg.video ? "\nAgrandado: puede verse menos nítido." : "\nAgrandada: puede verse menos nítida.") : "")
                    }

                    Texto { text: "Posición"; font.weight: Font.DemiBold; Layout.topMargin: 6 }
                    Texto { text: "Horizontal"; size: 0.9; opacity: 0.75 }
                    Slider {
                        Layout.fillWidth: true
                        // Siempre se puede mover: hasta media pantalla más allá de cada borde.
                        readonly property real a: Math.min(0, dlg.sw - dlg.shownW) - dlg.sw / 2
                        readonly property real b: Math.max(0, dlg.sw - dlg.shownW) + dlg.sw / 2
                        from: a; to: b
                        value: Math.max(a, Math.min(b, dlg.ox))
                        onMoved: dlg.ox = value
                    }
                    Texto { text: "Vertical"; size: 0.9; opacity: 0.75 }
                    Slider {
                        Layout.fillWidth: true
                        readonly property real a: Math.min(0, dlg.sh - dlg.shownH) - dlg.sh / 2
                        readonly property real b: Math.max(0, dlg.sh - dlg.shownH) + dlg.sh / 2
                        from: a; to: b
                        value: Math.max(a, Math.min(b, dlg.oy))
                        onMoved: dlg.oy = value
                    }

                    Texto { text: "Relleno"; font.weight: Font.DemiBold; Layout.topMargin: 6 }
                    Texto {
                        Layout.fillWidth: true
                        wrapMode: Text.Wrap
                        size: 0.9
                        opacity: 0.75
                        text: "Lo que se ve donde " + dlg.what + " no llega"
                              + (dlg.covers ? " (ahora " + dlg.what + " cubre toda la pantalla, así que no se nota)." : ":")
                    }
                    Opcion {
                        text: dlg.video ? "El mismo vídeo desenfocado" : "La misma imagen desenfocada"
                        checked: dlg.fill === "blur"
                        onClicked: dlg.fill = "blur"
                    }
                    Opcion {
                        text: "Negro"
                        checked: dlg.fill === "black"
                        onClicked: dlg.fill = "black"
                    }

                    Texto {
                        Layout.fillWidth: true
                        Layout.topMargin: 10
                        wrapMode: Text.Wrap
                        size: 0.9
                        opacity: 0.7
                        text: (dlg.video ? "Vídeo: " : "Imagen: ") + dlg.iw + "×" + dlg.ih + " · Pantalla: " + dlg.sw + "×" + dlg.sh
                              + (dlg.video
                                 ? "\n\nSe crea una copia del vídeo con este encuadre (con su audio) junto al original, que no se modifica. "
                                   + "Convertirlo tarda un poco: el avance se ve abajo. Si vuelves a ajustarlo, se parte otra vez del original."
                                 : "\n\nSe guarda una copia en JPG de máxima calidad junto al original, que no se modifica. "
                                   + "Si vuelves a ajustarla, se parte otra vez del original.")
                    }
                }
            }
        }

        GridLayout {
            Layout.fillWidth: true
            columns: win.narrow ? 1 : 2
            Texto {
                text: "Flechas: mover · +/−: zoom · Esc: cancelar"
                opacity: 0.6
                size: 0.9
            }
            Flow {
                Layout.fillWidth: win.narrow
                spacing: 8
                Button { text: "Cancelar"; onClicked: dlg.close() }
                Button {
                    text: "Guardar"
                    icon.name: "document-save"
                    onClicked: dlg.save(false)
                    ToolTip.visible: hovered
                    ToolTip.text: "Guarda la copia ajustada en la biblioteca (si ya era tu fondo, se actualiza)"
                }
                Button {
                    text: "Guardar y aplicar"
                    icon.name: "dialog-ok-apply"
                    highlighted: true
                    enabled: !Bridge.busy
                    onClicked: dlg.save(true)
                }
            }
        }
    }
}
