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

// Item son los datos públicos de un fondo del Workshop (no hace falta iniciar sesión para verlos).
type Item struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Preview    string `json:"preview"`    // imagen o GIF de vista previa
	Size       int64  `json:"size"`       // bytes
	Type       string `json:"type"`       // video, scene, web, application… ("" si no lo dice)
	Rating     string `json:"rating"`     // Everyone, Questionable o Mature
	Width      int    `json:"width"`      // de la etiqueta de resolución («3840 x 2160»), 0 si no la tiene
	Height     int    `json:"height"`     //
	Compatible bool   `json:"compatible"` // WLSelector puede usarlo ya
	Adult      bool   `json:"adult"`      // Questionable o Mature
	Reason     string `json:"reason"`     // por qué no se puede descargar ("" si se puede)

	URL           string   `json:"url"`           // página del fondo en Steam
	Thumb         string   `json:"thumb"`         // miniatura pequeña
	Genres        []string `json:"genres"`        // Anime, Landscape…
	Subscriptions int      `json:"subscriptions"` // suscripciones en total
	Stars         int      `json:"stars"`         // valoración, 0-5
	Local         bool     `json:"local"`         // SteamCMD ya lo tiene en el equipo (suscripción)
	App           string   `json:"-"`             // aplicación de Steam (siempre Wallpaper Engine, salvo para avisar)
}

var idRe = regexp.MustCompile(`^https?://(?:www\.)?steamcommunity\.com/(?:sharedfiles|workshop)/filedetails/?\?(?:.*&)?id=(\d+)`)

// IDFromURL saca el número del fondo de un enlace del Workshop («…/sharedfiles/filedetails/?id=2953286455») o de un
// número suelto. ok = false si no es un enlace del Workshop.
func IDFromURL(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if m := idRe.FindStringSubmatch(s); m != nil {
		return m[1], true
	}
	if s != "" && strings.Trim(s, "0123456789") == "" && len(s) <= 20 {
		return s, true
	}
	return "", false
}

// PageURL es la página de un fondo del Workshop: en el cliente de Steam si está instalado (allí «Suscribirse» usa la
// sesión que ya tiene abierta), si no en el navegador. WLSelector no se suscribe por su cuenta: necesitaría la sesión web
// del usuario.
func PageURL(id string, client bool) string {
	if client {
		return "steam://url/CommunityFilePage/" + id
	}
	return "https://steamcommunity.com/sharedfiles/filedetails/?id=" + id
}

// HasClient dice si hay un cliente de Steam que abra los enlaces steam:// (normal o Flatpak: los dos registran el
// esquema al instalarse).
func HasClient() bool {
	return strings.TrimSpace(sys.Output("xdg-mime", "query", "default", "x-scheme-handler/steam")) != ""
}

const detailsURL = "https://api.steampowered.com/ISteamRemoteStorage/GetPublishedFileDetails/v1/"

// Details consulta los datos públicos de un fondo.
func Details(id string) (Item, error) {
	items, err := DetailsMany([]string{id})
	if err != nil {
		return Item{}, err
	}
	if len(items) == 0 || items[0].ID != id {
		return Item{}, errors.New("ese fondo no existe o no es público")
	}
	if items[0].App != AppID {
		return Item{}, errors.New("ese enlace no es de un fondo de Wallpaper Engine: WLSelector solo usa el Workshop de Wallpaper Engine")
	}
	return items[0], nil
}

// DetailsMany consulta varios fondos a la vez (hasta 100). Devuelve los que existen, en el mismo orden. Los de otras
// aplicaciones se descartan, salvo si se pide uno solo (para que Details explique el error).
func DetailsMany(ids []string) ([]Item, error) {
	form := url.Values{"itemcount": {strconv.Itoa(len(ids))}}
	for i, id := range ids {
		form.Set(fmt.Sprintf("publishedfileids[%d]", i), id)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", detailsURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "WLSelector/0.1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("no se pudo contactar con Steam: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Steam respondió con un error %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return parseDetails(body, len(ids) == 1)
}

func parseDetails(body []byte, keepOther bool) ([]Item, error) {
	var r struct {
		Response struct {
			Details []struct {
				ID      string `json:"publishedfileid"`
				Result  int    `json:"result"`
				Title   string `json:"title"`
				Preview string `json:"preview_url"`
				Size    any    `json:"file_size"`
				App     int    `json:"consumer_app_id"`
				Banned  int    `json:"banned"`
				Subs    int    `json:"lifetime_subscriptions"`
				Tags    []struct {
					Tag string `json:"tag"`
				} `json:"tags"`
			} `json:"publishedfiledetails"`
		} `json:"response"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return nil, errors.New("Steam no devolvió los datos del fondo")
	}
	adult := AdultAllowed()
	out := []Item{}
	for _, d := range r.Response.Details {
		if d.Result != 1 || (strconv.Itoa(d.App) != AppID && !keepOther) {
			continue
		}
		it := Item{ID: d.ID, Title: strings.TrimSpace(d.Title), Preview: d.Preview, App: strconv.Itoa(d.App),
			Subscriptions: d.Subs}
		switch s := d.Size.(type) {
		case string:
			it.Size, _ = strconv.ParseInt(s, 10, 64)
		case float64:
			it.Size = int64(s)
		}
		tags := make([]string, len(d.Tags))
		for i, t := range d.Tags {
			tags[i] = t.Tag
		}
		if it.readTags(tags) {
			it.Reason = "Es un ajuste o un recurso para otros fondos, no un fondo."
		}
		if d.Banned != 0 {
			it.Reason = "Steam retiró este fondo"
		}
		it.check(adult)
		it.fill()
		out = append(out, it)
	}
	return out, nil
}

// check decide si se puede descargar.
func (it *Item) check(adultAllowed bool) {
	switch {
	case it.Reason != "":
	case it.Adult && !adultAllowed:
		it.Reason = "Contenido para adultos (" + it.Rating + "). Para descargarlo, actívalo en Ajustes → Cuenta de Steam."
	case it.Type == "web":
		it.Reason = "Es un fondo web (una página): WLSelector no puede usarlo."
	case it.Type == "application":
		it.Reason = "Es un programa de Windows: WLSelector no puede usarlo."
	case it.Type == "preset":
		it.Reason = "Es un ajuste para otro fondo, no un fondo."
	}
	it.Compatible = it.Reason == ""
}

// ── Contenido para adultos ──────────────────────────────────────────────────

func settingsFile() string { return filepath.Join(sys.ConfigDir(), "steam") }

// AdultAllowed dice si el usuario aceptó descargar contenido para adultos (desactivado al principio).
func AdultAllowed() bool { return sys.ReadState(settingsFile())["adult"] == "1" }

// SetAdult lo activa o desactiva.
func SetAdult(on bool) error {
	st := sys.ReadState(settingsFile())
	st["adult"] = map[bool]string{true: "1", false: "0"}[on]
	os.MkdirAll(filepath.Dir(settingsFile()), 0o755)
	return st.Write(settingsFile())
}

// ── Después de descargar ────────────────────────────────────────────────────

var videoExt = []string{".mp4", ".webm", ".mkv", ".mov", ".avi", ".m4v"}

// Project es lo que dice project.json de un fondo descargado.
type Project struct {
	Title, Type, File string
	Rating            string // Everyone, Questionable o Mature ("" si no lo dice)
	Preview           string // la imagen o el GIF de vista previa, en la carpeta ("" si no está)
}

// ReadProject lee project.json de la carpeta de un fondo.
func ReadProject(dir string) (Project, error) {
	data, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if err != nil {
		return Project{}, errors.New("el fondo no trae project.json")
	}
	var p struct {
		Title string `json:"title"`
		Type  string `json:"type"`
		File  string `json:"file"`
		Age   string `json:"contentrating"`
		Prev  string `json:"preview"`
	}
	data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
	if err := json.Unmarshal(data, &p); err != nil {
		return Project{}, fmt.Errorf("project.json no es válido: %w", err)
	}
	prev := ""
	if f := filepath.Join(dir, filepath.Base(p.Prev)); p.Prev != "" && sys.IsFile(f) {
		prev = f
	}
	return Project{Title: p.Title, Type: strings.ToLower(p.Type), File: p.File, Rating: p.Age, Preview: prev}, nil
}

// VideoFile es el vídeo de un fondo de tipo vídeo: el que dice project.json o, si no, el primero que haya.
func VideoFile(dir string, p Project) (string, error) {
	if p.File != "" && !strings.Contains(p.File, "..") {
		if f := filepath.Join(dir, filepath.FromSlash(p.File)); sys.IsFile(f) && slices.Contains(videoExt, strings.ToLower(filepath.Ext(f))) {
			return f, nil
		}
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !e.IsDir() && slices.Contains(videoExt, strings.ToLower(filepath.Ext(e.Name()))) {
			return filepath.Join(dir, e.Name()), nil
		}
	}
	return "", errors.New("el fondo no trae ningún vídeo")
}
