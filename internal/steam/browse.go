// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package steam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/sys"
)

// Buscar en el Workshop de Wallpaper Engine sin clave de la API: se lee la página pública del Workshop
// (steamcommunity.com/workshop/browse), la misma que se ve en el navegador. Esa página trae los resultados en un bloque
// JSON (los datos con los que la dibuja React), así que no hace falta interpretar el HTML. Si Valve la cambia, Browse
// devuelve ErrPageChanged en vez de resultados raros.
//
// Solo Wallpaper Engine: la aplicación va fija en la dirección y se descarta cualquier resultado de otra. Tampoco se
// muestran los ajustes (Preset), los recursos (Asset), los fondos web ni los programas.

// Query es una búsqueda.
type Query struct {
	Text       string   // texto a buscar ("" = todo)
	Sort       string   // trend (populares de la semana) | mostrecent | totaluniquesubscribers | toprated
	Type       string   // video | scene
	Genres     []string // etiquetas de género de Steam: Anime, Landscape… (todas a la vez)
	Resolution string   // etiqueta de resolución («1920 x 1080»), "" = cualquiera
	Page       int      // desde 1
}

// Results es una página de resultados.
type Results struct {
	Items []Item `json:"items"`
	Page  int    `json:"page"`
	Pages int    `json:"pages"` // Steam no deja pasar de la 1000
	Total int    `json:"total"`
}

// ErrPageChanged: la página del Workshop ya no trae los datos donde se esperaban.
var ErrPageChanged = errors.New("Steam cambió su página del Workshop y WLSelector ya no sabe leerla: hace falta actualizar WLSelector")

var (
	sorts      = []string{"trend", "mostrecent", "totaluniquesubscribers", "toprated"}
	Genres     = []string{"Abstract", "Animal", "Anime", "Cartoon", "CGI", "Cyberpunk", "Fantasy", "Game", "Girls", "Guys", "Landscape", "Medieval", "Memes", "MMD", "Music", "Nature", "Pixel art", "Relaxing", "Retro", "Sci-Fi", "Sports", "Technology", "Television", "Vehicle"}
	ssrData    = regexp.MustCompile(`(?s)<script[^>]*\bid="valve-ssr-data"[^>]*>(.*?)</script>`)
	browseBase = "https://steamcommunity.com/workshop/browse/"
)

// URL es la dirección de la página del Workshop para esa búsqueda.
func (q Query) URL(adult bool) string {
	sort := q.Sort
	if !slices.Contains(sorts, sort) {
		sort = "trend"
	}
	if q.Text != "" && sort == "trend" {
		sort = "textsearch" // con texto, «populares» es «lo que más se parece»
	}
	page := max(1, min(q.Page, 1000))
	v := url.Values{"appid": {AppID}, "section": {"readytouseitems"}, "browsesort": {sort}, "actualsort": {sort},
		"p": {strconv.Itoa(page)}}
	if sort == "trend" {
		v.Set("days", "7")
	}
	if q.Text != "" {
		v.Set("searchtext", q.Text)
	}
	tags := []string{map[string]string{"scene": "Scene"}[q.Type]}
	if tags[0] == "" {
		tags[0] = "Video"
	}
	if !adult {
		tags = append(tags, "Everyone")
	}
	for _, g := range q.Genres {
		if slices.Contains(Genres, g) {
			tags = append(tags, g)
		}
	}
	if q.Resolution != "" && resolutionTag.MatchString(q.Resolution) {
		tags = append(tags, q.Resolution)
	}
	v["requiredtags[]"] = tags
	return browseBase + "?" + v.Encode()
}

var resolutionTag = regexp.MustCompile(`^\d{3,5} x \d{3,5}$`)

// Browse busca en el Workshop de Wallpaper Engine.
func Browse(q Query) (Results, error) {
	adult := AdultAllowed()
	body, err := fetch(q.URL(adult), 12<<20)
	if err != nil {
		return Results{}, err
	}
	r, err := parseBrowse(body, adult)
	if r.Page == 0 {
		r.Page = max(1, q.Page)
	}
	return r, err
}

// fetch descarga una página de Steam.
func fetch(u string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "WLSelector/0.1")
	req.Header.Set("Accept-Language", "en")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("no se pudo contactar con Steam: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Steam respondió con un error %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, limit))
}

// rawItem es un fondo tal como viene en la página del Workshop.
type rawItem struct {
	ID      string `json:"publishedfileid"`
	App     int    `json:"consumer_appid"`
	Title   string `json:"title"`
	Preview string `json:"preview_url"`
	Size    string `json:"file_size"`
	Banned  bool   `json:"banned"`
	Subs    int    `json:"lifetime_subscriptions"`
	Stars   int    `json:"star_rating"`
	Tags    []struct {
		Tag string `json:"tag"`
	} `json:"tags"`
}

func parseBrowse(page []byte, adult bool) (Results, error) {
	m := ssrData.FindSubmatch(page)
	if m == nil {
		return Results{}, ErrPageChanged
	}
	var ssr struct {
		RenderContext struct {
			QueryData string `json:"queryData"`
		} `json:"renderContext"`
	}
	if json.Unmarshal(m[1], &ssr) != nil || ssr.RenderContext.QueryData == "" {
		return Results{}, ErrPageChanged
	}
	var qd struct {
		Queries []struct {
			Key   []json.RawMessage `json:"queryKey"`
			State struct {
				Data json.RawMessage `json:"data"`
			} `json:"state"`
		} `json:"queries"`
	}
	if json.Unmarshal([]byte(ssr.RenderContext.QueryData), &qd) != nil {
		return Results{}, ErrPageChanged
	}
	for _, q := range qd.Queries {
		if len(q.Key) == 0 || string(q.Key[0]) != `"workshop_browse"` {
			continue
		}
		var data struct {
			Result  int       `json:"eresult"`
			Page    int       `json:"current_page"`
			Pages   int       `json:"total_pages"`
			Total   int       `json:"total_count"`
			Results []rawItem `json:"results"`
		}
		if json.Unmarshal(q.State.Data, &data) != nil {
			return Results{}, ErrPageChanged
		}
		if data.Result != 0 && data.Result != 1 {
			return Results{}, fmt.Errorf("Steam no pudo hacer la búsqueda (código %d)", data.Result)
		}
		r := Results{Page: data.Page, Pages: data.Pages, Total: data.Total, Items: []Item{}}
		for _, raw := range data.Results {
			if strconv.Itoa(raw.App) != AppID || raw.Banned { // solo Wallpaper Engine
				continue
			}
			it := Item{ID: raw.ID, Title: strings.TrimSpace(raw.Title), Preview: raw.Preview, Subscriptions: raw.Subs, Stars: raw.Stars}
			it.Size, _ = strconv.ParseInt(raw.Size, 10, 64)
			tags := make([]string, len(raw.Tags))
			for i, t := range raw.Tags {
				tags[i] = t.Tag
			}
			if it.readTags(tags) {
				continue // ajuste o recurso: no es un fondo
			}
			if it.Adult && !adult {
				continue
			}
			it.check(adult)
			it.fill()
			r.Items = append(r.Items, it)
		}
		return r, nil
	}
	return Results{}, ErrPageChanged
}

// readTags saca de las etiquetas el tipo, la clasificación, la resolución y los géneros. notWallpaper: es un ajuste o un
// recurso para otros fondos.
func (it *Item) readTags(tags []string) (notWallpaper bool) {
	it.Genres = nil
	for _, t := range tags {
		tag := strings.TrimSpace(t)
		switch low := strings.ToLower(tag); {
		case low == "video" || low == "scene" || low == "web" || low == "application" || low == "preset":
			it.Type = low
		case low == "everyone" || low == "questionable" || low == "mature":
			it.Rating = tag
		case low == "asset":
			notWallpaper = true
		case slices.Contains(Genres, tag):
			it.Genres = append(it.Genres, tag)
		default:
			if w, h, ok := strings.Cut(tag, " x "); ok {
				if _, w2, ok := strings.Cut(w, " "); ok { // «Ultrawide 3440 x 1440»
					w = w2
				}
				it.Width, _ = strconv.Atoi(w)
				it.Height, _ = strconv.Atoi(h)
			}
		}
	}
	it.Adult = it.Rating == "Questionable" || it.Rating == "Mature"
	return notWallpaper || it.Type == "preset"
}

// fill completa la dirección del fondo y su miniatura pequeña: Steam la reduce a 480×480 (~35 KB en vez de ~500 KB).
// letterbox=false: sin relleno negro (las pequeñas se quedan como están). Los GIF no los reduce: van tal cual.
func (it *Item) fill() {
	it.URL = "https://steamcommunity.com/sharedfiles/filedetails/?id=" + it.ID
	it.Thumb = it.Preview
	if strings.HasPrefix(it.Preview, "https://images.steamusercontent.com/") && !strings.Contains(it.Preview, "?") {
		it.Thumb = it.Preview + "?imw=480&imh=480&ima=fit&impolicy=Letterbox&imcolor=%23000000&letterbox=false"
	}
}

// ── Mis suscripciones ───────────────────────────────────────────────────────

// Subscribed son los fondos que SteamCMD ya tiene en el equipo: al instalar Wallpaper Engine con tu cuenta, SteamCMD
// baja también los fondos a los que estás suscrito. Se piden sus datos a Steam (de 100 en 100).
func Subscribed() ([]Item, error) {
	ids := localItems()
	if len(ids) == 0 {
		return []Item{}, nil
	}
	adult := AdultAllowed()
	out := []Item{}
	for start := 0; start < len(ids); start += 100 {
		items, err := DetailsMany(ids[start:min(start+100, len(ids))])
		if err != nil {
			return out, err
		}
		for _, it := range items {
			if it.Adult && !adult {
				continue
			}
			it.Local = true
			out = append(out, it)
		}
	}
	return out, nil
}

// localItems son los números de los fondos que hay en la carpeta de SteamCMD (del más nuevo al más antiguo).
func localItems() []string {
	ents, _ := os.ReadDir(ContentDir())
	type entry struct {
		id string
		t  time.Time
	}
	var list []entry
	for _, e := range ents {
		if _, err := strconv.ParseUint(e.Name(), 10, 64); err != nil || !e.IsDir() {
			continue
		}
		if i, err := e.Info(); err == nil {
			list = append(list, entry{e.Name(), i.ModTime()})
		}
	}
	slices.SortFunc(list, func(a, b entry) int { return b.t.Compare(a.t) })
	ids := make([]string, len(list))
	for i, e := range list {
		ids[i] = e.id
	}
	return ids
}

// LocalDir es la carpeta del fondo si SteamCMD ya lo tiene ("" si no).
func LocalDir(id string) string {
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		return ""
	}
	if d := filepath.Join(ContentDir(), id); sys.IsFile(filepath.Join(d, "project.json")) {
		return d
	}
	return ""
}

// ── Qué fondos de Steam ya están en la biblioteca ───────────────────────────

func downloadsFile() string { return filepath.Join(sys.DataDir(), "steam-descargas") }

// Remember apunta que el fondo id quedó en path.
func Remember(id, path string) {
	st := sys.ReadState(downloadsFile())
	st[id] = path
	os.MkdirAll(filepath.Dir(downloadsFile()), 0o755)
	st.Write(downloadsFile())
}

// Downloaded son los fondos de Steam descargados (id → archivo) que todavía existen.
func Downloaded() map[string]string {
	out := map[string]string{}
	for id, path := range sys.ReadState(downloadsFile()) {
		if sys.IsFile(path) {
			out[id] = path
		}
	}
	return out
}
