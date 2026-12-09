// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package steam

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestIDFromURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://steamcommunity.com/sharedfiles/filedetails/?id=2953286455":                 "2953286455",
		"https://steamcommunity.com/sharedfiles/filedetails/?id=3168610590&searchtext=miku": "3168610590",
		"https://steamcommunity.com/workshop/filedetails/?l=spanish&id=1114970870":          "1114970870",
		"  3843633912 ":                     "3843633912",
		"https://www.youtube.com/watch?v=1": "",
		"https://evil.example/steamcommunity.com/sharedfiles/filedetails/?id=1": "",
	} {
		got, ok := IDFromURL(in)
		if got != want || ok != (want != "") {
			t.Errorf("%q → %q %v", in, got, ok)
		}
	}
}

// Respuesta real de la API (2026-12-07), recortada.
const detailsJSON = `{"response":{"result":1,"resultcount":1,"publishedfiledetails":[{"publishedfileid":"2953286455","result":1,
"creator":"1","consumer_app_id":431960,"file_size":"40748020","preview_url":"https://images.steamusercontent.com/ugc/x/",
"title":"hatsune MIKU 20","banned":0,"tags":[{"tag":"Wallpaper"},{"tag":"Video"},{"tag":"Anime"},{"tag":"3840 x 2160"},
{"tag":"Everyone"}]}]}}`

func TestParseDetails(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	items, err := parseDetails([]byte(detailsJSON), true)
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	it := items[0]
	if it.Title != "hatsune MIKU 20" || it.Type != "video" || it.Rating != "Everyone" || it.Width != 3840 || it.Height != 2160 ||
		it.Size != 40748020 || !it.Compatible || it.Adult || !strings.Contains(it.Thumb, "imw=480") || it.App != AppID {
		t.Fatalf("%+v", it)
	}
	other := strings.Replace(detailsJSON, "431960", "730", 1)
	if items, _ := parseDetails([]byte(other), false); len(items) != 0 {
		t.Fatal("en una lista, los fondos de otro juego se descartan")
	}
	if items, _ := parseDetails([]byte(other), true); len(items) != 1 || items[0].App != "730" {
		t.Fatal("si se pide uno solo, se devuelve para poder avisar")
	}
}

// Página del Workshop recortada: el bloque de datos con dos fondos de Wallpaper Engine (uno para adultos), un ajuste y uno
// de otra aplicación.
func browsePage(results string) []byte {
	query := `{"mutations":[],"queries":[{"state":{"data":null},"queryKey":["apphub",431960]},` +
		`{"state":{"data":{"eresult":1,"current_page":2,"total_pages":218,"total_count":6531,"results":[` + results + `]}},` +
		`"queryKey":["workshop_browse",{"appid":431960,"page":2}]}]}`
	q, _ := json.Marshal(query)
	return []byte(`<html><body><div>…</div><script type="application/json" id="valve-ssr-data">{"Config":{},` +
		`"renderContext":{"queryData":` + string(q) + `}}</script></body></html>`)
}

const browseResults = `{"publishedfileid":"1","consumer_appid":431960,"title":" Miku ","preview_url":"https://images.steamusercontent.com/ugc/1/A/",
"file_size":"1000","banned":false,"lifetime_subscriptions":5,"star_rating":4,"tags":[{"tag":"Video"},{"tag":"Anime"},{"tag":"Ultrawide 3440 x 1440"},{"tag":"Everyone"}]},
{"publishedfileid":"2","consumer_appid":431960,"title":"B","file_size":"1","tags":[{"tag":"Video"},{"tag":"Mature"}]},
{"publishedfileid":"3","consumer_appid":431960,"title":"C","file_size":"1","tags":[{"tag":"Preset"},{"tag":"Everyone"}]},
{"publishedfileid":"4","consumer_appid":730,"title":"D","file_size":"1","tags":[{"tag":"Video"},{"tag":"Everyone"}]}`

func TestParseBrowse(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	r, err := parseBrowse(browsePage(browseResults), false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Page != 2 || r.Pages != 218 || r.Total != 6531 || len(r.Items) != 1 {
		t.Fatalf("%+v", r)
	}
	it := r.Items[0]
	if it.ID != "1" || it.Title != "Miku" || it.Width != 3440 || it.Height != 1440 || !slices.Equal(it.Genres, []string{"Anime"}) ||
		it.Subscriptions != 5 || !it.Compatible || !strings.HasSuffix(it.URL, "?id=1") {
		t.Fatalf("%+v", it)
	}
	if r, _ := parseBrowse(browsePage(browseResults), true); len(r.Items) != 2 {
		t.Fatal("con el contenido para adultos permitido, debe salir también el Mature:", r.Items)
	}
	if _, err := parseBrowse([]byte("<html>otra cosa</html>"), false); !errors.Is(err, ErrPageChanged) {
		t.Fatal(err)
	}
}

func TestQueryURL(t *testing.T) {
	u := Query{Text: "miku", Sort: "trend", Genres: []string{"Anime", "<script>"}, Resolution: "1920 x 1080", Page: 3}.URL(false)
	for _, want := range []string{"appid=431960", "browsesort=textsearch", "searchtext=miku", "p=3",
		"requiredtags%5B%5D=Video", "requiredtags%5B%5D=Everyone", "requiredtags%5B%5D=Anime", "requiredtags%5B%5D=1920+x+1080"} {
		if !strings.Contains(u, want) {
			t.Errorf("falta %s en %s", want, u)
		}
	}
	if strings.Contains(u, "script") {
		t.Error("las etiquetas desconocidas no se mandan")
	}
	if u := (Query{Type: "scene", Sort: "nada", Page: 5000}).URL(true); !strings.Contains(u, "Scene") || strings.Contains(u, "Everyone") ||
		!strings.Contains(u, "browsesort=trend") || !strings.Contains(u, "p=1000") {
		t.Error(u)
	}
}

func TestDownloadedRecord(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	f := filepath.Join(t.TempDir(), "Miku.mp4")
	os.WriteFile(f, []byte("x"), 0o644)
	Remember("1", f)
	Remember("2", "/no/existe.mp4")
	if d := Downloaded(); len(d) != 1 || d["1"] != f {
		t.Fatal(d)
	}
}

func TestCheck(t *testing.T) {
	for _, c := range []struct {
		it    Item
		adult bool
		ok    bool
	}{
		{Item{Type: "video", Rating: "Everyone"}, false, true},
		{Item{Type: "video", Rating: "Mature", Adult: true}, false, false},
		{Item{Type: "video", Rating: "Mature", Adult: true}, true, true},
		{Item{Type: "scene", Rating: "Everyone"}, false, true}, // se convierten en vídeo (internal/scene)
		{Item{Type: "scene", Rating: "Mature", Adult: true}, false, false},
		{Item{Type: "web"}, true, false},
	} {
		c.it.check(c.adult)
		if c.it.Compatible != c.ok || c.ok != (c.it.Reason == "") {
			t.Errorf("%+v adultos=%v", c.it, c.adult)
		}
	}
}

func TestAdultSetting(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if AdultAllowed() {
		t.Fatal("debe empezar desactivado")
	}
	if err := SetAdult(true); err != nil || !AdultAllowed() {
		t.Fatal("no se activó", err)
	}
	SetAdult(false)
	if AdultAllowed() {
		t.Fatal("no se desactivó")
	}
}

// config.vdf de SteamCMD con una sesión guardada (valores inventados).
const configText = `"InstallConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"ConnectCache"
				{
					"7f3a"		"0123abcd"
				}
				"Accounts"
				{
					"lostxxi"
					{
						"SteamID"		"76561198000000000"
					}
				}
			}
		}
	}
}`

func TestAccountAndSession(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if Account() != "" || LoggedIn() {
		t.Fatal("sin configuración no hay cuenta")
	}
	os.MkdirAll(filepath.Dir(configVDF()), 0o755)
	os.WriteFile(configVDF(), []byte(configText), 0o644)
	if Account() != "lostxxi" || !LoggedIn() {
		t.Fatal(Account(), LoggedIn())
	}
	os.WriteFile(configVDF(), []byte(strings.Replace(configText, `"7f3a"		"0123abcd"`, "", 1)), 0o644)
	if LoggedIn() {
		t.Fatal("sin ConnectCache no hay sesión guardada")
	}
}

func TestParseDownload(t *testing.T) {
	ok := "Logging in using cached credentials.\nLogging in user 'x' [U:1:1] to Steam Public...OK\nWaiting for user info...OK\n" +
		"Downloading item 2953286455 ...\nSuccess. Downloaded item 2953286455 to \"/h/Steam/steamapps/workshop/content/431960/2953286455\" (40748020 bytes) Unloading Steam API...OK"
	if dir, err := parseDownload(ok, "2953286455"); err != nil || !strings.HasSuffix(dir, "/431960/2953286455") {
		t.Fatal(dir, err)
	}
	if _, err := parseDownload("Cached credentials not found.\nFAILED (No cached credentials and @NoPromptForPassword is set)", "1"); !errors.Is(err, ErrNeedLogin) {
		t.Fatal(err)
	}
	if _, err := parseDownload("Waiting for user info...OK\nERROR! Download item 1 failed (File Not Found).", "1"); err == nil ||
		!strings.Contains(err.Error(), "ya no existe") {
		t.Fatal(err)
	}
	if _, err := parseDownload("Logging in user 'x' to Steam Public...FAILED (Rate Limit Exceeded)", "1"); err == nil ||
		!strings.Contains(err.Error(), "demasiados intentos") {
		t.Fatal(err)
	}
}

func TestWatchLogin(t *testing.T) {
	// Lo que escribe SteamCMD al iniciar sesión con Steam Guard por correo (con colores, sin salto tras cada pregunta).
	r, w := io.Pipe()
	var steps []Step
	done := make(chan bool)
	go func() {
		ok, _ := watchLogin(r, func(s Step) { steps = append(steps, s) })
		done <- ok
	}()
	for _, part := range []string{"Logging in user 'lostxxi' to Steam Public...\x1b[0m\npass", "word: ",
		"\nThis computer has not been authenticated for your account using Steam Guard.\nSteam Guard code:",
		"\x1b[0mOK\nWaiting for client config...OK\nWaiting for user info...OK\n"} {
		w.Write([]byte(part))
	}
	w.Close()
	if !<-done || !slices.Equal(steps, []Step{NeedPassword, NeedEmailCode}) {
		t.Fatal(steps)
	}

	r, w = io.Pipe()
	go func() {
		w.Write([]byte("Logging in user 'x' to Steam Public...\npassword: "))
		w.Write([]byte("FAILED (Invalid Password)\npassword: "))
		w.Close()
	}()
	ok, reason := watchLogin(r, func(Step) {})
	if ok || reason != "Invalid Password" || loginError(reason).Error() != "contraseña incorrecta" {
		t.Fatal(ok, reason)
	}
}

func TestVideoFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "project.json"), []byte("\ufeff"+`{"type":"Video","file":"HM.mp4","title":"Miku"}`), 0o644)
	os.WriteFile(filepath.Join(dir, "HM.mp4"), []byte("x"), 0o644)
	p, err := ReadProject(dir)
	if err != nil || p.Type != "video" || p.Title != "Miku" {
		t.Fatal(p, err)
	}
	if f, err := VideoFile(dir, p); err != nil || filepath.Base(f) != "HM.mp4" {
		t.Fatal(f, err)
	}
	if _, err := VideoFile(dir, Project{File: "../../etc/passwd"}); err != nil { // se ignora y busca el vídeo
		t.Fatal(err)
	}
}

// Un GIF que empieza en negro (fundido) y luego es claro: la miniatura debe ser un fotograma claro.
func TestGifStill(t *testing.T) {
	pal := color.Palette{color.Black, color.White}
	g := &gif.GIF{}
	for i := range 10 {
		fr := image.NewPaletted(image.Rect(0, 0, 8, 8), pal)
		if i >= 3 {
			for p := range fr.Pix {
				fr.Pix[p] = 1
			}
		}
		g.Image, g.Delay = append(g.Image, fr), append(g.Delay, 5)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, g); err != nil {
		t.Fatal(err)
	}
	img, err := gifStill(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if l := lightness(img.(*image.RGBA)); l < 200 {
		t.Fatalf("salió un fotograma oscuro (%.0f)", l)
	}
}

func TestSteamImageHost(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://images.steamusercontent.com/ugc/1/A/": true,
		"https://shared.akamai.steamstatic.com/x.jpg":  true,
		"http://images.steamusercontent.com/ugc/1/A/":  false,
		"https://steamusercontent.com.evil.example/x":  false,
		"file:///etc/passwd":                           false,
	} {
		if steamImageHost(u) != ok {
			t.Error(u)
		}
	}
}
func TestPageURL(t *testing.T) {
	if got := PageURL("123", true); got != "steam://url/CommunityFilePage/123" {
		t.Error(got)
	}
	if got := PageURL("123", false); got != "https://steamcommunity.com/sharedfiles/filedetails/?id=123" {
		t.Error(got)
	}
}
