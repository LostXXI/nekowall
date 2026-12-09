// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package paper tiene lo que niri y los compositores wlroots hacen igual: imágenes con awww, vídeos con mpvpaper
// (uno por pantalla) y el estado con los pids de cada uno.
package paper

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/livefeed"
	"github.com/LostXXI/wlselector/internal/pause"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Awww pone una imagen con awww (targets nil = todas las pantallas), arrancando su proceso si hace falta.
func Awww(path string, targets []string) error {
	ready := func() bool { _, err := sys.Run("awww", "query"); return err == nil }
	if !ready() {
		if pid, err := sys.Detach(exec.Command("awww-daemon")); err == nil {
			// Lo arrancó WLSelector: al quitar un fondo de prueba se cierra (ver StopOwnAwww).
			os.MkdirAll(sys.RuntimeDir(), 0o755)
			os.WriteFile(ownAwww(), []byte(strconv.Itoa(pid)), 0o644)
		}
		sys.WaitFor(30, 100*time.Millisecond, ready)
	}
	args := []string{"img", "--transition-type", "fade", "--transition-duration", "0.8"}
	if targets != nil {
		args = append(args, "-o", strings.Join(targets, ","))
	}
	_, err := sys.Run("awww", append(args, path)...)
	return err
}

// Kill cierra el proceso guardado en esa clave, si sigue siendo ese programa, y la olvida.
func Kill(st sys.State, key, program string) {
	if pid, err := strconv.Atoi(st[key]); err == nil && sys.IsProgram(pid, program) {
		sys.Term(pid)
	}
	delete(st, key)
}

// StopVideo cierra el mpvpaper de una pantalla (y su escena en vivo, si la tenía).
func StopVideo(monitor string, st sys.State) {
	Kill(st, "pid."+monitor, "mpvpaper")
	os.Remove(pause.PaperSocket(monitor))
	livefeed.Stop(monitor)
}

// StartVideo pone un vídeo (o una escena en vivo, ver internal/livefeed) en una pantalla, en esa capa («bottom»,
// «background»). mouse: la escena recibe el ratón (con una capa transparente encima del fondo, que se queda los clics
// sobre el escritorio: no donde el compositor usa esos clics, como el menú de labwc).
func StartVideo(layer string, m backend.Monitor, video string, st sys.State, mouse bool) error {
	monitor := m.Name
	StopVideo(monitor, st)
	sock := pause.PaperSocket(monitor)
	os.MkdirAll(filepath.Dir(sock), 0o755)
	settings := pause.Load(func(k string) (string, bool) { v, ok := st[k]; return v, ok })
	file, opts := video, pause.PaperOptions(sock, settings)
	if livefeed.Is(video) {
		mouseLayer := ""
		if mouse {
			mouseLayer = layer
		}
		fifo, err := livefeed.Start(video, m, mouseLayer)
		if err != nil {
			return err
		}
		file, opts = fifo, opts+" "+strings.Join(livefeed.MpvOptions(), " ")
	}
	pid, err := sys.Detach(exec.Command("mpvpaper", "-l", layer, "-o", opts, monitor, file))
	if err != nil {
		livefeed.Stop(monitor)
		return err
	}
	st["pid."+monitor] = strconv.Itoa(pid)
	return nil
}

// MonitorNamed es la pantalla con ese nombre (solo el nombre si no está en la lista).
func MonitorNamed(mons []backend.Monitor, name string) backend.Monitor {
	if m := backend.Find(mons, name); m != nil {
		return *m
	}
	return backend.Monitor{Name: name}
}

// Saved es el fondo guardado de una pantalla.
type Saved struct{ Monitor, Path string }

// SavedOn son los fondos guardados de las pantallas conectadas cuyo archivo sigue existiendo.
func SavedOn(st sys.State, mons []backend.Monitor) []Saved {
	var out []Saved
	for _, m := range st.Keys("mon.") {
		if p := st["mon."+m]; backend.Find(mons, m) != nil && sys.IsFile(p) {
			out = append(out, Saved{m, p})
		}
	}
	return out
}

// Watch pausa y reanuda cada vídeo según want. Termina cuando ya no queda ningún mpvpaper de WLSelector.
// want recibe las pantallas con vídeo y los ajustes, y devuelve si hay que pausar cada una.
func Watch(stateFile string, want func(monitors []string, s pause.Settings) map[string]bool) {
	paused := map[string]bool{}
	sound := map[string]pause.Settings{} // el sonido que tiene cada mpvpaper (empezó con el de los ajustes)
	for tick := 0; ; tick++ {
		st := sys.ReadState(stateFile)
		var videos []string
		for _, m := range st.Keys("pid.") {
			if pid, err := strconv.Atoi(st["pid."+m]); err == nil && sys.IsProgram(pid, "mpvpaper") {
				videos = append(videos, m)
			}
		}
		if len(videos) == 0 {
			return
		}
		s := pause.LoadFile(stateFile)
		for _, m := range videos {
			old, known := sound[m]
			if !known {
				sound[m] = s
			} else if (old.Sound != s.Sound || old.Volume != s.Volume) && pause.SetSound(pause.PaperSocket(m), s) {
				sound[m] = s
			}
		}
		for m, w := range want(videos, s) {
			was, known := paused[m]
			// Cada ~5 s se reenvía aunque no haya cambiado: si el vídeo quedó en pausa (o en marcha) por otra
			// causa, se corrige solo.
			if (!known || was != w || tick%6 == 0) && pause.Set(pause.PaperSocket(m), w) {
				paused[m] = w
			}
		}
		time.Sleep(800 * time.Millisecond)
	}
}

// SpawnWatcher arranca `wlselector <sub>` en segundo plano si no está ya en marcha.
func SpawnWatcher(sub string) {
	if sys.OtherRunning(sub) {
		return
	}
	if exe, err := os.Executable(); err == nil {
		sys.Detach(exec.Command(exe, sub))
	}
}
