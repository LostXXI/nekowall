// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"github.com/LostXXI/wlselector/internal/backend"
	"math"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/jsonv"
	"github.com/LostXXI/wlselector/internal/qml"
)

// Tareas largas con barra de progreso: ajustar imágenes, convertir vídeos y descargar enlaces.

// job es un fondo que ajustar a la pantalla: un vídeo, o una imagen con su encuadre.
type job struct {
	path, name string
	args       []string
}

// taskQueue hace una conversión cada vez: ffmpeg ya usa todos los núcleos.
type taskQueue struct {
	queue        []job
	running      bool
	done, failed int
}

func (b *bridge) connectTasks() {
	b.largePolicy = qml.Setting("video/largePolicy", "ask")
	b.Do("setLargeVideoPolicy", func(a qml.Args) { b.setLargePolicy(a.Str(0)) })
	b.Set(map[string]any{"largeVideoPolicy": b.largePolicy})
	b.Do("requestOptimize", func(a qml.Args) { b.requestOptimize(a.Str(0)) })
	b.codecPolicy = qml.Setting("video/codecPolicy", "auto")
	b.Do("setCodecPolicy", func(a qml.Args) { b.setCodecPolicy(a.Str(0)) })
	b.Set(map[string]any{"codecPolicy": b.codecPolicy})
	b.Do("refreshHardware", func(qml.Args) { b.loadHardware(true) })
	b.loadHardware(false)
	b.Do("optimizeVideos", func(a qml.Args) { b.optimizeVideos(a.At(0).List(), a.Str(1), a.Str(2)) })
	b.Do("openAdjust", func(a qml.Args) { b.openAdjust(a.Str(0), a.Str(1)) })
	b.Do("adjustImage", func(a qml.Args) {
		b.adjustImage(a.Str(0), a.Str(1), a.Num(2), a.Num(3), a.Num(4), a.Num(5), a.Str(6), a.Bool(7))
	})
	b.Handle("clipboardUrl", func(qml.Args) any { return linkIn(qml.Clipboard()) })
	b.Do("linkInfo", func(a qml.Args) { b.linkInfo(strings.TrimSpace(a.Str(0))) })
	b.Do("linkPreview", func(a qml.Args) { b.linkPreview(a.Str(0)) })
	b.Do("linkDownload", func(a qml.Args) {
		b.linkDownload(a.Str(0), a.Str(1), a.Int(2), a.Bool(3), a.Str(4), a.Bool(5), a.Bool(6))
	})
	b.Do("setLinkAudio", func(a qml.Args) {
		qml.SetSetting(linkAudioKey, a.Bool(0))
		b.Set(map[string]any{"linkAudio": a.Bool(0)})
	})
}

func (b *bridge) showTask(text string) {
	b.Set(map[string]any{"taskActive": b.tasks.running, "taskProgress": 0, "taskText": text})
}

// runTask llama a la CLI contando el avance («progress N»). done recibe la última línea JSON, en el hilo principal.
func (b *bridge) runTask(done func(result), args ...string) {
	go func() {
		var stderr bytes.Buffer
		c := exec.Command(b.cli, args...)
		c.Stderr = &stderr
		last := ""
		stdout, err := c.StdoutPipe()
		if err == nil {
			err = c.Start()
		}
		if err == nil {
			for s := bufio.NewScanner(stdout); s.Scan(); {
				if p, ok := strings.CutPrefix(s.Text(), "progress "); ok {
					if n, err := strconv.Atoi(p); err == nil {
						qml.Post(func() { b.Set(map[string]any{"taskProgress": n}) })
					}
				} else if strings.HasPrefix(s.Text(), "{") {
					last = s.Text()
				}
			}
			err = c.Wait()
		}
		r := result{last, b.cliError(err, stderr.String())}
		qml.Post(func() { done(r) })
	}()
}

// ── Ajustar a la pantalla ───────────────────────────────────────────────────

// requestOptimize (clic derecho → «Optimizar para mi pantalla…») analiza el vídeo y, si conviene, lo ofrece.
func (b *bridge) requestOptimize(path string) {
	b.run(func(r result) {
		v := r.json().At(0)
		if msg, bad := v.Get("error").Str(); bad {
			r.err = errors.New(msg)
		} else if r.err == nil && v.Any == nil {
			r.err = errors.New("no es un vídeo")
		}
		if r.err != nil {
			b.problem("No se pudo analizar el vídeo: %v", r.err)
			return
		}
		if fps := v.Get("fps").NumOr(0); !b.isLarge(v) && fps <= 31 && v.Get("suits").BoolOr(true) {
			b.notice("«%s» ya es adecuado para tu pantalla y tu gráfica (%d×%d, %.0f fps, %s)", v.Get("name").StrOr(""),
				v.Get("width").Int(), v.Get("height").Int(), math.Round(fps), v.Get("codecName").StrOr(""))
			return
		}
		b.Emit("optimizeOffer", []any{v.Any})
	}, "probe", path)
}

// openAdjust abre la ventana «Ajustar»; antes averigua el original, si es una copia ya ajustada.
func (b *bridge) openAdjust(path, name string) {
	b.run(func(r result) {
		if r.err != nil {
			b.problem("No se pudo abrir el fondo: %v", r.err)
			return
		}
		o := r.json()
		b.Emit("adjustReady", map[string]any{"target": path, "name": name, "source": o.Get("source").Any,
			"preview": o.Get("preview").Any, "video": o.Get("video").BoolOr(false),
			"width": o.Get("width").Any, "height": o.Get("height").Any})
	}, "fit-source", path)
}

// adjustImage crea una copia con ese encuadre. scaleX/scaleY = píxeles de pantalla por píxel de imagen (distintos =
// estirada); x,y = esquina de la imagen en la pantalla.
func (b *bridge) adjustImage(target, name string, scaleX, scaleY, x, y float64, fill string, applyNow bool) {
	if slices.ContainsFunc(b.tasks.queue, func(j job) bool { return j.path == target }) {
		return
	}
	s := b.fitScreen()
	num := func(f float64, format byte, prec int) string { return strconv.FormatFloat(f, format, prec, 64) }
	args := []string{"optimize", target, "--width", strconv.Itoa(s.Width), "--height", strconv.Itoa(s.Height), "--replace-in-library"}
	if scaleX > 0 && scaleY > 0 {
		if fill == "" {
			fill = "blur"
		}
		args = append(args, "--scale-x", num(scaleX, 'g', 10), "--scale-y", num(scaleY, 'g', 10),
			"--x", num(x, 'f', 2), "--y", num(y, 'f', 2), "--fill", fill)
	}
	if backend.KindOf(target) == backend.Video {
		args = append(args, "--fps", "60") // los de un vídeo: los suyos, hasta 60
	}
	if applyNow {
		args = append(args, "--apply")
		if m := b.resolvedScreen(); m != "" {
			args = append(args, "--monitor", m)
		}
	}
	b.enqueue(job{target, name, args})
}

// optimizeVideos convierte esos vídeos. choice: «30» o «60» (a la altura de la pantalla con esos fps como máximo) u
// «orig» (mismo tamaño y fps: solo cambia el formato). codec: «auto» (el que mejor decodifica la gráfica) o un códec.
func (b *bridge) optimizeVideos(videos []jsonv.V, choice, codec string) {
	if codec == "" {
		codec = "auto"
	}
	s := b.primaryScreen()
	var jobs []job
	for _, v := range videos {
		p := v.Get("path").StrOr("")
		height, fps := min(s.Width, s.Height), 30
		switch choice {
		case "60":
			fps = 60
		case "orig":
			if codec == "auto" && v.Get("suits").BoolOr(false) { // ya conviene: solo era grande, y se pidió no tocar el tamaño
				continue
			}
			height, fps = max(v.Get("height").Int(), 1), max(int(math.Ceil(v.Get("fps").NumOr(30))), 1)
		}
		jobs = append(jobs, job{p, v.Get("name").StrOr(""), []string{"optimize", p, "--height", strconv.Itoa(height),
			"--fps", strconv.Itoa(fps), "--codec", codec, "--replace-in-library"}})
	}
	b.enqueue(jobs...)
}

// loadHardware lee el análisis de las gráficas (`wlselector hw --json`; con refresh lo repite aunque nada haya cambiado).
func (b *bridge) loadHardware(refresh bool) {
	args := []string{"hw", "--json"}
	if refresh {
		args = append(args, "--refresh")
	}
	b.run(func(r result) {
		if r.err != nil {
			b.problem("No se pudieron analizar las gráficas: %v", r.err)
			return
		}
		b.Set(map[string]any{"hardware": r.json().Any})
		if refresh {
			b.notice("Gráficas analizadas de nuevo")
		}
	}, args...)
}

func (b *bridge) setCodecPolicy(c string) {
	if c == b.codecPolicy || c == "" {
		return
	}
	b.codecPolicy = c
	qml.SetSetting("video/codecPolicy", c)
	b.Set(map[string]any{"codecPolicy": c})
}

func (b *bridge) enqueue(jobs ...job) {
	b.tasks.queue = append(b.tasks.queue, jobs...)
	if !b.tasks.running {
		b.tasks.done, b.tasks.failed = 0, 0
		b.nextJob()
	}
}

func (b *bridge) nextJob() {
	t := &b.tasks
	if len(t.queue) == 0 {
		t.running = false
		b.showTask("")
		if t.failed > 0 {
			b.problem("Optimización: %d listos, %d con error", t.done, t.failed)
		} else if t.done > 0 {
			b.notice("Listo: %d fondo(s) ajustados a tu pantalla (el original sigue en su carpeta)", t.done)
		}
		b.thumbsRequested = false
		b.loadList()
		b.loadStatus() // si era el fondo puesto, ahora es la copia
		return
	}
	j := t.queue[0]
	t.queue, t.running = t.queue[1:], true
	text := fmt.Sprintf("Ajustando «%s»", j.name)
	if n := len(t.queue); n > 0 {
		text += fmt.Sprintf(" (quedan %d)", n)
	}
	b.showTask(text)
	b.runTask(func(r result) {
		if r.err != nil {
			t.failed++
			b.problem("No se pudo ajustar «%s»: %v", j.name, r.err)
		} else {
			t.done++
		}
		b.nextJob()
	}, j.args...)
}

// ── Descargar con enlace ────────────────────────────────────────────────────

// linkIn es el enlace de un texto copiado, o "".
func linkIn(text string) string {
	text = strings.TrimSpace(text)
	if (strings.HasPrefix(text, "https://") || strings.HasPrefix(text, "http://")) && !strings.Contains(text, "\n") {
		return text
	}
	return ""
}

func (b *bridge) linkInfo(url string) {
	b.run(func(r result) {
		if r.err != nil {
			b.Emit("linkInfoFailed", url, r.err.Error())
			return
		}
		b.Emit("linkInfoReady", url, r.json().Any)
	}, "link-info", url)
}

// linkPreview pide una vista previa corta en H.264 hecha con ffmpeg (para vídeos que Qt no puede abrir, p. ej. AV1).
func (b *bridge) linkPreview(url string) {
	b.run(func(r result) {
		if path := r.json().Get("path").StrOr(""); r.err == nil && path != "" {
			b.Emit("linkPreviewReady", url, path)
		} else {
			b.Emit("linkPreviewFailed", url, fmt.Sprint(r.err))
		}
	}, "link-preview", url)
}

// linkAudioKey: la casilla «Con audio» de «Descargar con enlace» recuerda lo último elegido.
const linkAudioKey = "links/audio"

func (b *bridge) linkDownload(url, format string, convertTo int, reencode bool, title string, applyAfter, audio bool) {
	if b.tasks.running {
		b.problem("Espera a que termine la tarea en curso")
		return
	}
	b.tasks.running = true
	b.showTask(fmt.Sprintf("Descargando «%s»", title))
	args := []string{"link-download", url, "--format", format, "--title", title}
	if convertTo > 0 {
		args = append(args, "--convert", strconv.Itoa(convertTo))
	}
	if reencode {
		args = append(args, "--reencode")
	}
	if audio {
		args = append(args, "--audio")
	}
	b.runTask(func(r result) {
		b.tasks.running = false
		b.showTask("")
		path := r.json().Get("path").StrOr("")
		var missing []string
		for _, m := range r.json().Get("missing").List() {
			if t, ok := m.Str(); ok {
				missing = append(missing, t)
			}
		}
		switch {
		case r.err != nil || path == "":
			b.problem("No se pudo descargar «%s»: %v", title, r.err)
			if r.err != nil && strings.Contains(r.err.Error(), "iniciar sesión en Steam") {
				b.Emit("steamLoginNeeded")
			}
		case applyAfter:
			b.applyFile(path) // también lo añade a la biblioteca
		default:
			b.doImport([]string{path}, nil, "", "")
			b.notice("Descargado en «%s»: %s", filepath.Base(filepath.Dir(path)), filepath.Base(path))
		}
		if r.err == nil && path != "" && len(missing) > 0 {
			b.notice("La escena se grabó sin: %s (WLSelector aún no sabe dibujarlo)", strings.Join(missing, ", "))
		}
		if len(b.tasks.queue) > 0 { // lo que se pidió ajustar durante la descarga
			b.nextJob()
		}
	}, args...)
}
