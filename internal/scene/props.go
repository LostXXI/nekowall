// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"encoding/json"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Propiedades de usuario: las opciones que el autor de la escena deja cambiar (project.json → general.properties) y
// que el scene.json usa con {"user": "nombre", "value": …}. Formato aprendido de las escenas (documentación pública de
// Wallpaper Engine y lo medido en las 80 escenas de prueba).

// Property es una opción de la escena.
type Property struct {
	Name      string   `json:"name"`
	Type      string   `json:"type"` // bool, color, slider, combo, textinput, group, text, scenetexture, file…
	Label     string   `json:"label"`
	Value     any      `json:"value"` // la del autor: bool, «r g b», número o texto
	Min       float64  `json:"min,omitempty"`
	Max       float64  `json:"max,omitempty"`
	Step      float64  `json:"step,omitempty"`
	Precision int      `json:"precision,omitempty"`
	Options   []Option `json:"options,omitempty"`
	Condition string   `json:"condition,omitempty"` // solo se muestra si se cumple («otra.value == true»)
	Order     int      `json:"order"`
}

// Option es una entrada de una lista (combo).
type Option struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Values son los valores de las propiedades por nombre.
type Values map[string]any

// Editable dice si el usuario puede cambiarla (los grupos y los textos solo se muestran).
func (p Property) Editable() bool {
	switch p.Type {
	case "bool", "color", "slider", "combo", "textinput":
		return true
	}
	return false
}

// ReadProperties lee las propiedades de la escena de esa carpeta, en el orden en que las puso el autor. La
// «schemecolor» (el color que Wallpaper Engine usa para su interfaz) también se lista: muchas escenas la usan.
func ReadProperties(dir string) ([]Property, error) {
	b, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if err != nil {
		return nil, err
	}
	var p struct {
		General struct {
			Properties map[string]map[string]any `json:"properties"`
		} `json:"general"`
	}
	if err := json.Unmarshal(trimBOM(b), &p); err != nil {
		return nil, fmt.Errorf("project.json: %w", err)
	}
	var out []Property
	for name, m := range p.General.Properties {
		pr := Property{Name: name, Type: strings.ToLower(str(m["type"])), Value: m["value"], Condition: strings.TrimSpace(str(m["condition"]))}
		pr.Label = propertyLabel(str(m["text"]))
		pr.Order = int(number(m["order"]))
		if pr.Type == "" {
			pr.Type = "text" // solo texto (a menudo enlaces del autor)
		}
		switch pr.Type {
		case "slider":
			pr.Min, pr.Max, pr.Step = number(m["min"]), number(m["max"]), number(m["step"])
			pr.Precision = int(number(m["precision"]))
			if fr, _ := m["fraction"].(bool); !fr && pr.Step == 0 {
				pr.Step = 1
			}
			pr.Value = number(m["value"])
		case "bool":
			pr.Value = truthy(m["value"])
		case "color":
			pr.Value = colorText(m["value"])
		case "combo":
			pr.Value = valueText(m["value"])
			if list, ok := m["options"].([]any); ok {
				for _, o := range list {
					if om, ok := o.(map[string]any); ok {
						pr.Options = append(pr.Options, Option{Label: propertyLabel(str(om["label"])), Value: valueText(om["value"])})
					}
				}
			}
		case "textinput":
			pr.Value = str(m["value"])
		}
		if pr.Type == "text" && pr.Label == "" {
			continue
		}
		out = append(out, pr)
	}
	slices.SortStableFunc(out, func(a, b Property) int {
		if a.Order != b.Order {
			return a.Order - b.Order
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

// Defaults son los valores del autor.
func Defaults(props []Property) Values {
	v := Values{}
	for _, p := range props {
		if p.Editable() {
			v[p.Name] = p.Value
		}
	}
	return v
}

// Merge da los valores del autor con los del usuario encima (convertidos al tipo de cada propiedad; los que no existen
// o no se entienden se ignoran).
func Merge(props []Property, user Values) Values {
	v := Defaults(props)
	for _, p := range props {
		if u, ok := user[p.Name]; ok && p.Editable() {
			if c, err := p.Parse(u); err == nil {
				v[p.Name] = c
			}
		}
	}
	return v
}

// Parse convierte un valor (texto de la línea de órdenes o JSON) al tipo de la propiedad.
func (p Property) Parse(v any) (any, error) {
	s := valueText(v)
	switch p.Type {
	case "bool":
		switch strings.ToLower(s) {
		case "1", "true", "on", "sí", "si", "yes":
			return true, nil
		case "0", "false", "off", "no":
			return false, nil
		}
		return nil, fmt.Errorf("%s espera on u off, no «%s»", p.Name, s)
	case "slider":
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return nil, fmt.Errorf("%s espera un número, no «%s»", p.Name, s)
		}
		if p.Max > p.Min {
			f = max(p.Min, min(p.Max, f))
		}
		return f, nil
	case "color":
		c := colorText(s)
		if len(floats(c)) < 3 {
			return nil, fmt.Errorf("%s espera un color («#ff8800» o «1 0.5 0»), no «%s»", p.Name, s)
		}
		return c, nil
	case "combo":
		for _, o := range p.Options {
			if o.Value == s || strings.EqualFold(o.Label, s) {
				return o.Value, nil
			}
		}
		return nil, fmt.Errorf("%s no tiene la opción «%s»", p.Name, s)
	case "textinput":
		return s, nil
	}
	return nil, fmt.Errorf("%s no se puede cambiar", p.Name)
}

// Shown dice si la propiedad se muestra con esos valores (su condición se cumple, o no tiene).
func (p Property) Shown(v Values) bool {
	if p.Condition == "" {
		return true
	}
	ok, err := evalCondition(p.Condition, v)
	return err != nil || ok // si no se entiende la condición, mejor mostrarla
}

// ── Valores ─────────────────────────────────────────────────────────────────

// valueText escribe un valor como lo compara Wallpaper Engine en las condiciones («1», «true», «texto»).
func valueText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case int:
		return strconv.Itoa(x)
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// truthy lee un sí/no: true, un número distinto de 0, un texto que no sea «0» ni «false», o {"value": …} (ligado a una
// opción, con animación…).
func truthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case map[string]any:
		return truthy(x["value"])
	case float64:
		return x != 0
	case string:
		return x != "" && x != "0" && !strings.EqualFold(x, "false")
	}
	return false
}

// colorText deja un color como «r g b» con números de 0 a 1 (acepta también «#rrggbb» y «r,g,b»).
func colorText(v any) string {
	s := strings.TrimSpace(valueText(v))
	if strings.HasPrefix(s, "#") && (len(s) == 7 || len(s) == 4) {
		h := s[1:]
		if len(h) == 3 {
			h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
		}
		n, err := strconv.ParseUint(h, 16, 32)
		if err == nil {
			return fmt.Sprintf("%.5f %.5f %.5f", float64(n>>16&255)/255, float64(n>>8&255)/255, float64(n&255)/255)
		}
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(s, ",", " ")), " ")
}

// ── Textos ──────────────────────────────────────────────────────────────────

var (
	tagRe   = regexp.MustCompile(`(?is)<br\s*/?>|<hr\s*/?>|</p>|</div>|</h\d>`)
	anyTag  = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRe = regexp.MustCompile(`[ \t]+`)
	lineRe  = regexp.MustCompile(`\n\s*\n+`)
)

// Las etiquetas de Wallpaper Engine que traen muchas escenas en vez de un texto propio.
var weLabels = map[string]string{
	"ui_browse_properties_scheme_color": "Color del esquema",
	"ui_browse_properties_alignment":    "Alineación",
	"ui_browse_properties_volume":       "Volumen",
	"ui_browse_properties_rate":         "Velocidad",
	"ui_editor_properties_color":        "Color",
	"ui_editor_properties_speed":        "Velocidad",
	"ui_editor_properties_alpha":        "Opacidad",
	"ui_editor_properties_scale":        "Escala",
	"ui_editor_properties_brightness":   "Brillo",
	"ui_editor_properties_text":         "Texto",
}

// propertyLabel deja el texto de una propiedad legible: traduce las etiquetas de Wallpaper Engine y quita el HTML (los
// autores ponen enlaces e imágenes de donaciones: no se carga nada, solo queda el texto).
func propertyLabel(s string) string {
	if t, ok := weLabels[strings.ToLower(strings.TrimSpace(s))]; ok {
		return t
	}
	s = tagRe.ReplaceAllString(s, "\n")
	s = anyTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = spaceRe.ReplaceAllString(s, " ")
	s = lineRe.ReplaceAllString(s, "\n")
	return strings.TrimSpace(s)
}

// ── Enlaces del scene.json ──────────────────────────────────────────────────

// resolveUser cambia cada {"user": …, "value": …} por el valor de la propiedad (o deja el del autor si no existe):
// {"user": "nombre"} toma su valor; {"user": {"name": "lista", "condition": "2"}} vale true si la lista vale «2». Si
// el objeto lleva algo más (una animación), se deja con el nuevo «value».
func resolveUser(v any, vals Values) any {
	switch x := v.(type) {
	case []any:
		for i := range x {
			x[i] = resolveUser(x[i], vals)
		}
		return x
	case map[string]any:
		for k, e := range x {
			x[k] = resolveUser(e, vals)
		}
		u, ok := x["user"]
		if !ok {
			return x
		}
		val := x["value"]
		switch uu := u.(type) {
		case string:
			if pv, ok := vals[uu]; ok {
				val = pv
			}
		case map[string]any:
			if pv, ok := vals[str(uu["name"])]; ok {
				val = valueText(pv) == valueText(uu["condition"])
			}
		}
		if len(x) == 2 && hasKey(x, "value") { // solo user y value: el valor tal cual
			return val
		}
		delete(x, "user")
		x["value"] = val
		return x
	}
	return v
}

func hasKey(m map[string]any, k string) bool { _, ok := m[k]; return ok }

// ── Condiciones ─────────────────────────────────────────────────────────────

// evalCondition evalúa la condición de una propiedad: expresiones de JavaScript sencillas sobre los valores
// («a.value == true», «b.value != 2 && !c.value», con paréntesis). Comparación como «==» de JavaScript.
func evalCondition(expr string, vals Values) (bool, error) {
	p := &condParser{toks: tokenize(expr), vals: vals}
	v, err := p.or()
	if err != nil {
		return false, err
	}
	if p.pos < len(p.toks) {
		return false, fmt.Errorf("sobra «%s»", p.toks[p.pos])
	}
	return truthy(v), nil
}

var tokRe = regexp.MustCompile(`\s*(===|!==|==|!=|<=|>=|&&|\|\||[()!<>]|'[^']*'|"[^"]*"|[A-Za-z_][\w.]*|-?\d+(?:\.\d+)?)`)

func tokenize(s string) []string {
	var out []string
	for _, m := range tokRe.FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

type condParser struct {
	toks []string
	pos  int
	vals Values
}

func (p *condParser) peek() string {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return ""
}

func (p *condParser) next() string { t := p.peek(); p.pos++; return t }

func (p *condParser) or() (any, error) {
	l, err := p.and()
	for err == nil && p.peek() == "||" {
		p.next()
		var r any
		if r, err = p.and(); err == nil {
			l = truthy(l) || truthy(r)
		}
	}
	return l, err
}

func (p *condParser) and() (any, error) {
	l, err := p.cmp()
	for err == nil && p.peek() == "&&" {
		p.next()
		var r any
		if r, err = p.cmp(); err == nil {
			l = truthy(l) && truthy(r)
		}
	}
	return l, err
}

func (p *condParser) cmp() (any, error) {
	l, err := p.unary()
	if err != nil {
		return nil, err
	}
	switch op := p.peek(); op {
	case "==", "===", "!=", "!==", "<", ">", "<=", ">=":
		p.next()
		r, err := p.unary()
		if err != nil {
			return nil, err
		}
		return compare(l, r, op), nil
	}
	return l, nil
}

func (p *condParser) unary() (any, error) {
	switch t := p.next(); {
	case t == "":
		return nil, fmt.Errorf("condición incompleta")
	case t == "!":
		v, err := p.unary()
		return !truthy(v), err
	case t == "(":
		v, err := p.or()
		if err == nil && p.next() != ")" {
			err = fmt.Errorf("falta «)»")
		}
		return v, err
	case t == "true" || t == "false":
		return t == "true", nil
	case strings.HasPrefix(t, "'") || strings.HasPrefix(t, `"`):
		return t[1 : len(t)-1], nil
	case t[0] == '-' || t[0] >= '0' && t[0] <= '9':
		f, err := strconv.ParseFloat(t, 64)
		return f, err
	default:
		name := strings.TrimSuffix(t, ".value")
		return p.vals[name], nil
	}
}

// compare compara como «==» de JavaScript: si los dos parecen números, como números; si no, como texto.
func compare(a, b any, op string) bool {
	fa, okA := asNumber(a)
	fb, okB := asNumber(b)
	var c int
	if okA && okB {
		c = cmpFloat(fa, fb)
	} else {
		c = strings.Compare(valueText(a), valueText(b))
	}
	switch op {
	case "==", "===":
		return c == 0
	case "!=", "!==":
		return c != 0
	case "<":
		return c < 0
	case ">":
		return c > 0
	case "<=":
		return c <= 0
	}
	return c >= 0
}

func cmpFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

func asNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}
