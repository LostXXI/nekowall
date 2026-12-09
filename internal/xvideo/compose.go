// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package xvideo

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/livefeed"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Still es la imagen fija de una pantalla: su fondo, o un fotograma si es un vídeo.
type Still struct {
	Monitor backend.Monitor
	Path    string
}

// Stills son las imágenes fijas de las pantallas.
func Stills(a Assignments, mons []backend.Monitor) []Still {
	var out []Still
	for _, m := range mons {
		p := a[m.Name]
		if livefeed.Moving(p) {
			p = pause.StillFrame(p)
		}
		if p != "" {
			out = append(out, Still{m, p})
		}
	}
	return out
}

// Compose crea una imagen del tamaño de todo el escritorio con el fondo de cada pantalla recortado a su sitio
// (~/.cache/wlselector/span-<hash>.jpg), o "" si falla. Se reutiliza si ya existe la misma combinación.
func Compose(stills []Still, mons []backend.Monitor) string {
	w, h := Size(mons)
	key := fmt.Sprintf("%dx%d", w, h)
	for _, s := range stills {
		var t int64
		if st, err := os.Stat(s.Path); err == nil {
			t = st.ModTime().UnixNano()
		}
		key += fmt.Sprintf("|%s:%dx%d+%d+%d=%s@%d", s.Monitor.Name, s.Monitor.Width, s.Monitor.Height, s.Monitor.X, s.Monitor.Y, s.Path, t)
	}
	dir := sys.CacheDir()
	if os.MkdirAll(dir, 0o755) != nil {
		return ""
	}
	out := filepath.Join(dir, "span-"+backend.IDForPath(key)+".jpg")
	if !sys.Exists(out) {
		tmp := filepath.Join(dir, ".span-tmp.jpg")
		c := exec.Command("ffmpeg", append(scene(stills, w, h, "yuv420"), "-q:v", "2", tmp)...)
		c.Stderr = os.Stderr
		if c.Run() != nil || os.Rename(tmp, out) != nil {
			return ""
		}
	}
	// Composiciones viejas fuera (el escritorio ya no las usa: el nombre cambia con cada combinación).
	old, _ := filepath.Glob(filepath.Join(dir, "span-*"))
	for _, f := range old {
		if f != out {
			os.Remove(f)
		}
	}
	return out
}

// Size es el tamaño del rectángulo que abarca todas las pantallas.
func Size(mons []backend.Monitor) (w, h int) {
	w, h = 1, 1
	for _, m := range mons {
		w, h = max(w, m.X+m.Width), max(h, m.Y+m.Height)
	}
	return
}

// Pixels es la misma imagen que Compose, sin comprimir (BGRX) y de ese tamaño.
func Pixels(stills []Still, w, h int) ([]byte, error) {
	c := exec.Command("ffmpeg", append(scene(stills, w, h, "gbrp"), "-f", "rawvideo", "-pix_fmt", "bgr0", "-")...)
	c.Stderr = os.Stderr
	out, err := c.Output()
	if err != nil || len(out) != w*h*4 {
		return nil, backend.ErrCommand("ffmpeg (preparar el fondo)", "no se pudo crear la imagen; ¿está instalado ffmpeg?")
	}
	return out, nil
}

// scene son los argumentos de ffmpeg para componer un fotograma con cada fondo recortado a su pantalla. La base negra va
// en RGB: en YUV 4:2:0 (lo predeterminado) ffmpeg redondea un alto impar (p. ej. 979) y la imagen sale una línea corta.
func scene(stills []Still, w, h int, format string) []string {
	args := []string{"-v", "error", "-y", "-nostdin", "-f", "lavfi", "-i", fmt.Sprintf("color=c=black:s=%dx%d,format=gbrp", w, h)}
	var graph []string
	last := "0:v"
	for i, s := range stills {
		args = append(args, "-i", s.Path)
		graph = append(graph, fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%[2]d:%[3]d,setsar=1[s%[4]d];"+
			"[%[5]s][s%[4]d]overlay=%[6]d:%[7]d:format=%[8]s[c%[4]d]", i+1, s.Monitor.Width, s.Monitor.Height, i, last, max(s.Monitor.X, 0), max(s.Monitor.Y, 0), format))
		last = fmt.Sprintf("c%d", i)
	}
	return append(args, "-filter_complex", strings.Join(graph, ";"), "-map", "["+last+"]", "-frames:v", "1")
}
