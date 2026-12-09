// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package core

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/library"
)

type fake struct {
	current *backend.Wallpaper
	fail    bool
}

func (f *fake) Name() string                               { return "fake" }
func (f *fake) Capabilities() backend.Capabilities         { return backend.Capabilities{Static: true} }
func (f *fake) Monitors() []backend.Monitor                { return nil }
func (f *fake) Current(string) (*backend.Wallpaper, error) { return f.current, nil }
func (f *fake) Apply(w *backend.Wallpaper, _ string) error {
	if f.fail {
		return backend.ErrUnavailable("simulado")
	}
	f.current = w
	return nil
}

func setup(t *testing.T, names ...string) (*Service, *fake, string) {
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := library.OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lib.Close() })
	if _, err := lib.Import(dir); err != nil {
		t.Fatal(err)
	}
	f := &fake{}
	return &Service{Library: lib, Backend: f}, f, dir
}

func (f *fake) want(t *testing.T, name string) {
	t.Helper()
	if f.current == nil || filepath.Base(f.current.Path) != name {
		t.Fatalf("puesto %+v, quería %s", f.current, name)
	}
}

func TestNextAndPreviousWrapAround(t *testing.T) {
	s, f, _ := setup(t, "a.png", "b.png", "c.png")
	for _, step := range []struct {
		delta int
		want  string
	}{{1, "a.png"}, {1, "b.png"}, {1, "c.png"}, {1, "a.png"}, {-1, "c.png"}} {
		if _, err := s.Step(step.delta, ""); err != nil {
			t.Fatal(err)
		}
		f.want(t, step.want)
	}
}

func TestSkipsVideosWhenBackendLacksSupport(t *testing.T) {
	s, f, _ := setup(t, "a.mp4", "b.png")
	for range 2 {
		s.Step(1, "")
		f.want(t, "b.png")
	}
}

func TestRestorePreviousToggles(t *testing.T) {
	s, f, dir := setup(t, "a.png", "b.png")
	s.ApplyTarget(filepath.Join(dir, "a.png"), "")
	s.ApplyTarget(filepath.Join(dir, "b.png"), "")
	f.want(t, "b.png")
	s.RestorePrevious("")
	f.want(t, "a.png")
	s.RestorePrevious("")
	f.want(t, "b.png")
}

func TestFailedApplyDoesNotChangeState(t *testing.T) {
	s, f, dir := setup(t, "a.png")
	f.fail = true
	if _, err := s.ApplyTarget(filepath.Join(dir, "a.png"), ""); err == nil {
		t.Fatal("debía fallar")
	}
	if _, ok, _ := s.Library.State(keyCurrent); ok {
		t.Fatal("guardó el estado")
	}
	if _, err := s.RestorePrevious(""); !errors.Is(err, ErrNoPrevious) {
		t.Fatal(err)
	}
}

func TestUnknownTargetAndEmptyLibrary(t *testing.T) {
	s, _, _ := setup(t)
	if _, err := s.ApplyTarget("/no/existe.png", ""); !errors.Is(err, ErrNotInLibrary) {
		t.Fatal(err)
	}
	if _, err := s.Step(1, ""); !errors.Is(err, ErrNoCandidates) {
		t.Fatal(err)
	}
}

type resettable struct {
	fake
	reset *string
}

func (r *resettable) Reset(original string) error { r.reset = &original; return nil }

func TestOriginalWallpaper(t *testing.T) {
	s, f, dir := setup(t, "a.png", "b.png")
	outside := filepath.Join(t.TempDir(), "del-escritorio.jpg")
	os.WriteFile(outside, []byte("x"), 0o644)

	// El fondo de la biblioteca no cuenta como original.
	f.current = backend.FromPath(filepath.Join(dir, "b.png"))
	if _, err := s.ApplyTarget(filepath.Join(dir, "a.png"), ""); err != nil {
		t.Fatal(err)
	}
	if s.Original() != "" {
		t.Fatal("un fondo de la biblioteca no es el original:", s.Original())
	}
	// El primero de fuera sí, y solo el primero.
	f.current = backend.FromPath(outside)
	s.ApplyTarget(filepath.Join(dir, "a.png"), "")
	f.current = backend.FromPath(filepath.Join(t.TempDir(), "otro.jpg"))
	s.ApplyTarget(filepath.Join(dir, "b.png"), "")
	if s.Original() != outside {
		t.Fatal("original:", s.Original())
	}

	if _, err := s.ResetDesktop(); err == nil {
		t.Fatal("un escritorio sin Reset debe dar error")
	}
	r := &resettable{}
	s.Backend = r
	if got, err := s.ResetDesktop(); err != nil || got != outside || r.reset == nil || *r.reset != outside {
		t.Fatal(got, err)
	}
	os.Remove(outside) // si ya no existe, el predeterminado
	if got, _ := s.ResetDesktop(); got != "" || *r.reset != "" {
		t.Fatal(got)
	}
}

// Una escena se pone con su bucle grabado, pero lo puesto (estado, «anterior», Status) es la escena.
func TestScenesApplyTheirLoop(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	s, f, dir := setup(t, "a.png")
	sc := filepath.Join(dir, "Mi escena")
	os.MkdirAll(sc, 0o755)
	os.WriteFile(filepath.Join(sc, "project.json"), []byte(`{"type":"Scene","file":"scene.json","preview":"preview.jpg"}`), 0o644)
	os.WriteFile(filepath.Join(sc, "scene.pkg"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(sc, "preview.jpg"), []byte("x"), 0o644)
	if r, err := s.Library.Import(dir); err != nil || r.Added != 1 {
		t.Fatalf("importó %+v (%v): la escena es un solo fondo y su vista previa no se lista", r, err)
	}
	all, _ := s.Library.List(library.Filter{})
	if len(all) != 2 || all[0].Kind != backend.Scene || filepath.Base(all[0].Path) != "project.json" {
		t.Fatalf("biblioteca %+v", all)
	}
	version := "v1"
	s.SceneVideo = func(path string) (string, error) {
		out := SceneVideoPath(path, version)
		os.MkdirAll(filepath.Dir(out), 0o755)
		return out, os.WriteFile(out, []byte("mp4"), 0o644)
	}
	project := filepath.Join(sc, "project.json")
	if _, err := s.ApplyTarget(project, ""); err != nil {
		t.Fatal(err)
	}
	if f.current.Kind != backend.Video || filepath.Dir(f.current.Path) != SceneVideos() {
		t.Fatalf("el escritorio recibió %+v", f.current)
	}
	if st, _ := s.Status(); st.Current == nil || st.Current.Path != project || st.Current.Kind != backend.Scene {
		t.Fatalf("Status dice %+v", st.Current)
	}
	s.ApplyTarget(filepath.Join(dir, "a.png"), "")
	version = "v2" // cambió una opción: otro bucle, y el viejo (ya no se ve) se borra
	if w, err := s.RestorePrevious(""); err != nil || w.Path != project {
		t.Fatalf("anterior %+v (%v)", w, err)
	}
	if left, _ := filepath.Glob(filepath.Join(SceneVideos(), "*.mp4")); len(left) != 1 || filepath.Base(left[0]) != filepath.Base(SceneVideoPath(project, "v2")) {
		t.Fatalf("bucles guardados: %v", left)
	}
	s.SceneVideo = nil
	if _, err := s.ApplyTarget(project, ""); err == nil {
		t.Fatal("sin quien la grabe, una escena no se puede poner")
	}
}
