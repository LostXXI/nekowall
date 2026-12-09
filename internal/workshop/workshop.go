// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package workshop busca y descarga fondos de Wallhaven (wallhaven.cc, API pública sin clave).
//
//   - Siempre contenido apto (purity=100, SFW): no hay opción para cambiarlo.
//   - Las descargas van a la carpeta propia (Imágenes/WLSelector) como «wallhaven-<id>.<ext>»; como esa carpeta está
//     vigilada, aparecen solas en la biblioteca.
//   - No se conecta a nada hasta que el usuario abre la página Workshop.
package workshop

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/sys"
)

// UI es la página Workshop. Se usa solo desde el hilo principal.
type UI interface {
	Set(props map[string]any)
	Emit(signal string, args ...any)
	// Clear vacía la rejilla (búsqueda nueva) y Append añade filas al final: la rejilla se queda donde estaba.
	Clear()
	Append(rows []map[string]any)
}

// Workshop es el estado de la búsqueda y las descargas. Solo se toca desde el hilo principal.
type Workshop struct {
	ui   UI
	post func(func()) // ejecuta en el hilo principal
	api  string
	// retry es la espera entre reintentos: Wallhaven a veces responde 502/503 un rato, y cuando falla, falla rápido.
	retry time.Duration

	folder     string
	downloaded map[string]string // id → ruta en la biblioteca
	progress   map[string]int

	q                     query
	page, lastPage, count int
	generation            int // descarta respuestas de búsquedas anteriores
	// La página siguiente a la que se ve se pide por adelantado, para que al bajar ya esté.
	ahead map[int]*fetch
}

// fetch es una página pedida.
type fetch struct {
	data   []byte
	err    error
	done   bool
	wanted bool // el usuario ya llegó a ella: mostrarla al llegar
}

func New(ui UI, post func(func())) *Workshop {
	w := &Workshop{ui: ui, post: post, api: "https://wallhaven.cc/api/v1", retry: 500 * time.Millisecond, progress: map[string]int{}, ahead: map[int]*fetch{}}
	w.cleanup()
	return w
}

// ── Búsquedas ───────────────────────────────────────────────────────────────

// query es lo que se busca. sorting: popular, recent, toplist o random.
type query struct{ text, sorting, categories, atLeast, seed string }

func (q query) url(api string, page int) string {
	v := url.Values{"categories": {q.categories}, "purity": {"100"}, "page": {strconv.Itoa(page)}} // solo SFW, siempre
	if q.text != "" {
		v.Set("q", q.text)
	}
	if q.atLeast != "" {
		v.Set("atleast", q.atLeast)
	}
	switch q.sorting {
	case "recent":
		v.Set("sorting", "date_added")
	case "toplist":
		v.Set("sorting", "toplist")
		v.Set("topRange", "1M")
	case "random":
		v.Set("sorting", "random")
		if q.seed != "" {
			v.Set("seed", q.seed) // mismas páginas al seguir bajando
		}
	default:
		v.Set("sorting", "relevance")
		if q.text == "" {
			v.Set("sorting", "favorites")
		}
	}
	return api + "/search?" + v.Encode()
}

// Search empieza una búsqueda nueva. categories: "111" (general, anime, personas). atLeast: "1920x1080" o "".
func (w *Workshop) Search(text, sorting, categories, atLeast string) {
	if categories == "000" {
		categories = "111"
	}
	w.q = query{strings.TrimSpace(text), sorting, categories, atLeast, ""}
	w.page, w.lastPage, w.count = 0, 0, 0
	w.ahead = map[int]*fetch{}
	w.generation++
	w.ui.Clear()
	w.ui.Set(map[string]any{"searched": false, "total": 0, "count": 0, "error": "", "loading": false})
	w.show(1)
}

// LoadMore muestra la página siguiente, si la hay y no se está cargando ya.
func (w *Workshop) LoadMore() {
	if f := w.ahead[w.page+1]; w.page < w.lastPage && (f == nil || !f.wanted) {
		w.show(w.page + 1)
	}
}

// show pone una página en la rejilla: si ya llegó, al momento; si no, en cuanto llegue.
func (w *Workshop) show(page int) {
	w.request(page)
	f := w.ahead[page]
	f.wanted = true
	if f.done {
		w.arrived(page)
		return
	}
	w.ui.Set(map[string]any{"loading": true, "error": ""})
}

// request pide una página si no se ha pedido ya. Primero mira en las búsquedas guardadas.
func (w *Workshop) request(page int) {
	if w.ahead[page] != nil {
		return
	}
	f := &fetch{}
	w.ahead[page] = f
	gen, address, cache := w.generation, w.q.url(w.api, page), w.q.cacheFile(w.api, page)
	if f.data = readCache(cache, w.q.sorting == "recent"); f.data != nil {
		f.done = true
		return
	}
	go func() {
		data, err := get(address, 8, w.retry)
		if err == nil && cache != "" {
			sys.WriteAtomic(cache, string(data)) // se guarda aunque ya se busque otra cosa: sirve si vuelve a ella
		}
		w.post(func() {
			if gen != w.generation {
				return
			}
			f.data, f.err, f.done = data, err, true
			if f.wanted {
				w.arrived(page)
			} else if err != nil {
				delete(w.ahead, page) // se pidió por adelantado: se volverá a pedir al llegar a ella
			}
		})
	}()
}

// arrived muestra una página que el usuario está esperando.
func (w *Workshop) arrived(page int) {
	f := w.ahead[page]
	delete(w.ahead, page)
	if f.err != nil {
		w.ui.Set(map[string]any{"loading": false, "error": errorText(f.err)})
		return
	}
	root, _ := jsonv.Parse(f.data)
	meta := root.Get("meta")
	rows := parseResults(root.Get("data"))
	w.page = int(meta.Get("current_page").NumOr(float64(page)))
	w.lastPage = int(meta.Get("last_page").NumOr(float64(w.page)))
	w.count += len(rows)
	if s, ok := meta.Get("seed").Str(); ok {
		w.q.seed = s
	}
	w.ui.Append(rows)
	w.ui.Set(map[string]any{"searched": true, "total": meta.Get("total").Int(), "count": w.count})
	if w.page < w.lastPage {
		w.request(w.page + 1) // la siguiente, por adelantado
	}
	w.ui.Set(map[string]any{"loading": false})
}

// parseResults deja solo lo que usa la página. Cada fila tiene un valor, «wp».
func parseResults(data jsonv.V) []map[string]any {
	var rows []map[string]any
	for _, o := range data.List() {
		id := o.Get("id").StrOr("")
		if o.Get("purity").StrOr("") != "sfw" || !validID.MatchString(id) {
			continue // por si acaso: nunca mostrar otra cosa
		}
		colors := []any{}
		for _, c := range o.Get("colors").List() {
			colors = append(colors, c.StrOr(""))
		}
		rows = append(rows, map[string]any{"wp": map[string]any{
			"id": id, "url": o.Get("url").StrOr(""), "full": o.Get("path").StrOr(""), "thumb": o.Get("thumbs", "large").StrOr(""),
			"width": o.Get("dimension_x").Int(), "height": o.Get("dimension_y").Int(), "resolution": o.Get("resolution").StrOr(""),
			"size": o.Get("file_size").NumOr(0), "type": o.Get("file_type").StrOr(""), "category": o.Get("category").StrOr(""),
			"favorites": o.Get("favorites").Int(), "source": o.Get("source").StrOr(""), "colors": colors,
		}})
	}
	return rows
}

// FetchTags pide las etiquetas y el autor. Son un extra: si falla, el panel funciona igual.
func (w *Workshop) FetchTags(id string) {
	if !validID.MatchString(id) {
		return
	}
	address := w.api + "/w/" + id
	go func() {
		data, err := get(address, 5, w.retry)
		if err != nil {
			return
		}
		d, _ := jsonv.Parse(data)
		d = d.Get("data")
		tags := []any{}
		for _, t := range d.Get("tags").List() {
			if t.Get("purity").StrOr("") == "sfw" {
				tags = append(tags, t.Get("name").StrOr(""))
			}
		}
		w.post(func() { w.ui.Emit("tagsReady", id, tags, d.Get("uploader", "username").StrOr("")) })
	}()
}

// ── Red ─────────────────────────────────────────────────────────────────────

// statusError es una respuesta HTTP que no es 200.
type statusError int

func (e statusError) Error() string { return fmt.Sprintf("error %d", int(e)) }

const idleTimeout = 30 * time.Second

// open hace la petición. Se corta si pasan 30 s sin recibir nada; hay que llamar a close al terminar.
func open(address string) (body io.Reader, size int64, close func(), err error) {
	ctx, cancel := context.WithCancel(context.Background())
	idle := time.AfterFunc(idleTimeout, cancel)
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		cancel()
		return nil, 0, nil, err
	}
	req.Header.Set("User-Agent", "WLSelector/0.1")
	res, err := http.DefaultClient.Do(req)
	if err == nil && res.StatusCode != http.StatusOK {
		res.Body.Close()
		err = statusError(res.StatusCode)
	}
	if err != nil {
		if !idle.Stop() {
			err = context.DeadlineExceeded
		}
		cancel()
		return nil, 0, nil, err
	}
	return &idleReader{res.Body, idle}, res.ContentLength, func() { idle.Stop(); res.Body.Close(); cancel() }, nil
}

// idleReader aplaza el corte cada vez que llega algo.
type idleReader struct {
	r    io.Reader
	idle *time.Timer
}

func (r *idleReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		r.idle.Reset(idleTimeout)
	}
	if errors.Is(err, context.Canceled) {
		err = context.DeadlineExceeded
	}
	return n, err
}

// get descarga algo pequeño, reintentando los fallos pasajeros.
func get(address string, attempts int, wait time.Duration) ([]byte, error) {
	for n := 1; ; n++ {
		body, _, done, err := open(address)
		if err == nil {
			var data []byte
			data, err = io.ReadAll(body)
			done()
			if err == nil {
				return data, nil
			}
		}
		if n >= attempts || !temporary(err) {
			return nil, err
		}
		time.Sleep(wait)
	}
}

func temporary(err error) bool {
	var s statusError
	if errors.As(err, &s) {
		return s == 500 || s == 502 || s == 503 || s == 504
	}
	var d *net.DNSError
	var o *net.OpError
	if errors.As(err, &d) || errors.As(err, &o) && o.Op == "dial" {
		return false // sin conexión: decirlo ya
	}
	return true
}

func errorText(err error) string {
	var s statusError
	var d *net.DNSError
	var o *net.OpError
	switch {
	case errors.As(err, &s) && s == 429:
		return "Wallhaven pide esperar un momento (demasiadas búsquedas seguidas). Prueba en un minuto."
	case errors.As(err, &s) && s >= 500:
		return fmt.Sprintf("Wallhaven no responde ahora mismo (%v). Prueba más tarde.", s)
	case errors.Is(err, context.DeadlineExceeded):
		return "Wallhaven tardó demasiado en responder."
	case errors.As(err, &d), errors.As(err, &o):
		return "Sin conexión con Wallhaven. Revisa tu internet."
	}
	return err.Error()
}

// ── Descargas ───────────────────────────────────────────────────────────────

// validID: el nombre del archivo sale de la respuesta y no debe poder escribir fuera de la carpeta.
var validID = regexp.MustCompile(`^[A-Za-z0-9]{1,16}$`)

var fileID = regexp.MustCompile(`^wallhaven-([A-Za-z0-9]{1,16})(?:[^A-Za-z0-9]|$)`)

// idOfPath: «…/wallhaven-1pqgxg (1920x1080).jpg» → «1pqgxg».
func idOfPath(path string) string {
	if m := fileID.FindStringSubmatch(filepath.Base(path)); m != nil {
		return m[1]
	}
	return ""
}

// SetFolder es la carpeta de las descargas.
func (w *Workshop) SetFolder(dir string) { w.folder = dir }

// SetLibraryPaths: un fondo cuenta como «Descargado» solo si está en la biblioteca (si el usuario lo eliminó, se puede
// volver a descargar aunque quede el archivo).
func (w *Workshop) SetLibraryPaths(paths []string) {
	w.downloaded = map[string]string{}
	ids := []any{}
	for _, p := range paths {
		// Si hay varios (original y copia ajustada), vale el primero.
		if id := idOfPath(p); id != "" && w.downloaded[id] == "" {
			w.downloaded[id] = p
			ids = append(ids, id)
		}
	}
	w.ui.Set(map[string]any{"downloaded": ids})
}

// FileFor es la ruta en la biblioteca de un fondo de Wallhaven, o "".
func (w *Workshop) FileFor(id string) string { return w.downloaded[id] }

func (w *Workshop) setProgress(id string, pct int) {
	if pct < 0 {
		delete(w.progress, id)
	} else {
		w.progress[id] = pct
	}
	w.ui.Set(map[string]any{"progress": w.progress})
}

var allowedHost = func(u *url.URL) bool {
	return u.Scheme == "https" && (u.Host == "wallhaven.cc" || strings.HasSuffix(u.Host, ".wallhaven.cc"))
}

// Download descarga un fondo a la carpeta. applyAfter se devuelve al terminar, para que la página lo aplique.
func (w *Workshop) Download(id, address string, applyAfter bool) {
	if _, busy := w.progress[id]; busy || !validID.MatchString(id) {
		return
	}
	fail := func(msg string) { w.ui.Emit("downloadFailed", id, msg) }
	u, err := url.Parse(address)
	if err != nil || !allowedHost(u) {
		fail("enlace de descarga no válido")
		return
	}
	if w.folder == "" || os.MkdirAll(w.folder, 0o755) != nil {
		fail("no encuentro tu carpeta de fondos")
		return
	}
	if p := w.FileFor(id); p != "" { // ya está en la biblioteca: no se descarga dos veces
		w.ui.Emit("downloadFinished", id, p, applyAfter)
		return
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(u.Path), "."))
	if ext != "png" && ext != "jpeg" {
		ext = "jpg"
	}
	dest := filepath.Join(w.folder, "wallhaven-"+id+"."+ext)
	w.setProgress(id, 0)
	go func() {
		err := fetchFile(address, dest, func(pct int) { w.post(func() { w.setProgress(id, pct) }) })
		w.post(func() {
			w.setProgress(id, -1)
			if err != nil {
				fail(errorText(err))
			} else {
				w.ui.Emit("downloadFinished", id, dest, applyAfter)
			}
		})
	}()
}

// fetchFile descarga a un archivo oculto (la revisión de carpetas se salta los que empiezan por «.») y al final lo renombra.
func fetchFile(address, dest string, progress func(pct int)) error {
	body, size, done, err := open(address)
	if err != nil {
		return err
	}
	defer done()
	part := filepath.Join(filepath.Dir(dest), "."+filepath.Base(dest)+".part")
	f, err := os.Create(part)
	if err != nil {
		return fmt.Errorf("no se puede escribir en %s", filepath.Dir(dest))
	}
	defer os.Remove(part) // si llegó a su sitio, ya no existe
	last, got := 0, int64(0)
	buf := make([]byte, 64<<10)
	for {
		n, rerr := body.Read(buf)
		if n > 0 {
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return err
			}
			got += int64(n)
			if size > 0 && int(got*100/size) != last {
				last = int(got * 100 / size)
				progress(last)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if got == 0 {
		return errors.New("el archivo llegó vacío")
	}
	return os.Rename(part, dest)
}

// ── Caché ───────────────────────────────────────────────────────────────────
// Cada página de resultados se guarda en ~/.cache/wlselector/busquedas: repetir una búsqueda del día es instantáneo y no gasta
// red. «Recientes» caduca a los 15 min (cambia a menudo); «Aleatorio» no se guarda.

// ThumbsDir es donde Qt guarda las miniaturas: volver a ver una búsqueda no gasta red ni el límite de Wallhaven.
func ThumbsDir() string { return filepath.Join(sys.CacheDir(), "workshop") }

func searchesDir() string { return filepath.Join(sys.CacheDir(), "busquedas") }

// cacheFile es dónde se guarda una página, o "" si no se guarda.
func (q query) cacheFile(api string, page int) string {
	if q.sorting == "random" {
		return ""
	}
	return filepath.Join(searchesDir(), fmt.Sprintf("%x", sha1.Sum([]byte(q.url(api, page))))[:20]+".json")
}

func readCache(file string, expires bool) []byte {
	st, err := os.Stat(file)
	if err != nil || st.Size() == 0 || expires && time.Since(st.ModTime()) > 15*time.Minute {
		return nil
	}
	b, _ := os.ReadFile(file)
	return b
}

// lastMark es la última limpieza que tocaba hacer: cada día a las 23:59.
func lastMark(now time.Time) time.Time {
	mark := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 0, 0, now.Location())
	if now.Before(mark) {
		mark = mark.AddDate(0, 0, -1)
	}
	return mark
}

// cleanup borra cada día a las 23:59 las búsquedas y miniaturas guardadas. Si WLSelector estaba cerrado a esa hora, al
// abrirlo. Las descargas no se tocan nunca.
func (w *Workshop) cleanup() {
	stamp := filepath.Join(sys.CacheDir(), "workshop-limpieza")
	now := time.Now()
	last, err := time.ParseInLocation("2006-01-02T15:04:05", strings.TrimSpace(sys.ReadText(stamp)), time.Local)
	if err != nil || last.Before(lastMark(now)) {
		os.RemoveAll(searchesDir())
		// Solo los archivos: Qt puede estar usando las carpetas.
		filepath.WalkDir(ThumbsDir(), func(p string, e os.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() {
				os.Remove(p)
			}
			return nil
		})
		w.ahead = map[int]*fetch{}
		sys.WriteAtomic(stamp, now.Format("2006-01-02T15:04:05"))
	}
	next := lastMark(now).AddDate(0, 0, 1).Sub(now) + time.Second
	time.AfterFunc(next, func() { w.post(w.cleanup) })
}
