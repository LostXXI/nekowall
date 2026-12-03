// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

// «Bridge» en la versión en Go: lo que ven las ventanas de NekoWall. Aquí no hay lógica: las propiedades las pone Go
// (cmd/nekowall-gui) y las funciones lo llaman. No se llama Bridge.qml porque taparía el nombre «Bridge» en esta carpeta.
import QtQuick

QtObject {
    id: bridge

    // ── Entorno ──
    property bool wayland: false
    property bool glass: false            // el compositor desenfoca detrás de la ventana
    property bool reducedMotion: false
    property string mascotUrl: ""

    // ── Biblioteca ──
    property var wallpapers: []
    property bool loaded: false
    property bool busy: false
    property string currentId: ""         // fondo de la pantalla de destino
    property bool videoSupported: false

    // ── Pantalla de destino ──
    property string hostScreen: ""        // pantalla en la que está la ventana (la pone la ventana)
    property string target: ""            // "" = la de la ventana, "*" = todas, o el nombre de una
    property string targetLabel: ""
    property bool screenPicker: false
    onHostScreenChanged: call("setHostScreen", hostScreen)
    onTargetChanged: call("setTarget", target)

    signal wallpapersAboutToChange()
    signal statusChanged()
    signal applied(bool ok, string id, string message)
    signal error(string message)

    function apply(id) { call("apply", id) }
    function setFavorite(id, on) { call("setFavorite", id, on) }
    function cycleTarget() { call("cycleTarget") }
    function cursorScreenIndex() { return call("cursorScreenIndex") }
    function hudClosing() { call("hudClosing") }
    function formatSize(bytes) {
        if (!(bytes > 0)) return ""
        const mb = bytes / 1048576
        return mb >= 1 ? mb.toFixed(1) + " MB" : Math.max(1, Math.floor(bytes / 1024)) + " KB"
    }

    // ── Conexión con Go (internal/qml) ──
    function call(name, ...args) {
        Native.call = JSON.stringify([name, args])
        return JSON.parse(Native.call)
    }
    function receive(text) {
        const m = JSON.parse(text)
        for (const k in m.set) bridge[k] = m.set[k]
        if (m.emit) bridge[m.emit](...m.args)
    }
}
