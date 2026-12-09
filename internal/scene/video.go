// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"github.com/LostXXI/wlselector/internal/sys"
	"github.com/LostXXI/wlselector/internal/wepkg"
)

// videoTex es una textura con un vídeo dentro (en algunas escenas, el fondo entero): ffmpeg lo decodifica en bucle,
// al tamaño en que se dibuja y a los fotogramas por segundo de la escena, y cada fotograma se sube a la gráfica.
// En vivo no se espera a ffmpeg (si va lento, se repite el último fotograma); al grabar el bucle, sí.
type videoTex struct {
	tex     *texture
	cmd     *exec.Cmd
	frames  chan []byte // decodificados, en orden
	spare   chan []byte // búferes para reutilizar
	w, h    int
	shown   int     // cuántos fotogramas se han mostrado
	start   float64 // segundo de la escena en que empezó
	frameNo int     // el último fotograma de la escena en que se puso al día
}

// openVideo prepara el vídeo de una textura. nil si no se puede (sin ffmpeg, por ejemplo).
func (r *renderer) openVideo(tx *wepkg.Texture) *videoTex {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil || len(tx.Images) == 0 || len(tx.Images[0]) == 0 {
		return nil
	}
	mip := tx.Images[0][0]
	file, err := videoFile(mip.Data)
	if err != nil {
		return nil
	}
	vw, vh := float64(cmpOr(mip.Width, tx.ImageWidth)), float64(cmpOr(mip.Height, tx.ImageHeight))
	if vw <= 0 || vh <= 0 {
		vw, vh = float64(r.w), float64(r.h)
	}
	// lo justo para cubrir la imagen que se dibuja (un vídeo 4K en una pantalla 1080p se decodifica a 1080p)
	k := math.Min(1, math.Max(float64(r.w)/vw, float64(r.h)/vh))
	w, h := max(2, int(vw*k)&^1), max(2, int(vh*k)&^1)
	fps := max(1, int(math.Round(r.fps)))
	cmd := exec.Command(ff, "-nostdin", "-v", "error", "-hwaccel", "auto", "-stream_loop", "-1", "-i", file, "-an",
		"-vf", "scale="+strconv.Itoa(w)+":"+strconv.Itoa(h)+",fps="+strconv.Itoa(fps),
		"-f", "rawvideo", "-pix_fmt", "rgba", "pipe:1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	v := &videoTex{cmd: cmd, frames: make(chan []byte, 2), spare: make(chan []byte, 4), w: w, h: h, start: r.time,
		frameNo: -1}
	for range 4 {
		v.spare <- make([]byte, w*h*4)
	}
	go func() {
		defer close(v.frames)
		for buf := range v.spare {
			if _, err := io.ReadFull(out, buf); err != nil {
				return
			}
			v.frames <- buf
		}
	}()
	t := &texture{gl: upload(nil, w, h, 4, tx.Interpolate(), tx.Clamp(), false), channels: 4}
	t.res = [4]float32{float32(w), float32(h), float32(w), float32(h)}
	v.tex = t
	return v
}

// update pone el vídeo en el fotograma que toca en el segundo de la escena (una vez por fotograma).
func (v *videoTex) update(r *renderer) {
	if v.frameNo == r.frameNo {
		return
	}
	v.frameNo = r.frameNo
	want := int((r.time - v.start) * math.Round(r.fps))
	var last []byte
	for v.shown <= want {
		var buf []byte
		var ok bool
		if r.live {
			select {
			case buf, ok = <-v.frames:
			default:
			}
		} else {
			select {
			case buf, ok = <-v.frames:
			case <-time.After(10 * time.Second):
			}
		}
		if !ok {
			break
		}
		if last != nil {
			v.spare <- last
		}
		last = buf
		v.shown++
	}
	if last == nil {
		return
	}
	gl.BindTexture(glTexture2D, v.tex.gl.id)
	gl.TexSubImage2D(glTexture2D, 0, 0, 0, int32(v.w), int32(v.h), glRGBA, glUnsignedByte, unsafe.Pointer(&last[0]))
	runtime.KeepAlive(last)
	v.spare <- last
}

func (v *videoTex) close() {
	v.cmd.Process.Kill()
	v.cmd.Wait()
}

// videoFile guarda el vídeo en la caché (una sola vez por vídeo) y da su ruta: ffmpeg lo lee de ahí en bucle. Los
// que no se usan desde hace un mes se borran.
func videoFile(data []byte) (string, error) {
	dir := filepath.Join(sys.CacheDir(), "videos-de-escenas")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	file := filepath.Join(dir, hex.EncodeToString(sum[:12])+".mp4")
	now := time.Now()
	if os.Chtimes(file, now, now) == nil {
		return file, nil
	}
	old, _ := filepath.Glob(filepath.Join(dir, "*.mp4"))
	for _, f := range old {
		if st, err := os.Stat(f); err == nil && now.Sub(st.ModTime()) > 30*24*time.Hour {
			os.Remove(f)
		}
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return file, os.Rename(tmp, file)
}

func cmpOr(a, b int) int {
	if a > 0 {
		return a
	}
	return b
}
