// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package sys

import (
	"os"
	"path/filepath"
	"testing"
)

// La carpeta de NekoWall se mueve entera a la de WLSelector, con los ajustes de Qt renombrados y la ruta de la
// biblioteca de SteamCMD corregida.
func TestMoveLegacyDir(t *testing.T) {
	base := t.TempDir()
	old, dir := filepath.Join(base, LegacyName), filepath.Join(base, Name)
	vdf := "steamcmd/home/Steam/steamapps/libraryfolders.vdf"
	for f, text := range map[string]string{
		"library.db": "db", LegacyName + ".conf": "[General]", vdf: "\"path\"\t\t\"" + old + "/steamcmd/home/Steam\"",
	} {
		os.MkdirAll(filepath.Dir(filepath.Join(old, f)), 0o755)
		os.WriteFile(filepath.Join(old, f), []byte(text), 0o644)
	}
	if err := moveLegacyDir(old, dir, false); err != nil {
		t.Fatal(err)
	}
	if Exists(old) || ReadText(filepath.Join(dir, "library.db")) != "db" || !IsFile(filepath.Join(dir, Name+".conf")) {
		t.Fatal("no se mudó bien")
	}
	if got := ReadText(filepath.Join(dir, vdf)); got != "\"path\"\t\t\""+dir+"/steamcmd/home/Steam\"" {
		t.Fatalf("vdf: %s", got)
	}
	if err := moveLegacyDir(old, dir, false); err != nil { // ya mudada: nada
		t.Fatal(err)
	}
}

// Si la carpeta nueva ya existe (Qt la creó, u otro proceso arrancó a la vez), se mueve lo que le falte y lo que tengan
// las dos se queda donde estaba.
func TestMoveLegacyDirMerges(t *testing.T) {
	base := t.TempDir()
	old, dir := filepath.Join(base, LegacyName), filepath.Join(base, Name)
	os.MkdirAll(filepath.Join(old, LegacyName, "qmlcache"), 0o755) // caché de Qt: sobra
	os.WriteFile(filepath.Join(old, "a"), []byte("viejo"), 0o644)
	os.WriteFile(filepath.Join(old, "b"), []byte("viejo"), 0o644)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "b"), []byte("nuevo"), 0o644)
	if err := moveLegacyDir(old, dir, true); err != nil {
		t.Fatal(err)
	}
	if ReadText(filepath.Join(dir, "a")) != "viejo" || ReadText(filepath.Join(dir, "b")) != "nuevo" {
		t.Fatal("no se fusionó bien")
	}
	if Exists(filepath.Join(dir, LegacyName)) || !IsFile(filepath.Join(old, "b")) {
		t.Fatal("la caché de Qt o lo repetido")
	}
}

func TestLegacyPath(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "/d")
	t.Setenv("WLSELECTOR_PORTABLE", "")
	if p, ok := LegacyPath("/d/nekowall/escenas/x-1.mp4"); !ok || p != "/d/wlselector/escenas/x-1.mp4" {
		t.Fatal(p, ok)
	}
	if _, ok := LegacyPath("/d/otra/x.mp4"); ok {
		t.Fatal("no era de NekoWall")
	}
}
