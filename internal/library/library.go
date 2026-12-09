// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package library es la biblioteca SQLite: índice de fondos (sin copiar archivos), favoritos y estado.
// El esquema es el de siempre: una biblioteca creada con la versión en Rust se abre tal cual.
package library

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/sys"
)

// ErrNotFound y ErrUnsupported distinguen los fallos de importar un archivo suelto.
var (
	ErrNotFound    = errors.New("no existe")
	ErrUnsupported = errors.New("formato no soportado")
)

func dbErr(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("error de base de datos: %w", err)
}

// Entry es un fondo de la biblioteca.
type Entry struct {
	backend.Wallpaper
	Favorite, Missing bool
}

// Filter limita List. El valor cero = todo.
type Filter struct {
	Kind          backend.Kind
	FavoritesOnly bool
	Query         string
}

// FileError es un archivo que no se pudo leer al importar.
type FileError struct{ Path, Msg string }

// ImportReport es el resultado de Import.
type ImportReport struct {
	Added, Duplicates, Unsupported int
	// Recent: solo en la revisión de carpetas, archivos dejados para luego por ser muy recientes.
	Recent int
	Errors []FileError
}

// SyncReport es el resultado de SyncFolders.
type SyncReport struct {
	Added int
	// Recent: archivos recién modificados (quizá aún copiándose); se añadirán en la próxima revisión.
	Recent int
	// Removed: quitados porque se borraron de una carpeta revisada.
	Removed int
	Missing int
	// Dirs: carpetas y subcarpetas revisadas (para vigilarlas desde la interfaz).
	Dirs []string
}

// Counts resume la biblioteca.
type Counts struct{ Total, Favorites, Missing int }

// Library es la biblioteca abierta.
type Library struct{ db *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS wallpapers (
    id        TEXT PRIMARY KEY,
    path      TEXT NOT NULL UNIQUE,
    kind      TEXT NOT NULL,
    favorite  INTEGER NOT NULL DEFAULT 0,
    missing   INTEGER NOT NULL DEFAULT 0,
    size      INTEGER NOT NULL DEFAULT 0,
    added_at  INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS state (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
-- Carpetas añadidas por el usuario: se vuelven a revisar para encontrar fondos nuevos.
CREATE TABLE IF NOT EXISTS folders (
    path TEXT PRIMARY KEY
);
-- Archivos que el usuario quitó: la revisión de carpetas no los vuelve a añadir.
CREATE TABLE IF NOT EXISTS ignored (
    path TEXT PRIMARY KEY
);
`

// Open abre (o crea) la biblioteca de ese archivo.
func Open(path string) (*Library, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, fmt.Errorf("error de E/S: %w", err)
	}
	// Como URI, para que un «?» en la ruta no se tome por opciones. _txlock=immediate: las transacciones piden permiso para
	// escribir desde el principio; si no, dos WLSelector a la vez (la interfaz lanza varias órdenes) fallan con «database is
	// locked» en vez de esperarse.
	return open((&url.URL{Scheme: "file", Path: abs}).String() + "?_txlock=immediate")
}

// OpenMemory crea una biblioteca temporal en memoria.
func OpenMemory() (*Library, error) { return open(":memory:") }

func open(dsn string) (*Library, error) {
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, dbErr(err)
	}
	// Una sola conexión: con varias, «:memory:» sería una base distinta en cada una. Por eso cada consulta se
	// lee entera antes de escribir.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, dbErr(err)
	}
	return &Library{db}, nil
}

func (l *Library) Close() error { return l.db.Close() }

// querier es una conexión o una transacción.
type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

// column lee la primera columna de todas las filas.
func column(q querier, query string, args ...any) ([]string, error) {
	rows, err := q.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (l *Library) changed(query string, args ...any) (int, error) {
	r, err := l.db.Exec(query, args...)
	if err != nil {
		return 0, dbErr(err)
	}
	n, err := r.RowsAffected()
	return int(n), dbErr(err)
}

// inTx ejecuta f en una transacción: o se guarda todo o nada.
func (l *Library) inTx(f func(tx *sql.Tx) error) error {
	tx, err := l.db.Begin()
	if err != nil {
		return dbErr(err)
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return dbErr(tx.Commit())
}

func set(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, s := range list {
		m[s] = true
	}
	return m
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Import indexa un archivo o una carpeta (con sus subcarpetas) sin copiar nada. Las carpetas quedan recordadas
// para SyncFolders; un archivo importado a mano deja de estar en la lista de ignorados.
func (l *Library) Import(path string) (ImportReport, error) { return l.importPath(path, false) }

// importPath: con skipRecent deja para luego los archivos modificados hace menos de 3 s (aún copiándose).
func (l *Library) importPath(given string, skipRecent bool) (ImportReport, error) {
	var rep ImportReport
	path, err := sys.Canonical(given)
	if err != nil {
		return rep, fmt.Errorf("%w: %s", ErrNotFound, given)
	}
	isDir := sys.IsDir(path)
	if !isDir && kindOf(path) == "" {
		return rep, fmt.Errorf("%w: %s", ErrUnsupported, path)
	}
	err = l.inTx(func(tx *sql.Tx) error {
		files := []string{path}
		if isDir {
			files = collectFiles(path, &rep)
			if _, err := tx.Exec("INSERT OR IGNORE INTO folders (path) VALUES (?1)", path); err != nil {
				return dbErr(err)
			}
			ign, err := column(tx, "SELECT path FROM ignored")
			if err != nil {
				return dbErr(err)
			}
			ignored, kept := set(ign), files[:0]
			for _, f := range files {
				if ignored[f] {
					continue
				}
				if skipRecent && recent(f) {
					rep.Recent++
					continue
				}
				kept = append(kept, f)
			}
			files = kept
		} else if _, err := tx.Exec("DELETE FROM ignored WHERE path = ?1", path); err != nil {
			return dbErr(err)
		}
		for _, f := range files {
			kind := kindOf(f)
			if kind == "" {
				rep.Unsupported++
				continue
			}
			if strings.ToValidUTF8(f, "") != f {
				rep.Errors = append(rep.Errors, FileError{f, "ruta no UTF-8"})
				continue
			}
			var size int64
			if st, err := os.Stat(f); err == nil {
				size = st.Size()
			}
			r, err := tx.Exec(`INSERT OR IGNORE INTO wallpapers (id, path, kind, size, added_at)
			                   VALUES (?1, ?2, ?3, ?4, ?5)`, backend.IDForPath(f), f, string(kind), size, time.Now().Unix())
			if err != nil {
				return dbErr(err)
			}
			if n, _ := r.RowsAffected(); n == 0 {
				rep.Duplicates++
			} else {
				rep.Added++
			}
		}
		return nil
	})
	return rep, err
}

// recent dice si se modificó hace menos de 3 s (o en el futuro: un reloj cambiado tampoco es fiable).
func recent(f string) bool {
	st, err := os.Stat(f)
	return err == nil && time.Since(st.ModTime()) < 3*time.Second
}

const entryColumns = "SELECT id, path, kind, favorite, missing FROM wallpapers"

func scanEntry(scan func(...any) error) (Entry, error) {
	var e Entry
	var kind string
	err := scan(&e.ID, &e.Path, &kind, &e.Favorite, &e.Missing)
	switch e.Kind = backend.Kind(kind); e.Kind {
	case backend.Video, backend.Scene:
	default:
		e.Kind = backend.Static
	}
	return e, err
}

// List devuelve los fondos ordenados por ruta.
func (l *Library) List(f Filter) ([]Entry, error) {
	q := entryColumns
	var conds []string
	var args []any
	if f.Kind != "" {
		conds, args = append(conds, "kind = ?"), append(args, string(f.Kind))
	}
	if f.FavoritesOnly {
		conds = append(conds, "favorite = 1")
	}
	if text := strings.TrimSpace(f.Query); text != "" {
		esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text)
		conds, args = append(conds, `path LIKE ? ESCAPE '\'`), append(args, "%"+esc+"%")
	}
	if len(conds) > 0 {
		q += " WHERE " + strings.Join(conds, " AND ")
	}
	rows, err := l.db.Query(q+" ORDER BY path", args...)
	if err != nil {
		return nil, dbErr(err)
	}
	defer rows.Close()
	var out []Entry
	for rows.Next() {
		e, err := scanEntry(rows.Scan)
		if err != nil {
			return nil, dbErr(err)
		}
		out = append(out, e)
	}
	return out, dbErr(rows.Err())
}

// Get busca por id (nil si no está).
func (l *Library) Get(id string) (*Entry, error) {
	e, err := scanEntry(l.db.QueryRow(entryColumns+" WHERE id = ?1", id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, dbErr(err)
	}
	return &e, nil
}

// GetByPath busca por ruta (nil si no está).
func (l *Library) GetByPath(path string) (*Entry, error) { return l.Get(backend.IDForPath(path)) }

// SetFavorite devuelve false si el id no existe.
func (l *Library) SetFavorite(id string, favorite bool) (bool, error) {
	n, err := l.changed("UPDATE wallpapers SET favorite = ?1 WHERE id = ?2", boolInt(favorite), id)
	return n > 0, err
}

// RefreshMissing marca las entradas cuyo archivo ya no existe. Devuelve cuántas faltan.
func (l *Library) RefreshMissing() (int, error) {
	missing := 0
	err := l.inTx(func(tx *sql.Tx) error {
		paths, err := column(tx, "SELECT path FROM wallpapers")
		if err != nil {
			return dbErr(err)
		}
		for _, p := range paths {
			gone := !sys.Exists(p)
			missing += boolInt(gone)
			if _, err := tx.Exec("UPDATE wallpapers SET missing = ?1 WHERE path = ?2", boolInt(gone), p); err != nil {
				return dbErr(err)
			}
		}
		return nil
	})
	return missing, err
}

// Remove quita de la biblioteca (nunca borra el archivo original). El archivo queda «ignorado» para que la
// revisión de carpetas no lo vuelva a añadir. Devuelve false si el id no existe.
func (l *Library) Remove(id string) (bool, error) {
	e, err := l.Get(id)
	if err != nil || e == nil {
		return false, err
	}
	if _, err := l.changed("INSERT OR IGNORE INTO ignored (path) VALUES (?1)", e.Path); err != nil {
		return false, err
	}
	return l.Forget(id)
}

// Forget olvida un fondo SIN marcarlo como ignorado (el archivo se borró o se mandó a la papelera: si el
// usuario lo recupera, vuelve a aparecer). Devuelve false si no estaba.
func (l *Library) Forget(id string) (bool, error) {
	n, err := l.changed("DELETE FROM wallpapers WHERE id = ?1", id)
	return n > 0, err
}

// IsIgnored dice si está oculto (quitado a mano o sustituido por una copia).
func (l *Library) IsIgnored(path string) (bool, error) {
	r, err := column(l.db, "SELECT path FROM ignored WHERE path = ?1", path)
	return len(r) > 0, dbErr(err)
}

// Folders son las carpetas recordadas (las que se añadieron con «Añadir carpeta…»).
func (l *Library) Folders() ([]string, error) {
	r, err := column(l.db, "SELECT path FROM folders ORDER BY path")
	return r, dbErr(err)
}

// ForgetFolder deja de revisar una carpeta (sus fondos siguen en la biblioteca). false si no estaba.
func (l *Library) ForgetFolder(path string) (bool, error) {
	n, err := l.changed("DELETE FROM folders WHERE path = ?1", strings.TrimRight(path, "/"))
	return n > 0, err
}

// FolderInfo es una carpeta recordada con cuántos fondos de la biblioteca tiene dentro.
type FolderInfo struct {
	Path   string
	Count  int
	Exists bool // false: disco sin montar o carpeta borrada
}

// FolderInfos son las carpetas recordadas con su recuento (los fondos de una subcarpeta recordada cuentan en las dos).
func (l *Library) FolderInfos() ([]FolderInfo, error) {
	folders, err := l.Folders()
	if err != nil {
		return nil, err
	}
	out := make([]FolderInfo, 0, len(folders))
	for _, f := range folders {
		var n int
		if err := l.db.QueryRow("SELECT COUNT(*) FROM wallpapers WHERE substr(path, 1, length(?1)) = ?1",
			strings.TrimRight(f, "/")+"/").Scan(&n); err != nil {
			return nil, dbErr(err)
		}
		out = append(out, FolderInfo{f, n, sys.IsDir(f)})
	}
	return out, nil
}

// RemoveFolder quita una carpeta de la biblioteca: deja de revisarse y sus fondos dejan de aparecer (los archivos no se
// tocan). Los que también están en otra carpeta recordada se quedan. Devuelve los ids quitados (para sus miniaturas);
// ok = false si la carpeta no estaba.
func (l *Library) RemoveFolder(path string) (ids []string, ok bool, err error) {
	path = strings.TrimRight(path, "/")
	err = l.inTx(func(tx *sql.Tx) error {
		res, err := tx.Exec("DELETE FROM folders WHERE path = ?1", path)
		if err != nil {
			return dbErr(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		ok = true
		others, err := column(tx, "SELECT path FROM folders")
		if err != nil {
			return dbErr(err)
		}
		inside := func(p string) bool {
			for _, o := range others {
				if strings.HasPrefix(p, strings.TrimRight(o, "/")+"/") {
					return true
				}
			}
			return false
		}
		r, err := tx.Query("SELECT id, path FROM wallpapers WHERE substr(path, 1, length(?1)) = ?1", path+"/")
		if err != nil {
			return dbErr(err)
		}
		var drop []string
		for r.Next() {
			var id, p string
			if err := r.Scan(&id, &p); err != nil {
				r.Close()
				return dbErr(err)
			}
			if !inside(p) {
				drop = append(drop, id)
			}
		}
		r.Close()
		for _, id := range drop {
			if _, err := tx.Exec("DELETE FROM wallpapers WHERE id = ?1", id); err != nil {
				return dbErr(err)
			}
		}
		// Los ocultos de esa carpeta ya no hacen falta (si se vuelve a añadir, empieza de cero), salvo los que sigue
		// revisando otra carpeta.
		hidden, err := column(tx, "SELECT path FROM ignored WHERE substr(path, 1, length(?1)) = ?1", path+"/")
		if err != nil {
			return dbErr(err)
		}
		for _, p := range hidden {
			if inside(p) {
				continue
			}
			if _, err := tx.Exec("DELETE FROM ignored WHERE path = ?1", p); err != nil {
				return dbErr(err)
			}
		}
		ids = drop
		return nil
	})
	return ids, ok, err
}

// SyncFolders vuelve a revisar las carpetas recordadas: añade los fondos nuevos (salvo los quitados a mano) y
// marca los que ya no existen. Una carpeta que no existe (disco sin montar) se salta.
func (l *Library) SyncFolders() (SyncReport, error) {
	var rep SyncReport
	if err := l.adoptOldFolders(); err != nil {
		return rep, err
	}
	folders, err := l.Folders()
	if err != nil {
		return rep, err
	}
	for _, dir := range folders {
		if !sys.IsDir(dir) {
			continue
		}
		r, err := l.importPath(dir, true)
		if err != nil {
			return rep, err
		}
		rep.Added += r.Added
		rep.Recent += r.Recent
		// Borrados de una carpeta que sí está (no un disco sin montar): fuera de la biblioteca.
		inside, err := column(l.db, "SELECT path FROM wallpapers WHERE substr(path, 1, length(?1)) = ?1", strings.TrimRight(dir, "/")+"/")
		if err != nil {
			return rep, dbErr(err)
		}
		for _, p := range inside {
			if sys.Exists(p) {
				continue
			}
			n, err := l.changed("DELETE FROM wallpapers WHERE path = ?1", p)
			if err != nil {
				return rep, err
			}
			rep.Removed += n
		}
		rep.Dirs = append(rep.Dirs, dir)
		collectDirs(dir, &rep.Dirs)
	}
	rep.Missing, err = l.RefreshMissing()
	return rep, err
}

// adoptOldFolders: bibliotecas creadas antes de recordar carpetas. Una carpeta se recuerda si todos los fondos
// que contiene (subcarpetas incluidas, porque la revisión es recursiva) están en la biblioteca, o llegaron
// DESPUÉS de importarla (los copió el usuario luego). Si hay alguno más antiguo sin importar, se eligieron
// archivos sueltos y no se adopta. Los originales sustituidos por su copia optimizada («nombre (1080p30).mp4»)
// pasan a ignorados. Solo se hace una vez.
func (l *Library) adoptOldFolders() error {
	const key = "folders_adopted"
	if _, done, err := l.State(key); done || err != nil {
		return err
	}
	type row struct {
		path    string
		addedAt int64
	}
	var rows []row
	r, err := l.db.Query("SELECT path, added_at FROM wallpapers")
	if err != nil {
		return dbErr(err)
	}
	for r.Next() {
		var x row
		if err := r.Scan(&x.path, &x.addedAt); err != nil {
			r.Close()
			return dbErr(err)
		}
		rows = append(rows, x)
	}
	if err := r.Err(); err != nil {
		return dbErr(err)
	}
	ignored, err := column(l.db, "SELECT path FROM ignored")
	if err != nil {
		return dbErr(err)
	}
	known := set(ignored)
	for _, x := range rows {
		known[x.path] = true
	}
	ignore := func(p string) error {
		known[p] = true
		_, err := l.changed("INSERT OR IGNORE INTO ignored (path) VALUES (?1)", p)
		return err
	}
	// Originales de copias optimizadas que están en la biblioteca → ignorados.
	for _, x := range rows {
		stem := optimizedSourceStem(x.path)
		if stem == "" {
			continue
		}
		dir := filepath.Dir(x.path)
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			q := filepath.Join(dir, e.Name())
			if backend.Stem(q) == stem && backend.KindOf(q) == backend.Video && !known[q] {
				if err := ignore(q); err != nil {
					return err
				}
			}
		}
	}
	// Carpeta → momento de la última importación de algo de ella.
	parents := map[string]int64{}
	for _, x := range rows {
		d := filepath.Dir(x.path)
		parents[d] = max(parents[d], x.addedAt)
	}
	for dir, importedAt := range parents {
		adopt := true
		for _, f := range collectFiles(dir, &ImportReport{}) {
			if kindOf(f) != "" && !known[f] && changedAt(f) <= importedAt {
				adopt = false
				break
			}
		}
		if adopt {
			if _, err := l.changed("INSERT OR IGNORE INTO folders (path) VALUES (?1)", dir); err != nil {
				return err
			}
		}
	}
	return l.SetState(key, "1")
}

// changedAt es el momento (ctime) en que el archivo llegó a su sitio; al copiar o mover se conserva la fecha de
// modificación, pero no esta.
func changedAt(f string) int64 {
	st, err := os.Stat(f)
	if err != nil {
		return 0
	}
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		return int64(s.Ctim.Sec)
	}
	return 0
}

// Moved es un fondo que cambió de ruta (y por tanto de id) en Relocate.
type Moved struct{ OldID, NewID string }

// Relocate actualiza las rutas de los fondos que están dentro de oldDir para que apunten a newDir (tras mover o
// renombrar la carpeta). Conserva favoritos y fecha; el id se recalcula a partir de la ruta nueva. También
// corrige las rutas guardadas en el estado. Devuelve los ids cambiados, para renombrar las miniaturas.
func (l *Library) Relocate(oldDir, newDir string) ([]Moved, error) {
	oldDir, newDir = strings.TrimRight(oldDir, "/"), strings.TrimRight(newDir, "/")
	// La ruta nueva de p, o "" si no estaba dentro de oldDir.
	dest := func(p string) string {
		if rest, ok := strings.CutPrefix(p, oldDir+"/"); ok {
			return newDir + "/" + rest
		}
		return ""
	}
	var moved []Moved
	err := l.inTx(func(tx *sql.Tx) error {
		paths, err := column(tx, "SELECT path FROM wallpapers")
		if err != nil {
			return dbErr(err)
		}
		for _, p := range paths {
			np := dest(p)
			if np == "" {
				continue
			}
			m := Moved{backend.IDForPath(p), backend.IDForPath(np)}
			if _, err := tx.Exec("UPDATE wallpapers SET id = ?1, path = ?2, missing = ?3 WHERE path = ?4",
				m.NewID, np, boolInt(!sys.Exists(np)), p); err != nil {
				return dbErr(err)
			}
			moved = append(moved, m)
		}
		for _, table := range []string{"folders", "ignored"} {
			paths, err := column(tx, "SELECT path FROM "+table)
			if err != nil {
				return dbErr(err)
			}
			for _, p := range paths {
				np := dest(p)
				if p == oldDir {
					np = newDir
				}
				if np == "" {
					continue
				}
				if _, err := tx.Exec("UPDATE OR REPLACE "+table+" SET path = ?1 WHERE path = ?2", np, p); err != nil {
					return dbErr(err)
				}
			}
		}
		// current_path / previous_path, también los de cada pantalla («current_path@HDMI-1»), la carpeta propia y el fondo
		// que había antes de WLSelector.
		keys, err := column(tx, `SELECT key FROM state WHERE key IN ('current_path','previous_path','default_folder','original_path')
			OR key LIKE 'current\_path@%' ESCAPE '\' OR key LIKE 'previous\_path@%' ESCAPE '\'`)
		if err != nil {
			return dbErr(err)
		}
		for _, k := range keys {
			var v string
			if err := tx.QueryRow("SELECT value FROM state WHERE key = ?1", k).Scan(&v); err != nil {
				return dbErr(err)
			}
			if nv := dest(v); nv != "" {
				if _, err := tx.Exec("UPDATE state SET value = ?1 WHERE key = ?2", nv, k); err != nil {
					return dbErr(err)
				}
			}
		}
		return nil
	})
	return moved, err
}

// Counts cuenta los fondos.
func (l *Library) Counts() (Counts, error) {
	var c Counts
	err := l.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(favorite),0), COALESCE(SUM(missing),0) FROM wallpapers").
		Scan(&c.Total, &c.Favorites, &c.Missing)
	return c, dbErr(err)
}

// State lee un valor guardado (ok = false si no está).
func (l *Library) State(key string) (value string, ok bool, err error) {
	r, err := column(l.db, "SELECT value FROM state WHERE key = ?1", key)
	if err != nil || len(r) == 0 {
		return "", false, dbErr(err)
	}
	return r[0], true, nil
}

// SetState guarda un valor.
func (l *Library) SetState(key, value string) error {
	_, err := l.changed(`INSERT INTO state (key, value) VALUES (?1, ?2)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// collectFiles recorre una carpeta sin seguir enlaces simbólicos (evita ciclos). Se salta los ocultos: archivos a
// medio escribir (p. ej. «.nombre.part.mp4» de optimize) y carpetas como .thumbnails o .git.
func collectFiles(dir string, rep *ImportReport) []string {
	var out []string
	var walk func(string)
	walk = func(d string) {
		if IsScene(d) { // una escena es un solo fondo: su project.json (la vista previa y lo demás no se listan)
			out = append(out, filepath.Join(d, backend.SceneFile))
			return
		}
		ents, err := os.ReadDir(d)
		if err != nil {
			rep.Errors = append(rep.Errors, FileError{d, sys.Reason(err)})
			return
		}
		for _, e := range ents {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			p := filepath.Join(d, e.Name())
			if e.IsDir() {
				walk(p)
			} else if e.Type().IsRegular() {
				out = append(out, p)
			}
		}
	}
	walk(dir)
	sort.Strings(out)
	return out
}

// IsScene dice si la carpeta es una escena de Wallpaper Engine: un project.json de tipo «scene» con su scene.pkg (o el
// scene.json que indica).
func IsScene(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, backend.SceneFile))
	if err != nil {
		return false
	}
	var p struct {
		Type string `json:"type"`
		File string `json:"file"`
	}
	if json.Unmarshal(bytes.TrimPrefix(b, []byte("\ufeff")), &p) != nil || !strings.EqualFold(p.Type, "scene") {
		return false
	}
	return sys.IsFile(filepath.Join(dir, "scene.pkg")) || p.File != "" && sys.IsFile(filepath.Join(dir, filepath.Base(p.File)))
}

// kindOf es el tipo de fondo de un archivo; un project.json solo cuenta si su carpeta es una escena.
func kindOf(path string) backend.Kind {
	k := backend.KindOf(path)
	if k == backend.Scene && !IsScene(filepath.Dir(path)) {
		return ""
	}
	return k
}

// collectDirs añade las subcarpetas (sin seguir enlaces simbólicos).
func collectDirs(dir string, out *[]string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			p := filepath.Join(dir, e.Name())
			*out = append(*out, p)
			collectDirs(p, out)
		}
	}
}

// optimizedSourceStem: «/x/Nombre (1080p30).mp4» o «/x/Nombre (1080p30 HEVC).mp4» → «Nombre» (nombre de las copias que
// crea optimize), o "".
func optimizedSourceStem(path string) string {
	base, ok := strings.CutSuffix(filepath.Base(path), ").mp4")
	open := strings.LastIndex(base, " (")
	if !ok || open < 0 {
		return ""
	}
	size, codec, withCodec := strings.Cut(base[open+2:], " ")
	if withCodec && codec != "HEVC" && codec != "VP9" && codec != "MPEG-2" {
		return ""
	}
	h, f, ok := strings.Cut(size, "p")
	digits := func(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }
	if !ok || !digits(h) || !digits(f) {
		return ""
	}
	return base[:open]
}
