// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package hw

import (
	"fmt"
	"os"

	"github.com/ebitengine/purego"
)

// VA es lo que una tarjeta decodifica por hardware según VA-API (la interfaz de vídeo de Intel y AMD en Linux; con
// nvidia-vaapi-driver, también de NVIDIA). Es lo mismo que enseña `vainfo`, pero sin necesitarlo instalado.
type VA struct {
	Driver string         `json:"driver,omitempty"` // «Intel iHD driver for Intel(R) Gen Graphics - 26.4.3 ()»
	Decode map[string]int `json:"decode,omitempty"` // códec (nombre de ffprobe) → profundidad máxima en bits
	Error  string         `json:"error,omitempty"`  // por qué no se pudo preguntar
}

// Perfiles de VA-API (enum VAProfile de va/va.h) → códec con el nombre de ffprobe y profundidad de color.
var vaProfiles = map[int32]struct {
	codec string
	bits  int
}{
	0: {"mpeg2video", 8}, 1: {"mpeg2video", 8},
	2: {"mpeg4", 8}, 3: {"mpeg4", 8}, 4: {"mpeg4", 8},
	6: {"h264", 8}, 7: {"h264", 8}, 13: {"h264", 8}, 36: {"h264", 10},
	8: {"vc1", 8}, 9: {"vc1", 8}, 10: {"vc1", 8},
	14: {"vp8", 8},
	17: {"hevc", 8}, 18: {"hevc", 10}, 23: {"hevc", 12},
	19: {"vp9", 8}, 21: {"vp9", 10},
	32: {"av1", 10}, 33: {"av1", 10},
	37: {"vvc", 10},
}

const vaEntrypointVLD = 1 // decodificar

var (
	vaGetDisplayDRM          func(fd int32) uintptr
	vaInitialize             func(dpy uintptr, major, minor *int32) int32
	vaTerminate              func(dpy uintptr) int32
	vaErrorStr               func(status int32) string
	vaQueryVendorString      func(dpy uintptr) string
	vaMaxNumProfiles         func(dpy uintptr) int32
	vaMaxNumEntrypoints      func(dpy uintptr) int32
	vaQueryConfigProfiles    func(dpy uintptr, list *int32, num *int32) int32
	vaQueryConfigEntrypoints func(dpy uintptr, profile int32, list *int32, num *int32) int32
)

func loadVA() error {
	va, err := purego.Dlopen("libva.so.2", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("no está libva: %w", err)
	}
	drm, err := purego.Dlopen("libva-drm.so.2", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("no está libva-drm: %w", err)
	}
	for lib, fns := range map[uintptr]map[string]any{
		drm: {"vaGetDisplayDRM": &vaGetDisplayDRM},
		va: {"vaInitialize": &vaInitialize, "vaTerminate": &vaTerminate, "vaErrorStr": &vaErrorStr,
			"vaQueryVendorString": &vaQueryVendorString, "vaMaxNumProfiles": &vaMaxNumProfiles,
			"vaMaxNumEntrypoints": &vaMaxNumEntrypoints, "vaQueryConfigProfiles": &vaQueryConfigProfiles,
			"vaQueryConfigEntrypoints": &vaQueryConfigEntrypoints},
	} {
		for name, f := range fns {
			at, err := purego.Dlsym(lib, name)
			if err != nil {
				return err
			}
			purego.RegisterFunc(f, at)
		}
	}
	return nil
}

// ProbeVA pregunta a la tarjeta de ese nodo (/dev/dri/renderD128) qué decodifica. Carga el controlador de vídeo dentro
// del proceso: si es defectuoso puede cerrarlo, así que WLSelector lo llama desde un proceso aparte (ver Detect).
func ProbeVA(render string) VA {
	if err := loadVA(); err != nil {
		return VA{Error: err.Error()}
	}
	f, err := os.OpenFile(render, os.O_RDWR, 0)
	if err != nil {
		return VA{Error: err.Error()}
	}
	defer f.Close()
	dpy := vaGetDisplayDRM(int32(f.Fd()))
	if dpy == 0 {
		return VA{Error: "VA-API no reconoce la tarjeta"}
	}
	var major, minor int32
	if st := vaInitialize(dpy, &major, &minor); st != 0 {
		vaTerminate(dpy)
		return VA{Error: "no hay controlador de vídeo para esta tarjeta (" + vaErrorStr(st) + ")"}
	}
	defer vaTerminate(dpy)
	out := VA{Driver: vaQueryVendorString(dpy), Decode: map[string]int{}}
	profiles := make([]int32, max(vaMaxNumProfiles(dpy), 1))
	var n int32
	if vaQueryConfigProfiles(dpy, &profiles[0], &n) != 0 {
		out.Error = "el controlador no dijo qué formatos admite"
		return out
	}
	entries := make([]int32, max(vaMaxNumEntrypoints(dpy), 1))
	for _, p := range profiles[:min(int(n), len(profiles))] {
		known, ok := vaProfiles[p]
		if !ok {
			continue
		}
		var m int32
		if vaQueryConfigEntrypoints(dpy, p, &entries[0], &m) != 0 {
			continue
		}
		for _, e := range entries[:min(int(m), len(entries))] {
			if e == vaEntrypointVLD && known.bits > out.Decode[known.codec] {
				out.Decode[known.codec] = known.bits
			}
		}
	}
	return out
}
