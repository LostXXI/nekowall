// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package livefeed muestra las escenas en vivo en los escritorios que ponen los vídeos con mpv (X11 con xwinwrap,
// Wayland con mpvpaper): por cada pantalla, una tubería (FIFO) en la que `wlselector _scene --fifo` escribe la escena
// como vídeo y4m, y mpv la reproduce como si fuera un vídeo. Así las escenas tienen todo lo de los vídeos: pausas
// (mpv deja de leer y la escena deja de dibujarse), varias pantallas, «mostrar escritorio»…
package livefeed

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Is dice si el fondo es una escena.
func Is(path string) bool { return backend.KindOf(path) == backend.Scene }

// Moving dice si el fondo se reproduce con mpv: un vídeo o una escena.
func Moving(path string) bool {
	k := backend.KindOf(path)
	return k == backend.Video || k == backend.Scene
}

var notSafe = regexp.MustCompile(`[^A-Za-z0-9-]`)

func file(monitor, ext string) string {
	return filepath.Join(sys.RuntimeDir(), "vivo-"+notSafe.ReplaceAllString(monitor, "_")+ext)
}

// Fifo es la tubería de la escena de esa pantalla.
func Fifo(monitor string) string { return file(monitor, ".y4m") }

// Start lanza el dibujo en vivo de la escena para esa pantalla (cerrando el anterior) y da la tubería que se le pasa
// a mpv en vez del vídeo. mouseLayer: en Wayland, la capa («background», «bottom») donde poner la capa transparente
// que recibe el ratón (ver internal/wl); "" = sin ratón (o X11, donde se lee directamente).
func Start(scene string, m backend.Monitor, mouseLayer string) (string, error) {
	Stop(m.Name)
	fifo := Fifo(m.Name)
	if err := os.MkdirAll(filepath.Dir(fifo), 0o700); err != nil {
		return "", err
	}
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		return "", fmt.Errorf("no se pudo crear %s: %w", fifo, err)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	w, h := m.Width, m.Height
	if w <= 0 || h <= 0 {
		w, h = 1920, 1080
	}
	args := []string{"_scene", scene, "--fifo", fifo, "--size", fmt.Sprintf("%dx%d", w, h), "--at", fmt.Sprintf("%d,%d", m.X, m.Y),
		"--output", m.Name}
	if mouseLayer != "" {
		args = append(args, "--layer", mouseLayer)
	}
	pid, err := sys.Detach(exec.Command(exe, args...))
	if err != nil {
		os.Remove(fifo)
		return "", err
	}
	os.WriteFile(file(m.Name, ".pid"), []byte(strconv.Itoa(pid)), 0o600)
	return fifo, nil
}

// Stop cierra el dibujo en vivo de esa pantalla, si lo hay.
func Stop(monitor string) {
	pidFile := file(monitor, ".pid")
	if b, err := os.ReadFile(pidFile); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && sys.IsProgram(pid, "wlselector") &&
			slices.Contains(sys.Cmdline(pid), "_scene") {
			sys.Term(pid)
		}
	}
	os.Remove(pidFile)
	os.Remove(Fifo(monitor))
}

// MpvOptions son las opciones de mpv para una escena (sin «--»): mostrar cada fotograma en cuanto llega (la escena
// ya va a su ritmo) y sin leer por adelantado (el ratón y las pausas se notan al momento).
func MpvOptions() []string {
	return []string{"untimed", "cache=no", "demuxer-readahead-secs=0", "demuxer-max-bytes=32MiB", "hwdec=no"}
}

// Still es una imagen fija de la escena para poner debajo de ella (~/.cache/wlselector/frame-<id>.png), dibujada con
// las opciones elegidas. "" si no se pudo.
func Still(scene string) string {
	out := filepath.Join(sys.CacheDir(), "frame-"+backend.IDForPath(scene)+".png")
	if sys.Fresh(out, scene) {
		return out
	}
	exe, err := os.Executable()
	if err != nil || os.MkdirAll(sys.CacheDir(), 0o755) != nil {
		return ""
	}
	if sys.OK(exe, "scene", "frame", scene, "--out", out, "--size", "1920x1080") && sys.NotEmpty(out) {
		return out
	}
	return ""
}
