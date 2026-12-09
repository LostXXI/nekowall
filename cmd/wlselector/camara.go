// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package main

import (
	"fmt"
	"os"
	"time"

	"github.com/LostXXI/wlselector/internal/scene"
)

// La cámara que sigue al ratón en las escenas en vivo (internal/scene/camera.go): un ajuste general (Ajustes →
// Escenas: encendida o no, y su fuerza) y, en las opciones de cada escena, «como en Ajustes», «sí» (con su propia
// fuerza) o «no». Las de cada escena van después de las del autor, en un grupo «WLSelector», y se guardan con ellas.

const (
	cameraProp     = "wlselector_camara"        // "0" como en Ajustes, "1" sí, "2" no
	cameraZoomProp = "wlselector_camara_fuerza" // ampliación para esta escena, en %
)

// Fuerza de la cámara: cuánto se amplía la escena (y, por tanto, cuánto puede recorrer la vista), en %.
const (
	cameraZoomMin     = 105
	cameraZoomMax     = 130
	cameraZoomDefault = 110
)

// sceneOptions son las opciones de la escena: las del autor y, al final, las de WLSelector (aunque la escena no tenga
// project.json: entonces, con el error).
func sceneOptions(dir string) ([]scene.Property, error) {
	props, err := scene.ReadProperties(dir)
	return append(props, cameraProps(loadSceneSettings())...), err
}

// cameraProps son las opciones de WLSelector en cada escena. La fuerza solo se muestra con «Sí»; empieza en la de
// Ajustes.
func cameraProps(s sceneSettings) []scene.Property {
	general := "apagada"
	if s.Camera {
		general = fmt.Sprintf("encendida, %d %%", s.CameraZoom)
	}
	return []scene.Property{
		{Name: "wlselector_grupo", Type: "group", Label: "WLSelector"},
		{Name: cameraProp, Type: "combo", Label: "La cámara sigue al ratón", Value: "0", Options: []scene.Option{
			{Label: "Como en Ajustes (" + general + ")", Value: "0"}, {Label: "Sí", Value: "1"}, {Label: "No", Value: "2"}}},
		{Name: cameraZoomProp, Type: "slider", Label: "Fuerza de la cámara (ampliación, %)", Value: float64(s.CameraZoom),
			Min: cameraZoomMin, Max: cameraZoomMax, Step: 1, Condition: cameraProp + ".value == 1"},
	}
}

// sceneCameraZoom es la ampliación de la cámara para una escena con esos valores (1 = sin cámara).
func sceneCameraZoom(user scene.Values, s sceneSettings) float64 {
	on, pct := s.Camera, float64(s.CameraZoom)
	switch fmt.Sprint(user[cameraProp]) {
	case "1":
		on = true
		if v, ok := user[cameraZoomProp].(float64); ok {
			pct = v
		}
	case "2":
		on = false
	}
	if !on {
		return 1
	}
	return max(cameraZoomMin, min(pct, cameraZoomMax)) / 100
}

// sceneCamera pone la cámara en una escena en vivo y la tiene al día mientras se ve (si se cambia en Ajustes o en
// las opciones de la escena, se nota al momento). Devuelve con qué dejar de mirarlo.
func sceneCamera(sc *scene.Scene, key string) func() {
	var seen [2]time.Time
	first := true
	apply := func() {
		var now [2]time.Time
		for i, f := range []string{sceneSettingsFile(), sceneValuesFile(key)} {
			if st, err := os.Stat(f); err == nil {
				now[i] = st.ModTime()
			}
		}
		if now != seen || first {
			seen, first = now, false
			sc.SetCamera(sceneCameraZoom(loadSceneValues(key), loadSceneSettings()))
		}
	}
	apply()
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-t.C:
				apply()
			}
		}
	}()
	return func() { close(done) }
}
