// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Workshop de Steam: buscar fondos de Wallpaper Engine (solo ese Workshop) y ver tus suscripciones. Al elegir uno se abre
// «Descargar con enlace» con ese fondo: vista previa, formatos según tu gráfica, sesión de Steam y contenido para adultos.
// No se conecta a internet hasta abrir esta pestaña.
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

Item {
    id: page

    property bool mine: false                  // «Mis suscripciones»
    property string sorting: "trend"           // trend | mostrecent | totaluniquesubscribers | toprated
    property string type: "video"              // video | scene
    property bool started: false
    readonly property var genres: [            // etiquetas de Steam → nombre aquí
        ["", "Todos"], ["Anime", "Anime"], ["Game", "Videojuegos"], ["Landscape", "Paisajes"], ["Nature", "Naturaleza"],
        ["Abstract", "Abstracto"], ["Sci-Fi", "Ciencia ficción"], ["Cyberpunk", "Cyberpunk"], ["Fantasy", "Fantasía"],
        ["Girls", "Chicas"], ["Guys", "Chicos"], ["Pixel art", "Pixel art"], ["Relaxing", "Relajante"], ["Music", "Música"],
        ["Retro", "Retro"], ["Animal", "Animales"], ["Cartoon", "Dibujos animados"], ["CGI", "CGI"], ["MMD", "MMD"],
        ["Medieval", "Medieval"], ["Memes", "Memes"], ["Sports", "Deportes"], ["Technology", "Tecnología"],
        ["Television", "Televisión"], ["Vehicle", "Vehículos"]]
    readonly property var resolutions: [
        ["", "Cualquiera"], ["1920 x 1080", "1920×1080"], ["2560 x 1440", "2560×1440"], ["3840 x 2160", "3840×2160 (4K)"],
        ["1366 x 768", "1366×768"], ["1280 x 720", "1280×720"]]

    function doSearch() {
        started = true
        if (mine) SteamWorkshop.subscribed()
        else SteamWorkshop.search(search.text.trim(), sorting, type,
                                  genreBox.currentIndex > 0 ? [genres[genreBox.currentIndex][0]] : [],
                                  resolutions[resBox.currentIndex][0])
        grid.positionViewAtBeginning()
    }
    function open(wp) { linkDialog.openWith(wp.url) }
    function typeName(t) { return ({ video: "Vídeo", scene: "Escena", web: "Web", application: "Programa", preset: "Ajuste" })[t] || "Fondo" }

    onVisibleChanged: if (visible && !started) doSearch()
    Component.onCompleted: if (visible && !started) doSearch()

    Binding { target: SteamWorkshop; property: "libraryPaths"; value: Bridge.wallpapers.map(w => w.path) }
    // Al cambiar el permiso de contenido para adultos cambian los resultados.
    readonly property bool adultAllowed: Bridge.steam.adult === true
    onAdultAllowedChanged: if (started) doSearch()

    ColumnLayout {
        anchors.fill: parent
        spacing: 12

        // Sin sesión de Steam: un aviso bien visible con el botón para iniciarla (mirar no la necesita, descargar sí).
        Rectangle {
            Layout.fillWidth: true
            visible: Bridge.steam.loggedIn !== true
            implicitHeight: loginRow.implicitHeight + 24
            radius: 8
            color: "#1b2838"                   // el azul de Steam
            GridLayout {
                id: loginRow
                anchors { fill: parent; leftMargin: 14; rightMargin: 14; topMargin: 12; bottomMargin: 12 }
                columns: win.narrow ? 1 : 2
                columnSpacing: 14
                rowSpacing: 10
                ColumnLayout {
                    Layout.fillWidth: true
                    spacing: 4
                    Texto {
                        color: "white"
                        font.weight: Font.DemiBold
                        text: "Inicia sesión en Steam para descargar fondos de Wallpaper Engine"
                    }
                    Texto {
                        color: "#c7d5e0"
                        size: 0.9
                        text: Bridge.steam.has32bit === false
                              ? "Antes faltan las librerías de 32 bits de SteamCMD: el botón te dice cuáles instalar."
                              : "Hace falta una cuenta de Steam que tenga Wallpaper Engine, pero no hay que abrirlo ni instalar "
                                + "Steam. Para mirar no hace falta. WLSelector no guarda tu contraseña"
                                + (Bridge.steam.installed ? "." : "; la primera vez descarga SteamCMD, el descargador oficial de Valve (unos 200 MB).")
                    }
                }
                Button {
                    text: "Iniciar sesión en Steam"
                    icon.name: "im-user"
                    highlighted: true
                    Layout.alignment: Qt.AlignVCenter
                    onClicked: steamLoginDialog.begin()
                }
            }
        }

        RowLayout {
            Layout.fillWidth: true
            spacing: 10
            visible: !page.mine
            TextField {
                id: search
                Layout.fillWidth: true
                placeholderText: "Buscar en el Workshop de Wallpaper Engine: miku, lofi, paisaje…  (Enter)"
                Accessible.name: "Buscar en el Workshop de Wallpaper Engine"
                onAccepted: page.doSearch()
                Keys.onEscapePressed: { text = ""; page.doSearch() }
            }
            Button {
                text: "Buscar"
                icon.name: "search"
                highlighted: true
                onClicked: page.doSearch()
            }
        }

        Flow {
            Layout.fillWidth: true
            spacing: 8
            Flow {
                width: page.width < win.em * 30 ? parent.width : undefined
                spacing: 8
                rightPadding: 14
                Label { text: "Ver"; height: Math.max(32, implicitHeight + 12); verticalAlignment: Text.AlignVCenter; opacity: 0.7; rightPadding: 2 }
                FilterChip { text: "Explorar"; checked: !page.mine; onClicked: { page.mine = false; page.doSearch() } }
                FilterChip {
                    text: "Mis suscripciones"
                    checked: page.mine
                    onClicked: { page.mine = true; page.doSearch() }
                    ToolTip.visible: hovered
                    ToolTip.text: "Los fondos a los que estás suscrito en Steam que SteamCMD ya bajó a tu equipo: se usan sin volver a descargarlos"
                }
            }
            Flow {
                visible: !page.mine
                width: page.width < win.em * 30 ? parent.width : undefined
                spacing: 8
                rightPadding: 14
                Label { text: "Orden"; height: Math.max(32, implicitHeight + 12); verticalAlignment: Text.AlignVCenter; opacity: 0.7; rightPadding: 2 }
                FilterChip { text: "Populares"; checked: page.sorting === "trend"; onClicked: { page.sorting = "trend"; page.doSearch() } }
                FilterChip { text: "Recientes"; checked: page.sorting === "mostrecent"; onClicked: { page.sorting = "mostrecent"; page.doSearch() } }
                FilterChip { text: "Más suscritos"; checked: page.sorting === "totaluniquesubscribers"; onClicked: { page.sorting = "totaluniquesubscribers"; page.doSearch() } }
                FilterChip { text: "Mejor valorados"; checked: page.sorting === "toprated"; onClicked: { page.sorting = "toprated"; page.doSearch() } }
            }
            Flow {
                visible: !page.mine
                width: page.width < win.em * 30 ? parent.width : undefined
                spacing: 8
                rightPadding: 14
                Label { text: "Tipo"; height: Math.max(32, implicitHeight + 12); verticalAlignment: Text.AlignVCenter; opacity: 0.7; rightPadding: 2 }
                FilterChip { text: "Vídeos"; checked: page.type === "video"; onClicked: { page.type = "video"; page.doSearch() } }
                FilterChip {
                    text: "Escenas"
                    checked: page.type === "scene"
                    onClicked: { page.type = "scene"; page.doSearch() }
                    ToolTip.visible: hovered
                    ToolTip.text: "WLSelector las dibuja y las graba en un vídeo en bucle (algunos efectos todavía no se ven)"
                }
            }
            Flow {
                visible: !page.mine
                width: page.width < win.em * 30 ? parent.width : undefined
                spacing: 8
                rightPadding: 14
                Label { text: "Género"; height: Math.max(32, implicitHeight + 12); verticalAlignment: Text.AlignVCenter; opacity: 0.7; rightPadding: 2 }
                ComboBox {
                    id: genreBox
                    model: page.genres.map(g => g[1])
                    onActivated: page.doSearch()
                    Accessible.name: "Género"
                }
                Label { text: "Resolución"; height: Math.max(32, implicitHeight + 12); verticalAlignment: Text.AlignVCenter; opacity: 0.7; leftPadding: 6; rightPadding: 2 }
                ComboBox {
                    id: resBox
                    model: page.resolutions.map(r => r[1])
                    onActivated: page.doSearch()
                    Accessible.name: "Resolución"
                }
            }
        }

        RowLayout {
            Layout.fillWidth: true
            spacing: 10
            Texto {
                Layout.fillWidth: true
                opacity: 0.7
                size: 0.9
                text: (page.mine
                       ? (SteamWorkshop.searched ? SteamWorkshop.total + " fondos en tu equipo" : "Tus suscripciones")
                       : (SteamWorkshop.searched ? SteamWorkshop.total.toLocaleString(Qt.locale("es_ES"), "f", 0) + " fondos" : "Workshop de Wallpaper Engine"))
                      + " · solo Wallpaper Engine · " + (Bridge.steam.adult ? "contenido para adultos permitido" : "solo contenido apto")
                      + " · se guardan en «" + Bridge.folderName + "»"
            }
            Texto {
                visible: Bridge.steam.loggedIn === true
                opacity: 0.7
                size: 0.9
                text: "Steam: " + Bridge.steam.account
                Layout.fillWidth: false
            }
            ToolButton {
                visible: Bridge.steam.loggedIn === true
                text: "Cerrar sesión"
                icon.name: "system-log-out"
                onClicked: Bridge.steamLogout()
            }
        }

        GridView {
            id: grid
            Layout.fillWidth: true
            Layout.fillHeight: true
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            readonly property int columns: Math.max(1, Math.floor(width / Math.max(280, win.em * 15)))
            cellWidth: Math.floor(width / columns)
            cellHeight: cellWidth * 9 / 16 + Math.max(76, win.em * 3.4 + 20)
            model: SteamWorkshop.model
            cacheBuffer: cellHeight * 3
            ScrollBar.vertical: ScrollBar { }
            // Siempre hay unas páginas cargadas por delante de lo que se ve.
            readonly property real pageHeight: Math.ceil(30 / columns) * cellHeight
            function keepAhead() {
                if (count > 0 && SteamWorkshop.more && contentHeight - (contentY + height) < pageHeight * 2)
                    SteamWorkshop.loadMore()
            }
            onContentYChanged: keepAhead()
            onCountChanged: Qt.callLater(keepAhead)
            onHeightChanged: Qt.callLater(keepAhead)
            Connections {
                target: SteamWorkshop
                function onLoadingChanged() { if (!SteamWorkshop.loading) Qt.callLater(grid.keepAhead) }
            }
            FastWheel { flick: grid }

            delegate: Item {
                id: tile
                required property var wp
                required property int index
                width: grid.cellWidth
                height: grid.cellHeight
                readonly property bool have: SteamWorkshop.downloaded.indexOf(wp.id) >= 0
                // Imagen fija (los GIF animados solo se reproducen al elegir el fondo: así no ocupan memoria).
                property string still: SteamWorkshop.thumb(wp.thumb)
                Connections {
                    target: SteamWorkshop
                    function onThumbReady(preview, source) { if (preview === tile.wp.thumb) tile.still = source }
                }

                Rectangle {
                    anchors.fill: parent
                    anchors.margins: 4
                    radius: 10
                    color: tileHover.hovered ? Qt.rgba(palette.text.r, palette.text.g, palette.text.b, 0.06) : "transparent"
                }
                HoverHandler { id: tileHover }
                MouseArea {
                    anchors.fill: parent
                    cursorShape: Qt.PointingHandCursor
                    onClicked: page.open(tile.wp)
                }
                ToolTip.visible: tileHover.hovered && !tile.wp.compatible
                ToolTip.text: tile.wp.reason
                ToolTip.delay: 600

                ColumnLayout {
                    anchors.fill: parent
                    anchors.margins: 12
                    spacing: 4

                    Item {
                        Layout.fillWidth: true
                        Layout.preferredHeight: width * 9 / 16
                        Rectangle {
                            anchors.fill: parent
                            radius: 8
                            color: Qt.rgba(palette.text.r, palette.text.g, palette.text.b, 0.08)
                            visible: thumb.status !== Image.Ready
                        }
                        Miniatura {
                            id: thumb
                            anchors.fill: parent
                            source: tile.still
                            sourceSize.width: 480
                            opacity: tile.wp.compatible ? 1 : 0.45
                        }
                        Flow {                       // distintivos, encima de la miniatura
                            anchors { left: parent.left; top: parent.top; right: parent.right; margins: 8 }
                            spacing: 6
                            Badge { visible: tile.have; text: "✓ Descargado"; color: Qt.darker(palette.highlight, 1.8) }
                            Badge { visible: tile.wp.local && !tile.have; text: "En tu equipo"; color: "#2e7d32" }
                            Badge { visible: tile.wp.type !== "video"; text: page.typeName(tile.wp.type); color: "#5d4037" }
                            Badge { visible: tile.wp.adult; text: tile.wp.rating; color: "#b71c1c" }
                        }
                    }
                    Texto {
                        Layout.fillWidth: true
                        text: tile.wp.title
                        wrapMode: Text.NoWrap
                        elide: Text.ElideRight
                        font.weight: Font.DemiBold
                    }
                    RowLayout {
                        Layout.fillWidth: true
                        spacing: 6
                        Texto {
                            Layout.fillWidth: true
                            opacity: 0.75
                            size: 0.9
                            text: (tile.wp.width > 0 ? tile.wp.width + "×" + tile.wp.height + "  ·  " : "")
                                  + Bridge.formatSize(tile.wp.size)
                                  + (tile.wp.subscriptions > 0 ? "  ·  👥 " + tile.wp.subscriptions.toLocaleString(Qt.locale("es_ES"), "f", 0) : "")
                            wrapMode: Text.NoWrap
                            elide: Text.ElideRight
                        }
                        ToolButton {
                            icon.name: tile.have ? "dialog-ok-apply" : "download"
                            text: tile.have ? "Aplicar" : ""
                            display: tile.have ? AbstractButton.TextBesideIcon : AbstractButton.IconOnly
                            enabled: tile.wp.compatible && !Bridge.busy
                            focusPolicy: Qt.NoFocus
                            ToolTip.visible: hovered
                            ToolTip.text: tile.have ? "Aplicar este fondo" : "Elegir formato y descargar"
                            Accessible.name: ToolTip.text
                            onClicked: tile.have ? Bridge.applyFile(SteamWorkshop.fileFor(tile.wp.id)) : page.open(tile.wp)
                        }
                    }
                }
            }

            footer: Item {
                width: grid.width
                height: SteamWorkshop.loading && SteamWorkshop.results.length > 0 ? 56 : 0
                BusyIndicator { anchors.centerIn: parent; running: parent.height > 0; visible: running }
            }

            // Estados: cargando, error, sin resultados
            Column {
                anchors.centerIn: parent
                spacing: 10
                visible: SteamWorkshop.results.length === 0
                width: Math.min(parent.width - 40, 520)
                BusyIndicator {
                    anchors.horizontalCenter: parent.horizontalCenter
                    running: SteamWorkshop.loading
                    visible: running
                }
                Texto {
                    width: parent.width
                    horizontalAlignment: Text.AlignHCenter
                    size: 1.2
                    visible: !SteamWorkshop.loading
                    text: SteamWorkshop.error !== "" ? SteamWorkshop.error
                        : !SteamWorkshop.searched ? ""
                        : page.mine ? "No hay suscripciones en tu equipo. Al iniciar sesión e instalar Wallpaper Engine con SteamCMD, "
                                      + "SteamCMD baja los fondos a los que estás suscrito; también puedes buscarlos en «Explorar»."
                        : search.text !== "" ? "Nada en el Workshop para «" + search.text + "»"
                        : "No hay fondos con estos filtros"
                }
                Button {
                    anchors.horizontalCenter: parent.horizontalCenter
                    visible: SteamWorkshop.error !== "" && !SteamWorkshop.loading
                    text: "Reintentar"
                    icon.name: "view-refresh"
                    onClicked: page.doSearch()
                }
            }
        }

        RowLayout {
            Layout.fillWidth: true
            visible: SteamWorkshop.error !== "" && SteamWorkshop.results.length > 0
            Texto { text: SteamWorkshop.error; color: "#e0575e" }
            Button { text: "Reintentar"; onClicked: SteamWorkshop.loadMore() }
        }
    }

    component Badge: Rectangle {
        property alias text: badgeText.text
        radius: 4
        height: badgeText.implicitHeight + 6
        width: badgeText.implicitWidth + 12
        Texto { id: badgeText; anchors.centerIn: parent; color: "white"; size: 0.85; wrapMode: Text.NoWrap }
    }
}
