// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

package wlr

import (
	"strings"

	"github.com/LostXXI/nekowall/internal/sys"
)

// Edición de archivos .ini conservando el resto tal cual (comentarios y orden del usuario).

// section dice si la línea es el título de una sección, y cuál.
func section(line string) (string, bool) {
	t := strings.TrimSpace(line)
	if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
		return t[1 : len(t)-1], true
	}
	return "", false
}

func hasKey(line, key string) bool {
	k, _, ok := strings.Cut(line, "=")
	return ok && strings.TrimSpace(k) == key
}

func joinLines(ls []string) string { return strings.Join(ls, "\n") + "\n" }

// iniSet añade (o actualiza) `key = value` en una sección; la crea si no existe.
func iniSet(text, sec, key, value string) string {
	var out []string
	entry := key + " = " + value
	in, done := false, false
	for _, line := range sys.Lines(text) {
		if name, ok := section(line); ok {
			if in && !done {
				out, done = append(out, entry), true
			}
			in = name == sec
		} else if in && hasKey(line, key) {
			out, done = append(out, entry), true
			continue
		}
		out = append(out, line)
	}
	if !done {
		if !in {
			if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
				out = append(out, "")
			}
			out = append(out, "["+sec+"]")
		}
		out = append(out, entry)
	}
	return joinLines(out)
}

// iniRemove quita `key = …` de una sección.
func iniRemove(text, sec, key string) string {
	var out []string
	in := false
	for _, line := range sys.Lines(text) {
		if name, ok := section(line); ok {
			in = name == sec
		}
		if !in || !hasKey(line, key) {
			out = append(out, line)
		}
	}
	return joinLines(out)
}
