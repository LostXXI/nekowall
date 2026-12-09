// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package workshop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// page es una página Workshop de mentira: guarda lo que le llega. loop hace de hilo principal.
type page struct {
	props map[string]any
	rows  []map[string]any
	emits []string
	loop  chan func()
}

func (p *page) Set(m map[string]any) {
	for k, v := range m {
		p.props[k] = v
	}
}
func (p *page) Emit(s string, a ...any) {
	p.emits = append(p.emits, fmt.Sprint(append([]any{s}, a...)...))
}
func (p *page) Clear()                       { p.rows = nil }
func (p *page) Append(rows []map[string]any) { p.rows = append(p.rows, rows...) }

// until atiende el hilo principal hasta que se cumpla algo.
func (p *page) until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	limit := time.After(5 * time.Second)
	for !ok() {
		select {
		case f := <-p.loop:
			f()
		case <-limit:
			t.Fatalf("no llegó: %s (%v, %v)", what, p.props, p.emits)
		}
	}
}

type server struct {
	sync.Mutex
	hits map[string]int
	fail int // cuántas respuestas fallan antes de funcionar
	code int
}

func (s *server) count(path string) int { s.Lock(); defer s.Unlock(); return s.hits[path] }

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Lock()
	key := r.URL.Path
	if p := r.URL.Query().Get("page"); p != "" {
		key = r.URL.Query().Get("q") + "#" + p
	}
	s.hits[key]++
	fail := s.fail > 0
	if fail {
		s.fail--
	}
	s.Unlock()
	if fail {
		w.WriteHeader(s.code)
		return
	}
	q := r.URL.Query()
	switch {
	case strings.HasPrefix(r.URL.Path, "/w/"):
		fmt.Fprint(w, `{"data":{"uploader":{"username":"ana"},"tags":[{"name":"miku","purity":"sfw"},{"name":"otra","purity":"sketchy"}]}}`)
	case r.URL.Path == "/search":
		if q.Get("purity") != "100" {
			w.WriteHeader(400)
			return
		}
		fmt.Fprintf(w, `{"data":[{"id":"%[1]sp%[2]s","purity":"sfw","path":"x","colors":["#fff"],"thumbs":{"large":"t"},"dimension_x":10,"file_size":5},
			{"id":"malo%[2]s","purity":"nsfw"},{"id":"../../x","purity":"sfw"}],"meta":{"current_page":%[2]s,"last_page":3,"total":70}}`, q.Get("q"), q.Get("page"))
	case r.URL.Path == "/f/vacio.png":
	default:
		w.Header().Set("Content-Length", "300000")
		w.Write(make([]byte, 300000))
	}
}

func setup(t *testing.T) (*Workshop, *page, *server) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	s := &server{hits: map[string]int{}, code: 503}
	ts := httptest.NewServer(s)
	t.Cleanup(ts.Close)
	p := &page{props: map[string]any{}, loop: make(chan func(), 100)}
	w := New(p, func(f func()) { p.loop <- f })
	w.api, w.retry = ts.URL, time.Millisecond
	return w, p, s
}

func (p *page) ids() string {
	var out []string
	for _, r := range p.rows {
		out = append(out, r["wp"].(map[string]any)["id"].(string))
	}
	return strings.Join(out, " ")
}

func TestSearchPagesAreFetchedAheadAndOnlySFW(t *testing.T) {
	w, p, s := setup(t)
	w.Search(" miku ", "popular", "000", "1920x1080")
	if p.props["loading"] != true {
		t.Fatal("no muestra que carga")
	}
	p.until(t, "página 1", func() bool { return p.ids() == "mikup1" })
	if p.props["total"] != 70 || p.props["loading"] != false || p.props["searched"] != true || p.props["count"] != 1 {
		t.Fatal(p.props)
	}
	p.until(t, "página 2 por adelantado", func() bool { return w.ahead[2] != nil && w.ahead[2].done })
	w.LoadMore() // ya está: aparece al momento
	if p.ids() != "mikup1 mikup2" {
		t.Fatal(p.ids())
	}
	w.LoadMore() // aún no ha llegado: se espera, sin pedirla dos veces
	w.LoadMore()
	p.until(t, "página 3", func() bool { return p.ids() == "mikup1 mikup2 mikup3" })
	w.LoadMore() // no hay más
	for _, k := range []string{"miku#1", "miku#2", "miku#3"} {
		if s.count(k) != 1 {
			t.Errorf("%s pedida %d veces", k, s.count(k))
		}
	}
	// Repetir la búsqueda no gasta red.
	w.Search("miku", "popular", "111", "1920x1080")
	if p.ids() != "mikup1" || s.count("miku#1") != 1 {
		t.Fatal(p.ids(), s.hits)
	}
}

func TestNewSearchDropsOldAnswers(t *testing.T) {
	w, p, _ := setup(t)
	w.Search("vieja", "popular", "111", "")
	w.Search("nueva", "popular", "111", "")
	p.until(t, "la nueva", func() bool { return p.ids() == "nuevap1" })
	time.Sleep(50 * time.Millisecond)
	for len(p.loop) > 0 {
		(<-p.loop)()
	}
	if p.ids() != "nuevap1" {
		t.Fatal(p.ids())
	}
}

func TestRetriesAndErrors(t *testing.T) {
	w, p, s := setup(t)
	s.fail = 5 // fallos pasajeros: ni se notan
	w.Search("a", "recent", "111", "")
	p.until(t, "tras reintentar", func() bool { return p.ids() == "ap1" })

	s.Lock()
	s.fail, s.code = 1000, 429 // demasiadas búsquedas: no insistir
	s.Unlock()
	w.Search("b", "popular", "111", "")
	p.until(t, "el aviso", func() bool { return strings.Contains(fmt.Sprint(p.props["error"]), "esperar un momento") })
	if s.count("b#1") != 1 || p.props["loading"] != false {
		t.Fatal(s.hits, p.props)
	}
	s.Lock()
	s.fail = 0
	s.Unlock()
	w.Search("b", "popular", "111", "")
	p.until(t, "al reintentar", func() bool { return p.ids() == "bp1" && p.props["error"] == "" })

	w.api = "http://127.0.0.1:1"
	w.Search("c", "popular", "111", "")
	p.until(t, "sin conexión", func() bool { return strings.Contains(fmt.Sprint(p.props["error"]), "Sin conexión") })
}

func TestDownloads(t *testing.T) {
	w, p, _ := setup(t)
	old := allowedHost
	defer func() { allowedHost = old }()
	if u, _ := url.Parse("https://malwallhaven.cc/x.jpg"); old(u) {
		t.Fatal("acepta un dominio parecido")
	}
	if u, _ := url.Parse("https://w.wallhaven.cc/full/1p/wallhaven-1p.jpg"); !old(u) {
		t.Fatal("no acepta el suyo")
	}
	w.Download("abc123", "https://otro.sitio/x.png", false)
	if len(p.emits) != 1 || !strings.Contains(p.emits[0], "no válido") {
		t.Fatal(p.emits)
	}
	allowedHost = func(*url.URL) bool { return true }
	dir := filepath.Join(t.TempDir(), "nekowallpapers")
	w.SetFolder(dir)
	w.Download("../fuera", w.api+"/f/x.png", false) // un id imposible no hace nada
	w.Download("abc123", w.api+"/f/x.png", true)
	w.Download("abc123", w.api+"/f/x.png", true) // ya se está descargando
	p.until(t, "la descarga", func() bool { return len(p.emits) == 2 })
	dest := filepath.Join(dir, "wallhaven-abc123.png")
	if st, err := os.Stat(dest); err != nil || st.Size() != 300000 || !strings.HasPrefix(p.emits[1], "downloadFinished") || !strings.HasSuffix(p.emits[1], "true") {
		t.Fatal(err, p.emits)
	}
	w.Download("vacio1", w.api+"/f/vacio.png", false)
	p.until(t, "el error", func() bool { return len(p.emits) == 3 })
	files, _ := os.ReadDir(dir)
	if !strings.Contains(p.emits[2], "vacío") || len(files) != 1 || len(w.progress) != 0 {
		t.Fatal(p.emits, files)
	}
	// Lo que ya está en la biblioteca (también una copia ajustada) no se descarga otra vez.
	w.SetLibraryPaths([]string{"/a/wallhaven-abc123 (1920x1080).jpg", "/a/otro.png"})
	w.Download("abc123", w.api+"/f/x.png", false)
	if len(p.emits) != 4 || !strings.Contains(p.emits[3], "(1920x1080).jpg") || w.FileFor("abc123") == "" {
		t.Fatal(p.emits)
	}
	w.FetchTags("abc123")
	p.until(t, "las etiquetas", func() bool { return len(p.emits) == 5 })
	if !strings.Contains(p.emits[4], "[miku]") || !strings.Contains(p.emits[4], "ana") {
		t.Fatal(p.emits[4])
	}
}

func TestDailyCleanup(t *testing.T) {
	day := func(h, m int) time.Time { return time.Date(2026, 12, 3, h, m, 0, 0, time.Local) }
	if !lastMark(day(23, 59)).Equal(day(23, 59)) || !lastMark(day(12, 0)).Equal(day(23, 59).AddDate(0, 0, -1)) {
		t.Fatal("lastMark")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	thumb, search := filepath.Join(ThumbsDir(), "data8/a/x.d"), filepath.Join(searchesDir(), "x.json")
	write := func() {
		for _, f := range []string{thumb, search} {
			os.MkdirAll(filepath.Dir(f), 0o755)
			os.WriteFile(f, []byte("x"), 0o644)
		}
	}
	exists := func(f string) bool { _, err := os.Stat(f); return err == nil }
	p := &page{props: map[string]any{}, loop: make(chan func(), 10)}
	write()
	New(p, func(f func()) { p.loop <- f }) // primera vez: limpia
	if exists(thumb) || exists(search) || !exists(filepath.Dir(thumb)) {
		t.Fatal("no limpió")
	}
	write()
	New(p, func(f func()) { p.loop <- f }) // el mismo día: no
	if !exists(thumb) || !exists(search) {
		t.Fatal("limpió dos veces el mismo día")
	}
}
