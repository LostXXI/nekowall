// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// «dm»: los iconos del escritorio de una pantalla. La lógica está en Go (internal/icons).
import QtQuick

Conexion {
    property QtObject icons: null         // un icono por fila
    property string flavor: "pcmanfm"     // a quién se imita: «pcmanfm» (Wayland) o «caja» (MATE)
    property int count: 0
    property int selectedCount: 0
    property int current: -1

    // ── Rejilla ──
    property int cellWidth: 80
    property int cellHeight: 80
    property int marginWidth: 3
    property int marginHeight: 1

    // ── Ajustes ──
    property int iconSize: 48
    property font font
    property color fgColor: "white"
    property color shadowColor: "black"
    property bool singleClick: false
    property bool hideItems: false
    property bool showHidden: false
    property string sortColumn: "name"
    property bool sortAscending: true
    property bool folderFirst: true
    property bool hiddenLast: false
    property bool allSticky: false
    property bool tooltips: true
    property bool confirmTrash: false
    property bool confirmDelete: true
    property bool useTrash: true
    property var prefs: ({})
    property string settingsFile: ""
    property bool keepAligned: true       // solo Caja
    property bool lockPositions: false

    signal message(string text)

    function setViewSize(w, h) { call("setViewSize", w, h) }

    // ── Selección ──
    function select(row, mode) { call("select", row, mode) }        // 0 solo este · 1 alternar (Ctrl) · 2 rango (Mayús)
    function clearSelection() { call("clearSelection") }
    function selectAll() { call("selectAll") }
    function invertSelection() { call("invertSelection") }
    function beginRubberBand(additive) { call("beginRubberBand", additive ? true : false) }
    function rubberBand(x, y, w, h) { call("rubberBand", x, y, w, h) }
    function navigate(key, extend) { call("navigate", key, extend ? true : false) }
    function rowAt(x, y) { return call("rowAt", x, y) }
    function cellFor(x, y) { const p = call("cellFor", x, y); return Qt.point(p[0], p[1]) }

    // ── Abrir ──
    function open(row) { call("open", row) }
    function openSelected() { call("openSelected") }
    function appsFor(row) { return call("appsFor", row) }           // [{id, name, icon, isDefault}]
    function openWith(row, app) { call("openWith", row, app) }
    function openFolder() { call("openFolder") }
    function openTerminal() { call("openTerminal") }
    function openWLSelector() { call("openWLSelector") }

    // ── Archivos ──
    function trashSelected() { call("trashSelected") }
    function deleteSelected() { call("deleteSelected") }
    function renameItem(row, name) { return call("renameItem", row, name) }   // "" si fue bien; si no, el error
    function createFolder() { return call("createFolder") }         // fila nueva (para renombrarla) o -1
    function createFile() { return call("createFile") }
    function createLauncher(name, command, icon, terminal) { return call("createLauncher", name, command, icon, terminal) }
    function copySelected(cut) { call("copySelected", cut) }
    function copyPaths() { call("copyPaths") }
    function canPaste() { return call("canPaste") }
    function paste(row) { call("paste", row) }
    function dropUrls(uris, x, y, copy) { call("dropUrls", texts(uris), x, y, copy ? true : false) }
    function moveSelection(dx, dy) { call("moveSelection", dx, dy) }
    function dropSelectionOn(row) { call("dropSelectionOn", row) }
    function isDropTarget(row) { return call("isDropTarget", row) }
    function setStickySelected(on) { call("setStickySelected", on) }
    function properties(row) { return call("properties", row) }
    function trashCount() { return call("trashCount") }
    function emptyTrash() { call("emptyTrash") }

    // ── Ajustes de pcmanfm-qt ──
    function setSort(column) { call("setSort", column) }
    function setSortAscending(on) { call("setSortAscending", on) }
    function setFolderFirst(on) { call("setFolderFirst", on) }
    function setHiddenLast(on) { call("setHiddenLast", on) }
    function setShowHidden(on) { call("setShowHidden", on) }
    function setHideItems(on) { call("setHideItems", on) }
    function savePrefs(p) { call("savePrefs", p) }
    function fontFamilies() { return call("fontFamilies") }

    // ── Caja ──
    function cajaText(text, domain) { return call("cajaText", text, domain) }
    function organizeByName() { call("organizeByName") }
    function setKeepAligned(on) { call("setKeepAligned", on) }
}
