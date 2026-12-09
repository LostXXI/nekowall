// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// «Pegar enlace»: descargar un fondo desde un enlace (YouTube, Reddit, una página con vídeo, un archivo
// directo, un fondo del Workshop de Wallpaper Engine en Steam…). Vista previa FIJA a la izquierda; los formatos, de menor a mayor, en un carrusel a la
// derecha que se desplaza por su cuenta. Se descarga a la carpeta de fondos, sin audio salvo que se marque «Con audio».
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

Popup {
    id: dlg

    property string analyzed: ""      // enlace analizado
    property var info: null           // respuesta de link-info
    property bool analyzing: false
    property string error: ""
    property int choice: -1           // índice en info.formats
    property bool playing: false
    property string previewError: ""
    property string previewSource: ""   // lo que reproduce la vista previa (enlace o archivo generado)
    property bool makingPreview: false
    property bool triedGenerated: false
    // Códecs que el reproductor de Qt no abre sin decodificación por hardware.
    // Un códec que la gráfica no decodifica (según Bridge.hardware). Sin datos de la gráfica, todo salvo H.264.
    function heavyCodec(c) {
        const id = ({ "H.264": "h264", "H.265": "hevc", "VP9": "vp9", "VP8": "vp8", "AV1": "av1" })[c]
        if (!id) return false
        const d = Bridge.hardware.decode || {}
        return Object.keys(d).length === 0 ? id !== "h264" : !(id in d)
    }

    readonly property var formats: info ? info.formats : []
    readonly property var steam: info && info.steam ? info.steam : null      // datos si es un fondo del Workshop de Steam
    // Se puede descargar: hay formatos y, si es de Steam, hay sesión iniciada.
    readonly property bool canDownload: choice >= 0 && formats.length > 0 && !Bridge.taskActive
                                        && (!steam || steam.local || Bridge.steam.loggedIn === true)
                                        && !(steam && steam.needsEngine)
    readonly property int screenH: Math.max(1, Bridge.fitHeight())

    function openWith(text) {
        urlField.text = text || Bridge.clipboardUrl()
        info = null
        error = ""
        playing = false
        open()
        if (urlField.text !== "") analyze()
        else urlField.forceActiveFocus()
    }
    function analyze() {
        const u = urlField.text.trim()
        if (u === "") return
        analyzed = u
        info = null
        error = ""
        playing = false
        previewError = ""
        previewSource = ""
        makingPreview = false
        triedGenerated = false
        analyzing = true
        Bridge.linkInfo(u)
    }
    // Recomendado: el más grande que no supera tu pantalla, evitando los códecs que tu gráfica no decodifica si hay otro
    // (si no hay ninguno que quepa, el más pequeño).
    function recommended() {
        let best = -1
        for (let i = 0; i < formats.length; ++i)
            if (formats[i].height <= screenH + 16 && !heavyCodec(formats[i].codec)) best = i
        if (best < 0)
            for (let i = 0; i < formats.length; ++i)
                if (formats[i].height <= screenH + 16) best = i
        return best >= 0 ? best : 0
    }
    // ▶: el enlace tal cual, o una vista previa en H.264 hecha por WLSelector si el códec no se puede
    // reproducir aquí (o si el reproductor falló).
    function startPreview() {
        previewError = ""
        if (!info || !info.preview) return
        if (heavyCodec(info.preview_codec) && !triedGenerated) { generatePreview(); return }
        previewSource = info.preview
        playing = true
    }
    function generatePreview() {
        triedGenerated = true
        makingPreview = true
        playing = false
        Bridge.linkPreview(info.preview)
    }
    function sizeText(f) {
        if (!f.size) return ""
        return (f.approx ? "~" : "") + Bridge.formatSize(f.size)
    }
    function download(applyAfter) {
        const f = formats[choice]
        const url = info.direct_url ? info.direct_url : analyzed
        // Con audio solo si el sitio lo tiene aparte (yt-dlp) y el formato elegido no lo trae ya dentro.
        const audio = info.audio === true && Bridge.linkAudio && f.audio !== true
        Bridge.linkDownload(url, f.id, f.convert_to, f.reencode === true, info.title || "fondo", applyAfter, audio)
        close()
    }
    function durationText(s) {
        if (!s) return ""
        s = Math.round(s)
        return Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0")
    }

    Connections {
        target: Bridge
        function onLinkInfoReady(url, data) {
            if (url !== dlg.analyzed) return
            dlg.analyzing = false
            dlg.info = data
            dlg.choice = dlg.recommended()
        }
        function onLinkPreviewReady(url, path) {
            if (!dlg.info || url !== dlg.info.preview) return
            dlg.makingPreview = false
            dlg.previewSource = "file://" + path
            dlg.playing = true
        }
        function onLinkPreviewFailed(url, message) {
            if (!dlg.info || url !== dlg.info.preview) return
            dlg.makingPreview = false
            dlg.previewError = "No se pudo preparar la vista previa: " + message
        }
        function onLinkInfoFailed(url, message) {
            if (url !== dlg.analyzed) return
            dlg.analyzing = false
            dlg.error = message
        }
    }

    parent: Overlay.overlay
    anchors.centerIn: parent
    width: parent ? Math.min(parent.width - 40, 1200) : 900
    height: parent ? Math.min(parent.height - 40, 760) : 600
    modal: true
    padding: 16
    Overlay.modal: Rectangle { color: Qt.rgba(0, 0, 0, 0.6) }
    onClosed: playing = false

    contentItem: ColumnLayout {
        spacing: 12

        Texto { text: "Descargar desde un enlace"; size: 1.35; font.weight: Font.DemiBold }

        GridLayout {
            Layout.fillWidth: true
            columns: win.narrow ? 2 : 3
            TextField {
                id: urlField
                Layout.fillWidth: true
                Layout.columnSpan: win.narrow ? 2 : 1
                placeholderText: "Pega aquí el enlace: YouTube, Reddit, el Workshop de Steam, una página con vídeo o un vídeo directo…"
                selectByMouse: true
                onAccepted: dlg.analyze()
            }
            Button {
                text: "Pegar"
                Layout.fillWidth: win.narrow
                icon.name: "edit-paste"
                onClicked: { const u = Bridge.clipboardUrl(); if (u !== "") { urlField.text = u; dlg.analyze() } else urlField.paste() }
            }
            Button {
                text: "Analizar"
                Layout.fillWidth: win.narrow
                icon.name: "search"
                highlighted: true
                enabled: !dlg.analyzing && urlField.text.trim() !== ""
                onClicked: dlg.analyze()
            }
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
                    width: Math.max(1, Math.min(area.width, (area.height - caption.room) * 16 / 9))
                    height: width * 9 / 16
                    anchors.centerIn: parent
                    anchors.verticalCenterOffset: -caption.room / 2
                    color: "black"
                    radius: 6
                    clip: true

                    AnimatedImage {          // animada: las vistas previas del Workshop de Steam suelen ser GIF
                        anchors.fill: parent
                        source: dlg.info && dlg.info.thumbnail ? dlg.info.thumbnail : ""
                        fillMode: Image.PreserveAspectFit
                        asynchronous: true
                        visible: !videoLoader.item || !videoLoader.item.ready
                        playing: visible && dlg.visible
                    }
                    Loader {
                        id: videoLoader
                        anchors.fill: parent
                        active: dlg.playing && dlg.previewSource !== ""
                        source: "LinkPreview.qml"
                        onStatusChanged: if (status === Loader.Error) {
                            dlg.playing = false
                            dlg.previewError = "La vista previa de vídeo necesita qt6-multimedia; se muestra la miniatura."
                        }
                        onLoaded: {
                            item.source = dlg.previewSource
                            item.failed.connect(msg => {
                                dlg.playing = false
                                // Si falló el enlace tal cual, se intenta una vez con la versión H.264.
                                if (!dlg.triedGenerated) dlg.generatePreview()
                                else dlg.previewError = "No se pudo reproducir la vista previa."
                            })
                        }
                    }
                    BusyIndicator {
                        anchors.centerIn: parent
                        running: dlg.analyzing || dlg.makingPreview || (dlg.playing && (!videoLoader.item || !videoLoader.item.ready))
                        visible: running
                    }
                    // Mensajes cuando no hay nada que ver
                    Texto {
                        anchors.centerIn: parent
                        width: parent.width - 60
                        horizontalAlignment: Text.AlignHCenter
                        wrapMode: Text.Wrap
                        color: dlg.error !== "" ? "#ff8a80" : "white"
                        visible: !dlg.analyzing && !dlg.info
                        text: dlg.error !== "" ? dlg.error
                              : "Pega un enlace y pulsa «Analizar» para ver la vista previa y los formatos."
                    }
                    Texto {                    // fondo para adultos sin aceptar: la vista previa no se enseña
                        anchors.centerIn: parent
                        width: parent.width - 60
                        horizontalAlignment: Text.AlignHCenter
                        wrapMode: Text.Wrap
                        color: "white"
                        visible: !!(dlg.steam && dlg.steam.adult && !dlg.info.thumbnail)
                        text: "Vista previa oculta: contenido para adultos (" + (dlg.steam ? dlg.steam.rating : "") + ")."
                    }
                    Button {
                        anchors.left: parent.left
                        anchors.bottom: parent.bottom
                        anchors.margins: 12
                        visible: !!(dlg.info && dlg.info.preview)
                        enabled: !dlg.makingPreview
                        text: dlg.makingPreview ? (win.narrow ? "Preparando…" : "Preparando la vista previa…")
                              : dlg.playing ? "⏸ Detener" : win.narrow ? "▶ Ver" : "▶ Reproducir vista previa"
                        onClicked: dlg.playing ? (dlg.playing = false) : dlg.startPreview()
                    }
                }
                Texto {
                    id: caption                    // debajo de la vista previa, sin taparla ni salirse
                    readonly property real room: text === "" ? 0 : implicitHeight + 8
                    anchors.top: frame.bottom
                    anchors.topMargin: 6
                    anchors.horizontalCenter: frame.horizontalCenter
                    width: area.width
                    horizontalAlignment: Text.AlignHCenter
                    wrapMode: Text.Wrap
                    size: 0.9
                    opacity: 0.7
                    text: dlg.previewError !== "" ? dlg.previewError
                          : dlg.info && dlg.heavyCodec(dlg.info.preview_codec)
                            ? "Este vídeo es " + dlg.info.preview_codec + ": la vista previa es una copia corta en H.264 que prepara WLSelector."
                          : dlg.info && dlg.info.preview ? "La vista previa se reproduce en baja calidad y sin descargar nada." : ""
                }
            }

            // ── Formatos (carrusel que se desplaza) ─────────────────────────────
            ScrollView {
                id: rail
                Layout.fillWidth: win.narrow
                Layout.preferredWidth: Math.max(340, win.em * 19)
                Layout.fillHeight: true
                clip: true
                contentWidth: availableWidth
                ScrollBar.horizontal.policy: ScrollBar.AlwaysOff

                ColumnLayout {
                    width: rail.availableWidth
                    spacing: 8

                    Texto {
                        Layout.fillWidth: true
                        visible: !!dlg.info
                        text: dlg.info ? dlg.info.title : ""
                        font.weight: Font.DemiBold
                        wrapMode: Text.Wrap
                    }
                    Texto {
                        visible: !!(dlg.info && dlg.info.duration)
                        text: dlg.info ? "Duración " + dlg.durationText(dlg.info.duration) : ""
                        opacity: 0.75
                        size: 0.9
                    }
                    // ── Workshop de Steam: por qué no se puede, o falta iniciar sesión ──
                    Texto {
                        Layout.fillWidth: true
                        visible: !!dlg.steam
                        size: 0.9
                        opacity: 0.75
                        wrapMode: Text.Wrap
                        text: dlg.steam ? "Workshop de Wallpaper Engine · "
                                          + ({ video: "Vídeo", scene: "Escena", web: "Web", application: "Programa" }[dlg.steam.type] || "Fondo")
                                          + (dlg.steam.rating ? " · " + dlg.steam.rating : "") : ""
                    }
                    Button {
                        visible: !!dlg.steam
                        text: "Suscribirse en Steam…"
                        icon.name: "bookmark-new"
                        onClicked: Bridge.openSteamPage(dlg.steam.id)
                        ToolTip.visible: hovered
                        ToolTip.delay: 400
                        ToolTip.text: "Abre su página en Steam (en el cliente, si lo tienes): pulsa «Suscribirse» allí y queda en tu perfil. "
                                      + "WLSelector no toca tu cuenta. Si tienes Wallpaper Engine, Steam lo descarga y WLSelector usa esa copia."
                    }
                    // ── Escenas: se guardan como escenas, con sus opciones ──
                    Texto {
                        Layout.fillWidth: true
                        visible: !!(dlg.steam && dlg.steam.type === "scene" && dlg.steam.compatible)
                        size: 0.9
                        wrapMode: Text.Wrap
                        text: !dlg.steam ? ""
                              : "Se guarda como escena, con sus opciones (colores, capas…): las cambias con clic derecho → "
                                + "«Ajustar escena…». Al ponerla, WLSelector la dibuja con tus opciones (la primera vez tarda un poco). "
                                + (dlg.steam.local
                                   ? (dlg.steam.missing && dlg.steam.missing.length
                                      ? "No se verán: " + dlg.steam.missing.join(", ") + "."
                                      : "Se verá completa.")
                                   : "Si usa textos, relojes o scripts, por ahora no se verán.")
                    }
                    Rectangle {
                        Layout.fillWidth: true
                        visible: !!(dlg.steam && dlg.steam.needsEngine && dlg.steam.compatible)
                        implicitHeight: engineText.implicitHeight + 20
                        radius: 8
                        color: Qt.rgba(0.95, 0.65, 0.15, 0.12)
                        border.color: Qt.rgba(0.95, 0.65, 0.15, 0.7)
                        Texto {
                            id: engineText
                            anchors { fill: parent; margins: 10 }
                            wrapMode: Text.Wrap
                            text: "Para las escenas hace falta Wallpaper Engine instalado con SteamCMD (unos 770 MB): WLSelector "
                                  + "usa sus shaders, pero no lo abre. Todavía no se puede instalar desde aquí."
                        }
                    }
                    Rectangle {
                        Layout.fillWidth: true
                        visible: !!(dlg.steam && (!dlg.steam.compatible || (!Bridge.steam.loggedIn && !dlg.steam.local)))
                        implicitHeight: steamBox.implicitHeight + 20
                        radius: 8
                        color: Qt.rgba(0.95, 0.65, 0.15, 0.12)
                        border.color: Qt.rgba(0.95, 0.65, 0.15, 0.7)
                        ColumnLayout {
                            id: steamBox
                            anchors { fill: parent; margins: 10 }
                            spacing: 8
                            Texto {
                                Layout.fillWidth: true
                                wrapMode: Text.Wrap
                                text: !dlg.steam ? ""
                                      : !dlg.steam.compatible ? dlg.steam.reason
                                      : "Para descargar fondos del Workshop hay que iniciar sesión con una cuenta de Steam que "
                                        + "tenga Wallpaper Engine (no hace falta abrirlo)."
                            }
                            Button {
                                visible: !!(dlg.steam && dlg.steam.compatible && !Bridge.steam.loggedIn && !dlg.steam.local)
                                text: "Iniciar sesión en Steam"
                                icon.name: "im-user"
                                onClicked: steamLoginDialog.begin()
                            }
                            Button {
                                visible: !!(dlg.steam && dlg.steam.adult && !Bridge.steam.adult)
                                text: "Permitir contenido para adultos…"
                                onClicked: adultDialog.ask(() => dlg.analyze())
                            }
                        }
                    }

                    Texto {
                        visible: dlg.formats.length > 0
                        text: "Formato (de menor a mayor)"
                        font.weight: Font.DemiBold
                        Layout.topMargin: 6
                    }

                    Repeater {
                        model: dlg.formats
                        delegate: ItemDelegate {
                            id: card
                            required property var modelData
                            required property int index
                            Layout.fillWidth: true
                            highlighted: dlg.choice === index
                            onClicked: dlg.choice = index
                            contentItem: RowLayout {
                                spacing: 10
                                RadioButton {
                                    checked: dlg.choice === card.index
                                    onClicked: dlg.choice = card.index
                                    focusPolicy: Qt.NoFocus
                                }
                                ColumnLayout {
                                    Layout.fillWidth: true
                                    spacing: 2
                                    Texto {
                                        Layout.fillWidth: true
                                        font.weight: Font.DemiBold
                                        text: card.modelData.codec === "imagen"
                                              ? "Imagen " + card.modelData.width + "×" + card.modelData.height
                                              : card.modelData.scene ? "Escena de Wallpaper Engine (con sus opciones)"
                                              : card.modelData.height + "p"
                                                + (card.modelData.fps ? " · " + card.modelData.fps + " fps" : "")
                                                + " · " + card.modelData.codec + (card.modelData.reencode ? " (convertido)" : "")
                                                + (dlg.sizeText(card.modelData) ? " · " + dlg.sizeText(card.modelData) : "")
                                    }
                                    Texto {
                                        Layout.fillWidth: true
                                        wrapMode: Text.Wrap
                                        size: 0.9
                                        opacity: 0.75
                                        visible: text !== ""
                                        text: {
                                            const f = card.modelData
                                            let t = []
                                            if (index === dlg.recommended()) t.push("✓ el adecuado para tu pantalla")
                                            else if (f.height > dlg.screenH + 16) t.push("más grande que tu pantalla: gasta más batería")
                                            if (f.reencode) t.push("convertido por WLSelector a " + f.codec + ", que tu gráfica decodifica")
                                            else if (f.convert_to > 0) t.push("lo crea WLSelector convirtiendo el vídeo")
                                            if (dlg.heavyCodec(f.codec)) t.push(f.codec + ": tu gráfica no lo decodifica; gasta mucha CPU y puede no reproducirse como fondo en KDE")
                                            else if (f.codec !== "imagen" && Object.keys(Bridge.hardware.decode || {}).length > 0) t.push("tu gráfica lo decodifica")
                                            return t.join(" · ")
                                        }
                                    }
                                }
                            }
                        }
                    }

                    CheckBox {
                        Layout.topMargin: 6
                        visible: dlg.formats.length > 0 && dlg.info && dlg.info.audio === true && !dlg.steam
                        text: "Con audio"
                        checked: Bridge.linkAudio
                        onToggled: Bridge.setLinkAudio(checked)
                        ToolTip.visible: hovered
                        ToolTip.text: "Descarga también el sonido. Se oye si activas «Reproducir el sonido de los vídeos» en Ajustes."
                    }
                    Texto {
                        Layout.fillWidth: true
                        Layout.topMargin: 10
                        visible: dlg.formats.length > 0
                        wrapMode: Text.Wrap
                        size: 0.9
                        opacity: 0.7
                        text: dlg.steam && dlg.steam.local
                              ? "Ya está en tu equipo (es una de tus suscripciones): se usa esa copia, sin descargar nada. "
                                + (dlg.steam.type === "scene" ? "Se copia a la carpeta «" + Bridge.folderName + "» y aparece sola en tu biblioteca."
                                                              : "El vídeo pasa a la carpeta «" + Bridge.folderName + "» y aparece solo en tu biblioteca.")
                              : dlg.steam
                              ? "Se descarga con SteamCMD (Wallpaper Engine no se abre) y queda "
                                + (dlg.steam.type === "scene" ? "la escena" : "solo el vídeo") + " en la carpeta "
                                + "«" + Bridge.folderName + "»; aparece en tu biblioteca y funciona sin conexión."
                              : (dlg.info && dlg.info.audio === true && Bridge.linkAudio
                                 ? "Se descarga con audio a la carpeta «" + Bridge.folderName + "», "
                                 : "Se descarga sin audio (pesa menos) a la carpeta «" + Bridge.folderName + "», ")
                              + "y aparece sola en tu biblioteca."
                              + "\n\nMoeWalls: su botón «Download» no se puede usar desde aquí. Descarga el vídeo en su web "
                              + "y arrástralo a WLSelector, o pega aquí el enlace del archivo."
                    }
                }
            }
        }

        GridLayout {
            Layout.fillWidth: true
            columns: win.narrow ? 1 : 2
            Texto {
                text: "Solo descarga contenido que tengas permiso para usar."
                opacity: 0.6
                size: 0.9
            }
            Flow {
                Layout.fillWidth: win.narrow
                spacing: 8
                Button { text: "Cancelar"; onClicked: dlg.close() }
                Button {
                    text: "Descargar"
                    icon.name: "download"
                    enabled: dlg.canDownload
                    onClicked: dlg.download(false)
                }
                Button {
                    text: "Descargar y aplicar"
                    icon.name: "dialog-ok-apply"
                    highlighted: true
                    enabled: dlg.canDownload
                    onClicked: dlg.download(true)
                }
            }
        }
    }
}
