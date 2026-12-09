// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package icons

import (
	"fmt"
	"image"
	"net/url"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/LostXXI/wlselector/internal/qml"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Operaciones con archivos del escritorio.

func lexists(p string) bool { _, err := os.Lstat(p); return err == nil }

// splitExt separa «nombre.ext» en «nombre» y «.ext». Un nombre que empieza por punto no tiene extensión.
func splitExt(name string) (string, string) {
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		return name[:i], name[i:]
	}
	return name, ""
}

// freeName es ese nombre o, si está ocupado, «nombre (2).ext», «nombre (3).ext»…
func freeName(dir, name string) string {
	base, ext := splitExt(name)
	if sys.IsDir(filepath.Join(dir, name)) {
		base, ext = name, ""
	}
	for n, try := 2, name; ; n++ {
		if !lexists(filepath.Join(dir, try)) {
			return try
		}
		try = fmt.Sprintf("%s (%d)%s", base, n, ext)
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return fmt.Sprintf(many, n)
}

func (m *Model) selectedPaths() []string {
	var out []string
	for _, it := range m.selected() {
		if !it.special {
			out = append(out, it.path)
		}
	}
	return out
}

// transfer copia o mueve a una carpeta. at: si va al escritorio, dónde quedan (nil = donde toque).
func (m *Model) transfer(sources []string, dest string, move bool, at *image.Point) {
	taken := map[image.Point]bool{}
	for _, it := range m.items {
		if m.f.sticky(it) {
			taken[it.pos] = true
		}
	}
	count := 0
	for _, src := range sources {
		st, err := os.Lstat(src)
		if err != nil || move && filepath.Dir(src) == dest { // ya está ahí
			continue
		}
		if st.IsDir() && strings.HasPrefix(dest+"/", src+"/") {
			continue // una carpeta dentro de sí misma
		}
		name := freeName(dest, filepath.Base(src))
		if at != nil && dest == m.folder {
			p := *at
			for n := 0; taken[p] && n < 500; n++ {
				p = m.f.next(p)
			}
			m.pending[name], taken[p] = p, true
		}
		c := exec.Command("cp", "-a", "--", src, filepath.Join(dest, name))
		if move {
			c = exec.Command("mv", "--", src, filepath.Join(dest, name))
		}
		count++
		go func() {
			err := c.Run()
			qml.Post(func() {
				if err != nil {
					m.message(fmt.Sprintf("No se pudo copiar/mover «%s»", name))
				}
				m.reload()
			})
		}()
	}
	if count > 0 && move {
		m.message(plural(count, "Moviendo 1 elemento…", "Moviendo %d elementos…"))
	} else if count > 0 {
		m.message(plural(count, "Copiando 1 elemento…", "Copiando %d elementos…"))
	}
}

func (m *Model) trashSelected() {
	if !m.useTrash {
		m.deleteSelected()
		return
	}
	ok, failed := m.removeSelected(qml.Trash)
	if failed > 0 {
		m.message(fmt.Sprintf("No se pudo mover %d elemento(s) a la papelera", failed))
	} else if ok > 0 {
		m.message(plural(ok, "Movido a la papelera", "%d elementos movidos a la papelera"))
	}
}

func (m *Model) deleteSelected() {
	if _, failed := m.removeSelected(func(p string) bool { return os.RemoveAll(p) == nil }); failed > 0 {
		m.message(fmt.Sprintf("No se pudo eliminar %d elemento(s)", failed))
	}
}

func (m *Model) removeSelected(remove func(path string) bool) (ok, failed int) {
	for _, it := range m.selected() {
		if it.special { // Equipo, Carpeta personal, Papelera: no se borran
			continue
		}
		if remove(it.path) {
			m.f.renamed(it.file, "")
			ok++
		} else {
			failed++
		}
	}
	m.f.saved()
	m.reload()
	return
}

// rename devuelve "" si fue bien, o qué pasó.
func (m *Model) rename(row int, name string) string {
	if !m.valid(row) {
		return "" // el icono desapareció mientras se renombraba
	}
	it := m.items[row]
	name = strings.TrimSpace(name)
	if name == "" || name == it.name || it.special {
		return ""
	}
	if it.launcher {
		msg := renameLauncher(it.path, name)
		m.reload()
		return msg
	}
	dest := filepath.Join(m.folder, name)
	switch {
	case strings.Contains(name, "/") || name == "." || name == "..":
		return "El nombre no puede contener «/»"
	case lexists(dest):
		return fmt.Sprintf("Ya existe «%s»", name)
	case os.Rename(it.path, dest) != nil:
		return "No se pudo renombrar"
	}
	m.f.renamed(it.file, name)
	m.f.saved()
	it.file = name // conserva la selección
	m.rescan()
	return ""
}

// create crea algo con un nombre libre y lo selecciona. Devuelve su fila (para renombrarlo), o −1.
func (m *Model) create(name, failure string, make func(path string) error) int {
	name = freeName(m.folder, name)
	if make(filepath.Join(m.folder, name)) != nil {
		m.message(failure)
		return -1
	}
	m.rescan()
	row := slices.IndexFunc(m.items, func(it *item) bool { return it.file == name })
	m.selectRow(row, only)
	return row
}

func (m *Model) createLauncher(name, command, icon string, terminal bool) bool {
	name, command, icon = strings.TrimSpace(name), strings.TrimSpace(command), strings.TrimSpace(icon)
	if name == "" || command == "" {
		return false
	}
	if icon == "" {
		icon = "application-x-executable"
	}
	file := freeName(m.folder, strings.NewReplacer("/", "-", `\`, "-").Replace(name)+".desktop")
	text := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s\nExec=%s\nIcon=%s\nTerminal=%t\n", name, command, icon, terminal)
	err := os.WriteFile(filepath.Join(m.folder, file), []byte(text), 0o744)
	m.reload()
	return err == nil
}

func (m *Model) copySelected(cut bool) {
	for _, it := range m.items {
		it.cut = cut && it.selected && !it.special
	}
	m.show()
	if paths := m.selectedPaths(); len(paths) > 0 {
		qml.CopyFiles(paths, cut)
	}
}

// paste pega en esa carpeta, o en el escritorio con −1.
func (m *Model) paste(into int) {
	files, cut := qml.CopiedFiles()
	dest := m.folder
	if m.valid(into) && m.items[into].dir {
		dest = m.items[into].path
	}
	m.transfer(files, dest, cut, nil)
	if cut {
		qml.ClearClipboard()
		for _, it := range m.items {
			it.cut = false
		}
		m.show()
	}
}

// sameDisk dice si dos rutas están en el mismo disco.
func sameDisk(a, b string) bool {
	var x, y syscall.Stat_t
	return syscall.Stat(a, &x) == nil && syscall.Stat(b, &y) == nil && x.Dev == y.Dev
}

// dropUrls recibe archivos soltados desde otro programa. Como libfm: mover si es el mismo disco y copiar si no (Ctrl = copiar).
func (m *Model) dropUrls(uris []string, x, y float64, copy bool) {
	var files []string
	for _, s := range uris {
		if u, err := url.Parse(strings.TrimSpace(s)); err == nil && u.Scheme == "file" {
			files = append(files, filepath.Clean(u.Path))
		}
	}
	if len(files) == 0 {
		return
	}
	dest, at := m.folder, m.f.dropCell(x, y)
	if r := m.rowAt(x, y); r >= 0 {
		if m.isTrash(m.items[r]) {
			for _, f := range files {
				qml.Trash(f)
			}
			return
		}
		if m.items[r].dir {
			dest = m.items[r].path
		}
	}
	m.transfer(files, dest, !copy && sameDisk(files[0], dest), &at)
}

func (m *Model) isTrash(it *item) bool {
	return it.file == trashCan || it.special && it.file == "trash"
}

// isDropTarget: una carpeta o la papelera, que no esté entre lo que se arrastra.
func (m *Model) isDropTarget(row int) bool {
	return m.valid(row) && !m.items[row].selected && (m.items[row].dir || m.isTrash(m.items[row]))
}

func (m *Model) dropSelectionOn(row int) {
	if !m.isDropTarget(row) {
		return
	}
	if m.isTrash(m.items[row]) {
		m.trashSelected()
	} else {
		m.transfer(m.selectedPaths(), m.items[row].path, true, nil)
	}
}

func trashCount() int {
	l, _ := os.ReadDir(filepath.Join(trashDir(), "files"))
	return len(l)
}

func (m *Model) emptyTrash() {
	for _, d := range []string{"files", "info"} {
		l, _ := os.ReadDir(filepath.Join(trashDir(), d))
		for _, e := range l {
			os.RemoveAll(filepath.Join(trashDir(), d, e.Name()))
		}
	}
	m.f.trashChanged()
	m.message("Papelera vaciada")
}

func (m *Model) properties(row int) map[string]any {
	if !m.valid(row) {
		return map[string]any{}
	}
	it := m.items[row]
	out := map[string]any{"name": it.name, "fileName": it.file, "icon": it.icon, "mime": it.mime, "location": filepath.Dir(it.path), "target": ""}
	out["type"], _ = qml.MimeInfo(it.mime)
	st, err := os.Stat(it.path)
	if err != nil {
		return out
	}
	var accessed int64
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		accessed = int64(s.Atim.Sec)
		id := strconv.Itoa(int(s.Uid))
		out["owner"] = id
		if u, err := user.LookupId(id); err == nil {
			out["owner"] = u.Username
		}
	}
	out["size"], out["modified"], out["accessed"] = qml.Describe(st.Size(), st.ModTime().Unix(), accessed)
	if it.dir {
		l, _ := os.ReadDir(it.path)
		out["size"] = plural(len(l), "1 elemento", "%d elementos")
	}
	out["permissions"] = st.Mode().Perm().String()[1:]
	if l, err := os.Readlink(it.path); err == nil {
		if !filepath.IsAbs(l) {
			l = filepath.Join(filepath.Dir(it.path), l)
		}
		out["target"] = l
	} else if it.launcher {
		out["target"] = it.exec
	}
	return out
}
