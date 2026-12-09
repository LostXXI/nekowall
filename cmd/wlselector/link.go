// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/hw"
	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/steam"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Descargar un fondo desde un enlace («Descargar con enlace»).
//
// Con yt-dlp (si está instalado) se entienden cientos de sitios (YouTube, Reddit, X, Vimeo, páginas con un vídeo
// incrustado…) y se listan sus formatos. Sin yt-dlp, o si no reconoce la página, solo funcionan los enlaces directos a
// un archivo de vídeo o imagen.
//
// Para cada altura se ofrece un único formato, el más liviano de reproducir: H.264 si existe (casi todos los equipos lo
// decodifican por hardware), si no VP9; AV1 solo si no hay otro. Sin audio, salvo que se pida (--audio). Si el sitio
// da una sola versión, se ofrecen además versiones más pequeñas que WLSelector crea convirtiendo el vídeo tras descargarlo.

var (
	videoExt = []string{"mp4", "webm", "mkv", "mov", "m4v"}
	imageExt = []string{"jpg", "jpeg", "png", "webp"}
)

const userAgent = "WLSelector/0.1"

// format es una de las opciones que se ofrecen al usuario.
type format struct {
	ID        string  `json:"id"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	FPS       float64 `json:"fps"`
	Ext       string  `json:"ext"`
	Codec     string  `json:"codec"` // «H.264», «VP9», «AV1», «imagen»…
	Size      *int64  `json:"size"`  // bytes; nil si no se sabe
	Approx    bool    `json:"approx"`
	ConvertTo int     `json:"convert_to"` // >0 = versión creada por WLSelector convirtiendo el original a esa altura
	Reencode  bool    `json:"reencode"`   // misma altura, pero convertida (el original no le conviene a la gráfica)
	Suits     bool    `json:"suits"`      // la gráfica lo reproduce bien (ver hw.Info.Suits)
	Audio     bool    `json:"audio"`      // ya trae el audio dentro (no hace falta añadírselo)
	Scene     bool    `json:"scene"`      // una escena de Wallpaper Engine: se guarda tal cual (con sus opciones)
}

// codecIDs pasa los nombres de codecs (abajo) a los de ffprobe.
var codecIDs = map[string]string{"H.264": "h264", "VP9": "vp9", "H.265": "hevc", "VP8": "vp8", "AV1": "av1"}

// suits dice si la gráfica reproduce bien un formato con ese nombre de códec. Los desconocidos, como si no.
func suits(name string) bool {
	id, ok := codecIDs[name]
	return ok && hardware().Suits(id, 8)
}

func hasYtdlp() bool { return sys.OK("yt-dlp", "--version") }

// extOf es la extensión del archivo de un enlace, sin la parte «?…» ni «#…».
func extOf(url string) string {
	url = cleanURL(url)
	if e := url[strings.LastIndexByte(url, '.')+1:]; len(e) <= 5 && !strings.Contains(e, "/") {
		return strings.ToLower(e)
	}
	return ""
}

func cleanURL(url string) string {
	if i := strings.IndexAny(url, "?#"); i >= 0 {
		return url[:i]
	}
	return url
}

func isHTTP(proto string) bool { return proto == "https" || proto == "http" }

// codecs, de mejor a peor para un fondo (lo que menos cuesta reproducir), con los nombres que usan ffprobe y yt-dlp.
var codecs = []struct {
	name     string
	prefixes []string
}{
	{"H.264", []string{"avc", "h264"}}, {"VP9", []string{"vp09", "vp9"}}, {"H.265", []string{"hev", "hvc", "h265"}},
	{"VP8", []string{"vp8"}}, {"AV1", []string{"av01", "av1"}}, {"vídeo", []string{""}},
}

// codecOf da el nombre de un códec y su puesto (menor = mejor).
func codecOf(vcodec string) (name string, rank int) {
	vcodec = strings.ToLower(vcodec)
	for i, c := range codecs {
		if slices.ContainsFunc(c.prefixes, func(p string) bool { return strings.HasPrefix(vcodec, p) }) {
			return c.name, i
		}
	}
	return "vídeo", len(codecs)
}

// pickFormats elige un formato por altura de la lista de yt-dlp (solo vídeo, descarga directa por http).
// hasAudio: el formato de yt-dlp trae sonido.
func hasAudio(f jsonv.V) bool {
	a := f.Get("acodec").StrOr("none")
	return a != "none" && a != ""
}

// maxVideoHeight es la altura del formato de vídeo más grande (0 si no hay vídeo).
func maxVideoHeight(raw []jsonv.V) int {
	h := 0
	for _, f := range raw {
		if f.Get("vcodec").StrOr("") != "none" {
			h = max(h, f.Get("height").Int())
		}
	}
	return h
}

func pickFormats(raw []jsonv.V) []format {
	type ranked struct {
		format
		rank int
	}
	best := map[int]ranked{}
	for _, f := range raw {
		vcodec, h := f.Get("vcodec").StrOr(""), f.Get("height").Int()
		// Menos de 360p no sirve como fondo.
		if vcodec == "none" || h < 360 || !isHTTP(f.Get("protocol").StrOr("https")) {
			continue
		}
		name, rank := codecOf(vcodec)
		if !suits(name) { // antes los que la gráfica decodifica
			rank += len(codecs)
		}
		r := ranked{format{ID: f.Get("format_id").StrOr(""), Width: f.Get("width").Int(), Height: h, FPS: f.Get("fps").NumOr(0),
			Ext: f.Get("ext").StrOr("mp4"), Codec: name, Audio: hasAudio(f)}, rank}
		for _, k := range []string{"filesize", "filesize_approx"} {
			if n, ok := f.Get(k).Num(); ok {
				size := int64(n)
				r.Size = &size
				break
			}
		}
		_, exact := f.Get("filesize").Num()
		r.Approx = !exact
		// Mejor códec; a igualdad, más fps.
		if b, ok := best[h]; !ok || rank < b.rank || rank == b.rank && int(r.FPS) > int(b.FPS) {
			best[h] = r
		}
	}
	var out []format
	for _, r := range best {
		out = append(out, r.format)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Height < out[j].Height })
	return out
}

// addConversions: si solo hay una versión, añade versiones más pequeñas creadas por WLSelector. De menor a mayor.
func addConversions(list []format) []format {
	if len(list) != 1 || list[0].Codec == "imagen" {
		return list
	}
	src := list[0]
	var out []format
	for _, h := range []int{480, 720, 1080, 1440, 2160} {
		if h+16 >= src.Height {
			continue
		}
		ratio := float64(h) / float64(src.Height)
		f := src
		f.Width, f.Height, f.ConvertTo = int(float64(src.Width)*ratio)&^1, h, h
		f.Codec, f.Ext, f.Approx = conversionName(), "mp4", true
		if src.Size != nil {
			n := int64(math.Max(float64(*src.Size)*ratio*ratio, 1))
			f.Size = &n
		}
		out = append(out, f)
	}
	// Un formato que la gráfica no decodifica (p. ej. AV1 en una Intel UHD 620) se reproduce mal y gasta mucha CPU (y el
	// plugin de vídeo de KDE puede no reproducirlo): se ofrece la misma altura convertida, antes que el original.
	if _, known := codecIDs[src.Codec]; known && !suits(src.Codec) {
		f := src
		f.Codec, f.Ext, f.ConvertTo, f.Reencode, f.Approx = conversionName(), "mp4", src.Height, true, true
		out = append(out, f)
	}
	return markSuits(append(out, src))
}

// conversionName es el nombre del formato al que WLSelector convierte por defecto (el recomendado para la gráfica).
func conversionName() string {
	if f := hardware().Formats(); len(f) > 0 {
		return codecNameOf(f[0].ID)
	}
	return "H.264"
}

func codecNameOf(id string) string {
	for name, i := range codecIDs {
		if i == id {
			return name
		}
	}
	return hw.Name(id)
}

func markSuits(list []format) []format {
	for i := range list {
		list[i].Suits = list[i].ConvertTo > 0 || suits(list[i].Codec)
	}
	return list
}

func roundFps(list []format) []format {
	for i := range list {
		list[i].FPS = math.Round(list[i].FPS)
	}
	return list
}

// probeDirect son los datos de un enlace directo (sin yt-dlp): tamaño con ffprobe.
func probeDirect(url string) (map[string]any, error) {
	ext := extOf(url)
	isImage := slices.Contains(imageExt, ext)
	if !isImage && !slices.Contains(videoExt, ext) {
		if hasYtdlp() {
			return nil, errors.New("no encontré ningún vídeo en ese enlace")
		}
		return nil, errors.New("ese enlace no es un archivo de vídeo. Para páginas (YouTube, Reddit…) instala yt-dlp")
	}
	i, err := probe(url)
	if err != nil {
		return nil, errors.New("no se pudo leer el archivo del enlace")
	}
	f := format{ID: "directo", Width: i.width, Height: i.height, FPS: i.fps, Ext: ext}
	if n, err := strconv.ParseInt(i.size, 10, 64); err == nil {
		f.Size = &n
	}
	thumbnail, preview := "", url
	if f.Codec, _ = codecOf(i.codec); isImage {
		f.Codec, thumbnail, preview = "imagen", url, ""
	}
	var duration any
	if i.duration > 0 {
		duration = i.duration
	}
	name := path.Base(cleanURL(url))
	return map[string]any{
		"title": strings.TrimSuffix(name, path.Ext(name)), "duration": duration, "thumbnail": thumbnail, "preview": preview,
		"preview_codec": f.Codec, "image": isImage, "webpage_url": url, "formats": roundFps(addConversions([]format{f})),
	}, nil
}

// linkInfo es `wlselector link-info <url>`: título, miniatura, vista previa y formatos (de menor a mayor).
func linkInfo(url string) (map[string]any, error) {
	if id, ok := steam.IDFromURL(url); ok { // un fondo del Workshop de Wallpaper Engine (enlace o número)
		return steamLinkInfo(id)
	}
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return nil, errors.New("pega un enlace que empiece por https://")
	}
	// Enlace directo a un archivo: ffprobe lo lee en ~0,2 s (yt-dlp tardaría ~5 s en rendirse).
	if e := extOf(url); slices.Contains(videoExt, e) || slices.Contains(imageExt, e) {
		if v, err := probeDirect(url); err == nil {
			return v, nil
		}
	}
	if !hasYtdlp() {
		return probeDirect(url)
	}
	d, ok := jsonv.Parse([]byte(sys.Output("yt-dlp", "-J", "--no-playlist", "--no-warnings", "--socket-timeout", "20", "--", url)))
	if !ok {
		return probeDirect(url) // yt-dlp no reconoce la página: quizá es un enlace directo
	}
	if d.Get("_type").StrOr("") == "playlist" {
		d = d.Get("entries").At(0)
	}
	raw := []jsonv.V{d}
	if f := d.Get("formats"); f.IsList() {
		raw = f.List()
	}
	formats := pickFormats(raw)
	if len(formats) == 0 {
		// Páginas genéricas: yt-dlp encuentra el vídeo pero no su tamaño → se mira con ffprobe.
		for _, f := range raw {
			u := f.Get("url").StrOr("")
			if !slices.Contains(videoExt, extOf(u)) {
				continue
			}
			v, err := probeDirect(u)
			if err != nil {
				return nil, err
			}
			v["title"], v["thumbnail"], v["webpage_url"], v["direct_url"] = d.Get("title").Any, d.Get("thumbnail").Any, url, u
			return v, nil
		}
		if h := maxVideoHeight(raw); h > 0 {
			return nil, fmt.Errorf("este vídeo solo está en %dp o menos: como fondo se vería borroso (WLSelector usa 360p o más)", h)
		}
		return nil, errors.New("no encontré ningún vídeo en ese enlace")
	}
	preview, previewCodec := previewOf(raw)
	return map[string]any{
		"title": d.Get("title").Any, "duration": d.Get("duration").Any, "thumbnail": d.Get("thumbnail").Any,
		"webpage_url": d.Get("webpage_url").StrOr(url), "preview": preview, "preview_codec": previewCodec, "image": false,
		"formats": roundFps(addConversions(formats)), "audio": slices.ContainsFunc(raw, hasAudio),
	}, nil
}

// previewOf elige la vista previa: el formato más pequeño de al menos 360p, mejor en H.264 (carga rápido y casi todo lo
// reproduce).
func previewOf(raw []jsonv.V) (url, codec string) {
	bestRank, bestH := math.MaxInt, 0
	for _, f := range raw {
		vcodec, ok := f.Get("vcodec").Str()
		h := f.Get("height").Int()
		if !ok || vcodec == "none" || h < 360 || !isHTTP(f.Get("protocol").StrOr("")) {
			continue
		}
		if name, rank := codecOf(vcodec); rank < bestRank || rank == bestRank && h < bestH {
			bestRank, bestH, codec, url = rank, h, name, f.Get("url").StrOr("")
		}
	}
	return url, codec
}

// makePreview es `wlselector link-preview <url>`: vista previa corta (10 s, 360p, H.264) hecha con ffmpeg, para vídeos que
// el reproductor de Qt no puede abrir (p. ej. AV1 sin decodificación por hardware).
func makePreview(url, out string) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	tmp := strings.TrimSuffix(out, ".mp4") + ".part.mp4"
	_, stderr, err := sys.Exec("ffmpeg", "-hide_banner", "-v", "error", "-nostdin", "-y", "-t", "10", "-i", url, "-vf", "scale=-2:360", "-an",
		"-c:v", "libx264", "-preset", "ultrafast", "-crf", "30", "-pix_fmt", "yuv420p", "-movflags", "+faststart", tmp)
	if err != nil {
		os.Remove(tmp)
		return errors.New(sys.LastLine(stderr, "ffmpeg falló"))
	}
	return os.Rename(tmp, out)
}

// safeName es un nombre de archivo seguro a partir del título.
func safeName(title string) string {
	s := strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsNumber(c) || unicode.Is(unicode.Other_Alphabetic, c) || strings.ContainsRune(" -_()[].,'!", c) {
			return c
		}
		return ' '
	}, title)
	s = strings.Trim(strings.Join(strings.Fields(s), " "), ". ")
	if r := []rune(s); len(r) > 80 {
		s = strings.TrimSpace(string(r[:80]))
	}
	if s == "" {
		return "fondo"
	}
	return s
}

// contentLength es el tamaño del archivo según el servidor, tras las redirecciones (0 si no lo dice).
func contentLength(url string) int64 {
	var n int64
	for _, l := range sys.Lines(sys.Output("curl", "-sIL", "-A", userAgent, "--max-time", "15", "--", url)) {
		if k, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "content-length") {
			if x, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				n = x
			}
		}
	}
	return n
}

// download es lo que pide `wlselector link-download`.
type download struct {
	url, format, title, outDir, tmpDir string
	convertTo                          int
	reencode                           bool
	audio                              bool     // con yt-dlp: añadirle el mejor audio (si el formato no lo trae)
	codec                              string   // formato de la conversión: «auto» o un códec de ffprobe
	missing                            []string // lo que una escena no puede dibujar («partículas»…)
}

// run descarga a una carpeta temporal (para que la carpeta vigilada no vea archivos a medias), convierte si hace falta
// y mueve el resultado a outDir. Devuelve la ruta final.
func (d *download) run() (string, error) {
	if err := os.MkdirAll(d.outDir, 0o755); err != nil {
		return "", err
	}
	os.RemoveAll(d.tmpDir)
	if err := os.MkdirAll(d.tmpDir, 0o755); err != nil {
		return "", err
	}
	defer os.RemoveAll(d.tmpDir) // también si falla: no deja restos

	// Con conversión, la descarga es solo una parte del trabajo.
	bar := wholeBar
	if d.convertTo > 0 {
		bar = progress{0, 60}
	}
	fetch := d.withYtdlp
	switch {
	case d.format == "steam":
		fetch = d.withSteam
	case d.format == "directo" || !hasYtdlp():
		fetch = d.withCurl
	}
	result, err := fetch(bar)
	if err != nil {
		return "", err
	}
	stem := safeName(d.title)
	if sys.IsDir(result) { // una escena: su carpeta, entera
		destDir := freePath(d.outDir, func(n int) string {
			if n == 1 {
				return stem
			}
			return fmt.Sprintf("%s (%d)", stem, n)
		})
		if os.Rename(result, destDir) != nil {
			if err := copyDir(result, destDir); err != nil {
				os.RemoveAll(destDir)
				return "", err
			}
		}
		dest := filepath.Join(destDir, backend.SceneFile)
		if id, ok := steam.IDFromURL(d.url); ok && d.format == "steam" {
			steam.Remember(id, dest)
		}
		wholeBar.report(100)
		return dest, nil
	}
	if d.convertTo > 0 {
		c, err := convert(result, d.convertTo, 60, d.reencode, d.codec, progress{60, 40})
		if err != nil {
			return "", err
		}
		result = c.out
		stem = fmt.Sprintf("%s (%dp)", stem, d.convertTo)
	}
	ext := backend.Ext(result)
	if ext == "" {
		ext = "mp4"
	}
	dest := freePath(d.outDir, func(n int) string {
		if n == 1 {
			return stem + "." + ext
		}
		return fmt.Sprintf("%s (%d).%s", stem, n, ext)
	})
	if err := move(result, dest); err != nil {
		return "", err
	}
	if id, ok := steam.IDFromURL(d.url); ok && d.format == "steam" {
		steam.Remember(id, dest) // para marcarlo como «Descargado» en el Workshop de Steam
	}
	wholeBar.report(100)
	return dest, nil
}

// move renombra o, si están en discos distintos, copia.
func move(from, to string) error {
	if os.Rename(from, to) == nil {
		return nil
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err = errors.Join(err, out.Close()); err != nil {
		os.Remove(to)
	}
	return err
}

func (d download) withCurl(bar progress) (string, error) {
	ext := extOf(d.url)
	if ext == "" {
		ext = "mp4"
	}
	dest := filepath.Join(d.tmpDir, "descarga."+ext)
	total := contentLength(d.url)
	var stderr bytes.Buffer
	c := exec.Command("curl", "-fL", "--retry", "3", "-sS", "-A", userAgent, "-o", dest, "--", d.url)
	c.Stderr = &stderr
	if err := c.Start(); err != nil {
		return "", fmt.Errorf("no se pudo ejecutar curl: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	last := -1
	for {
		select {
		case err := <-done:
			if err != nil {
				msg := "no se pudo descargar el archivo del enlace"
				if l := sys.LastLine(stderr.String(), ""); l != "" {
					msg += " (" + l + ")"
				}
				return "", errors.New(msg)
			}
			bar.report(100)
			return dest, nil
		case <-time.After(200 * time.Millisecond):
			// Avance: tamaño ya descargado frente al total (si el servidor lo dice).
			if st, err := os.Stat(dest); err == nil && total > 0 {
				if p := int(min(st.Size()*100/total, 99)); p != last {
					last = p
					bar.report(p)
				}
			}
		}
	}
}

func (d download) withYtdlp(bar progress) (string, error) {
	var stderr bytes.Buffer
	formats := d.format
	if d.audio {
		// El audio en AAC (m4a) cabe en el mismo MP4; mejor estéreo (YouTube también ofrece 5.1 a ~390 kbps, que
		// triplica lo que pesa un vídeo de 360p). Si no hay m4a, el que haya (y entonces, si no cabe, sale MKV). Si el
		// sitio no tiene audio aparte, el formato tal cual.
		formats = fmt.Sprintf("%[1]s+bestaudio[ext=m4a][audio_channels<=2]/%[1]s+bestaudio[ext=m4a]/%[1]s+bestaudio/%[1]s", d.format)
	}
	c := exec.Command("yt-dlp", "--no-playlist", "--no-warnings", "--newline", "--no-part", "--socket-timeout", "20", "-f", formats,
		"--merge-output-format", "mp4/mkv",
		"-o", filepath.Join(d.tmpDir, "descarga.%(ext)s"), "--progress-template", "download:avance %(progress._percent_str)s",
		"--print", "after_move:filepath", "--", d.url)
	c.Stderr = &stderr
	stdout, err := c.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := c.Start(); err != nil {
		return "", fmt.Errorf("no se pudo ejecutar yt-dlp: %w", err)
	}
	file, last := "", -1
	for s := bufio.NewScanner(stdout); s.Scan(); {
		line := strings.TrimSpace(s.Text())
		if p, ok := strings.CutPrefix(line, "avance "); ok {
			v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(p), "%")), 64)
			if err == nil && int(v) != last {
				last = int(v)
				bar.report(last)
			}
		} else if line != "" {
			file = line
		}
	}
	io.Copy(io.Discard, stdout)
	if c.Wait() == nil && sys.IsFile(file) {
		return file, nil
	}
	msg := "yt-dlp falló"
	for _, l := range sys.Lines(stderr.String()) {
		if strings.Contains(l, "ERROR") {
			msg = strings.TrimSpace(strings.TrimPrefix(l, "ERROR:"))
		}
	}
	return "", errors.New(msg)
}
