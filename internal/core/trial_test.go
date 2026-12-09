// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/sys"
)

// snapper es un escritorio que guarda el fondo en un archivo (como Plasma o MATE en su configuración).
type snapper struct {
	fake
	file      string // la «configuración del escritorio»
	stopped   int
	loginUndo string
}

func (s *snapper) Apply(w *backend.Wallpaper, m string) error {
	os.WriteFile(s.file, []byte(w.Path), 0o644)
	return s.fake.Apply(w, m)
}

func (s *snapper) RestoreScript() (string, error) {
	return "printf %s " + sys.ShellQuote(sys.ReadText(s.file)) + " > " + sys.ShellQuote(s.file), nil
}
func (s *snapper) StopAll() { s.stopped++ }
func (s *snapper) AddLoginCommand(key, cmd string) (string, error) {
	return s.loginUndo, nil
}

// trialEnv simula la versión portable con su carpeta personal aparte.
func trialEnv(t *testing.T) string {
	home := t.TempDir()
	portable := t.TempDir()
	os.WriteFile(filepath.Join(portable, sys.PortableMark), nil, 0o644)
	t.Setenv("WLSELECTOR_PORTABLE", portable)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(home, "run"))
	return home
}

func TestTrialRestoresTheDesktop(t *testing.T) {
	home := trialEnv(t)
	s, _, dir := setup(t, "a.png", "b.png")
	b := &snapper{file: filepath.Join(home, "escritorio.conf")}
	os.WriteFile(b.file, []byte("el fondo de siempre"), 0o644)
	s.Backend = b
	if !sys.Trial() {
		t.Fatal("la portable sin «mantener» debería estar en modo prueba")
	}
	if _, err := s.ApplyTarget(filepath.Join(dir, "a.png"), ""); err != nil {
		t.Fatal(err)
	}
	if !TrialActive() || !sys.IsFile(sys.TrialAutostart()) {
		t.Fatal("el primer fondo de prueba debería dejar el script y su arranque")
	}
	auto := sys.ReadText(sys.TrialAutostart())
	if !strings.Contains(auto, "Exec=sh \""+sys.TrialScript()+"\"") {
		t.Errorf("arranque:\n%s", auto)
	}
	// El segundo fondo no cambia el script: sigue guardando el escritorio de antes de la prueba.
	if _, err := s.ApplyTarget(filepath.Join(dir, "b.png"), ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sys.ReadText(sys.TrialScript()), "el fondo de siempre") {
		t.Fatalf("el script ya no guarda el fondo de antes:\n%s", sys.ReadText(sys.TrialScript()))
	}
	if err := s.EndTrial(); err != nil {
		t.Fatal(err)
	}
	if got := sys.ReadText(b.file); got != "el fondo de siempre" {
		t.Errorf("el escritorio quedó con %q", got)
	}
	if b.stopped != 1 {
		t.Errorf("StopAll se llamó %d veces", b.stopped)
	}
	if TrialActive() || sys.Exists(sys.TrialAutostart()) || sys.Exists(sys.TrialDir()) {
		t.Error("el script tenía que borrarse con su arranque y su carpeta")
	}
}

func TestTrialKeepCancelsWithoutTouching(t *testing.T) {
	home := trialEnv(t)
	s, _, dir := setup(t, "a.png")
	b := &snapper{file: filepath.Join(home, "escritorio.conf")}
	os.WriteFile(b.file, []byte("antes"), 0o644)
	s.Backend = b
	mark := filepath.Join(home, "arranque-del-compositor")
	os.WriteFile(mark, nil, 0o644)
	b.loginUndo = "rm -f " + sys.ShellQuote(mark)
	if _, err := s.ApplyTarget(filepath.Join(dir, "a.png"), ""); err != nil {
		t.Fatal(err)
	}
	CancelTrial()
	if sys.Exists(mark) {
		t.Fatal("CancelTrial no quitó el arranque del compositor")
	}
	if _, err := s.ApplyTarget(filepath.Join(dir, "a.png"), ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTrialKeep(true); err != nil {
		t.Fatal(err)
	}
	if sys.Trial() || TrialActive() || sys.Exists(sys.TrialAutostart()) {
		t.Error("con «mantener», ni modo prueba ni script")
	}
	if got := sys.ReadText(b.file); !strings.HasSuffix(got, "a.png") {
		t.Errorf("el fondo de prueba tenía que quedarse, está %q", got)
	}
	// Ya no es de prueba: otro fondo no deja script.
	if _, err := s.ApplyTarget(filepath.Join(dir, "a.png"), ""); err != nil {
		t.Fatal(err)
	}
	if TrialActive() {
		t.Error("sin modo prueba no hay script")
	}
	if err := s.SetTrialKeep(false); err != nil || !sys.Trial() {
		t.Errorf("al desactivar «mantener» vuelve el modo prueba (%v)", err)
	}
}

func TestTrialForgetsAfterLoginRestore(t *testing.T) {
	home := trialEnv(t)
	s, _, dir := setup(t, "a.png")
	b := &snapper{file: filepath.Join(home, "escritorio.conf")}
	s.Backend = b
	if _, err := s.ApplyTarget(filepath.Join(dir, "a.png"), ""); err != nil {
		t.Fatal(err)
	}
	s.Status()
	if b.stopped != 0 {
		t.Fatal("con la prueba en marcha no se olvida nada")
	}
	// Al iniciar sesión el script deja el escritorio como estaba y se borra.
	if out, err := exec.Command("sh", sys.TrialScript()).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	s.Status()
	s.Status()
	if b.stopped != 1 {
		t.Errorf("tras la prueba, StopAll una vez (fueron %d)", b.stopped)
	}
}

// Sin nada que restaurar (el fondo de la ventana raíz de X11 se acaba con la sesión): ni arranque ni script en la caché.
func TestTrialSessionOnly(t *testing.T) {
	home := trialEnv(t)
	s, f, dir := setup(t, "a.png")
	b := &stopOnly{fake: f}
	s.Backend = b
	if _, err := s.ApplyTarget(filepath.Join(dir, "a.png"), ""); err != nil {
		t.Fatal(err)
	}
	if !TrialActive() || sys.Exists(sys.TrialAutostart()) || sys.Exists(sys.TrialScript()) {
		t.Fatal("tenía que haber solo el script de la sesión")
	}
	// Al cerrar la sesión se borra la carpeta de la sesión: la prueba terminó y su estado sobra.
	os.RemoveAll(filepath.Join(home, "run"))
	s.Status()
	if TrialActive() || b.stopped != 1 {
		t.Errorf("activa=%v, StopAll %d veces", TrialActive(), b.stopped)
	}
	if _, err := s.ApplyTarget(filepath.Join(dir, "a.png"), ""); err != nil {
		t.Fatal(err)
	}
	if err := s.EndTrial(); err != nil || TrialActive() {
		t.Errorf("EndTrial: %v, activa=%v", err, TrialActive())
	}
	// La carpeta de la sesión sigue (hay otra sesión abierta por SSH) pero la sesión gráfica es otra.
	t.Setenv("XDG_SESSION_ID", "c7")
	if _, err := s.ApplyTarget(filepath.Join(dir, "a.png"), ""); err != nil || !TrialActive() {
		t.Fatalf("prueba en la sesión c7: %v", err)
	}
	t.Setenv("XDG_SESSION_ID", "c8")
	s.Status()
	if TrialActive() || b.stopped != 3 {
		t.Errorf("en otra sesión la prueba terminó: activa=%v, StopAll %d veces", TrialActive(), b.stopped)
	}
}

type stopOnly struct {
	*fake
	stopped int
}

func (s *stopOnly) StopAll() { s.stopped++ }

func TestTrialNotForInstalled(t *testing.T) {
	trialEnv(t)
	t.Setenv("WLSELECTOR_PORTABLE", "")
	if sys.Trial() {
		t.Error("la versión instalada nunca está en modo prueba")
	}
}

func TestOriginalIsPerMachineInPortable(t *testing.T) {
	trialEnv(t)
	if id := sys.MachineID(); id == "" {
		t.Skip("sin machine-id")
	} else if k := originalKey(); k != keyOriginal+"#"+id {
		t.Errorf("clave del original en la portable: %q", k)
	}
}
