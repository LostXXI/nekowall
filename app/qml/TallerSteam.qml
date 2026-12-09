// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// «SteamWorkshop»: buscar fondos en el Workshop de Wallpaper Engine (solo ese) y ver las suscripciones que ya están en el
// equipo. La lógica está en Go (cmd/wlselector-gui/tallersteam.go e internal/steam).
import QtQuick

Conexion {
    property QtObject model: null         // resultados; cada fila tiene un solo valor, «wp»
    property int count: 0
    readonly property var results: ({ length: count })
    property bool loading: false
    property bool searched: false
    property bool more: false
    property bool mine: false             // viendo «Mis suscripciones»
    property int total: 0
    property string error: ""
    property var downloaded: []           // ids que ya están en la biblioteca

    property var libraryPaths: []
    onLibraryPathsChanged: call("setLibraryPaths", libraryPaths)

    // sort: trend | mostrecent | totaluniquesubscribers | toprated · type: video | scene · genres: ["Anime", …]
    // resolution: «1920 x 1080» o ""
    function search(text, sort, type, genres, resolution) { call("search", text, sort, type, genres, resolution) }
    function subscribed() { call("subscribed") }
    function loadMore() { call("loadMore") }
    function fileFor(id) { return call("fileFor", id) }
    // Miniatura fija (un fotograma del medio si la vista previa es un GIF): la dirección si ya está, "" si se está
    // preparando (llega con thumbReady).
    function thumb(preview) { return call("thumb", preview) }
    signal thumbReady(string preview, string source)
}
