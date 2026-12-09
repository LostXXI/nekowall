// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package core une la biblioteca y el escritorio. Sin dependencias de Qt ni del compositor.
package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/library"
	"github.com/LostXXI/wlselector/internal/sys"
)

const (
	keyCurrent  = "current_path"
	keyPrevious = "previous_path"
	keyOriginal = "original_path" // el fondo que tenía el escritorio antes de que WLSelector pusiera el primero
)

var (
	ErrNotInLibrary = errors.New("no está en la biblioteca")
	ErrNoCandidates = errors.New("no hay fondos aplicables en la biblioteca")
	ErrNoPrevious   = errors.New("no hay un fondo anterior registrado")
)

// MonitorStatus es una pantalla con su fondo (nil si no se sabe).
type MonitorStatus struct {
	backend.Monitor
	Current *backend.Wallpaper
}

// Status es la foto del estado.
type Status struct {
	Backend      string
	Capabilities backend.Capabilities
	Current      *backend.Wallpaper
	Counts       library.Counts
	// Monitors: cada pantalla con su fondo (vacío si el escritorio no distingue pantallas).
	Monitors []MonitorStatus
}

// Service aplica fondos de la biblioteca en el escritorio. En todos los métodos, monitor "" = todas las pantallas.
type Service struct {
	Library *library.Library
	Backend backend.Backend
	// SceneVideo da el vídeo que se pone en el escritorio para una escena (su project.json): su bucle grabado con las
	// opciones elegidas, en SceneVideoPath. Sin él, las escenas no se pueden aplicar.
	SceneVideo func(path string) (string, error)
	// SceneLive dice si el usuario quiere las escenas en vivo (si el escritorio sabe mostrarlas así). Nil = sí.
	SceneLive func() bool
}

// SceneVideos es la carpeta de los bucles grabados de las escenas (en datos, no en la caché: el escritorio los vuelve a
// abrir al iniciar sesión).
func SceneVideos() string { return filepath.Join(sys.DataDir(), "escenas") }

// SceneVideoPath es el vídeo de la escena con esas opciones (version: un resumen de ellas).
func SceneVideoPath(scene, version string) string {
	return filepath.Join(SceneVideos(), backend.IDForPath(scene)+"-"+version+".mp4")
}

// sceneOf traduce lo que dice el escritorio: si es el bucle grabado de una escena de la biblioteca, la escena. (El
// escritorio puede guardar la ruta de la carpeta de cuando se llamaba NekoWall: cuenta como la de ahora.)
func (s *Service) sceneOf(w *backend.Wallpaper) *backend.Wallpaper {
	if w == nil {
		return w
	}
	if p, ok := sys.LegacyPath(w.Path); ok {
		w = &backend.Wallpaper{ID: backend.IDForPath(p), Path: p, Kind: w.Kind}
	}
	if filepath.Dir(w.Path) != SceneVideos() {
		return w
	}
	id, _, _ := strings.Cut(filepath.Base(w.Path), "-")
	if e, err := s.Library.Get(id); err == nil && e != nil {
		return &e.Wallpaper
	}
	return w
}

// current es el fondo de esa pantalla según el escritorio (una escena si es su bucle).
func (s *Service) current(monitor string) (*backend.Wallpaper, error) {
	w, err := s.Backend.Current(monitor)
	return s.sceneOf(w), err
}

// shown es lo que de verdad se pone en el escritorio para w.
func (s *Service) shown(w *backend.Wallpaper) (*backend.Wallpaper, error) {
	if w.Kind != backend.Scene {
		return w, nil
	}
	if l, ok := s.Backend.(backend.LiveScener); ok && l.LiveScenes() && (s.SceneLive == nil || s.SceneLive()) {
		return w, nil // en vivo: el escritorio recibe la escena
	}
	if s.SceneVideo == nil {
		return nil, errors.New("las escenas no se pueden aplicar desde aquí")
	}
	v, err := s.SceneVideo(w.Path)
	if err != nil {
		return nil, err
	}
	return &backend.Wallpaper{ID: backend.IDForPath(v), Path: v, Kind: backend.Video}, nil
}

// pruneSceneVideos borra los bucles viejos de esa escena (con otras opciones) que no se ven en ninguna pantalla.
func (s *Service) pruneSceneVideos(scene, keep string) {
	inUse := map[string]bool{keep: true}
	for _, m := range append(s.Backend.Monitors(), backend.Monitor{}) {
		if w, _ := s.Backend.Current(m.Name); w != nil {
			inUse[w.Path] = true
		}
	}
	old, _ := filepath.Glob(filepath.Join(SceneVideos(), backend.IDForPath(scene)+"-*.mp4"))
	for _, f := range old {
		if !inUse[f] {
			os.Remove(f)
		}
	}
}

// key es la clave de estado de una pantalla («current_path@HDMI-1»); sin pantalla, la de siempre.
func key(base, monitor string) string {
	if monitor == "" {
		return base
	}
	return base + "@" + monitor
}

// Apply aplica un fondo y registra el anterior para poder restaurarlo. El estado solo se actualiza si el
// escritorio tuvo éxito.
func (s *Service) Apply(w *backend.Wallpaper, monitor string) error {
	before, _ := s.current(monitor)
	s.rememberOriginal(before)
	show, err := s.shown(w) // una escena: antes de tocar nada (grabarla puede tardar o fallar)
	if err != nil {
		return err
	}
	if err := s.prepareTrial(); err != nil {
		return fmt.Errorf("no se pudo apuntar cómo estaba el escritorio (modo prueba): %w", err)
	}
	if err := s.Backend.Apply(show, monitor); err != nil {
		return err
	}
	if show != w {
		s.pruneSceneVideos(w.Path, show.Path)
	}
	if before != nil && before.Path != w.Path {
		if err := s.Library.SetState(key(keyPrevious, monitor), before.Path); err != nil {
			return err
		}
	}
	if err := s.Library.SetState(key(keyCurrent, monitor), w.Path); err != nil {
		return err
	}
	if monitor != "" {
		// «Actual» global = último aplicado en cualquier pantalla.
		return s.Library.SetState(keyCurrent, w.Path)
	}
	return nil
}

// ApplyTarget acepta un id de la biblioteca o una ruta (que se indexa si hace falta).
func (s *Service) ApplyTarget(target, monitor string) (*backend.Wallpaper, error) {
	e, err := s.Library.Get(target)
	if err != nil {
		return nil, err
	}
	if e == nil {
		unknown := fmt.Errorf("%w: %s", ErrNotInLibrary, target)
		if !sys.Exists(target) {
			return nil, unknown
		}
		if _, err := s.Library.Import(target); err != nil {
			return nil, err
		}
		path, err := sys.Canonical(target)
		if err != nil {
			return nil, err
		}
		if e, err = s.Library.GetByPath(path); err != nil {
			return nil, err
		}
		if e == nil {
			return nil, unknown
		}
	}
	return &e.Wallpaper, s.Apply(&e.Wallpaper, monitor)
}

// Step aplica el siguiente (+1) o el anterior (−1) de la biblioteca.
func (s *Service) Step(delta int, monitor string) (*backend.Wallpaper, error) {
	var f library.Filter
	if !s.Backend.Capabilities().Video {
		f.Kind = backend.Static
	}
	all, err := s.Library.List(f)
	if err != nil {
		return nil, err
	}
	var list []*backend.Wallpaper
	for i := range all {
		if !all[i].Missing {
			list = append(list, &all[i].Wallpaper)
		}
	}
	n := len(list)
	if n == 0 {
		return nil, ErrNoCandidates
	}
	current, ok, err := s.Library.State(key(keyCurrent, monitor))
	if err != nil {
		return nil, err
	}
	if !ok {
		if w, _ := s.current(monitor); w != nil {
			current = w.Path
		}
	}
	// Si el actual no está en la lista: el primero al avanzar, el último al retroceder.
	idx := 0
	if delta < 0 {
		idx = n - 1
	}
	for i, w := range list {
		if w.Path == current {
			idx = ((i+delta)%n + n) % n
			break
		}
	}
	return list[idx], s.Apply(list[idx], monitor)
}

// rememberOriginal apunta, la primera vez, el fondo que tenía el escritorio antes de WLSelector: el que se vuelve a poner al
// desinstalar. Solo si no es de la biblioteca ni una imagen que compuso WLSelector (si no, ya no es el original).
func (s *Service) rememberOriginal(before *backend.Wallpaper) {
	if before == nil || before.Path == "" || !sys.Exists(before.Path) || strings.HasPrefix(before.Path, sys.CacheDir()+"/") {
		return
	}
	if _, ok, err := s.Library.State(originalKey()); ok || err != nil {
		return
	}
	if e, err := s.Library.GetByPath(before.Path); err != nil || e != nil {
		return
	}
	s.Library.SetState(originalKey(), before.Path)
}

// Original es el fondo que tenía el escritorio antes de WLSelector ("" si no se sabe o ya no existe).
func (s *Service) Original() string {
	p, ok, err := s.Library.State(originalKey())
	if !ok || err != nil || !sys.Exists(p) {
		return ""
	}
	return p
}

// ResetDesktop quita el fondo que puso WLSelector: vuelve al original o, si no se sabe, al predeterminado del escritorio.
// Devuelve a cuál volvió ("" = el predeterminado).
func (s *Service) ResetDesktop() (string, error) {
	r, ok := s.Backend.(backend.Resetter)
	if !ok {
		return "", fmt.Errorf("en este escritorio (%s) WLSelector no sabe quitar el fondo: elige otro en sus ajustes", s.Backend.Name())
	}
	orig := s.Original()
	if err := r.Reset(orig); err != nil {
		return "", err
	}
	return orig, nil
}

// RestorePrevious vuelve al fondo anterior (y el actual pasa a ser «anterior»: alterna).
func (s *Service) RestorePrevious(monitor string) (*backend.Wallpaper, error) {
	prev, ok, err := s.Library.State(key(keyPrevious, monitor))
	if err != nil {
		return nil, err
	}
	w := backend.FromPath(prev)
	if !ok || w == nil {
		return nil, ErrNoPrevious
	}
	return w, s.Apply(w, monitor)
}

// Status reúne escritorio, fondo actual y recuento.
func (s *Service) Status() (Status, error) {
	s.settleTrial()
	st := Status{Backend: s.Backend.Name(), Capabilities: s.Backend.Capabilities()}
	var err error
	if st.Current, err = s.current(""); err != nil {
		return st, err
	}
	if st.Counts, err = s.Library.Counts(); err != nil {
		return st, err
	}
	for _, m := range s.Backend.Monitors() {
		cur, _ := s.current(m.Name)
		st.Monitors = append(st.Monitors, MonitorStatus{m, cur})
	}
	return st, nil
}
