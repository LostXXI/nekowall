// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package rcfile añade y quita el bloque de WLSelector en los archivos de configuración de los gestores de ventanas, sin tocar
// nada más.
package rcfile

import (
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LostXXI/wlselector/internal/sys"
)

// Edit es un bloque de WLSelector en un archivo de configuración del usuario.
type Edit struct {
	File   string
	System string // si el usuario no tiene el archivo, se parte de una copia de este…
	Start  string // …o de este texto
	Before string // el bloque va antes de la última línea que empieza así ("" = al final)
	Open   string // comentario: principio y final
	Close  string
	Body   string
	Script bool   // ejecutable
	Title  string // qué es el bloque ("" = el fondo y el atajo)
}

const (
	title = "fondo y atajo Meta+Alt+W"
	end   = "WLSelector (fin)"
)

func (e Edit) marks() (string, string) { return e.marksOf("WLSelector") }

// legacyMarks son las del bloque de cuando WLSelector se llamaba NekoWall: se reconocen para quitarlo o renovarlo.
func (e Edit) legacyMarks() (string, string) { return e.marksOf("NekoWall") }

func (e Edit) marksOf(name string) (string, string) {
	t := e.Title
	if t == "" {
		t = title
	}
	return strings.TrimSpace(e.Open + " " + name + " (inicio: " + t + ") " + e.Close),
		strings.TrimSpace(e.Open + " " + strings.Replace(end, "WLSelector", name, 1) + " " + e.Close)
}

// without quita el bloque (y el de NekoWall, si quedaba).
func (e Edit) without(text string) string {
	first, last := e.marks()
	oldFirst, oldLast := e.legacyMarks()
	var out []string
	in := false
	for _, l := range sys.Lines(text) {
		switch strings.TrimSpace(l) {
		case first, oldFirst:
			in = true
		case last, oldLast:
			in = false
		default:
			if !in {
				out = append(out, l)
			}
		}
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "\n") + "\n"
}

// base es de lo que se parte si el usuario no tiene el archivo.
func (e Edit) base() string {
	if e.System != "" && sys.IsFile(e.System) {
		return sys.ReadText(e.System)
	}
	return e.Start
}

// with añade (o renueva) el bloque.
func (e Edit) with(text string) string {
	first, last := e.marks()
	lines := sys.Lines(e.without(text))
	at := len(lines)
	for i := len(lines) - 1; i >= 0 && e.Before != ""; i-- {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), e.Before) {
			at = i
			break
		}
	}
	block := append([]string{first}, strings.Split(strings.TrimRight(e.Body, "\n"), "\n")...)
	out := append(append(append([]string{}, lines[:at]...), append(block, last)...), lines[at:]...)
	return strings.Join(out, "\n") + "\n"
}

// Present dice si el bloque ya está (o el de NekoWall).
func (e Edit) Present() bool {
	first, _ := e.marks()
	oldFirst, _ := e.legacyMarks()
	text := sys.ReadText(e.File)
	return strings.Contains(text, first) || strings.Contains(text, oldFirst)
}

// Write pone (o renueva) el bloque.
func (e Edit) Write() error {
	text := e.base()
	if sys.IsFile(e.File) {
		text = sys.ReadText(e.File)
	}
	if err := os.MkdirAll(filepath.Dir(e.File), 0o755); err != nil {
		return err
	}
	if err := sys.WriteIfChanged(e.File, e.with(text)); err != nil {
		return err
	}
	if e.Script {
		return os.Chmod(e.File, 0o755)
	}
	return nil
}

// Remove quita el bloque, y el archivo si solo existía por él.
func (e Edit) Remove() error {
	if !e.Present() {
		return nil
	}
	text := e.without(sys.ReadText(e.File))
	if text == "" || strings.TrimSpace(text) == strings.TrimSpace(e.base()) {
		return os.Remove(e.File)
	}
	return sys.WriteIfChanged(e.File, text)
}

var plain = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// Quote es una ruta para sh.
func Quote(s string) string {
	if plain.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// XML es un texto para un archivo XML.
func XML(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// Keys son la línea de inicio y la del atajo (sin atajo, solo la primera), para los archivos que llevan las dos.
func Keys(startup, hud string, key func(hud string) string) string {
	if hud == "" {
		return startup
	}
	return startup + "\n" + key(hud)
}

// Manager es un gestor de ventanas conocido: su proceso, sus archivos y cómo se entera de los cambios.
type Manager struct {
	Process string
	Edits   func(restore, hud string) []Edit // hud "" = sin atajo
	Reload  []string
}

// Running es el gestor de la lista que está en marcha, o nil.
func Running(list []Manager) *Manager {
	var names []string
	for _, m := range list {
		names = append(names, m.Process)
	}
	if i := slices.Index(names, sys.FirstRunning(names...)); i >= 0 {
		return &list[i]
	}
	return nil
}

// Ensure pone lo que falte. Si ya estaba no toca nada: el usuario puede haber cambiado el atajo.
func (m *Manager) Ensure(restore, hud string) error {
	for _, e := range m.Edits(restore, hud) {
		if !e.Present() {
			if err := e.Write(); err != nil {
				return err
			}
		}
	}
	return nil
}

// Register pone (o renueva) el inicio y el atajo, y dice en qué archivos.
func (m *Manager) Register(restore, hud string) (string, error) {
	var files []string
	for _, e := range m.Edits(restore, hud) {
		if err := e.Write(); err != nil {
			return "", err
		}
		files = append(files, strings.Replace(e.File, Home(""), "~", 1))
	}
	sys.OK(m.Reload[0], m.Reload[1:]...)
	return strings.Join(files, " y "), nil
}

// Remove quita lo de WLSelector de todos esos gestores.
func Remove(list []Manager) error {
	var errs []error
	for _, m := range list {
		for _, e := range m.Edits("x", "x") {
			errs = append(errs, e.Remove())
		}
	}
	return errors.Join(errs...)
}

// Home es una ruta dentro de la carpeta personal («~/» con p "").
func Home(p string) string { h, _ := os.UserHomeDir(); return filepath.Join(h, p) }
