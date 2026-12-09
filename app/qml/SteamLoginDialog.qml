// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector
// Iniciar sesión en Steam (para descargar fondos del Workshop de Wallpaper Engine). Cuenta y contraseña; después, si
// Steam lo pide, el código de Steam Guard (del correo o de la app del móvil). La contraseña se le pasa a SteamCMD y se
// olvida: WLSelector no la guarda.
import QtQuick
import QtQuick.Controls
import QtQuick.Layouts

Dialogo {
    id: dlg
    property string step: "account"     // account | working | emailCode | appCode | done | failed
    property string message: ""
    readonly property bool asking: step === "account" || step === "emailCode" || step === "appCode"
    wanted: 500
    title: "Iniciar sesión en Steam"
    closePolicy: step === "working" ? Popup.NoAutoClose : Popup.CloseOnEscape

    function begin() {
        step = "account"; message = ""
        user.text = Bridge.steam.account || ""
        password.text = ""; code.text = ""
        open();
        (user.text === "" ? user : password).forceActiveFocus()
    }
    function submit() {
        if (step === "account") {
            if (user.text.trim() === "" || password.text === "") return
            step = "working"; message = "Preparando…"
            Bridge.steamLogin(user.text.trim(), password.text)
            password.text = ""
        } else if (step === "emailCode" || step === "appCode") {
            if (code.text.trim() === "") return
            Bridge.steamAnswer(code.text.trim())
            code.text = ""
        }
    }

    Connections {
        target: Bridge
        function onSteamLoginStep(s, msg) {
            if (!dlg.opened) return
            dlg.step = s
            dlg.message = msg
            if (s === "emailCode" || s === "appCode") code.forceActiveFocus()
        }
    }
    onRejected: if (step !== "done") Bridge.steamCancelLogin()

        Texto {
            visible: dlg.step === "account"
            text: "Hace falta una cuenta de Steam que tenga <b>Wallpaper Engine</b>. WLSelector descarga los fondos con "
                  + "SteamCMD, el descargador oficial de Valve: Wallpaper Engine no se abre ni hace falta instalarlo."
        }
        Texto {
            visible: dlg.step === "account" && !Bridge.steam.installed
            opacity: 0.75
            text: "La primera vez se descarga SteamCMD (unos 200 MB) en tu carpeta personal; no necesita permisos de administrador."
        }
        Warning {
            visible: dlg.step === "account" && Bridge.steam.has32bit === false
            text: "SteamCMD es un programa de 32 bits y faltan sus librerías. En Void: <b>sudo xbps-install -S void-repo-multilib</b> y luego <b>sudo xbps-install -S glibc-32bit libgcc-32bit</b>; "
                  + "en Debian: <b>sudo apt install lib32gcc-s1</b>; en Arch: <b>sudo pacman -S lib32-gcc-libs</b>."
        }
        Label { text: "Nombre de cuenta"; visible: dlg.step === "account" }
        TextField {
            id: user
            visible: dlg.step === "account"
            Layout.fillWidth: true
            placeholderText: "El nombre con el que entras a Steam (no tu apodo)"
            inputMethodHints: Qt.ImhNoAutoUppercase | Qt.ImhNoPredictiveText
            onAccepted: password.forceActiveFocus()
        }
        Label { text: "Contraseña"; visible: dlg.step === "account" }
        TextField {
            id: password
            visible: dlg.step === "account"
            Layout.fillWidth: true
            echoMode: TextInput.Password
            inputMethodHints: Qt.ImhSensitiveData | Qt.ImhNoPredictiveText
            onAccepted: dlg.submit()
        }
        Texto {
            visible: dlg.step === "account"
            opacity: 0.75
            size: 0.9
            text: "WLSelector no guarda tu contraseña: se la pasa a SteamCMD, que guarda solo un permiso de sesión "
                  + "(como la app de Steam). Puedes cerrarla cuando quieras en Ajustes → Cuenta de Steam."
        }

        Texto {
            visible: dlg.step === "emailCode" || dlg.step === "appCode"
            text: dlg.step === "emailCode"
                  ? "Steam te envió un <b>código de Steam Guard</b> por correo. Escríbelo aquí:"
                  : "Abre la <b>app de Steam</b> del móvil → Steam Guard y escribe el código que aparece:"
        }
        TextField {
            id: code
            visible: dlg.step === "emailCode" || dlg.step === "appCode"
            Layout.fillWidth: true
            font.capitalization: Font.AllUppercase
            inputMethodHints: Qt.ImhUppercaseOnly | Qt.ImhNoPredictiveText
            onAccepted: dlg.submit()
        }

        RowLayout {
            visible: dlg.step === "working"
            spacing: 10
            BusyIndicator { running: dlg.step === "working" }
            Texto { text: dlg.message }
        }
        Texto {
            visible: dlg.step === "done"
            text: "✓ Sesión iniciada como <b>" + dlg.message + "</b>. Ya puedes descargar fondos del Workshop con «Descargar con enlace»."
        }
        Texto {
            visible: dlg.step === "failed"
            color: "#ff8a80"
            text: "No se pudo iniciar sesión: " + dlg.message
        }

    footer: DialogButtonBox {
        Button {
            text: dlg.step === "done" ? "Cerrar" : "Cancelar"
            DialogButtonBox.buttonRole: DialogButtonBox.RejectRole
        }
        Button {
            visible: dlg.asking || dlg.step === "failed"
            text: dlg.step === "failed" ? "Volver a intentar" : dlg.step === "account" ? "Iniciar sesión" : "Enviar código"
            highlighted: true
            DialogButtonBox.buttonRole: DialogButtonBox.ActionRole   // no cierra la ventana
            enabled: dlg.step === "failed" || (dlg.step === "account" ? user.text.trim() !== "" && password.text !== "" : code.text.trim() !== "")
            onClicked: dlg.step === "failed" ? dlg.begin() : dlg.submit()
        }
    }

    component Warning: Rectangle {
        property alias text: warnText.text
        Layout.fillWidth: true
        implicitHeight: warnText.implicitHeight + 20
        radius: 8
        color: Qt.rgba(0.95, 0.65, 0.15, 0.12)
        border.color: Qt.rgba(0.95, 0.65, 0.15, 0.7)
        Texto { id: warnText; anchors { fill: parent; margins: 10 } }
    }
}
