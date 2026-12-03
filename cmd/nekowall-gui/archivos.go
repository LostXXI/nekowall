// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package main

import (
	"bufio"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	ui "github.com/LostXXI/nekowall/app/qml"
	"github.com/LostXXI/nekowall/internal/qml"
	"github.com/LostXXI/nekowall/internal/sys"
)

// uiDir deja los archivos QML (que van dentro del programa) en ~/.cache/nekowall/qml-<versión>. Como archivos normales, Qt
// guarda su versión ya compilada y las siguientes veces abre más rápido. Cada versión de NekoWall usa su carpeta.
func uiDir() (string, error) {
	names, err := fs.Glob(ui.Files, "*.qml")
	if err != nil {
		return "", err
	}
	texts := make([][]byte, len(names))
	h := sha256.New()
	for i, n := range names {
		if texts[i], err = ui.Files.ReadFile(n); err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%s %d\n", n, len(texts[i]))
		h.Write(texts[i])
	}
	dir := filepath.Join(sys.CacheDir(), fmt.Sprintf("qml-%x", h.Sum(nil)[:6]))
	if sys.IsDir(dir) {
		return dir, nil
	}
	// Se escribe aparte y se renombra: si dos ventanas se abren a la vez, ninguna ve la carpeta a medias.
	if err := os.MkdirAll(sys.CacheDir(), 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(sys.CacheDir(), ".qml-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	for i, n := range names {
		if err := os.WriteFile(filepath.Join(tmp, n), texts[i], 0o644); err != nil {
			return "", err
		}
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return "", err
	}
	old, _ := filepath.Glob(filepath.Join(sys.CacheDir(), "qml-*"))
	if err := os.Rename(tmp, dir); err != nil && !sys.IsDir(dir) {
		return "", err
	}
	for _, d := range old { // versiones anteriores
		if d != dir {
			os.RemoveAll(d)
		}
	}
	return dir, nil
}

// ── Ilustración del selector ────────────────────────────────────────────────

// mascotSettings es la imagen elegida y su punto focal. "" = desactivada.
func mascotSettings() (file string, x, y float64) {
	if qml.Setting("hud/showMascot", "true") != "true" {
		return "", 0, 0
	}
	num := func(key, d string) float64 { f, _ := strconv.ParseFloat(qml.Setting(key, d), 64); return f }
	return qml.Setting("hud/mascot", filepath.Join(sys.DataHome(), "nekowall/mascota.jpg")),
		num("hud/mascotFocusX", "0.63"), num("hud/mascotFocusY", "0.47")
}

// mascotURL es la ilustración ya preparada para el selector: recortada al panel derecho, con el fundido y la opacidad
// incluidos (se crea una vez en ~/.cache/nekowall). Así el selector solo dibuja una imagen, sin capas ni máscaras.
func mascotURL(file string, focusX, focusY float64, screens []qml.Screen) string {
	st, err := os.Stat(file)
	if err != nil || file == "" {
		return ""
	}
	var scr qml.Screen
	for _, s := range screens {
		if s.Primary {
			scr = s
		}
	}
	if scr.Width == 0 {
		return ""
	}
	key := sha256.Sum256(fmt.Appendf(nil, "%s|%d|%g|%g|%dx%d", file, st.ModTime().Unix(), focusX, focusY, scr.Width, scr.Height))
	out := filepath.Join(sys.CacheDir(), fmt.Sprintf("ilustracion-%x.png", key[:8]))
	if !sys.Exists(out) && bakeMascot(file, out, focusX, focusY, scr.Width, scr.Height) != nil {
		return ""
	}
	return (&url.URL{Scheme: "file", Path: out}).String()
}

// bakeMascot: el panel es el 62 % derecho de la pantalla; la ilustración va a 1,3 veces la altura de la pantalla con su
// punto focal en (78 %, 22 %) del panel, con un fundido hacia la izquierda y opacidad 0,8.
func bakeMascot(src, out string, focusX, focusY float64, sw, sh int) error {
	panel := int(math.Round(float64(sw) * 0.62))
	h := int(math.Round(float64(sh) * 1.3))
	// ffmpeg la lee (cualquier formato), la escala y la coloca; aquí solo se aplica el fundido.
	pos := func(size, focus float64, iw string) string { return fmt.Sprintf("%.0f-%s*%g", size, iw, focus) }
	filter := fmt.Sprintf("scale=-1:%d:flags=lanczos,format=rgba,pad=iw+%d:ih+%d:%d:%d:color=black@0,crop=%d:%d:'%d-(%s)':'%d-(%s)'",
		h, 2*panel, 2*sh, panel, sh, panel, sh,
		panel, pos(float64(panel)*0.78, focusX, fmt.Sprintf("(iw-%d)", 2*panel)),
		sh, pos(float64(sh)*0.22, focusY, fmt.Sprintf("(ih-%d)", 2*sh)))
	raw, stderr, err := sys.Exec("ffmpeg", "-v", "error", "-nostdin", "-i", src, "-vf", filter, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "rgba", "-")
	if err != nil || len(raw) != panel*sh*4 {
		return fmt.Errorf("ffmpeg: %s", strings.TrimSpace(stderr))
	}
	img := &image.NRGBA{Pix: []byte(raw), Stride: panel * 4, Rect: image.Rect(0, 0, panel, sh)}
	for x := range panel {
		a := fadeAt(float64(x) / float64(panel))
		for y := range sh {
			p := &img.Pix[y*img.Stride+x*4+3]
			*p = uint8(math.Round(float64(*p) * a))
		}
	}
	old, _ := filepath.Glob(filepath.Join(sys.CacheDir(), "ilustracion-*.png"))
	tmp := out + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, img)
	if e := w.Flush(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	for _, o := range old { // otra imagen u otra resolución
		os.Remove(o)
	}
	return os.Rename(tmp, out)
}

// fadeAt es la opacidad en esa fracción del ancho del panel: 0 a la izquierda, 0,8 desde el 70 %.
func fadeAt(t float64) float64 {
	switch {
	case t < 0.35:
		return 0.8 / 3 * t / 0.35
	case t < 0.7:
		return 0.8/3 + (0.8-0.8/3)*(t-0.35)/0.35
	}
	return 0.8
}
