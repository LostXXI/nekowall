// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package backend tiene los modelos y el contrato común de los escritorios. Independiente de Qt y del compositor.
package backend

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Kind es el tipo de fondo. El valor vacío significa «formato no soportado».
type Kind string

const (
	Static Kind = "static"
	Video  Kind = "video"
	// Scene es una escena de Wallpaper Engine: su ruta es el project.json de su carpeta. Los escritorios no la reciben
	// nunca: el núcleo la convierte antes en lo que se ve (hoy, su bucle grabado).
	Scene Kind = "scene"
)

// SceneFile es el archivo que representa a una escena en la biblioteca.
const SceneFile = "project.json"

var kinds = map[string]Kind{
	"png": Static, "jpg": Static, "jpeg": Static, "webp": Static, "bmp": Static, "gif": Static, "avif": Static, "tiff": Static,
	"mp4": Video, "mkv": Video, "webm": Video, "mov": Video, "avi": Video, "m4v": Video,
}

// splitName separa «nombre.ext» en nombre y extensión (sin punto). Un archivo como «.png» no tiene extensión.
func splitName(path string) (stem, ext string) {
	name := filepath.Base(path)
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		return name[:i], name[i+1:]
	}
	return name, ""
}

// Stem es el nombre del archivo sin carpeta ni extensión.
func Stem(path string) string { s, _ := splitName(path); return s }

// Ext es la extensión en minúsculas y sin punto.
func Ext(path string) string { _, e := splitName(path); return strings.ToLower(e) }

// KindOf detecta el tipo por extensión ("" si no está soportado); un project.json es una escena (si su carpeta lo es
// de verdad, lo comprueba la biblioteca).
func KindOf(path string) Kind {
	if filepath.Base(path) == SceneFile {
		return Scene
	}
	return kinds[Ext(path)]
}

// Name es el nombre que se muestra: el del archivo sin extensión o, en una escena, el de su carpeta.
func Name(path string) string {
	if filepath.Base(path) == SceneFile {
		return filepath.Base(filepath.Dir(path))
	}
	return Stem(path)
}

// Wallpaper es un fondo: un archivo con un id estable.
type Wallpaper struct {
	ID   string
	Path string
	Kind Kind
}

// FromPath crea un fondo a partir de una ruta (nil si el formato no está soportado).
func FromPath(path string) *Wallpaper {
	k := KindOf(path)
	if k == "" {
		return nil
	}
	return &Wallpaper{ID: IDForPath(path), Path: path, Kind: k}
}

// IDForPath es el FNV-1a de 64 bits de la ruta. No cambiarlo: son los ids de las bibliotecas ya creadas
// y los nombres de sus miniaturas.
func IDForPath(path string) string {
	h := uint64(0xcbf29ce484222325)
	for _, b := range []byte(strings.ToValidUTF8(path, "�")) {
		h ^= uint64(b)
		h *= 0x100000001b3
	}
	return fmt.Sprintf("%016x", h)
}

// LiveScener es un escritorio que sabe mostrar escenas en vivo (si no, se le da su bucle grabado).
type LiveScener interface{ LiveScenes() bool }

// Capabilities dice qué sabe hacer un escritorio.
type Capabilities struct {
	Static, Video, PerMonitor, PauseVideo bool
}

// ErrorKind clasifica los fallos de un escritorio.
type ErrorKind int

const (
	NotFound ErrorKind = iota
	Unsupported
	Unavailable
	CommandFailed
)

// Error es un fallo al hablar con el escritorio, con un mensaje para el usuario.
type Error struct {
	Kind ErrorKind
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func ErrNotFound(path string) error {
	return &Error{NotFound, "el archivo no existe: " + path}
}

func ErrUnsupported(format string, a ...any) error {
	return &Error{Unsupported, "no soportado por este backend: " + fmt.Sprintf(format, a...)}
}

func ErrUnavailable(format string, a ...any) error {
	return &Error{Unavailable, "backend no disponible: " + fmt.Sprintf(format, a...)}
}

func ErrCommand(command, detail string) error {
	return &Error{CommandFailed, fmt.Sprintf("falló `%s`: %s", command, detail)}
}

// Monitor es una pantalla. Name es el nombre del conector (eDP-1, HDMI-1…), el mismo que da Qt (QScreen::name).
type Monitor struct {
	Name          string
	X, Y          int
	Width, Height int
	Primary       bool
}

// Find busca una pantalla por su nombre.
func Find(mons []Monitor, name string) *Monitor {
	for i := range mons {
		if mons[i].Name == name {
			return &mons[i]
		}
	}
	return nil
}

// Names devuelve los nombres de las pantallas.
func Names(mons []Monitor) []string {
	out := make([]string, 0, len(mons))
	for _, m := range mons {
		out = append(out, m.Name)
	}
	return out
}

// Targets son las pantallas en las que aplicar: todas con monitor "", o esa si existe.
func Targets(monitor string, mons []Monitor) ([]string, error) {
	if monitor == "" {
		return Names(mons), nil
	}
	if Find(mons, monitor) == nil {
		return nil, ErrUnsupported("no hay ninguna pantalla «%s» (hay: %s)", monitor, strings.Join(Names(mons), ", "))
	}
	return []string{monitor}, nil
}

// LeftToRight ordena de izquierda a derecha (y de arriba abajo) y marca la primera como principal: en Wayland no
// hay «pantalla principal».
func LeftToRight(mons []Monitor) []Monitor {
	sort.SliceStable(mons, func(i, j int) bool {
		a, b := mons[i], mons[j]
		return a.X < b.X || a.X == b.X && a.Y < b.Y
	})
	if len(mons) > 0 {
		mons[0].Primary = true
	}
	return mons
}

// PrimaryName es el nombre de la pantalla principal ("" si no hay).
func PrimaryName(mons []Monitor) string {
	for _, m := range mons {
		if m.Primary {
			return m.Name
		}
	}
	return ""
}

// Backend es un escritorio en el que poner fondos. En todos los métodos, monitor "" = todas las pantallas
// (en Current, la principal).
// Resetter lo cumplen los escritorios que saben quitar el fondo que puso WLSelector (al desinstalar): vuelven a original
// (el que tenía el escritorio antes de WLSelector, imagen o carpeta de fondo) o, si es "", al predeterminado del
// escritorio. También paran los vídeos.
type Resetter interface {
	Reset(original string) error
}

// Snapshotter lo cumplen los escritorios que guardan el fondo en su propia configuración (Plasma, MATE, XFCE,
// pcmanfm-qt, awww): RestoreScript devuelve órdenes de sh que lo dejan como está AHORA, usando solo las herramientas del
// escritorio (se ejecutan al iniciar sesión, cuando el pendrive con WLSelector puede no estar). "" = nada que guardar.
// Se usa en el modo prueba de la versión portable.
type Snapshotter interface {
	RestoreScript() (string, error)
}

// LoginRunner lo cumplen los escritorios que no leen ~/.config/autostart (Wayfire): AddLoginCommand hace que cmd se
// ejecute al iniciar sesión y devuelve la orden de sh que lo quita (o "" si no hace falta).
type LoginRunner interface {
	AddLoginCommand(key, cmd string) (undo string, err error)
}

// Stopper lo cumplen los escritorios donde WLSelector tiene procesos propios (vídeos, swaybg): StopAll los cierra y olvida
// los fondos que puso, sin poner otro.
type Stopper interface {
	StopAll()
}

// Unpinner lo cumplen los escritorios donde WLSelector puede quedar fijado en la barra de tareas (al desinstalar).
type Unpinner interface {
	Unpin() error
}

type Backend interface {
	Name() string
	Capabilities() Capabilities
	Apply(w *Wallpaper, monitor string) error
	// Current devuelve nil si no se sabe.
	Current(monitor string) (*Wallpaper, error)
	// Monitors devuelve las pantallas conectadas (vacío si el escritorio no lo dice).
	Monitors() []Monitor
}
