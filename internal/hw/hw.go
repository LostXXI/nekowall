// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

// Package hw averigua qué tarjetas gráficas hay (integrada y dedicada), qué formatos de vídeo decodifica cada una por
// hardware y, con eso, a qué formato conviene convertir un vídeo para que el fondo se reproduzca bien y gaste poco.
//
// Lo que decodifica se pregunta al controlador (VA-API), no a una tabla por modelo: la misma gráfica puede decodificar
// unos formatos u otros según el controlador instalado (o no decodificar nada si falta).
package hw

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LostXXI/wlselector/internal/gpu"
	"github.com/LostXXI/wlselector/internal/sys"
)

// Info es el resultado del análisis.
type Info struct {
	Cards    []Card   `json:"cards"`
	Encoders []string `json:"encoders"` // formatos a los que el ffmpeg instalado sabe convertir
	Old      bool     `json:"old"`      // modo de gráfica antigua: los vídeos los decodifica el procesador
	Advice   string   `json:"advice"`   // qué instalar para que la gráfica decodifique (vacío si no hace falta)
	Key      string   `json:"key"`      // para saber si la caché sigue valiendo
}

// Primary es la tarjeta que dibuja el escritorio (la que reproduce el fondo). nil si no hay ninguna.
func (i Info) Primary() *Card {
	for k := range i.Cards {
		if i.Cards[k].Primary {
			return &i.Cards[k]
		}
	}
	return nil
}

// decode es lo que decodifica la tarjeta principal por hardware. nil si no se sabe (sin controlador, gráfica antigua…).
func (i Info) decode() map[string]int {
	if p := i.Primary(); p != nil && !i.Old && len(p.VA.Decode) > 0 {
		return p.VA.Decode
	}
	return nil
}

// HWDecodes dice si la gráfica decodifica ese códec (nombre de ffprobe) con esa profundidad de color.
func (i Info) HWDecodes(codec string, bits int) bool {
	d, ok := i.decode()[codec]
	return ok && bits <= d
}

// Suits dice si un vídeo en ese formato se reproduce bien tal cual. Si la gráfica decodifica algo, lo que ella
// decodifica; si no (gráfica antigua o sin controlador de vídeo), solo H.264 de 8 bits, lo más ligero para el procesador.
func (i Info) Suits(codec string, bits int) bool {
	if i.decode() == nil {
		return codec == "h264" && bits <= 8
	}
	return i.HWDecodes(codec, bits)
}

// Format es un formato al que WLSelector puede convertir.
type Format struct {
	ID          string `json:"id"`   // códec de ffprobe: h264, hevc, vp9, mpeg2video
	Name        string `json:"name"` // «H.264»
	HW          bool   `json:"hw"`   // la gráfica lo decodifica
	Detail      string `json:"detail"`
	Recommended bool   `json:"recommended"`
}

// Encoder es el codificador de ffmpeg de cada formato.
var Encoder = map[string]string{"h264": "libx264", "hevc": "libx265", "vp9": "libvpx-vp9", "mpeg2video": "mpeg2video"}

// Names son los nombres para mostrar de los códecs (nombres de ffprobe).
var Names = map[string]string{"h264": "H.264", "hevc": "HEVC (H.265)", "vp9": "VP9", "mpeg2video": "MPEG-2", "av1": "AV1",
	"vp8": "VP8", "vc1": "VC-1 (WMV9)", "mpeg4": "MPEG-4", "vvc": "VVC (H.266)"}

// Name es el nombre para mostrar de un códec.
func Name(codec string) string {
	if n, ok := Names[codec]; ok {
		return n
	}
	return strings.ToUpper(codec)
}

var formatOrder = []string{"h264", "hevc", "vp9", "mpeg2video"}

var details = map[string]string{
	"h264":       "conversión rápida; se reproduce bien en casi cualquier equipo",
	"hevc":       "archivo un 40 % más pequeño; la conversión tarda bastante más",
	"vp9":        "archivo más pequeño; la conversión es lenta",
	"mpeg2video": "el archivo ocupa unas 3 veces más; solo compensa en equipos muy antiguos",
}

// Formats son los formatos que conviene ofrecer al convertir, el recomendado primero: los que la gráfica decodifica (y
// ffmpeg sabe crear). Si la gráfica no decodifica ninguno, los dos más ligeros para el procesador: H.264 y MPEG-2.
func (i Info) Formats() []Format {
	var out []Format
	add := func(id string, hw bool) {
		if slices.Contains(i.Encoders, id) && !slices.ContainsFunc(out, func(f Format) bool { return f.ID == id }) {
			f := Format{ID: id, Name: Name(id), HW: hw, Detail: details[id]}
			switch {
			case id == "h264" && !hw:
				f.Detail = "versión fácil de decodificar; la mejor opción para el procesador"
			case id == "mpeg2video" && !hw:
				f.Detail = "lo más ligero para el procesador; el archivo ocupa unas 3 veces más"
			}
			out = append(out, f)
		}
	}
	for _, id := range formatOrder {
		if i.HWDecodes(id, 8) {
			add(id, true)
		}
	}
	if len(out) == 0 {
		add("h264", false)
		add("mpeg2video", false)
	}
	if len(out) > 0 {
		out[0].Recommended = true
	}
	return out
}

// Target es el formato al que convertir un vídeo de ese códec y profundidad. choice es lo que eligió el usuario
// («auto» o un códec). Con «auto» y sin necesidad de recodificar (no cambia el tamaño), "" si el original ya conviene.
func (i Info) Target(choice, codec string, bits int, resize bool) string {
	formats := i.Formats()
	if choice != "auto" && choice != "" {
		if slices.ContainsFunc(formats, func(f Format) bool { return f.ID == choice }) || slices.Contains(i.Encoders, choice) {
			return choice
		}
	}
	if !resize && i.Suits(codec, bits) {
		return ""
	}
	if len(formats) == 0 {
		return "h264"
	}
	return formats[0].ID
}

// ── Detección ───────────────────────────────────────────────────────────────

func cacheFile() string { return filepath.Join(sys.CacheDir(), "hardware.json") }

// vaDirs son las carpetas donde los sistemas instalan los controladores de VA-API.
func vaDirs() []string {
	dirs := []string{"/usr/lib/dri", "/usr/lib64/dri", "/usr/lib/x86_64-linux-gnu/dri", "/usr/lib/aarch64-linux-gnu/dri",
		"/usr/lib64/dri-nonfree", "/usr/lib64/dri-freeworld", "/usr/lib/i386-linux-gnu/dri"}
	if p := os.Getenv("LIBVA_DRIVERS_PATH"); p != "" {
		dirs = append(strings.Split(p, ":"), dirs...)
	}
	return dirs
}

// key cambia si cambian las tarjetas, sus controladores, el ffmpeg o el modo elegido para la gráfica.
func key(cards []Card) string {
	var b strings.Builder
	for _, c := range cards {
		fmt.Fprintf(&b, "%s/%s/%s;", c.ID, c.Driver, c.Render)
	}
	stamp := func(p string) {
		if st, err := os.Stat(p); err == nil {
			fmt.Fprintf(&b, "%s=%d;", p, st.ModTime().UnixNano())
		}
	}
	for _, d := range vaDirs() {
		stamp(d)
	}
	if ff, err := exec.LookPath("ffmpeg"); err == nil {
		stamp(ff)
	}
	fmt.Fprintf(&b, "gpu=%s;va=%s;v2", gpu.Forced(), os.Getenv("LIBVA_DRIVER_NAME"))
	return b.String()
}

// Detect hace el análisis o lo lee de la caché (~/.cache/wlselector/hardware.json) si nada ha cambiado. self es el
// programa `wlselector`: VA-API se consulta con `wlselector _va-probe <nodo>` en un proceso aparte, porque un controlador de
// vídeo defectuoso podría cerrar el proceso que lo carga.
func Detect(self string, refresh bool) Info {
	cards := readCards("/sys/class/drm", pciIDsFile())
	k := key(cards)
	if !refresh {
		var cached Info
		if json.Unmarshal([]byte(sys.ReadText(cacheFile())), &cached) == nil && cached.Key == k {
			cached.Old = gpu.Old()
			return cached
		}
	}
	for n := range cards {
		c := &cards[n]
		switch {
		case c.Old:
			c.VA.Error = "gráfica antigua: los vídeos los decodifica el procesador"
		case c.Render == "":
			c.VA.Error = "la tarjeta no tiene nodo de dibujo (/dev/dri/renderD*)"
		default:
			c.VA = probeIsolated(self, c.Render)
		}
		if c.Driver == "nvidia" && len(c.VA.Decode) == 0 && c.VA.Error != "" {
			// Sin nvidia-vaapi-driver no se puede preguntar. Todas las NVIDIA de 2015 en adelante decodifican H.264 y
			// HEVC (mpv las usa con NVDEC).
			c.VA.Decode = map[string]int{"h264": 8, "hevc": 8, "mpeg2video": 8, "vc1": 8}
			c.VA.Driver = "estimado (sin nvidia-vaapi-driver no se puede preguntar)"
		}
	}
	info := Info{Cards: cards, Encoders: encoders(), Old: gpu.Old(), Key: k}
	info.Advice = advice(info)
	if b, err := json.Marshal(info); err == nil {
		os.MkdirAll(sys.CacheDir(), 0o755)
		sys.WriteAtomic(cacheFile(), string(b)+"\n")
	}
	return info
}

func probeIsolated(self, render string) VA {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, self, "_va-probe", render)
	c.Env = append(os.Environ(), "LIBVA_MESSAGING_LEVEL=0")
	out, err := c.Output()
	var va VA
	if json.Unmarshal(out, &va) != nil {
		if err == nil {
			err = fmt.Errorf("respuesta no válida")
		}
		return VA{Error: "el controlador de vídeo falló al preguntarle (" + err.Error() + ")"}
	}
	return va
}

// encoders son los formatos de formatOrder que el ffmpeg instalado sabe crear.
func encoders() []string {
	out, _ := sys.Run("ffmpeg", "-hide_banner", "-encoders")
	var list []string
	for _, id := range formatOrder {
		if strings.Contains(out, " "+Encoder[id]+" ") {
			list = append(list, id)
		}
	}
	return list
}

// advice dice qué paquete instalar si la gráfica principal podría decodificar vídeo pero falta su controlador.
func advice(i Info) string {
	p := i.Primary()
	if p == nil || p.Old || p.Virtual || len(p.VA.Decode) > 0 && p.Driver != "nvidia" {
		return ""
	}
	if p.Driver == "nvidia" && !strings.HasPrefix(p.VA.Driver, "estimado") {
		return ""
	}
	mgr := "xbps"
	switch {
	case sys.Has("apt-get"):
		mgr = "apt"
	case sys.Has("pacman"):
		mgr = "pacman"
	case sys.Has("dnf"):
		mgr = "dnf"
	}
	pkgs := map[string]map[string]string{
		"intel": {"xbps": "intel-media-driver", "apt": "intel-media-va-driver", "pacman": "intel-media-driver", "dnf": "intel-media-driver"},
		"intel-old": {"xbps": "libva-intel-driver", "apt": "i965-va-driver", "pacman": "libva-intel-driver",
			"dnf": "libva-intel-driver"},
		"amd":    {"xbps": "mesa-vaapi", "apt": "mesa-va-drivers", "pacman": "mesa", "dnf": "mesa-va-drivers-freeworld"},
		"nvidia": {"xbps": "nvidia-vaapi-driver", "apt": "nvidia-vaapi-driver", "pacman": "libva-nvidia-driver", "dnf": "libva-nvidia-driver"},
	}
	install := map[string]string{"xbps": "sudo xbps-install -S ", "apt": "sudo apt install ", "pacman": "sudo pacman -S ",
		"dnf": "sudo dnf install "}[mgr]
	var kind string
	switch {
	case p.Vendor == "Intel" && intelModern(p.deviceID):
		kind = "intel"
	case p.Vendor == "Intel":
		kind = "intel-old"
	case p.Vendor == "AMD":
		kind = "amd"
	case p.Driver == "nvidia":
		return "Para que WLSelector sepa exactamente qué formatos decodifica tu NVIDIA (y el fondo de KDE pueda usarla), instala " +
			pkgs["nvidia"][mgr] + ":  " + install + pkgs["nvidia"][mgr]
	default:
		return ""
	}
	return "Tu gráfica puede decodificar vídeo, pero falta su controlador de vídeo y ahora lo hace el procesador. " +
		"Instálalo y reinicia WLSelector:  " + install + pkgs[kind][mgr]
}

// intelModern: Intel de 2014 (Broadwell) en adelante, las que usa intel-media-driver; las anteriores usan el antiguo i965.
func intelModern(d uint64) bool {
	switch d {
	case 0x0a84, 0x1a84, 0x1a85, 0x5a84, 0x5a85, 0x22b0, 0x22b1, 0x22b2, 0x22b3: // Apollo Lake, Broxton, Braswell
		return true
	}
	return d >= 0x1600 && !(d >= 0x2000 && d < 0x3000)
}
