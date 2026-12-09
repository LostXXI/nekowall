// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package plasma

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/LostXXI/wlselector/internal/sys"
)

// Modo prueba (versión portable): RestoreScript guarda el plugin de fondo de cada escritorio y la configuración del suyo
// y de los que usa WLSelector (aunque no estén activos, WLSelector escribe en ellos), y devuelve un script que la vuelve a
// escribir con gdbus (sin WLSelector).

// snapshotJS lee de cada escritorio su plugin y las claves de esos grupos. Se devuelve con encodeURIComponent: gdbus
// escapa las comillas a su manera y así no hay ninguna.
const snapshotJS = `var out = [];
var ds = desktops();
for (var i = 0; i < ds.length; i++) {
  var d = ds[i];
  var p = d.wallpaperPlugin;
  var groups = {};
  var plugins = [p, "` + imagePlugin + `", "` + VideoPlugin + `", "` + ScenePlugin + `"];
  for (var g = 0; g < plugins.length; g++) {
    if (groups[plugins[g]]) continue;
    d.currentConfigGroup = ["Wallpaper", plugins[g], "General"];
    var cfg = {};
    var keys = d.configKeys;
    for (var j = 0; j < keys.length; j++) cfg[keys[j]] = String(d.readConfig(keys[j]));
    groups[plugins[g]] = cfg;
  }
  out.push({id: d.id, plugin: p, groups: groups});
}
print("FOTO=" + encodeURIComponent(JSON.stringify(out)) + "=FIN");`

type desktopSnapshot struct {
	ID     int                          `json:"id"`
	Plugin string                       `json:"plugin"`
	Groups map[string]map[string]string `json:"groups"` // plugin → su configuración
}

// snapshot lee la configuración de fondo de todos los escritorios.
func (b *Backend) snapshot() ([]desktopSnapshot, error) {
	out, err := b.evaluate(snapshotJS)
	if err != nil {
		return nil, err
	}
	_, rest, ok := strings.Cut(out, "FOTO=")
	enc, _, ok2 := strings.Cut(rest, "=FIN")
	if !ok || !ok2 {
		return nil, fmt.Errorf("Plasma no devolvió la configuración del fondo: %s", strings.TrimSpace(out))
	}
	raw, err := url.PathUnescape(enc)
	if err != nil {
		return nil, err
	}
	var snap []desktopSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return nil, err
	}
	// Plasma no guarda las claves que nunca se cambiaron: se completan con las predeterminadas del plugin, así lo que
	// cambie la prueba (el sonido, por ejemplo) también vuelve a como estaba.
	for i := range snap {
		for plugin, cfg := range snap[i].Groups {
			if cfg == nil {
				cfg = map[string]string{}
				snap[i].Groups[plugin] = cfg
			}
			for k, v := range pluginDefaults(plugin) {
				if _, ok := cfg[k]; !ok {
					cfg[k] = v
				}
			}
		}
	}
	return snap, nil
}

// pluginDefaults son los valores predeterminados de la configuración de un plugin de fondo (su contents/config/main.xml),
// sin los que se calculan con código.
func pluginDefaults(plugin string) map[string]string {
	dirs := []string{sys.DataHome()}
	for _, d := range strings.Split(os.Getenv("XDG_DATA_DIRS"), ":") {
		if d != "" {
			dirs = append(dirs, d)
		}
	}
	dirs = append(dirs, systemDataDirs...)
	for _, d := range dirs {
		data, err := os.ReadFile(filepath.Join(d, "plasma/wallpapers", plugin, "contents/config/main.xml"))
		if err != nil {
			continue
		}
		var kcfg struct {
			Groups []struct {
				Entries []struct {
					Name    string `xml:"name,attr"`
					Default *struct {
						Code  string `xml:"code,attr"`
						Value string `xml:",chardata"`
					} `xml:"default"`
				} `xml:"entry"`
			} `xml:"group"`
		}
		if xml.Unmarshal(data, &kcfg) != nil {
			return nil
		}
		out := map[string]string{}
		for _, g := range kcfg.Groups {
			for _, e := range g.Entries {
				if e.Default != nil && e.Default.Code != "true" && e.Name != "" {
					out[e.Name] = strings.TrimSpace(e.Default.Value)
				}
			}
		}
		return out
	}
	return nil
}

// restoreJS vuelve a poner en cada escritorio (por su id) la configuración de esos plugins y, al final, su plugin. Dice
// cuántos encontró: al iniciar sesión, Plasma puede no haber creado aún los escritorios.
func restoreJS(snap []desktopSnapshot) string {
	data, _ := json.Marshal(snap)
	return "var snap = " + string(data) + ";\nvar n = 0;\nvar ds = desktops();\n" +
		"for (var i = 0; i < ds.length; i++) {\n  var d = ds[i];\n" +
		"  for (var j = 0; j < snap.length; j++) {\n    var s = snap[j];\n    if (s.id != d.id) continue;\n" +
		"    for (var p in s.groups) {\n      if (p == s.plugin) continue;\n" +
		"      d.currentConfigGroup = [\"Wallpaper\", p, \"General\"];\n" +
		"      for (var k in s.groups[p]) d.writeConfig(k, s.groups[p][k]);\n    }\n" +
		"    d.wallpaperPlugin = s.plugin;\n    d.currentConfigGroup = [\"Wallpaper\", s.plugin, \"General\"];\n" +
		"    var c = s.groups[s.plugin] || {};\n    for (var k in c) d.writeConfig(k, c[k]);\n    n++;\n  }\n}\n" +
		"print(\"restaurados=\" + n);"
}

// gvariantString escribe s como cadena en el formato de texto de GVariant: gdbus interpreta así sus argumentos, y un
// texto cualquiera (como un script) puede no entenderlo («unknown keyword»).
func gvariantString(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(s) + "'"
}

// RestoreScript devuelve las órdenes que dejan el fondo de Plasma como está ahora.
func (b *Backend) RestoreScript() (string, error) {
	snap, err := b.snapshot()
	if err != nil {
		return "", err
	}
	if len(snap) == 0 {
		return "", nil
	}
	return "# Plasma: el plugin de fondo y su configuración de cada escritorio\n" +
		"JS=" + sys.ShellQuote(gvariantString(restoreJS(snap))) + "\n" +
		// Al iniciar sesión, Plasma tarda: se reintenta mientras no responda o no tenga escritorios. Si responde con un
		// error, tres intentos y se avisa.
		"i=0; ok=\nwhile [ $i -lt 90 ]; do\n" +
		"  out=$(gdbus call --session --timeout 5 --dest org.kde.plasmashell --object-path /PlasmaShell " +
		"--method org.kde.PlasmaShell.evaluateScript \"$JS\" 2>&1)\n" +
		"  case \"$out\" in\n    *restaurados=0*) ;;\n    *restaurados=*) ok=1; break ;;\n" +
		"    *ServiceUnknown*|*NameHasNoOwner*|*NoReply*|*Timeout*|*\"not provided\"*) ;;\n    *) i=$((i+30)) ;;\n  esac\n" +
		"  i=$((i+1)); sleep 1\ndone\n" +
		"[ -n \"$ok\" ] || echo \"Plasma no dejó el fondo como estaba: $out\" >&2\n" + removePortableScenePlugin(), nil
}
