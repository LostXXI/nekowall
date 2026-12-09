// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package sys

import (
	"path/filepath"
	"strings"
)

// ── Modo prueba (versión portable) ──────────────────────────────────────────
// La versión portable sirve para probar WLSelector en un equipo sin cambiarlo: mientras no se active «Mantener el fondo al
// iniciar sesión», los fondos son solo para esta sesión. No se escriben arranques ni atajos, y antes del primer fondo se
// apunta cómo estaba el escritorio en un pequeño script (en la carpeta personal, no en el pendrive: tiene que poder
// ejecutarse aunque el pendrive ya no esté) que lo deja igual al iniciar la próxima sesión, o al cerrar WLSelector si se
// elige «Quitar el fondo».

// trialKeepMark: si existe en los ajustes de la portable, sus fondos se quedan al iniciar sesión (como la instalada).
const trialKeepMark = "mantener-al-iniciar"

// TrialKeepFile es el archivo que marca «Mantener el fondo al iniciar sesión».
func TrialKeepFile() string { return filepath.Join(ConfigDir(), trialKeepMark) }

// Trial dice si los fondos que se pongan son de prueba: versión portable sin «Mantener el fondo al iniciar sesión».
func Trial() bool { return Portable() != "" && !IsFile(TrialKeepFile()) }

// TrialDir guarda, en la caché del usuario (fuera del pendrive), el script que deja el escritorio como estaba.
func TrialDir() string { return filepath.Join(CacheHome(), "wlselector-prueba") }

// TrialScript es ese script; si existe, hay un fondo de prueba puesto.
func TrialScript() string { return filepath.Join(TrialDir(), "restaurar.sh") }

// TrialSessionScript es el script cuando no hay nada que restaurar al iniciar sesión (el fondo era solo de la sesión,
// como el de la ventana raíz de X11): va en la carpeta de la sesión, que se borra al cerrarla, y no lleva arranque.
func TrialSessionScript() string { return filepath.Join(RuntimeDir(), "prueba.sh") }

// LegacyTrialScripts son los dos scripts del modo prueba de una portable de cuando se llamaba NekoWall: si se actualiza
// la portable a mitad de una prueba, la prueba sigue siendo esa (y su script, el que deja el escritorio como estaba).
func LegacyTrialScripts() (script, session string) {
	return filepath.Join(CacheHome(), LegacyName+"-prueba", "restaurar.sh"),
		filepath.Join(filepath.Dir(RuntimeDir()), LegacyName, "prueba.sh")
}

// TrialAutostart lo ejecuta una vez al iniciar la próxima sesión (y se borra él mismo).
func TrialAutostart() string {
	return filepath.Join(ConfigHome(), "autostart", "wlselector-prueba.desktop")
}

// MachineID identifica este equipo (systemd y elogind/dbus lo dejan en uno de estos archivos), o "".
func MachineID() string {
	for _, f := range []string{"/etc/machine-id", "/var/lib/dbus/machine-id"} {
		if id := strings.TrimSpace(ReadText(f)); id != "" {
			return id
		}
	}
	return ""
}

// ShellQuote entrecomilla para sh.
func ShellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
