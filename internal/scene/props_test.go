// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const testProject = `{"type":"scene","file":"scene.json","general":{"properties":{
 "schemecolor":{"order":0,"text":"ui_browse_properties_scheme_color","type":"color","value":"0.78 0.58 0.56"},
 "art":{"order":100,"text":"Art","type":"combo","value":"0","options":[{"label":"Uno","value":"0"},{"label":"Dos","value":"1"}]},
 "animated":{"order":101,"text":"<b>Animated</b>","type":"bool","value":true},
 "speed":{"order":102,"text":"Speed","type":"slider","min":1,"max":10,"step":0.1,"precision":2,"fraction":true,"value":2},
 "custom":{"order":103,"text":"Custom","type":"bool","value":false},
 "case":{"order":104,"text":"Case","type":"textinput","value":"NZXT","condition":"custom.value == true"},
 "info":{"order":105,"text":"<a href='https://example.com'><img src='x.png'></a>Gracias &amp; saludos","type":"text"},
 "aboutMe":{"order":106,"text":"<br>Donaciones<br>"}
}}}`

func writeProject(t *testing.T) string {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte("\ufeff"+testProject), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestReadProperties(t *testing.T) {
	props, err := ReadProperties(writeProject(t))
	if err != nil {
		t.Fatal(err)
	}
	var names, labels []string
	for _, p := range props {
		names, labels = append(names, p.Name), append(labels, p.Label)
	}
	if want := []string{"schemecolor", "art", "animated", "speed", "custom", "case", "info", "aboutMe"}; !reflect.DeepEqual(names, want) {
		t.Errorf("orden %v, quería %v", names, want)
	}
	if labels[0] != "Color del esquema" || labels[2] != "Animated" || labels[6] != "Gracias & saludos" || labels[7] != "Donaciones" {
		t.Errorf("etiquetas %q", labels)
	}
	if props[7].Type != "text" || props[1].Options[1].Label != "Dos" || props[3].Max != 10 {
		t.Errorf("tipos o datos: %+v", props)
	}
}

func TestMergeAndParse(t *testing.T) {
	props, _ := ReadProperties(writeProject(t))
	v := Merge(props, Values{"speed": "99", "animated": "off", "art": "Dos", "schemecolor": "#ff8000", "nada": 1, "info": "x"})
	if v["speed"] != 10.0 || v["animated"] != false || v["art"] != "1" || v["schemecolor"] != "1.00000 0.50196 0.00000" {
		t.Errorf("valores %v", v)
	}
	if _, ok := v["nada"]; ok {
		t.Error("una propiedad que no existe no se guarda")
	}
	if _, ok := v["info"]; ok {
		t.Error("los textos no tienen valor")
	}
	bad := Merge(props, Values{"speed": "rápido", "art": "Tres"})
	if bad["speed"] != 2.0 || bad["art"] != "0" {
		t.Errorf("un valor que no se entiende deja el del autor: %v", bad)
	}
}

func TestConditions(t *testing.T) {
	v := Values{"custom": false, "art": "1", "n": 3.0, "name": "hola"}
	for expr, want := range map[string]bool{
		"custom.value == true":                       false,
		"!custom.value":                              true,
		"art.value == 1":                             true,
		"art.value === '1' && n.value > 2":           true,
		"(art.value != 1 || n.value <= 2) && true":   false,
		"name.value == \"hola\"":                     true,
		"nadie.value":                                false,
		"custom.value == false || name.value == 'x'": true,
	} {
		got, err := evalCondition(expr, v)
		if err != nil || got != want {
			t.Errorf("%s = %v (%v), quería %v", expr, got, err, want)
		}
	}
	if _, err := evalCondition("art.value ==", v); err == nil {
		t.Error("una condición incompleta es un error")
	}
	props, _ := ReadProperties(writeProject(t))
	for _, p := range props {
		if p.Name == "case" && p.Shown(v) {
			t.Error("«case» solo se ve con custom activado")
		}
	}
}

func TestResolveUser(t *testing.T) {
	var tree any
	json.Unmarshal([]byte(`{"objects":[
	  {"visible":{"user":"animated","value":true},"color":{"user":"tint","value":"1 1 1"}},
	  {"visible":{"user":{"condition":"1","name":"art"},"value":true}},
	  {"alpha":{"user":"fade","value":0.5,"animation":{"c0":[]}}},
	  {"showSeconds":{"user":"secs","value":{"user":"h24","value":false}}},
	  {"origin":"1 2 3"}]}`), &tree)
	got := resolveUser(tree, Values{"animated": false, "tint": "0 0 1", "art": "0", "h24": true})
	want := `{"objects":[{"color":"0 0 1","visible":false},{"visible":false},{"alpha":{"animation":{"c0":[]},"value":0.5}},{"showSeconds":true},{"origin":"1 2 3"}]}`
	if b, _ := json.Marshal(got); string(b) != want {
		t.Errorf("resultado\n%s\nquería\n%s", b, want)
	}
}
