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
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/gpu"
	"github.com/LostXXI/wlselector/internal/hw"
	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Análisis (ffprobe) y conversión (ffmpeg) de vídeos e imágenes. La conversión crea una copia junto al original
// («<nombre> (1080p30).mp4»); el original no se toca.

type mediaInfo struct {
	width, height int
	fps, duration float64
	codec         string
	bits          int // profundidad de color: 8, 10 o 12
	size          string
}

// bitsOf es la profundidad de color de un formato de píxel de ffprobe: «yuv420p10le» → 10.
func bitsOf(pixFmt string) int {
	for _, b := range []string{"16", "14", "12", "10", "9"} {
		if strings.Contains(pixFmt, "p"+b) {
			n, _ := strconv.Atoi(b)
			return n
		}
	}
	return 8
}

// parseRate: «30000/1001» → 29.97. 0 si no se puede leer.
func parseRate(s string) float64 {
	a, b, frac := strings.Cut(s, "/")
	n, _ := strconv.ParseFloat(a, 64)
	if !frac {
		return n
	}
	if d, _ := strconv.ParseFloat(b, 64); d > 0 {
		return n / d
	}
	return 0
}

// probe lee el tamaño y los fps de un archivo o enlace.
func probe(target string) (mediaInfo, error) {
	stdout, stderr, err := sys.Exec("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries",
		"stream=width,height,avg_frame_rate,r_frame_rate,codec_name,pix_fmt:format=duration,size", "-of", "json", target)
	if err != nil {
		if !sys.ExitedWithError(err) {
			return mediaInfo{}, fmt.Errorf("no se pudo ejecutar ffprobe: %w", err)
		}
		return mediaInfo{}, errors.New(strings.TrimSpace(stderr))
	}
	v, ok := jsonv.Parse([]byte(stdout))
	if !ok {
		return mediaInfo{}, errors.New("ffprobe no respondió con JSON")
	}
	st, format := v.Get("streams").At(0), v.Get("format")
	i := mediaInfo{width: st.Get("width").Int(), height: st.Get("height").Int(), codec: st.Get("codec_name").StrOr(""), size: format.Get("size").StrOr(""),
		bits: bitsOf(st.Get("pix_fmt").StrOr(""))}
	if i.width == 0 || i.height == 0 {
		return i, errors.New("no tiene pista de vídeo")
	}
	if i.fps = parseRate(st.Get("avg_frame_rate").StrOr("")); i.fps <= 0 {
		i.fps = parseRate(st.Get("r_frame_rate").StrOr(""))
	}
	i.duration, _ = strconv.ParseFloat(format.Get("duration").StrOr(""), 64)
	return i, nil
}

// collectVideos son los vídeos (por extensión) de esas rutas, recorriendo carpetas.
func collectVideos(paths []string) []string {
	var out []string
	var walk func(string)
	walk = func(p string) {
		if sys.IsDir(p) {
			ents, _ := os.ReadDir(p)
			for _, e := range ents {
				walk(filepath.Join(p, e.Name()))
			}
		} else if backend.KindOf(p) == backend.Video {
			out = append(out, p)
		}
	}
	for _, p := range paths {
		if c, err := sys.Canonical(p); err == nil {
			p = c
		}
		walk(p)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// targetSize es el tamaño de salida: altura máxima maxH sin agrandar nunca, ancho par y proporcional.
func targetSize(i mediaInfo, maxH int) (w, h int) {
	if i.height <= maxH {
		return i.width &^ 1, i.height &^ 1
	}
	return int(math.Round(float64(i.width)*float64(maxH)/float64(i.height)/2)) * 2, maxH &^ 1
}

// targetFps son los fps de salida: nunca más que el original.
func targetFps(i mediaInfo, maxFps int) int {
	if src := int(math.Round(i.fps)); src > 0 {
		return min(src, maxFps)
	}
	return maxFps
}

// codecSuffix es lo que se añade al nombre de la copia si no es H.264: «(1080p30 HEVC)».
var codecSuffix = map[string]string{"hevc": "HEVC", "vp9": "VP9", "mpeg2video": "MPEG-2"}

// outputPath: «/carpeta/Video 4K.mp4» → «/carpeta/Video 4K (1080p30).mp4» (o «(1080p30 HEVC).mp4» en otro formato).
func outputPath(src string, h, fps int, codec string) string {
	suffix := ""
	if s := codecSuffix[codec]; s != "" {
		suffix = " " + s
	}
	return filepath.Join(filepath.Dir(src), fmt.Sprintf("%s (%dp%d%s).mp4", backend.Stem(src), h, fps, suffix))
}

// encoderArgs son las opciones de ffmpeg para crear ese formato. cpu: lo decodificará el procesador (versión más ligera).
func encoderArgs(codec string, cpu bool) []string {
	switch codec {
	case "hevc":
		return []string{"-c:v", "libx265", "-preset", "fast", "-crf", "24", "-tag:v", "hvc1", "-x265-params", "log-level=error"}
	case "vp9":
		return []string{"-c:v", "libvpx-vp9", "-crf", "32", "-b:v", "0", "-deadline", "good", "-cpu-used", "4", "-row-mt", "1"}
	case "mpeg2video":
		return []string{"-c:v", "mpeg2video", "-q:v", "4"}
	}
	args := []string{"-c:v", "libx264", "-preset", "veryfast", "-crf", "21"}
	if cpu {
		args = append(args, "-tune", "fastdecode")
	}
	return args
}

// partPath es el archivo a medio escribir: oculto, porque la revisión de carpetas se salta los que empiezan por «.».
func partPath(out, ext string) string {
	return filepath.Join(filepath.Dir(out), "."+backend.Stem(out)+".part."+ext)
}

// converted es el resultado de una conversión.
type converted struct {
	out, encoder string
	reused       bool
}

// convert pasa un vídeo a esa altura y esos fps como máximo, en el formato codec («auto»: el que mejor decodifica la
// gráfica, ver hw.Info.Target). Con «auto» también convierte si el formato no le conviene a la gráfica (p. ej. AV1 en
// una gráfica que no lo decodifica). force: aunque no cambie el tamaño ni los fps. Informa del avance en bar.
func convert(src string, maxH, maxFps int, force bool, codec string, bar progress) (converted, error) {
	i, err := probe(src)
	if err != nil {
		return converted{}, err
	}
	if gpu.Old() { // lo decodifica el procesador: pequeño y a 30 fps
		maxH, maxFps = min(maxH, gpu.MaxHeight), min(maxFps, gpu.MaxFps)
	}
	w, h := targetSize(i, maxH)
	fps := targetFps(i, maxFps)
	changeFps := math.Abs(i.fps-float64(fps)) > 0.5
	resize := changeFps || h < i.height&^1
	info := hardware()
	target := info.Target(codec, i.codec, i.bits, resize || force)
	if target == "" || !resize && target == i.codec && info.Suits(i.codec, i.bits) {
		return converted{}, fmt.Errorf("no hace falta: el vídeo ya es %d×%d a %.0f fps en %s, que tu equipo reproduce bien",
			i.width, i.height, math.Round(i.fps), hw.Name(i.codec))
	}
	out := outputPath(src, h, fps, target)
	if _, err := probe(out); err == nil {
		return converted{out, "existente", true}, nil
	}
	filter := fmt.Sprintf("scale=%d:%d", w, h)
	if changeFps {
		filter = fmt.Sprintf("fps=%d,%s", fps, filter)
	}
	// Medido (T480s, 4K→1080p de 14 s): libx264 veryfast 9,6 s y 3,7 MB con SSIM 0,987, frente a 14-15 s y 7-12 MB por
	// VA-API (scale_vaapi falla al redimensionar con iHD + ffmpeg 6.1, y el camino híbrido es más lento). Por eso se
	// convierte con el procesador, a prioridad baja (nice) para que el escritorio no se trabe.
	tmp := partPath(out, "mp4")
	args := []string{"-n", "10", "ffmpeg", "-hide_banner", "-v", "error", "-nostdin", "-y", "-nostats", "-progress", "pipe:1",
		"-i", src, "-vf", filter}
	args = append(args, encoderArgs(target, !info.HWDecodes(target, 8))...)
	c := exec.Command("nice", append(args, "-pix_fmt", "yuv420p",
		"-map", "0:v:0", "-map", "0:a?", "-c:a", "copy", "-movflags", "+faststart", tmp)...)
	err = runFfmpeg(c, tmp, i.duration, bar)
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		os.Remove(tmp)
		return converted{}, err
	}
	bar.report(100)
	return converted{out, hw.Encoder[target], false}, nil
}

// runFfmpeg ejecuta y va informando del avance según la duración del vídeo.
func runFfmpeg(c *exec.Cmd, tmp string, duration float64, bar progress) error {
	var stderr bytes.Buffer
	c.Stderr = &stderr
	stdout, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return fmt.Errorf("no se pudo ejecutar ffmpeg: %w", err)
	}
	last := -1
	for s := bufio.NewScanner(stdout); s.Scan(); {
		v, ok := strings.CutPrefix(s.Text(), "out_time_us=")
		us, err := strconv.ParseFloat(v, 64)
		if !ok || err != nil || duration <= 0 {
			continue
		}
		if pct := int(min(max(us/1e6/duration*100, 0), 99)); pct != last {
			last = pct
			bar.report(pct)
		}
	}
	io.Copy(io.Discard, stdout)
	if c.Wait() != nil || !sys.NotEmpty(tmp) {
		return errors.New(sys.LastLine(stderr.String(), "ffmpeg falló"))
	}
	return nil
}

// progress es la parte de la barra de la interfaz que corresponde a una tarea (p. ej. 60-100 % cuando antes hubo una
// descarga). La interfaz lee las líneas «progress N» de la salida.
type progress struct{ from, span int }

var wholeBar = progress{0, 100}

func (p progress) report(pct int) {
	fmt.Println("progress", p.from+min(max(pct, 0), 100)*p.span/100)
}

// ── Imágenes ────────────────────────────────────────────────────────────────

// dirWritable prueba a crear un archivo (los permisos solos no bastan para saberlo).
func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".wlselector-escritura-")
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(f.Name())
	return true
}

// frame es cómo queda la imagen en una pantalla de sw×sh: sx/sy = píxeles de pantalla por píxel de la imagen en
// horizontal y en vertical (distintos = imagen estirada); (x, y) = esquina superior izquierda de la imagen en la
// pantalla (puede ser negativa). Lo que no cubra se rellena con la imagen desenfocada, o de negro.
type frame struct {
	sw, sh       int
	sx, sy, x, y float64
	black        bool
}

// coverFrame es lo que hace el escritorio por defecto: cubrir la pantalla, centrada.
func coverFrame(iw, ih, sw, sh int) frame {
	s := max(float64(sw)/float64(iw), float64(sh)/float64(ih))
	return frame{sw: sw, sh: sh, sx: s, sy: s, x: (float64(sw) - float64(iw)*s) / 2, y: (float64(sh) - float64(ih)*s) / 2}
}

// filter es el filtro de ffmpeg del encuadre de una imagen de iw×ih. Solo se escala la parte visible (rápido aunque el
// zoom sea grande).
func (f frame) filter(iw, ih int) (string, error) {
	fg, px, py, err := f.visible(iw, ih, "lanczos")
	if err != nil {
		return "", err
	}
	if f.black {
		return fmt.Sprintf("color=c=black:s=%dx%d:d=1[bg];[0:v]%s[fg];[bg][fg]overlay=%d:%d:shortest=1,format=yuvj444p", f.sw, f.sh, fg, px, py), nil
	}
	return fmt.Sprintf("[0:v]split=2[a][b];"+
		"[a]scale=%d:%d:force_original_aspect_ratio=increase,crop=%[1]d:%[2]d,gblur=sigma=30,eq=brightness=-0.06[bg];"+
		"[b]%[3]s[fg];[bg][fg]overlay=%[4]d:%[5]d,format=yuvj444p", f.sw, f.sh, fg, px, py), nil
}

// videoFilter es lo mismo para cada fotograma de un vídeo a fps fotogramas por segundo; la salida se llama [v]. El
// desenfoque del fondo se hace a un cuarto del tamaño (en un vídeo se repite en cada fotograma: así es mucho más rápido
// y, desenfocado, no se nota).
func (f frame) videoFilter(iw, ih, fps int) (string, error) {
	fg, px, py, err := f.visible(iw, ih, "bicubic")
	if err != nil {
		return "", err
	}
	if f.black {
		return fmt.Sprintf("color=c=black:s=%dx%d:r=%d[bg];[0:v]fps=%[3]d,%[4]s[fg];[bg][fg]overlay=%[5]d:%[6]d:shortest=1,format=yuv420p[v]",
			f.sw, f.sh, fps, fg, px, py), nil
	}
	qw, qh := max(f.sw/4, 2)&^1, max(f.sh/4, 2)&^1
	return fmt.Sprintf("[0:v]fps=%d,split=2[a][b];"+
		"[a]scale=%d:%d:force_original_aspect_ratio=increase,crop=%[2]d:%[3]d,gblur=sigma=8,scale=%d:%d,eq=brightness=-0.06[bg];"+
		"[b]%s[fg];[bg][fg]overlay=%d:%d,format=yuv420p[v]", fps, qw, qh, f.sw, f.sh, fg, px, py), nil
}

// visible recorta y escala la parte de la imagen que cae en la pantalla; (px, py) es dónde va.
func (f frame) visible(iw, ih int, flags string) (fg string, px, py int, err error) {
	if !(f.sx > 0 && f.sy > 0) || math.IsInf(f.sx+f.sy, 0) {
		return "", 0, 0, errors.New("escala no válida")
	}
	// En cada eje: parte de la imagen que cae dentro de la pantalla (en píxeles de la imagen) y dónde y con qué tamaño va.
	axis := func(img, screen int, scale, pos float64) (from, size, dst, at int, ok bool) {
		a := max(-pos/scale, 0)
		b := min((float64(screen)-pos)/scale, float64(img))
		if b-a < 1 {
			return 0, 0, 0, 0, false
		}
		from = int(math.Floor(a))
		size = max(min(int(math.Ceil(b)), img)-from, 1)
		dst = max(int(math.Round(float64(size)*scale)), 1)
		return from, size, dst, int(math.Round(pos + float64(from)*scale)), true
	}
	cx, cw, dw, px, okx := axis(iw, f.sw, f.sx, f.x)
	cy, ch, dh, py, oky := axis(ih, f.sh, f.sy, f.y)
	if !okx || !oky {
		return "", 0, 0, errors.New("la imagen quedó fuera de la pantalla")
	}
	return fmt.Sprintf("crop=%d:%d:%d:%d,scale=%d:%d:flags=%s", cw, ch, cx, cy, dw, dh, flags), px, py, nil
}

// scaled es el mismo encuadre en una pantalla k veces más pequeña.
func (f frame) scaled(k float64) frame {
	return frame{sw: int(math.Round(float64(f.sw)*k/2)) * 2, sh: int(math.Round(float64(f.sh)*k/2)) * 2,
		sx: f.sx * k, sy: f.sy * k, x: f.x * k, y: f.y * k, black: f.black}
}

// fitVideo encuadra un vídeo en la pantalla como fitImage (cada fotograma igual) y guarda «nombre (ancho×alto).mp4»
// junto al original, en el formato que mejor decodifica la gráfica y con el audio tal cual. fps: máximo de fotogramas
// por segundo (nunca más que el original).
func fitVideo(src string, f frame, maxFps int, codec, fallbackDir string, bar progress) (converted, error) {
	i, err := probe(src)
	if err != nil {
		return converted{}, err
	}
	if gpu.Old() { // lo decodifica el procesador: pequeño y a 30 fps
		maxFps = min(maxFps, gpu.MaxFps)
		if f.sh > gpu.MaxHeight {
			f = f.scaled(float64(gpu.MaxHeight) / float64(f.sh))
		}
	}
	f.sw, f.sh = max(f.sw&^1, 2), max(f.sh&^1, 2) // yuv420p: medidas pares
	fps := targetFps(i, maxFps)
	filter, err := f.videoFilter(i.width, i.height, fps)
	if err != nil {
		return converted{}, err
	}
	info := hardware()
	target := info.Target(codec, i.codec, i.bits, true)
	dir := filepath.Dir(src)
	if !dirWritable(dir) {
		if dir = fallbackDir; dir == "" {
			return converted{}, errors.New("no se puede escribir en la carpeta del vídeo")
		}
	}
	out := freePath(dir, func(n int) string {
		if n == 1 {
			return fmt.Sprintf("%s (%dx%d).mp4", backend.Stem(src), f.sw, f.sh)
		}
		return fmt.Sprintf("%s (%dx%d-%d).mp4", backend.Stem(src), f.sw, f.sh, n)
	})
	tmp := partPath(out, "mp4")
	args := []string{"-n", "10", "ffmpeg", "-hide_banner", "-v", "error", "-nostdin", "-y", "-nostats", "-progress", "pipe:1",
		"-i", src, "-filter_complex", filter, "-map", "[v]", "-map", "0:a?"}
	args = append(args, encoderArgs(target, !info.HWDecodes(target, 8))...)
	c := exec.Command("nice", append(args, "-c:a", "copy", "-movflags", "+faststart", tmp)...)
	err = runFfmpeg(c, tmp, i.duration, bar)
	if err == nil {
		err = os.Rename(tmp, out)
	}
	if err != nil {
		os.Remove(tmp)
		return converted{}, err
	}
	bar.report(100)
	return converted{out, hw.Encoder[target], false}, nil
}

// previewFrame es un fotograma del vídeo (a un 10 % de su duración, como mucho al segundo 3) a tamaño completo, para la
// vista previa de «Ajustar». Se guarda en la caché.
func previewFrame(src string) (string, error) {
	i, err := probe(src)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(src)
	if err != nil {
		return "", err
	}
	out := filepath.Join(sys.CacheDir(), "ajustar", fmt.Sprintf("%s-%d.jpg", backend.IDForPath(src), st.ModTime().Unix()))
	if sys.NotEmpty(out) {
		return out, nil
	}
	os.MkdirAll(filepath.Dir(out), 0o755)
	old, _ := filepath.Glob(filepath.Join(filepath.Dir(out), backend.IDForPath(src)+"-*.jpg"))
	for _, o := range old {
		os.Remove(o)
	}
	at := strconv.FormatFloat(min(i.duration/10, 3), 'f', 2, 64)
	tmp := partPath(out, "jpg")
	_, stderr, err := sys.Exec("ffmpeg", "-hide_banner", "-v", "error", "-nostdin", "-y", "-ss", at, "-i", src,
		"-frames:v", "1", "-q:v", "2", tmp)
	if err != nil || !sys.NotEmpty(tmp) {
		os.Remove(tmp)
		return "", errors.New(sys.LastLine(stderr, "ffmpeg falló"))
	}
	return out, os.Rename(tmp, out)
}

// freePath es el primer nombre libre: name(1), name(2)… (así nunca se pisa un archivo que el escritorio está mostrando).
func freePath(dir string, name func(n int) string) string {
	for n := 1; ; n++ {
		if p := filepath.Join(dir, name(n)); !sys.Exists(p) {
			return p
		}
	}
}

// freeImagePath: «fondo (1920x1080).jpg», «fondo (1920x1080-2).jpg»…
func freeImagePath(dir, stem string, sw, sh int) string {
	return freePath(dir, func(n int) string {
		if n == 1 {
			return fmt.Sprintf("%s (%dx%d).jpg", stem, sw, sh)
		}
		return fmt.Sprintf("%s (%dx%d-%d).jpg", stem, sw, sh, n)
	})
}

// fitImage ajusta una imagen a la pantalla y guarda un JPG de máxima calidad junto al original (que no se toca). Con f
// nil: como la muestra el escritorio (cubrir y centrar), y solo si sobra imagen. Si la carpeta del original no admite
// escritura (p. ej. los fondos del sistema), la copia va a fallbackDir (la carpeta de fondos).
func fitImage(src string, sw, sh int, fallbackDir string, f *frame) (converted, error) {
	i, err := probe(src)
	if err != nil {
		return converted{}, err
	}
	if f == nil {
		if i.width <= sw && i.height <= sh {
			return converted{}, fmt.Errorf("no hace falta: la imagen ya es %d×%d (tu pantalla es %d×%d)", i.width, i.height, sw, sh)
		}
		c := coverFrame(i.width, i.height, sw, sh)
		f = &c
	}
	filter, err := f.filter(i.width, i.height)
	if err != nil {
		return converted{}, err
	}
	dir := filepath.Dir(src)
	if !dirWritable(dir) {
		if dir = fallbackDir; dir == "" {
			return converted{}, errors.New("no se puede escribir en la carpeta de la imagen")
		}
	}
	out := freeImagePath(dir, backend.Stem(src), f.sw, f.sh)
	tmp := partPath(out, "jpg")
	wholeBar.report(10)
	// Máxima calidad de JPG: medido con una ilustración 1915×2456 → 1,7 MB y SSIM 0,979 (con -q:v 2: 0,97 MB pero SSIM
	// 0,956, se notaba en los detalles finos).
	_, stderr, err := sys.Exec("nice", "-n", "10", "ffmpeg", "-hide_banner", "-v", "error", "-nostdin", "-y", "-i", src,
		"-filter_complex", filter, "-frames:v", "1", "-qmin", "1", "-q:v", "1", tmp)
	if err != nil || !sys.NotEmpty(tmp) {
		os.Remove(tmp)
		return converted{}, errors.New(sys.LastLine(stderr, "ffmpeg falló"))
	}
	if err := os.Rename(tmp, out); err != nil {
		return converted{}, err
	}
	wholeBar.report(100)
	return converted{out, "ffmpeg (jpg)", false}, nil
}
