// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

func sortedKeys(m map[string]int) []string { return slices.Sorted(maps.Keys(m)) }

// Options es cómo se graba el vídeo.
type Options struct {
	Width, Height int     // resolución del vídeo (la escena la cubre entera, recortando si hace falta)
	FPS           int     // fotogramas por segundo
	Seconds       float64 // duración del bucle
	Fade          float64 // segundos de fundido entre el final y el principio para que no se note el salto
}

func (o Options) normalized() Options {
	if o.Width <= 0 || o.Height <= 0 {
		o.Width, o.Height = 1920, 1080
	}
	o.Width, o.Height = o.Width&^1, o.Height&^1 // los códecs piden tamaños pares
	if o.FPS <= 0 {
		o.FPS = 30
	}
	if o.Seconds <= 0 {
		o.Seconds = 20
	}
	o.Fade = math.Max(0, math.Min(o.Fade, o.Seconds/2))
	return o
}

// Record dibuja el bucle y entrega cada fotograma (RGBA, fila 0 arriba) a frame. El fotograma i es el segundo
// Fade + i/FPS; los del último tramo se mezclan con los del principio, así el último enlaza con el primero.
func (s *Scene) Record(ctx context.Context, o Options, frame func(pix []byte, i, total int) error) error {
	o = o.normalized()
	gctx, err := newContext()
	if err != nil {
		return err
	}
	defer gctx.close()
	r, err := newRenderer(s, o.Width, o.Height, float64(o.FPS))
	if err != nil {
		return err
	}
	defer r.free()
	fps := float64(o.FPS)
	total := int(math.Round(o.Seconds * fps))
	fade := int(math.Round(o.Fade * fps))
	pix := make([]byte, o.Width*o.Height*4)
	var other []byte
	if fade > 0 {
		other = make([]byte, len(pix))
	}
	for i := range total {
		if err := ctx.Err(); err != nil {
			return err
		}
		t := float64(fade+i) / fps
		r.render(t)
		r.frame.read(pix)
		if fade > 0 && i >= total-fade {
			r.render(t - o.Seconds)
			r.frame.read(other)
			mix(pix, other, float64(i-(total-fade)+1)/float64(fade))
		}
		if err := frame(pix, i, total); err != nil {
			return err
		}
	}
	return nil
}

// mix deja en a la mezcla de a y b (w = peso de b, de 0 a 1).
func mix(a, b []byte, w float64) {
	wb := int(w * 256)
	wa := 256 - wb
	for i := range a {
		a[i] = byte((int(a[i])*wa + int(b[i])*wb) >> 8)
	}
}

// Still dibuja un solo fotograma (para vistas previas y pruebas).
func (s *Scene) Still(o Options, at float64) ([]byte, error) {
	o = o.normalized()
	gctx, err := newContext()
	if err != nil {
		return nil, err
	}
	defer gctx.close()
	r, err := newRenderer(s, o.Width, o.Height, float64(o.FPS))
	if err != nil {
		return nil, err
	}
	defer r.free()
	r.render(at)
	pix := make([]byte, o.Width*o.Height*4)
	r.frame.read(pix)
	return pix, nil
}

// Encode graba el bucle en un vídeo con ffmpeg. codec son los argumentos de salida (p. ej. «-c:v libx264 -crf 18»);
// vacío, H.264 de buena calidad. progress recibe la fracción hecha.
func (s *Scene) Encode(ctx context.Context, o Options, out string, codec []string, progress func(float64)) error {
	o = o.normalized()
	if len(codec) == 0 {
		codec = []string{"-c:v", "libx264", "-preset", "medium", "-crf", "18", "-pix_fmt", "yuv420p"}
	}
	args := []string{"-hide_banner", "-v", "error", "-nostdin", "-y",
		"-f", "rawvideo", "-pix_fmt", "rgba", "-s", fmt.Sprintf("%dx%d", o.Width, o.Height),
		"-r", strconv.Itoa(o.FPS), "-i", "pipe:0", "-an"}
	args = append(args, codec...)
	args = append(args, "-movflags", "+faststart", out)
	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("no se pudo abrir ffmpeg: %w", err)
	}
	recErr := s.Record(ctx, o, func(pix []byte, i, total int) error {
		if _, err := stdin.Write(pix); err != nil {
			return err
		}
		if progress != nil {
			progress(float64(i+1) / float64(total))
		}
		return nil
	})
	stdin.Close()
	waitErr := cmd.Wait()
	switch {
	case recErr != nil && !errors.Is(recErr, io.ErrClosedPipe) && !strings.Contains(recErr.Error(), "broken pipe"):
		return recErr
	case waitErr != nil:
		msg := strings.TrimSpace(stderr.String())
		if i := strings.LastIndex(msg, "\n"); i >= 0 {
			msg = msg[i+1:]
		}
		if msg == "" {
			msg = waitErr.Error()
		}
		return fmt.Errorf("ffmpeg: %s", msg)
	}
	return recErr
}
