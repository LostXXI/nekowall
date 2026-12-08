// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall
// Ventana principal: cabecera con acciones, barra lateral, páginas y barra de estado.
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts
import QtQuick.Dialogs

ApplicationWindow {
    id: win
    width: 1280
    height: 820
    minimumWidth: Math.max(420, em * 22)
    minimumHeight: Math.max(360, em * 20)
    // Todo se mide en líneas de texto: con la letra del sistema más grande, la ventana se considera estrecha antes.
    FontMetrics { id: metrics; font: Qt.application.font }
    readonly property real em: Math.max(12, metrics.height)
    readonly property bool narrow: width < em * 50
    visible: true
    title: "NekoWall"
    // Modo oscuro fuera de KDE cuando el sistema no da una paleta oscura (p. ej. niri): ver main.cpp.
    palette.window: nekoDark ? "#1c2026" : undefined
    palette.windowText: nekoDark ? "#e6e9ed" : undefined
    palette.base: nekoDark ? "#14171c" : undefined
    palette.alternateBase: nekoDark ? "#1c2026" : undefined
    palette.text: nekoDark ? "#e6e9ed" : undefined
    palette.placeholderText: nekoDark ? "#8a919a" : undefined
    palette.button: nekoDark ? "#262b33" : undefined
    palette.buttonText: nekoDark ? "#e6e9ed" : undefined
    palette.toolTipBase: nekoDark ? "#262b33" : undefined
    palette.toolTipText: nekoDark ? "#e6e9ed" : undefined
    palette.highlight: nekoDark ? "#39c5bb" : undefined
    palette.highlightedText: nekoDark ? "#0b0f14" : undefined
    palette.link: nekoDark ? "#39c5bb" : undefined
    palette.light: nekoDark ? "#343a44" : undefined
    palette.midlight: nekoDark ? "#2c323b" : undefined
    palette.mid: nekoDark ? "#22272e" : undefined
    palette.dark: nekoDark ? "#101216" : undefined
    palette.shadow: nekoDark ? "#000000" : undefined
    palette.disabled.windowText: nekoDark ? "#6b727c" : undefined
    palette.disabled.text: nekoDark ? "#6b727c" : undefined
    palette.disabled.buttonText: nekoDark ? "#6b727c" : undefined
    // La pantalla de la ventana es el destino por defecto de «Aplicar» («donde está el ratón»).
    onScreenChanged: Bridge.hostScreen = screen ? screen.name : ""
    Component.onCompleted: Bridge.hostScreen = screen ? screen.name : ""

    // --page=N abre la ventana en esa página (0 Biblioteca · 1 Workshop · 2 Ajustes · 3 Acerca de).
    // --link=<enlace>: abre «Descargar con enlace» con ese enlace ya analizado (p. ej. desde el navegador).
    readonly property string startLink: {
        for (const a of Qt.application.arguments)
            if (a.startsWith("--link=")) return a.slice(7)
        return ""
    }
    property int pageIndex: {
        for (const a of Qt.application.arguments)
            if (a.startsWith("--page=")) return Math.max(0, Math.min(3, parseInt(a.slice(7)) || 0))
        return 0
    }
    property string statusText: ""
    property bool statusIsError: false
    property var undoRemoved: null      // { path, name } del último fondo quitado

    function notify(text, isError) {
        statusText = text
        statusIsError = isError
        statusTimer.restart()
    }
    function nameOf(id) {
        for (const w of Bridge.wallpapers) if (w.id === id) return w.name
        return ""
    }
    function undoRemove() {
        if (!undoRemoved) return
        Bridge.importPaths([undoRemoved.path])
        undoRemoved = null
    }

    Timer { id: statusTimer; interval: win.statusIsError ? 8000 : 5000; onTriggered: { if (!Bridge.busy) win.statusText = ""; win.undoRemoved = null } }

    Connections {
        target: Bridge
        function onNotice(text, isError) { win.notify(text, isError) }
        function onError(msg) { win.notify(msg, true) }
        function onApplied(ok, id, msg) {
            win.notify(ok ? "Fondo aplicado: " + win.nameOf(id) : "No se pudo aplicar: " + msg, !ok)
        }
        function onLargeVideosFound(videos, paths) { videoDialog.openFor(videos, paths) }
        function onAdjustReady(info) { adjustDialog.openFor(info) }
        function onSceneReady(info) { sceneDialog.openFor(info) }
        function onOptimizeOffer(videos) { videoDialog.openFor(videos, null) }
        function onSteamLoginNeeded() { steamLoginDialog.begin() }
        function onRemoved(id, path) {
            const name = path.split("/").pop()
            win.undoRemoved = { path: path, name: name }
            win.notify("Quitado de la biblioteca: " + name + " (el archivo sigue en su carpeta)", false)
        }
    }

    // Atajos globales de la ventana
    Shortcut { sequences: [StandardKey.Find]; onActivated: { win.pageIndex = 0; library.focusSearch() } }
    Shortcut { sequences: [StandardKey.Open]; onActivated: filesDialog.open() }
    Shortcut { sequence: "Ctrl+Shift+O"; onActivated: folderDialog.open() }
    Shortcut { sequences: [StandardKey.Refresh]; onActivated: Bridge.refresh() }
    Shortcut { sequences: [StandardKey.Undo]; enabled: win.undoRemoved !== null; onActivated: win.undoRemove() }
    Shortcut { sequences: [StandardKey.Quit]; onActivated: Qt.quit() }
    Shortcut { sequence: "Ctrl+H"; onActivated: Bridge.openHud() }

    FileDialog {
        id: filesDialog
        title: "Añadir imágenes y vídeos"
        fileMode: FileDialog.OpenFiles
        nameFilters: ["Imágenes y vídeos (*.png *.jpg *.jpeg *.webp *.bmp *.gif *.avif *.tiff *.mp4 *.mkv *.webm *.mov *.avi *.m4v)",
                      "Escenas de Wallpaper Engine (project.json)", "Todos los archivos (*)"]
        onAccepted: Bridge.importPaths(selectedFiles)
    }
    FolderDialog {
        id: folderDialog
        title: "Añadir una carpeta de fondos"
        onAccepted: Bridge.importPaths([selectedFolder])
    }

    AdjustDialog { id: adjustDialog }
    SceneDialog { id: sceneDialog }
    SteamLoginDialog { id: steamLoginDialog }

    // Versión portable en modo prueba: al cerrar con un fondo de prueba puesto, se pregunta si quitarlo ya.
    property bool trialAsked: false
    onClosing: (close) => {
        if (Bridge.trialMode && Bridge.trialActive && !trialAsked) {
            close.accepted = false
            trialCloseDialog.open()
        }
    }
    Connections {
        target: Bridge
        function onTrialEnded(quit) { if (quit) { win.trialAsked = true; win.close() } }
    }
    Dialogo {
        id: trialCloseDialog
        wanted: 520
        title: "¿Quitar el fondo de prueba?"
        Texto {
            text: "Estás probando NekoWall desde la versión portable: el fondo que pusiste es solo para esta sesión.<br><br>"
                  + "<b>Quitar el fondo</b>: el escritorio queda ahora mismo como estaba antes de probar NekoWall.<br><br>"
                  + "<b>Dejarlo hasta cerrar sesión</b>: se queda hasta que cierres la sesión o reinicies; al volver a entrar, "
                  + "el escritorio estará como antes (aunque el pendrive ya no esté conectado)."
                  + (Bridge.otherManagers.length
                     ? "<br><br>" + Bridge.otherManagers.join(", ") + " sigue activo: no se ha desactivado nada."
                     : "")
        }
        footer: DialogButtonBox {
            Button { text: "Cancelar"; DialogButtonBox.buttonRole: DialogButtonBox.RejectRole }
            Button {
                text: "Dejarlo hasta cerrar sesión"
                DialogButtonBox.buttonRole: DialogButtonBox.ActionRole
                onClicked: { win.trialAsked = true; trialCloseDialog.close(); win.close() }
            }
            Button {
                text: "Quitar el fondo"
                icon.name: "edit-undo"
                enabled: !Bridge.busy
                DialogButtonBox.buttonRole: DialogButtonBox.AcceptRole
            }
        }
        onAccepted: Bridge.endTrial(true)
    }

    // Contenido para adultos del Workshop de Steam: desactivado al principio; para activarlo hay que confirmar la edad.
    Dialogo {
        id: adultDialog
        property var after: null           // qué hacer si se activa (p. ej. volver a analizar el enlace)
        function ask(then) { after = then || null; adultAge.checked = false; open() }
        wanted: 480
        title: "Contenido para adultos"
            Texto {
                text: "Algunos fondos del Workshop de Wallpaper Engine están clasificados como <b>Questionable</b> "
                      + "(sugerente) o <b>Mature</b> (solo para adultos). Al activarlo, NekoWall te dejará verlos y descargarlos."
            }
            Casilla { id: adultAge; text: "Confirmo que soy mayor de edad" }
        footer: DialogButtonBox {
            Button { text: "Cancelar"; DialogButtonBox.buttonRole: DialogButtonBox.RejectRole }
            Button {
                text: "Activar"
                enabled: adultAge.checked
                DialogButtonBox.buttonRole: DialogButtonBox.AcceptRole
            }
        }
        onAccepted: {
            Bridge.setSteamAdult(true)
            if (after) Qt.callLater(after)
        }
    }
    LinkDialog {
        id: linkDialog
        Component.onCompleted: if (win.startLink !== "") Qt.callLater(() => linkDialog.openWith(win.startLink))
    }

    // Vídeos que conviene convertir (al importar) o vídeo a optimizar (menú contextual): más grandes que la pantalla,
    // con demasiados fotogramas o en un formato que la gráfica no decodifica. Se elige el tamaño y el formato; los
    // formatos son los que la gráfica decodifica (Bridge.hardware.formats), con el más conveniente marcado.
    Dialogo {
        id: videoDialog
        property var videos: []
        property var paths: null           // null = vídeos que ya están en la biblioteca
        property var formats: []
        property string codec: ""
        readonly property bool importing: paths !== null
        readonly property int targetH: Math.min(Bridge.screenHeight, Bridge.screenWidth)
        readonly property bool anyLarge: videos.some(v => v.width > Bridge.screenWidth || v.height > Bridge.screenHeight)
        readonly property bool anyFast: videos.some(v => v.fps > 31)
        readonly property bool any60: videos.some(v => v.fps >= 50)
        readonly property var unsuited: videos.filter(v => v.suits === false)
        readonly property var card: Bridge.primaryCard()
        readonly property bool hwDecodes: Object.keys(Bridge.hardware.decode || {}).length > 0
        function openFor(v, p) {
            videos = v; paths = p
            formats = Bridge.hardware.formats || []
            const pick = formats.find(f => f.id === Bridge.codecPolicy) || formats.find(f => f.recommended) || formats[0]
            codec = pick ? pick.id : "h264"
            if (anyLarge || anyFast) opt30.checked = true
            else optOrig.checked = true
            remember.checked = false
            open()
        }
        function codecList(list) {
            return [...new Set(list.map(v => v.codecName || Bridge.codecName(v.codec)))].join(", ")
        }
        wanted: 600
        title: anyLarge
               ? (videos.length === 1 ? "Vídeo más grande que tu pantalla"
                                      : videos.length + " vídeos más grandes que tu pantalla")
               : unsuited.length > 0
                 ? (videos.length === 1 ? "Vídeo en un formato que tu gráfica no decodifica"
                                        : videos.length + " vídeos en formatos que tu gráfica no decodifica")
                 : "Vídeo con demasiados fotogramas"

            Texto {
                visible: videoDialog.anyLarge || videoDialog.anyFast
                text: "Tu pantalla es de " + Bridge.screenWidth + "×" + Bridge.screenHeight + ". "
                      + (videoDialog.anyLarge
                         ? "No verás la diferencia, pero un vídeo más grande gasta más batería y más memoria."
                         : "A 30 fps el fondo se ve casi igual y el escritorio trabaja la mitad.")
            }
            Texto {
                visible: videoDialog.unsuited.length > 0
                text: (videoDialog.hwDecodes && videoDialog.card
                       ? "Tu gráfica (" + videoDialog.card.label + ") no decodifica " + videoDialog.codecList(videoDialog.unsuited)
                         + ": lo haría el procesador, que gasta más batería y puede ir a tirones. "
                       : "Tu gráfica no decodifica vídeo, así que lo hace el procesador: "
                         + videoDialog.codecList(videoDialog.unsuited) + " le cuesta más que H.264. ")
                      + "Conviértelo a un formato de la lista de abajo."
            }
            ColumnLayout {
                Layout.fillWidth: true
                spacing: 2
                Repeater {
                    model: videoDialog.videos.slice(0, 5)
                    Texto {
                        text: "• " + modelData.name + "  —  " + modelData.width + "×" + modelData.height
                              + " · " + Math.round(modelData.fps) + " fps · " + (modelData.codecName || modelData.codec)
                              + (modelData.bits > 8 ? " " + modelData.bits + " bits" : "")
                              + (modelData.suits === false ? "  ✗ tu gráfica no lo decodifica" : "")
                    }
                }
                Label {
                    visible: videoDialog.videos.length > 5
                    opacity: 0.75
                    text: "…y " + (videoDialog.videos.length - 5) + " más"
                }
            }

            Texto { text: "Tamaño"; font.weight: Font.DemiBold; Layout.topMargin: 4 }
            ButtonGroup { id: choiceGroup }
            Opcion {
                id: opt30
                ButtonGroup.group: choiceGroup
                text: "Convertir a " + videoDialog.targetH + "p · 30 fps (recomendado)"
            }
            Opcion {
                id: opt60
                ButtonGroup.group: choiceGroup
                visible: videoDialog.any60 && videoDialog.anyLarge
                text: "Convertir a " + videoDialog.targetH + "p · 60 fps (más fluido, más consumo)"
            }
            Opcion {
                id: optOrig
                ButtonGroup.group: choiceGroup
                visible: videoDialog.unsuited.length > 0
                text: "Mantener el tamaño y los fps; solo cambiar el formato"
                      + (videoDialog.anyLarge || videoDialog.anyFast ? "" : " (recomendado)")
            }
            Opcion {
                id: optKeep
                ButtonGroup.group: choiceGroup
                text: videoDialog.importing ? "Importar tal cual" : "Dejarlo como está"
            }

            Texto {
                visible: !optKeep.checked
                text: "Formato" + (videoDialog.card ? " (según tu gráfica: " + videoDialog.card.label + ")" : "")
                font.weight: Font.DemiBold
                Layout.topMargin: 4
            }
            ColumnLayout {                     // grupo propio: los botones de un mismo padre se excluyen entre sí
                Layout.fillWidth: true
                visible: !optKeep.checked
                spacing: 0
                Repeater {
                    model: videoDialog.formats
                    Opcion {
                        checked: videoDialog.codec === modelData.id
                        onToggled: if (checked) videoDialog.codec = modelData.id
                        text: "<b>" + modelData.name + "</b>" + (modelData.recommended ? " (recomendado)" : "")
                              + " — " + modelData.detail + (modelData.hw ? "; tu gráfica lo decodifica" : "")
                    }
                }
            }
            Texto {
                opacity: 0.75
                visible: !optKeep.checked
                text: "Se crea una copia junto al original, p. ej. «nombre (" + videoDialog.targetH
                      + "p30).mp4», y la biblioteca usa la copia. El original no se modifica ni se borra."
            }
            Casilla {
                id: remember
                visible: videoDialog.importing
                text: "Recordar mi elección (se puede cambiar en Ajustes)"
            }
        footer: DialogButtonBox {
            Button { text: "Cancelar"; DialogButtonBox.buttonRole: DialogButtonBox.RejectRole }
            Button {
                text: videoDialog.importing ? "Importar" : (optKeep.checked ? "Cerrar" : "Convertir")
                highlighted: true
                DialogButtonBox.buttonRole: DialogButtonBox.AcceptRole
            }
        }
        onAccepted: {
            const choice = optKeep.checked ? "keep" : opt60.checked ? "60" : optOrig.checked ? "orig" : "30"
            const f = formats.find(f => f.id === codec)
            const c = !f || f.recommended ? "auto" : codec   // el recomendado se guarda como «auto»: sigue a la gráfica
            if (importing) Bridge.importWithChoice(paths, videos, choice, c, remember.checked)
            else if (choice !== "keep") Bridge.optimizeVideos(videos, choice, c)
        }
    }

    Dialogo {
        id: removeDialog
        property var target: null
        wanted: 460
        title: "¿Quitar de la biblioteca?"
        Texto {
            text: removeDialog.target
                  ? "«" + removeDialog.target.name + "» dejará de aparecer en NekoWall.\n\nEl archivo no se borra: sigue en su carpeta y puedes deshacerlo con Ctrl+Z."
                  : ""
        }
        footer: DialogButtonBox {
            Button { text: "Cancelar"; DialogButtonBox.buttonRole: DialogButtonBox.RejectRole }
            Button { text: "Quitar"; icon.name: "list-remove"; DialogButtonBox.buttonRole: DialogButtonBox.AcceptRole }
        }
        onAccepted: if (target) Bridge.removeWallpaper(target.id)
        onClosed: library.focusGrid()
    }

    // Arrastrar archivos o carpetas sobre la ventana = importar
    DropArea {
        id: drop
        anchors.fill: parent
        onDropped: (d) => { if (d.hasUrls) Bridge.importPaths(d.urls) }
        Rectangle {
            anchors.fill: parent
            anchors.margins: 8
            z: 100
            visible: drop.containsDrag
            radius: 12
            color: Qt.rgba(win.palette.highlight.r, win.palette.highlight.g, win.palette.highlight.b, 0.15)
            border.width: 2
            border.color: win.palette.highlight
            Texto { anchors.centerIn: parent; width: parent.width - 32; horizontalAlignment: Text.AlignHCenter; text: "Suelta para añadir a la biblioteca"; size: 1.5 }
        }
    }

    header: ToolBar {
        RowLayout {
            anchors.fill: parent
            anchors.leftMargin: 16
            anchors.rightMargin: 12
            spacing: 8
            Texto { text: "NekoWall" + (Bridge.portable ? " (portable)" : ""); size: 1.65; font.weight: Font.DemiBold; wrapMode: Text.NoWrap; Layout.fillWidth: false; visible: win.width > win.em * 25 || win.pageIndex !== 0 }
            Label {
                visible: !win.narrow
                text: Bridge.loaded ? "(" + Bridge.wallpapers.length + " fondos)" : ""
                opacity: 0.7
                Layout.alignment: Qt.AlignBaseline
            }
            Item { Layout.fillWidth: true }
            Button {
                text: "Añadir"
                icon.name: "list-add"
                visible: win.pageIndex === 0         // solo en la Biblioteca
                onClicked: addMenu.popup(this, 0, height)
                ToolTip.visible: hovered && !addMenu.visible
                ToolTip.text: "Añadir fondos a la biblioteca"
                Menu {
                    id: addMenu
                    MenuItem { text: "Archivos…   (Ctrl+O)"; icon.name: "document-open"; onTriggered: filesDialog.open() }
                    MenuItem { text: "Carpeta…   (Ctrl+Mayús+O)"; icon.name: "folder-add"; onTriggered: folderDialog.open() }
                    MenuSeparator { visible: Bridge.defaultFolder !== "" }
                    MenuItem {
                        text: "Abrir «Mis fondos» (nekowallpapers)"
                        icon.name: "folder-pictures"
                        visible: Bridge.defaultFolder !== ""
                        height: visible ? implicitHeight : 0
                        onTriggered: Bridge.openDefaultFolder()
                    }
                }
            }
            Button {
                // Descargar un fondo desde un enlace (YouTube, Reddit, un vídeo directo…): botón azul.
                id: linkButton
                text: win.narrow ? "Enlace" : "Descargar con enlace"
                visible: win.pageIndex === 0         // solo en la Biblioteca, junto a «Añadir»
                onClicked: linkDialog.openWith("")
                ToolTip.visible: hovered
                ToolTip.text: "Descarga un fondo (también animado) desde un enlace: YouTube, Reddit, una página con vídeo o un archivo directo. Eliges el formato."
                contentItem: Label {
                    text: linkButton.text
                    color: "white"
                    font.weight: Font.DemiBold
                    horizontalAlignment: Text.AlignHCenter
                    verticalAlignment: Text.AlignVCenter
                }
                background: Rectangle {
                    implicitHeight: 32
                    radius: 5
                    color: linkButton.down ? "#1565c0" : linkButton.hovered ? "#3d9bff" : "#1e88ff"
                    border.width: linkButton.visualFocus ? 2 : 0
                    border.color: "white"
                }
                leftPadding: 14
                rightPadding: 14
            }
            Button {
                text: win.narrow ? "Selector" : "Selector rápido"
                icon.name: "view-preview"
                visible: win.pageIndex === 0         // solo en la Biblioteca
                highlighted: true                    // la acción principal
                onClicked: Bridge.openHud()
                ToolTip.visible: hovered
                ToolTip.text: "Abrir el HUD (" + Bridge.shortcut + " desde cualquier lugar)"
            }
        }
    }

    readonly property var pages: [
        { text: "Biblioteca", icon: "folder-pictures" },
        { text: "Workshop", icon: "download" },
        { text: "Ajustes", icon: "configure" },
        { text: "Acerca de", icon: "help-about" }
    ]

    GridLayout {
        anchors.fill: parent
        columns: win.narrow ? 1 : 2
        columnSpacing: 0
        rowSpacing: 0

        // Con poco sitio, las páginas van en pestañas arriba en vez de en la barra lateral.
        TabBar {
            visible: win.narrow
            Layout.fillWidth: true
            currentIndex: win.pageIndex
            Repeater {
                model: win.pages
                TabButton { text: modelData.text; onClicked: win.pageIndex = index }
            }
        }

        // Barra lateral
        Pane {
            visible: !win.narrow
            Layout.fillHeight: true
            Layout.preferredWidth: win.em * 12
            padding: 8
            background: Rectangle { color: Qt.darker(win.palette.window, 1.12) }
            ColumnLayout {
                anchors.fill: parent
                spacing: 2
                Repeater {
                    model: win.pages
                    ItemDelegate {
                        Layout.fillWidth: true
                        text: modelData.text
                        icon.name: modelData.icon
                        highlighted: win.pageIndex === index
                        onClicked: win.pageIndex = index
                    }
                }
                Item { Layout.fillHeight: true }
            }
        }

        ColumnLayout {
            Layout.fillWidth: true
            Layout.fillHeight: true
            spacing: 0

            // Versión portable: modo prueba y otros programas de fondos (no se desactivan: se avisa).
            Rectangle {
                id: trialBanner
                property bool dismissed: false
                readonly property bool others: Bridge.otherManagers.length > 0
                visible: Bridge.portable && !dismissed && (others || Bridge.trialMode)
                Layout.fillWidth: true
                Layout.margins: win.narrow ? 10 : 16
                Layout.bottomMargin: 0
                implicitHeight: bannerRow.implicitHeight + 16
                radius: 8
                color: others ? Qt.rgba(0.95, 0.65, 0.15, 0.12) : Qt.rgba(0.22, 0.77, 0.73, 0.10)
                border.color: others ? Qt.rgba(0.95, 0.65, 0.15, 0.7) : Qt.rgba(0.22, 0.77, 0.73, 0.5)
                RowLayout {
                    id: bannerRow
                    anchors { fill: parent; margins: 8; leftMargin: 12 }
                    spacing: 10
                    Texto { text: trialBanner.others ? "⚠" : "ℹ"; size: 1.3; color: trialBanner.others ? "#f0a020" : "#39c5bb"; Layout.fillWidth: false }
                    Texto {
                        text: {
                            const who = "<b>" + Bridge.otherManagers.join(", ") + "</b>"
                            if (trialBanner.others && Bridge.trialMode)
                                return who + " está activo: el fondo de NekoWall se pondrá encima mientras pruebas. "
                                       + "Al cerrar NekoWall (eligiendo «Quitar el fondo») o la sesión vuelve el tuyo. No se desactiva nada."
                            if (trialBanner.others)
                                return who + " también pone fondos: al iniciar sesión puede verse uno u otro. NekoWall no lo desactiva; "
                                       + "si quieres usar solo NekoWall, ciérralo o quítalo de tu arranque."
                            return "<b>Modo prueba:</b> los fondos que pongas son solo para esta sesión y el escritorio volverá a como estaba. "
                                   + "Para que se queden, activa «Mantener el fondo al iniciar sesión» en Ajustes."
                        }
                    }
                    ToolButton {
                        text: "✕"
                        onClicked: trialBanner.dismissed = true
                        ToolTip.visible: hovered
                        ToolTip.text: "Ocultar el aviso"
                    }
                }
            }

            StackLayout {
                Layout.fillWidth: true
                Layout.fillHeight: true
                Layout.margins: win.narrow ? 10 : 16
                currentIndex: win.pageIndex

                LibraryPage {
                    id: library
                    onRemoveRequested: (w) => { removeDialog.target = w; removeDialog.open() }
                    Component.onCompleted: focusGrid()
                }
                ColumnLayout {                       // Workshop: Wallhaven o el de Steam (Wallpaper Engine)
                    id: shops
                    property int source: 0
                    spacing: 12
                    Flow {
                        Layout.fillWidth: true
                        spacing: 8
                        Label { text: "Fuente"; height: Math.max(32, implicitHeight + 12); verticalAlignment: Text.AlignVCenter; opacity: 0.7; rightPadding: 2 }
                        FilterChip { text: "Wallhaven"; checked: shops.source === 0; onClicked: shops.source = 0 }
                        FilterChip { text: "Steam · Wallpaper Engine"; checked: shops.source === 1; onClicked: shops.source = 1 }
                    }
                    StackLayout {
                        Layout.fillWidth: true
                        Layout.fillHeight: true
                        currentIndex: shops.source
                        WorkshopPage {
                            onNotify: (text, isError) => win.notify(text, isError)
                        }
                        SteamPage { }
                    }
                }
                SettingsPage { }
                ScrollView {                             // Acerca de
                    id: about
                    clip: true
                    contentWidth: availableWidth
                    ColumnLayout {
                        width: about.availableWidth
                        spacing: 8
                        Texto { text: "NekoWall"; size: 1.95; font.weight: Font.DemiBold }
                        Texto { text: "Gestor de fondos de pantalla estáticos y animados para Linux." }
                        Texto { text: "Versión " + (typeof nekoVersion === "undefined" ? "?" : nekoVersion); opacity: 0.7 }
                        Texto { text: "© 2026 Lost (LostXXI) · github.com/LostXXI/nekowall"; font.weight: Font.DemiBold }
                        Texto {
                            text: "Licencia PolyForm Noncommercial 1.0.0: puedes usarlo, estudiarlo y modificarlo libremente para "
                                  + "uso personal y sin ánimo de lucro. Venderlo o usarlo para ganar dinero requiere permiso del autor."
                            opacity: 0.8
                        }
                        Texto { text: "Inspirado visualmente en Aura (github.com/antwny/aura); no reutiliza su código."; opacity: 0.7 }
                    }
                }
            }
        }
    }

    // Barra de estado: fondo actual, backend y mensajes (visibilidad del estado)
    footer: ToolBar {
        RowLayout {
            anchors.fill: parent
            anchors.leftMargin: 16
            anchors.rightMargin: 16
            spacing: 12
            ColumnLayout {
                // Con poco sitio, los mensajes ocupan el lugar del fondo actual.
                visible: !win.narrow || (win.statusText === "" && !Bridge.taskActive)
                Layout.fillWidth: true
                Layout.horizontalStretchFactor: 2
                spacing: 0
                Texto {
                    text: (Bridge.currentId ? "Fondo actual: " + (win.nameOf(Bridge.currentId) || "fuera de la biblioteca")
                                            : "Fondo actual: desconocido")
                          + (Bridge.screenPicker ? "  (" + Bridge.targetLabel + ")" : "")
                    wrapMode: Text.NoWrap
                    elide: Text.ElideRight
                    ToolTip.visible: currentHover.hovered && truncated
                    ToolTip.text: text
                    HoverHandler { id: currentHover }
                }
                Texto {
                    text: Bridge.desktopName
                          + (Bridge.backend ? (Bridge.videoSupported ? " · imágenes y vídeo" : " · solo imágenes") : "")
                    opacity: 0.7
                    size: 0.9
                }
            }
            ColumnLayout {
                visible: Bridge.taskActive
                Layout.fillWidth: win.narrow
                spacing: 2
                Texto { text: Bridge.taskText + "  " + Bridge.taskProgress + " %"; size: 0.9; wrapMode: Text.NoWrap; elide: Text.ElideMiddle; Layout.maximumWidth: win.narrow ? Infinity : win.em * 20 }
                ProgressBar { from: 0; to: 100; value: Bridge.taskProgress; Layout.fillWidth: true; Layout.preferredWidth: win.em * 14 }
            }
            BusyIndicator {
                running: Bridge.busy
                visible: running
                Layout.preferredHeight: 24
                Layout.preferredWidth: 24
            }
            Texto {                                  // los mensajes largos (errores) ocupan hasta tres líneas
                visible: text !== ""
                text: win.statusText
                Layout.horizontalStretchFactor: 3
                color: win.statusIsError ? "#e0575e" : win.palette.windowText
                horizontalAlignment: win.narrow ? Text.AlignLeft : Text.AlignRight
                maximumLineCount: 3
                elide: Text.ElideRight
                ToolTip.visible: statusHover.hovered && truncated
                ToolTip.text: text
                HoverHandler { id: statusHover }
            }
            Button {
                text: "Deshacer"
                icon.name: "edit-undo"
                visible: win.undoRemoved !== null
                onClicked: win.undoRemove()
            }
        }
    }
}
