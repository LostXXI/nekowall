// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Base de los objetos que se manejan desde Go (internal/qml): Go cambia sus propiedades y emite sus señales con receive(),
// y sus funciones llaman a Go con call().
import QtQuick

QtObject {
    id: conexion
    property int handle: -1     // lo pone Go cuando ya atiende las llamadas

    function call(name, ...args) {
        if (handle < 0) return null
        Native.call = JSON.stringify([handle, name, args])
        return JSON.parse(NativeAnswer.text)
    }
    function receive(text) {
        const m = JSON.parse(text)
        for (const k in m.set) conexion[k] = m.set[k]
        if (m.emit) conexion[m.emit](...m.args)
    }
    // Lo que dan los diálogos y al soltar archivos son direcciones (url), no textos.
    function texts(list) { return Array.from(list, String) }
}
