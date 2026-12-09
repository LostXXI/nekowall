// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// «Workshop»: buscar y descargar fondos de Wallhaven. La lógica está en Go (internal/workshop).
import QtQuick

Conexion {
    property QtObject model: null         // resultados; cada fila tiene un solo valor, «wp»
    property int count: 0
    readonly property var results: ({ length: count })
    property bool loading: false
    property bool searched: false
    property int total: 0
    property string error: ""
    property var progress: ({})           // id → porcentaje de las descargas en curso
    property var downloaded: []           // ids que ya están en la biblioteca

    property string folder: ""
    property var libraryPaths: []
    onFolderChanged: call("setFolder", folder)
    onLibraryPathsChanged: call("setLibraryPaths", libraryPaths)

    signal tagsReady(string id, var tags, string uploader)
    signal downloadFinished(string id, string path, bool applyAfter)
    signal downloadFailed(string id, string message)

    // sorting: popular | recent | toplist | random · categories: "111" (general, anime, personas) · atleast: "1920x1080" o ""
    function search(query, sorting, categories, atleast) { call("search", query, sorting, categories, atleast) }
    function loadMore() { call("loadMore") }
    function fetchTags(id) { call("fetchTags", id) }
    function download(wallpaper, applyAfter) { call("download", wallpaper, applyAfter) }
    function fileFor(id) { return call("fileFor", id) }
}
