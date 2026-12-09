// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Ventana «Ajustar escena»: las opciones que el autor de una escena de Wallpaper Engine deja cambiar (colores, capas,
// velocidades…), con vista previa. La vista previa (izquierda) queda fija y es un fotograma que dibuja WLSelector con
// las opciones elegidas; las opciones van a la derecha en un panel con su propia barra.
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import QtQuick.Dialogs

Popup {
    id: dlg

    property string wid: ""          // id en la biblioteca
    property string path: ""         // su project.json
    property string name: ""
    property var props: []           // name, type, label, default, editable, min, max, step, precision, options, condition
    property var values: ({})        // los valores que se están eligiendo
    property var defaults: ({})      // los del autor
    property var missing: []
    property bool engine: true
    property real sceneW: 1920
    property real sceneH: 1080
    property string frameFile: ""
    property bool drawing: false
    property string failure: ""

    readonly property var changed: {
        let c = {}
        for (const p of props)
            if (p.editable && String(values[p.name]) !== String(defaults[p.name])) c[p.name] = values[p.name]
        return c
    }
    readonly property int changedCount: Object.keys(changed).length
    readonly property int editableCount: props.filter(p => p.editable).length

    function openFor(info) {
        wid = info.id; path = info.path; name = info.name
        props = info.properties || []
        let v = {}, d = {}
        for (const p of props) if (p.editable) { v[p.name] = p.value; d[p.name] = p["default"] }
        values = v; defaults = d
        missing = info.missing || []
        engine = info.engine !== false
        sceneW = info.width > 0 ? info.width : 1920
        sceneH = info.height > 0 ? info.height : 1080
        frameFile = ""; failure = ""
        open()
        redraw.restart()
    }
    function set(n, v) {
        let c = Object.assign({}, values)
        c[n] = v
        values = c
        redraw.restart()
    }
    function resetAll() { values = Object.assign({}, defaults); redraw.restart() }
    function save(applyNow) { Bridge.saveScene(wid, path, changed, applyNow); close() }

    // ── Condiciones del autor («custom.value == true && art.value != 2»): cuándo se muestra una opción ──
    function shown(p) {
        if (!p.condition) return true
        try {
            const toks = p.condition.match(/===|!==|==|!=|<=|>=|&&|\|\||[()!<>]|'[^']*'|"[^"]*"|[A-Za-z_][\w.]*|-?\d+(?:\.\d+)?/g) || []
            let i = 0
            const truthy = x => !(x === false || x === 0 || x === "" || x === "0" || x === "false" || x === undefined || x === null)
            const num = x => typeof x === "boolean" ? (x ? 1 : 0) : (typeof x === "number" ? x : (String(x).trim() !== "" && !isNaN(Number(x)) ? Number(x) : NaN))
            function cmp(a, b, op) {
                const na = num(a), nb = num(b)
                const c = !isNaN(na) && !isNaN(nb) ? (na < nb ? -1 : na > nb ? 1 : 0)
                                                     : (String(a) < String(b) ? -1 : String(a) > String(b) ? 1 : 0)
                return { "==": c === 0, "===": c === 0, "!=": c !== 0, "!==": c !== 0, "<": c < 0, ">": c > 0, "<=": c <= 0, ">=": c >= 0 }[op]
            }
            function unary() {
                const t = toks[i++]
                if (t === undefined) throw "incompleta"
                if (t === "!") return !truthy(unary())
                if (t === "(") { const v = or(); if (toks[i++] !== ")") throw "falta )"; return v }
                if (t === "true" || t === "false") return t === "true"
                if (t[0] === "'" || t[0] === '"') return t.slice(1, -1)
                if (/^-?\d/.test(t)) return Number(t)
                return dlg.values[t.replace(/\.value$/, "")]
            }
            function comparison() {
                const l = unary()
                const op = toks[i]
                if (["==", "===", "!=", "!==", "<", ">", "<=", ">="].includes(op)) { i++; return cmp(l, unary(), op) }
                return l
            }
            function and() { let l = comparison(); while (toks[i] === "&&") { i++; const r = comparison(); l = truthy(l) && truthy(r) } return l }
            function or() { let l = and(); while (toks[i] === "||") { i++; const r = and(); l = truthy(l) || truthy(r) } return l }
            return truthy(or())
        } catch (e) {
            return true   // si no se entiende, mejor mostrarla
        }
    }
    // «r g b» (0–1) ↔ color de Qt
    function toColor(s) {
        const f = String(s || "").trim().split(/[\s,]+/).map(Number)
        return f.length >= 3 && f.every(x => !isNaN(x)) ? Qt.rgba(f[0], f[1], f[2], 1) : "white"
    }
    function fromColor(c) { return c.r.toFixed(5) + " " + c.g.toFixed(5) + " " + c.b.toFixed(5) }
    function hex(c) {
        const h = x => ("0" + Math.round(x * 255).toString(16)).slice(-2)
        return "#" + h(c.r) + h(c.g) + h(c.b)
    }

    // Cada cambio vuelve a dibujar la vista previa (tras una pausa corta: al arrastrar no se piden cien).
    Timer {
        id: redraw
        interval: 250
        onTriggered: {
            if (!dlg.opened && !dlg.visible) return
            if (!dlg.engine) return
            dlg.drawing = true
            const w = Math.min(960, Math.max(320, Math.round(frame.width)))
            Bridge.scenePreview(dlg.path, dlg.values, w, Math.round(w * dlg.sceneH / dlg.sceneW))
        }
    }
    Connections {
        target: Bridge
        function onScenePreviewReady(p, file) {
            if (p !== dlg.path) return
            dlg.frameFile = file; dlg.drawing = false; dlg.failure = ""
        }
        function onScenePreviewFailed(msg) { dlg.drawing = false; dlg.failure = msg }
    }

    ColorDialog {
        id: colorDialog
        property string target: ""
        title: "Elegir color"
        onAccepted: dlg.set(target, dlg.fromColor(selectedColor))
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
            text: "Ajustar escena · " + dlg.name
            size: 1.35
            font.weight: Font.DemiBold
            wrapMode: Text.NoWrap
            elide: Text.ElideRight
        }

        GridLayout {                 // con poco ancho, la vista previa va arriba y las opciones debajo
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
                    width: Math.max(1, Math.min(area.width, (area.height - caption.room) * dlg.sceneW / dlg.sceneH))
                    height: width * dlg.sceneH / dlg.sceneW
                    anchors.centerIn: parent
                    anchors.verticalCenterOffset: -caption.room / 2
                    color: "black"
                    clip: true

                    Image {
                        anchors.fill: parent
                        source: dlg.frameFile ? "file://" + dlg.frameFile : ""
                        fillMode: Image.PreserveAspectFit
                        cache: false
                        smooth: true
                    }
                    BusyIndicator {
                        anchors.centerIn: parent
                        running: dlg.drawing && dlg.frameFile === ""
                        visible: running
                    }
                    Rectangle {               // «dibujando…» encima de la anterior, sin taparla
                        visible: dlg.drawing && dlg.frameFile !== ""
                        anchors { right: parent.right; bottom: parent.bottom; margins: 8 }
                        radius: 4; height: dlabel.implicitHeight + 6; width: dlabel.implicitWidth + 12
                        color: Qt.rgba(0, 0, 0, 0.7)
                        Texto { id: dlabel; anchors.centerIn: parent; text: "Dibujando…"; color: "white"; size: 0.9; wrapMode: Text.NoWrap }
                    }
                    Texto {
                        anchors.centerIn: parent
                        width: parent.width - 40
                        horizontalAlignment: Text.AlignHCenter
                        visible: !dlg.engine || (dlg.failure !== "" && dlg.frameFile === "")
                        color: "white"
                        text: !dlg.engine ? "Para dibujar escenas hace falta Wallpaper Engine instalado con SteamCMD (Ajustes → Cuenta de Steam)."
                                          : "No se pudo dibujar la vista previa: " + dlg.failure
                    }
                }
                Rectangle {
                    anchors.fill: frame
                    color: "transparent"
                    border.width: 2
                    border.color: dlg.palette.highlight
                }
                Texto {
                    id: caption
                    readonly property real room: text === "" ? 0 : implicitHeight + 8
                    anchors.top: frame.bottom
                    anchors.topMargin: 6
                    anchors.horizontalCenter: frame.horizontalCenter
                    width: area.width
                    horizontalAlignment: Text.AlignHCenter
                    opacity: 0.7
                    size: 0.9
                    text: "Un fotograma con estas opciones · en el escritorio se mueve"
                          + (dlg.missing.length ? "\nAún no se dibujan: " + dlg.missing.join(", ") : "")
                }
            }

            // ── Opciones (panel con su propia barra) ────────────────────────────
            ScrollView {
                id: rail
                Layout.fillWidth: win.narrow
                Layout.preferredWidth: Math.max(320, win.em * 19)
                Layout.fillHeight: true
                clip: true
                contentWidth: availableWidth
                ScrollBar.horizontal.policy: ScrollBar.AlwaysOff

                ColumnLayout {
                    width: rail.availableWidth
                    spacing: 8

                    Texto {
                        visible: dlg.editableCount === 0
                        text: "El autor de esta escena no dejó opciones para cambiar."
                        opacity: 0.75
                    }

                    Repeater {
                        model: dlg.props
                        delegate: ColumnLayout {
                            id: row
                            required property var modelData
                            readonly property var p: modelData
                            readonly property var v: dlg.values[p.name]
                            readonly property bool isChanged: p.editable && String(v) !== String(dlg.defaults[p.name])
                            Layout.fillWidth: true
                            visible: dlg.shown(p)
                            spacing: 4

                            // Grupo: un título
                            Texto {
                                visible: row.p.type === "group"
                                Layout.topMargin: 8
                                text: row.p.label
                                font.weight: Font.DemiBold
                            }
                            // Texto del autor (a veces, sus enlaces: solo se muestra el texto)
                            Texto {
                                visible: row.p.type === "text"
                                text: row.p.label
                                size: 0.9
                                opacity: 0.7
                            }
                            // Opciones que aún no se pueden cambiar (una imagen propia…)
                            Texto {
                                visible: !row.p.editable && row.p.type !== "group" && row.p.type !== "text"
                                text: row.p.label + " — aún no se puede cambiar desde WLSelector"
                                size: 0.9
                                opacity: 0.6
                            }

                            // Casilla
                            Casilla {
                                visible: row.p.type === "bool"
                                text: row.p.label + (row.isChanged ? "  •" : "")
                                checked: row.v === true
                                onToggled: dlg.set(row.p.name, checked)
                            }

                            // Título de las demás
                            Texto {
                                visible: ["slider", "combo", "color", "textinput"].includes(row.p.type)
                                text: row.p.label + (row.p.type === "slider" ? " · " + Number(row.v).toFixed(Math.min(row.p.precision || 0, 3)) : "")
                                      + (row.isChanged ? "  •" : "")
                                size: 0.95
                            }
                            Slider {
                                visible: row.p.type === "slider"
                                Layout.fillWidth: true
                                from: row.p.min || 0
                                to: row.p.max > row.p.min ? row.p.max : 1
                                stepSize: row.p.step > 0 ? row.p.step : 0
                                snapMode: Slider.SnapAlways
                                value: Number(row.v)
                                onMoved: dlg.set(row.p.name, Number(value.toFixed(Math.max(row.p.precision || 0, 4))))
                            }
                            ComboBox {
                                visible: row.p.type === "combo"
                                Layout.fillWidth: true
                                model: (row.p.options || []).map(o => o.label)
                                currentIndex: Math.max(0, (row.p.options || []).findIndex(o => String(o.value) === String(row.v)))
                                onActivated: (i) => dlg.set(row.p.name, String(row.p.options[i].value))
                            }
                            RowLayout {
                                visible: row.p.type === "color"
                                Layout.fillWidth: true
                                spacing: 8
                                Button {
                                    id: swatch
                                    Layout.preferredWidth: Math.max(80, win.em * 4)
                                    contentItem: Rectangle {
                                        implicitHeight: 22
                                        radius: 3
                                        color: dlg.toColor(row.v)
                                        border.color: Qt.rgba(0.5, 0.5, 0.5, 0.8)
                                    }
                                    onClicked: {
                                        colorDialog.target = row.p.name
                                        colorDialog.selectedColor = dlg.toColor(row.v)
                                        colorDialog.open()
                                    }
                                    ToolTip.visible: hovered
                                    ToolTip.text: "Elegir color"
                                }
                                TextField {
                                    Layout.fillWidth: true
                                    text: row.p.type === "color" ? dlg.hex(dlg.toColor(row.v)) : ""
                                    validator: RegularExpressionValidator { regularExpression: /#?[0-9a-fA-F]{6}/ }
                                    onEditingFinished: {
                                        const t = text.startsWith("#") ? text : "#" + text
                                        if (acceptableInput) dlg.set(row.p.name, dlg.fromColor(Qt.color(t)))
                                    }
                                }
                            }
                            TextField {
                                visible: row.p.type === "textinput"
                                Layout.fillWidth: true
                                text: row.p.type === "textinput" ? String(row.v) : ""
                                onEditingFinished: if (text !== String(row.v)) dlg.set(row.p.name, text)
                            }
                        }
                    }

                    Texto {
                        Layout.fillWidth: true
                        Layout.topMargin: 12
                        size: 0.9
                        opacity: 0.7
                        text: "• = cambiada (no es la del autor).\n\nCada escena guarda sus opciones. Al ponerla, WLSelector la "
                              + "dibuja con ellas y la graba en un bucle de 30 s; la primera vez con unas opciones nuevas tarda "
                              + "un poco (el avance se ve abajo)."
                    }
                }
            }
        }

        GridLayout {
            Layout.fillWidth: true
            columns: win.narrow ? 1 : 2
            Button {
                text: "Valores del autor"
                icon.name: "edit-undo"
                enabled: dlg.changedCount > 0
                onClicked: dlg.resetAll()
                ToolTip.visible: hovered
                ToolTip.text: "Vuelve a dejar todas las opciones como las dejó el autor de la escena"
            }
            Flow {
                Layout.fillWidth: true
                layoutDirection: Qt.RightToLeft
                spacing: 8
                Button {
                    text: "Guardar y aplicar"
                    icon.name: "dialog-ok-apply"
                    highlighted: true
                    enabled: !Bridge.busy && dlg.engine
                    onClicked: dlg.save(true)
                }
                Button {
                    text: "Guardar"
                    icon.name: "document-save"
                    onClicked: dlg.save(false)
                }
                Button { text: "Cancelar"; onClicked: dlg.close() }
            }
        }
    }
}
