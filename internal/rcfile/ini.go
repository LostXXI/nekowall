// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package rcfile

import (
	"strings"

	"github.com/LostXXI/wlselector/internal/sys"
)

// Edición de archivos .ini conservando el resto tal cual (comentarios y orden del usuario).

// Section dice si la línea es el título de una sección, y cuál.
func Section(line string) (string, bool) {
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

// JoinLines es la inversa de sys.Lines.
func JoinLines(ls []string) string { return strings.Join(ls, "\n") + "\n" }

// IniSet añade (o actualiza) `key = value` en una sección; la crea si no existe.
func IniSet(text, sec, key, value string) string {
	var out []string
	entry := key + " = " + value
	in, done := false, false
	for _, line := range sys.Lines(text) {
		if name, ok := Section(line); ok {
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
	return JoinLines(out)
}

// IniRemove quita `key = …` de una sección.
func IniRemove(text, sec, key string) string {
	var out []string
	in := false
	for _, line := range sys.Lines(text) {
		if name, ok := Section(line); ok {
			in = name == sec
		}
		if !in || !hasKey(line, key) {
			out = append(out, line)
		}
	}
	return JoinLines(out)
}

// IniGet es el valor de una clave de una sección, o "".
func IniGet(text, sec, key string) string {
	in := false
	for _, line := range sys.Lines(text) {
		if name, ok := Section(line); ok {
			in = name == sec
		} else if in && hasKey(line, key) {
			_, v, _ := strings.Cut(line, "=")
			return strings.TrimSpace(v)
		}
	}
	return ""
}
