// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package pause tiene lo común a los vídeos de fondo de MATE, niri y wlroots: ajustes de pausa, batería,
// órdenes a mpv y el fotograma que va debajo del vídeo.
package pause

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LostXXI/wlselector/internal/backend"
	"github.com/LostXXI/wlselector/internal/gpu"
	"github.com/LostXXI/wlselector/internal/livefeed"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Modos de pausa (los mismos que el plugin de vídeo de KDE).
const (
	WhenBig     = 0 // ventana maximizada o a pantalla completa
	WhenActive  = 1 // ventana activa
	WhenVisible = 2 // cualquier ventana visible
	Never       = 3
)

// Settings son las opciones de Ajustes → «Vídeo: pausa y ahorro».
type Settings struct {
	Mode           int
	BatteryPauses  bool
	BatteryPercent int
	Sound          bool // el sonido de los vídeos (se para con el vídeo cuando se pausa)
	Volume         int  // 0-100
}

// Default son los valores por defecto del plugin de KDE (main.xml de Smart Video Wallpaper Reborn), salvo el volumen:
// el sonido va apagado y, al encenderlo, empieza a la mitad.
func Default() Settings {
	return Settings{Mode: WhenBig, BatteryPauses: true, BatteryPercent: 10, Volume: 50}
}

// Validate comprueba los rangos.
func (s Settings) Validate() error {
	if s.Mode < 0 || s.Mode > 3 || s.BatteryPercent < 0 || s.BatteryPercent > 100 || s.Volume < 0 || s.Volume > 100 {
		return fmt.Errorf("valores fuera de rango: modo %d (0-3), batería %d %% (0-100), volumen %d (0-100)",
			s.Mode, s.BatteryPercent, s.Volume)
	}
	return nil
}

// AudioOptions son las opciones de sonido de mpv (sin «--»).
func (s Settings) AudioOptions() []string {
	if !s.Sound {
		return []string{"no-audio"}
	}
	return []string{fmt.Sprintf("volume=%d", s.Volume)}
}

// SetSound cambia el sonido de un mpv que ya está en marcha («aid»: la pista de audio; no = sin sonido).
func SetSound(socket string, s Settings) bool {
	aid := `"no"`
	if s.Sound {
		aid = `"auto"`
	}
	return Send(socket, fmt.Sprintf(`{"command":["set_property","volume",%d]}`, s.Volume)) &&
		Send(socket, `{"command":["set_property","aid",`+aid+`]}`)
}

func atMost(v string, max, d int) int {
	if n, err := strconv.Atoi(v); err == nil && n >= 0 && n <= max {
		return n
	}
	return d
}

// Load lee los ajustes de un estado; lo que falte o no valga toma el valor por defecto.
func Load(get func(key string) (string, bool)) Settings {
	s := Default()
	if v, ok := get("pause_mode"); ok {
		s.Mode = atMost(v, 3, s.Mode)
	}
	if v, ok := get("battery_pauses"); ok {
		s.BatteryPauses = v == "true"
	}
	if v, ok := get("battery_level"); ok {
		s.BatteryPercent = atMost(v, 100, s.BatteryPercent)
	}
	if v, ok := get("sound"); ok {
		s.Sound = v == "true"
	}
	if v, ok := get("volume"); ok {
		s.Volume = atMost(v, 100, s.Volume)
	}
	return s
}

// Save escribe los ajustes en un estado.
func (s Settings) Save(set func(key, value string)) {
	set("pause_mode", strconv.Itoa(s.Mode))
	set("battery_pauses", strconv.FormatBool(s.BatteryPauses))
	set("battery_level", strconv.Itoa(s.BatteryPercent))
	set("sound", strconv.FormatBool(s.Sound))
	set("volume", strconv.Itoa(s.Volume))
}

// LoadFile y SaveFile son lo mismo sobre un archivo de estado de WLSelector.
func LoadFile(path string) Settings {
	st := sys.ReadState(path)
	return Load(func(k string) (string, bool) { v, ok := st[k]; return v, ok })
}

func SaveFile(path string, s Settings) error {
	st := sys.ReadState(path)
	s.Save(func(k, v string) { st[k] = v })
	return st.Write(path)
}

// LowBattery dice si hay que pausar por batería: descargándose y por debajo del nivel elegido.
func (s Settings) LowBattery() bool {
	if !s.BatteryPauses {
		return false
	}
	const base = "/sys/class/power_supply"
	ents, _ := os.ReadDir(base)
	for _, e := range ents {
		read := func(f string) string { return strings.TrimSpace(sys.ReadText(filepath.Join(base, e.Name(), f))) }
		if read("type") == "Battery" && read("status") == "Discharging" {
			if c, err := strconv.Atoi(read("capacity")); err == nil {
				return c < s.BatteryPercent
			}
		}
	}
	return false
}

// Send manda una orden (JSON) al mpv de ese socket.
func Send(socket, command string) bool {
	c, err := net.Dial("unix", socket)
	if err != nil {
		return false
	}
	defer c.Close()
	_, err = c.Write([]byte(command + "\n"))
	return err == nil
}

// Set pausa o reanuda el mpv de ese socket.
func Set(socket string, paused bool) bool {
	return Send(socket, fmt.Sprintf(`{"command":["set_property","pause",%t]}`, paused))
}

// PaperSocket es el socket IPC del mpvpaper de una pantalla (niri y wlroots).
func PaperSocket(monitor string) string {
	return filepath.Join(sys.RuntimeDir(), "mpvpaper-"+monitor+".sock")
}

// PaperOptions son las opciones de mpv para mpvpaper: en bucle, con el sonido elegido y sin la configuración ni los
// scripts personales de mpv (un script de controles dibujaría su barra encima del fondo) ni mensajes en pantalla.
func PaperOptions(socket string, s Settings) string {
	return "config=no load-scripts=no osc=no osd-level=0 osd-bar=no input-cursor=no input-default-bindings=no " +
		strings.Join(s.AudioOptions(), " ") + " loop-file=inf " + strings.Join(VideoOptions(), " ") +
		" panscan=1.0 input-ipc-server=" + socket
}

// VideoOptions es cómo decodifica y dibuja mpv: por hardware, solo con los métodos seguros. Con una gráfica antigua, con el
// procesador (no sabe H.264 y pedírselo puede colgarla), con el escalado más simple y sin el filtro de bloques donde menos se nota.
func VideoOptions() []string {
	if !gpu.Old() {
		return []string{"hwdec=auto-safe"}
	}
	return []string{"hwdec=no", "scale=bilinear", "cscale=bilinear", "dscale=bilinear", "dither-depth=no", "correct-downscaling=no",
		"linear-downscaling=no", "sigmoid-upscaling=no", "vd-lavc-fast=yes", "vd-lavc-skiploopfilter=nonref"}
}

// StillFrame es un fotograma del vídeo (~/.cache/wlselector/frame-<id>.jpg), para poner debajo de él. Se reutiliza
// mientras sea más reciente que el vídeo. "" si no se pudo crear.
func StillFrame(video string) string {
	if livefeed.Is(video) { // una escena: un fotograma dibujado
		return livefeed.Still(video)
	}
	if os.MkdirAll(sys.CacheDir(), 0o755) != nil {
		return ""
	}
	out := filepath.Join(sys.CacheDir(), "frame-"+backend.IDForPath(video)+".jpg")
	if sys.Fresh(out, video) {
		return out
	}
	// El segundo 1; si el vídeo es más corto, el primer fotograma.
	for _, at := range []string{"1", "0"} {
		c := exec.Command("ffmpeg", "-v", "error", "-y", "-nostdin", "-ss", at, "-i", video, "-frames:v", "1", "-q:v", "3", out)
		c.Stderr = os.Stderr
		if c.Run() == nil && sys.NotEmpty(out) {
			return out
		}
	}
	return ""
}
