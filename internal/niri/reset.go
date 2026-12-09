// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package niri

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LostXXI/wlselector/internal/paper"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Reset cierra los vídeos y vuelve a la imagen original; si no se sabe, awww queda en negro (con Noctalia, su fondo se
// queda: es de Noctalia).
func (b Backend) Reset(original string) error {
	stopAll()
	switch {
	case original != "" && sys.IsFile(original):
		return setImage(original, nil)
	case !noctalia() && sys.Has("awww"):
		_, err := sys.Run("awww", "clear", "000000")
		return err
	}
	return nil
}

// stopAll cierra los vídeos de WLSelector y olvida sus fondos (sin poner otro).
func stopAll() {
	st := sys.ReadState(statePath())
	for _, m := range st.Keys("pid.") {
		paper.StopVideo(m, st)
	}
	for _, k := range st.Keys("mon.") {
		delete(st, "mon."+k)
	}
	st.Write(statePath())
}

// Modo prueba de la versión portable (ver sys.Trial). niri no lee ~/.config/autostart: el script de un solo uso se
// lanza desde wlselector-prueba.kdl (incluido desde config.kdl), que el propio script quita.

// RestoreScript: el fondo de cada pantalla de Noctalia (lo guarda ella: el de prueba se quedaría) o las imágenes de awww.
func (b Backend) RestoreScript() (string, error) {
	if !noctalia() {
		return paper.AwwwRestoreScript(), nil
	}
	var cmds []string
	for _, m := range b.Monitors() {
		p, err := sys.Run("noctalia", "msg", "wallpaper-get", m.Name)
		if p = strings.TrimSpace(p); err == nil && p != "" {
			cmds = append(cmds, "  noctalia msg wallpaper-set "+sys.ShellQuote(m.Name)+" "+sys.ShellQuote(p))
		}
	}
	if len(cmds) == 0 {
		return "", nil
	}
	return "# Noctalia: el fondo de cada pantalla\n" +
		"i=0; while [ $i -lt 30 ] && ! noctalia msg wallpaper-get >/dev/null 2>&1; do i=$((i+1)); sleep 1; done\n" +
		"if noctalia msg wallpaper-get >/dev/null 2>&1; then\n" + strings.Join(cmds, "\n") + "\nfi", nil
}

// trialInclude es la línea de config.kdl que incluye el arranque de un solo uso.
const trialInclude = `include "wlselector-prueba.kdl"`

// AddLoginCommand: un wlselector-prueba.kdl con `spawn-at-startup` y su include en config.kdl; devuelve cómo quitarlos.
func (Backend) AddLoginCommand(key, cmd string) (string, error) {
	dir := filepath.Join(sys.ConfigHome(), "niri")
	main, file := filepath.Join(dir, "config.kdl"), filepath.Join(dir, "wlselector-prueba.kdl")
	if !sys.IsFile(main) {
		return "", nil
	}
	kdl := "// WLSelector (versión portable): deja el fondo como estaba al iniciar sesión; se borra solo.\n" +
		"spawn-at-startup \"sh\" \"-c\" " + kdlString(cmd) + "\n"
	if err := os.WriteFile(file, []byte(kdl), 0o644); err != nil {
		return "", err
	}
	text := sys.ReadText(main)
	if !slices.Contains(sys.Lines(text), trialInclude) {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		if err := os.WriteFile(main, []byte(text+trialInclude+"\n"), 0o644); err != nil {
			return "", err
		}
	}
	// Primero la línea (niri recarga config.kdl al cambiar: sin ella no busca el archivo) y luego el archivo.
	return "sed -i " + sys.ShellQuote(`/^include "wlselector-prueba\.kdl"$/d`) + " " + sys.ShellQuote(main) +
		"; rm -f " + sys.ShellQuote(file), nil
}

// kdlString escribe s como cadena de KDL.
func kdlString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// ForgetSession quita de wlselector.kdl el arranque de los fondos (al desactivar «Mantener el fondo al iniciar sesión»);
// el atajo se queda.
func (Backend) ForgetSession() {
	file := filepath.Join(sys.ConfigHome(), "niri", "wlselector.kdl")
	text := sys.ReadText(file)
	var keep []string
	for _, l := range strings.SplitAfter(text, "\n") {
		if !(strings.HasPrefix(l, "spawn-at-startup") && strings.Contains(l, "_niri-restore")) {
			keep = append(keep, l)
		}
	}
	if text != "" {
		sys.WriteIfChanged(file, strings.Join(keep, ""))
	}
}

// StopAll cierra los vídeos y el awww que abrió WLSelector.
func (Backend) StopAll() {
	stopAll()
	paper.StopOwnAwww()
}
