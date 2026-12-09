// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package icons

import (
	"fmt"
	"hash/fnv"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/LostXXI/wlselector/internal/appimage"
	"github.com/LostXXI/wlselector/internal/sys"
)

// isAppImage: por el tipo que da el sistema o, si no lo conoce, por la extensión.
func isAppImage(mime, name string) bool {
	return mime == "application/vnd.appimage" || mime == "application/x-iso9660-appimage" ||
		strings.HasSuffix(strings.ToLower(name), ".appimage")
}

// appImageThumb es el icono propio de un AppImage (como lo enseñan los gestores de archivos), o "" si no se puede
// sacar. Se lee sin ejecutarlo y se guarda en la caché: solo se vuelve a leer si el archivo cambia.
func appImageThumb(it *item) string {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s\x00%d\x00%d\x00lector-1", it.path, it.size, it.mtime) // lector-N: si el lector mejora, se reintenta
	dir := filepath.Join(sys.CacheDir(), "iconos-appimage")
	base := filepath.Join(dir, fmt.Sprintf("%016x", h.Sum64()))
	for _, kind := range []string{"png", "svg", "xpm"} {
		if sys.IsFile(base + "." + kind) {
			return (&url.URL{Scheme: "file", Path: base + "." + kind}).String()
		}
	}
	if sys.Exists(base + ".no") { // ya se intentó y no tiene icono legible
		return ""
	}
	os.MkdirAll(dir, 0o755)
	data, kind, err := appimage.Icon(it.path)
	if err != nil {
		os.WriteFile(base+".no", nil, 0o644)
		return ""
	}
	if os.WriteFile(base+"."+kind, data, 0o644) != nil {
		return ""
	}
	return (&url.URL{Scheme: "file", Path: base + "." + kind}).String()
}
