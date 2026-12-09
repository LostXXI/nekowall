// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package library

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/LostXXI/wlselector/internal/backend"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func tmp(t *testing.T) string { return must(filepath.EvalSymlinks(t.TempDir())) }

// touch crea el archivo con fecha de hace un minuto (la revisión deja para luego lo muy reciente).
func touch(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o755), os.WriteFile(p, []byte("x"), 0o644)); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	return p
}

func memory(t *testing.T) *Library {
	l := must(OpenMemory())
	t.Cleanup(func() { l.Close() })
	return l
}

func TestImportsFolderRecursivelyAndDetectsDuplicates(t *testing.T) {
	d := tmp(t)
	touch(t, d, "a.png")
	touch(t, d, "sub/b.mp4")
	touch(t, d, "sub/notas.txt")
	lib := memory(t)
	r := must(lib.Import(d))
	if r.Added != 2 || r.Duplicates != 0 || r.Unsupported != 1 {
		t.Fatalf("%+v", r)
	}
	if r = must(lib.Import(d)); r.Added != 0 || r.Duplicates != 2 {
		t.Fatalf("%+v", r)
	}
	if n := len(must(lib.List(Filter{}))); n != 2 {
		t.Fatal(n)
	}
	if n := len(must(lib.List(Filter{Kind: backend.Video}))); n != 1 {
		t.Fatal(n)
	}
}

func TestSingleUnsupportedFileIsAnError(t *testing.T) {
	d := tmp(t)
	lib := memory(t)
	if _, err := lib.Import(touch(t, d, "x.txt")); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
	if _, err := lib.Import(filepath.Join(d, "nada.png")); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestFavoritesSearchAndWildcardEscaping(t *testing.T) {
	d := tmp(t)
	touch(t, d, "gato_negro.png")
	touch(t, d, "gatoXnegro.png")
	lib := memory(t)
	must(lib.Import(d))
	// «_» debe tratarse literal, no como comodín de LIKE.
	q := func(s string) []Entry { return must(lib.List(Filter{Query: s})) }
	if len(q("gato_negro")) != 1 || len(q("100%")) != 0 {
		t.Fatal("comodines sin escapar")
	}
	if !must(lib.SetFavorite(q("gato_negro")[0].ID, true)) || must(lib.SetFavorite("inexistente", true)) {
		t.Fatal("SetFavorite")
	}
	if len(must(lib.List(Filter{FavoritesOnly: true}))) != 1 || must(lib.Counts()) != (Counts{2, 1, 0}) {
		t.Fatal("favoritos")
	}
}

func TestDetectsMissingFilesAndRemoveKeepsOriginal(t *testing.T) {
	d := tmp(t)
	a, b := touch(t, d, "a.png"), touch(t, d, "b.png")
	lib := memory(t)
	must(lib.Import(d))
	os.Remove(a)
	if must(lib.RefreshMissing()) != 1 || must(lib.Counts()).Missing != 1 {
		t.Fatal("no detecta el que falta")
	}
	if !must(lib.Remove(must(lib.GetByPath(b)).ID)) {
		t.Fatal("no lo quita")
	}
	if _, err := os.Stat(b); err != nil {
		t.Fatal("borró el original")
	}
}

func TestStateAndPersistenceAcrossReopen(t *testing.T) {
	d := tmp(t)
	db := filepath.Join(d, "sub/lib ¿rara? #1.db")
	lib := must(Open(db))
	must(lib.Import(touch(t, d, "a.png")))
	if err := errors.Join(lib.SetState("k", "v1"), lib.SetState("k", "v2"), lib.Close()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(db); err != nil {
		t.Fatal("no usó ese nombre de archivo:", err)
	}
	lib = must(Open(db))
	defer lib.Close()
	if v, ok, _ := lib.State("k"); !ok || v != "v2" {
		t.Fatal(v)
	}
	if _, ok, _ := lib.State("otro"); ok || must(lib.Counts()).Total != 1 {
		t.Fatal("estado")
	}
}

func TestRelocateKeepsFavoritesAndIgnoresSimilarPrefixes(t *testing.T) {
	d := tmp(t)
	a, b, other := filepath.Join(d, "Aura"), filepath.Join(d, "Videos"), filepath.Join(d, "Aura2")
	ax, bx := touch(t, a, "x.mp4"), touch(t, b, "x.mp4") // ya movido en disco
	touch(t, other, "y.mp4")
	lib := memory(t)
	must(lib.Import(a))
	must(lib.Import(other))
	oldID := backend.IDForPath(ax)
	must(lib.SetFavorite(oldID, true))
	lib.SetState("current_path", ax)
	lib.SetState("previous_path@HDMI-1", ax)

	if moved := must(lib.Relocate(a, b)); len(moved) != 1 {
		t.Fatal("Aura2 no debe confundirse con Aura", moved)
	}
	if e := must(lib.GetByPath(bx)); e == nil || !e.Favorite || e.Missing {
		t.Fatalf("ruta nueva: %+v", e)
	}
	if must(lib.Get(oldID)) != nil || must(lib.Counts()).Total != 2 {
		t.Fatal("queda la vieja")
	}
	for _, k := range []string{"current_path", "previous_path@HDMI-1"} {
		if v, _, _ := lib.State(k); v != bx {
			t.Fatal(k, v)
		}
	}
	if f := must(lib.Folders()); !slices.Contains(f, b) || slices.Contains(f, a) {
		t.Fatal(f)
	}
}

func TestSyncFindsNewFilesAndRespectsRemovedOnes(t *testing.T) {
	d := tmp(t)
	touch(t, d, "a.png")
	lib := memory(t)
	must(lib.Import(d))
	if f := must(lib.Folders()); !reflect.DeepEqual(f, []string{d}) {
		t.Fatal(f)
	}
	// Archivos copiados después a la carpeta (también en subcarpetas).
	b, c := touch(t, d, "b.png"), touch(t, d, "sub/c.mp4")
	touch(t, d, ".c.part.mp4") // conversión a medias: oculto, no cuenta
	if r := must(lib.SyncFolders()); r.Added != 2 || !slices.Contains(r.Dirs, filepath.Join(d, "sub")) {
		t.Fatalf("%+v", r)
	}
	// Quitar uno: la revisión no lo vuelve a añadir…
	must(lib.Remove(must(lib.GetByPath(b)).ID))
	if r := must(lib.SyncFolders()); r.Added != 0 {
		t.Fatalf("%+v", r)
	}
	// Un archivo que aún se está copiando espera a la próxima revisión.
	os.WriteFile(filepath.Join(d, "copiando.mp4"), []byte("x"), 0o644)
	if r := must(lib.SyncFolders()); r.Added != 0 || r.Recent != 1 {
		t.Fatalf("%+v", r)
	}
	// …salvo que se importe a mano («deshacer»).
	if r := must(lib.Import(b)); r.Added != 1 {
		t.Fatalf("%+v", r)
	}
	// Borrado de la carpeta → desaparece de la biblioteca.
	os.Remove(c)
	if r := must(lib.SyncFolders()); r.Removed != 1 || r.Missing != 0 {
		t.Fatalf("%+v", r)
	}
	if !must(lib.ForgetFolder(d)) {
		t.Fatal("ForgetFolder")
	}
	touch(t, d, "z.png")
	if r := must(lib.SyncFolders()); r.Added != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestOldLibrariesAdoptFullyImportedFolders(t *testing.T) {
	full, partial := tmp(t), tmp(t)
	lib := memory(t)
	must(lib.Import(touch(t, full, "a.png")))
	must(lib.Import(touch(t, full, "b.png")))
	must(lib.Import(touch(t, partial, "x.png")))
	touch(t, partial, "y.png")
	// Simula una importación antigua en «full» (nuevo.png llega después) y una futura en «partial» (y.png ya
	// estaba cuando se eligió solo x.png).
	must(lib.changed("UPDATE wallpapers SET added_at = added_at - 1000 WHERE path LIKE ?1", full+"/%"))
	must(lib.changed("UPDATE wallpapers SET added_at = added_at + 1000 WHERE path LIKE ?1", partial+"/%"))
	touch(t, full, "nuevo.png")
	// La carpeta completa se adopta (y encuentra el nuevo); la parcial no (y.png no entra).
	if r := must(lib.SyncFolders()); r.Added != 1 {
		t.Fatalf("%+v", r)
	}
	if f := must(lib.Folders()); !reflect.DeepEqual(f, []string{full}) {
		t.Fatal(f)
	}
}

func TestAdoptionIgnoresOriginalsOfOptimizedCopies(t *testing.T) {
	d := tmp(t)
	lib := memory(t)
	must(lib.Import(touch(t, d, "a.png")))
	touch(t, d, "v/Clip 4k.mp4")
	must(lib.Import(touch(t, d, "v/Clip 4k (1080p30).mp4")))
	must(lib.changed("UPDATE wallpapers SET added_at = added_at + 1000"))
	if r := must(lib.SyncFolders()); r.Added != 0 {
		t.Fatalf("%+v", r)
	}
	if f := must(lib.Folders()); !reflect.DeepEqual(f, []string{d, filepath.Join(d, "v")}) {
		t.Fatal(f)
	}
	if s := optimizedSourceStem("/x/Clip 4k (1080p30).mp4"); s != "Clip 4k" {
		t.Fatal(s)
	}
	if s := optimizedSourceStem("/x/Clip (2019).mp4"); s != "" {
		t.Fatal(s)
	}
	if s := optimizedSourceStem("/x/Miku (720p30 HEVC).mp4"); s != "Miku" {
		t.Fatal(s)
	}
	if s := optimizedSourceStem("/x/Miku (720p30 remix).mp4"); s != "" {
		t.Fatal(s)
	}
}

// La interfaz lanza varias órdenes a la vez sobre la misma biblioteca: se esperan unas a otras.
func TestConcurrentWritersWaitForEachOther(t *testing.T) {
	d := tmp(t)
	db := filepath.Join(d, "lib.db")
	for i := range 40 {
		touch(t, d, fmt.Sprintf("f%d.png", i))
	}
	first := must(Open(db))
	defer first.Close()
	must(first.Import(d))
	errs := make(chan error)
	for range 6 {
		go func() {
			l, err := Open(db)
			for i := 0; i < 15 && err == nil; i++ {
				_, err = l.RefreshMissing()
				if err == nil {
					_, err = l.SyncFolders()
				}
			}
			errs <- errors.Join(err, l.Close())
		}()
	}
	for range 6 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}

func TestRemoveFolder(t *testing.T) {
	base, _ := filepath.EvalSymlinks(t.TempDir())
	a, sub := filepath.Join(base, "a"), filepath.Join(base, "b", "sub")
	for _, f := range []string{filepath.Join(a, "1.png"), filepath.Join(a, "2.png"), filepath.Join(base, "b", "3.png"),
		filepath.Join(sub, "4.png"), filepath.Join(sub, "5.png")} {
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte("x"), 0o644)
	}
	lib, err := OpenMemory()
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	lib.Import(a)
	lib.Import(filepath.Join(base, "b"))
	lib.Import(sub)   // subcarpeta de b, también recordada
	lib.SyncFolders() // (la primera vez adopta las carpetas de las bibliotecas antiguas: aquí ya ha pasado)
	e5, _ := lib.GetByPath(filepath.Join(sub, "5.png"))
	lib.Remove(e5.ID) // oculto a mano
	infos, _ := lib.FolderInfos()
	if len(infos) != 3 || infos[0].Count != 2 || infos[1].Count != 2 || infos[2].Count != 1 {
		t.Fatalf("%+v", infos)
	}

	ids, ok, err := lib.RemoveFolder(a + "/")
	if err != nil || !ok || len(ids) != 2 {
		t.Fatal(ids, ok, err)
	}
	if _, ok, _ := lib.RemoveFolder(a); ok {
		t.Error("ya no estaba")
	}
	// La subcarpeta: sus fondos siguen porque b también la revisa, y el oculto sigue oculto.
	if ids, _, _ := lib.RemoveFolder(sub); len(ids) != 0 {
		t.Error("los fondos de sub los sigue revisando b:", ids)
	}
	lib.SyncFolders()
	if hidden, _ := lib.IsIgnored(filepath.Join(sub, "5.png")); !hidden {
		t.Error("el fondo oculto a mano debe seguir oculto")
	}
	l, _ := lib.List(Filter{})
	if len(l) != 2 {
		t.Errorf("quedan los de b: %+v", l)
	}
	for _, f := range []string{"1.png", "2.png"} {
		if _, err := os.Stat(filepath.Join(a, f)); err != nil {
			t.Error("no debe tocar los archivos:", err)
		}
	}
	if f, _ := lib.Folders(); len(f) != 1 {
		t.Error(f)
	}
}
