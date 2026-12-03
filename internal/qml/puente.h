// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

#pragma once
// Lo único de NekoWall que no es Go: lo justo de Qt para abrir las ventanas QML y hablar con ellas. Todo cruza como
// texto JSON. Todas las funciones se llaman desde el hilo principal, salvo nk_post.

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

void nk_init(int argc, char **argv);
// Datos del entorno que solo sabe Qt: plataforma, pantallas, desenfoque. JSON; liberar con free().
char *nk_info(void);
int nk_cursor_screen(void);
// Ajustes de la interfaz (QSettings, ~/.config/nekowall/nekowall.conf), como JSON.
char *nk_setting(const char *key);
void nk_set_setting(const char *key, const char *json);
// Carga Puente.qml como «Bridge» y después la ventana. Devuelve 0 si no se pudo.
int nk_load(const char *dir, const char *file);
int nk_has_module(const char *path);
// Entrega un mensaje a Puente.qml.
void nk_send(const char *json);
// Llama a una función (sin argumentos) de la ventana.
void nk_invoke(const char *method);
void nk_blur_behind(void);
int nk_exec(void);
// Ejecuta la tarea id en el hilo principal. Se puede llamar desde cualquier hilo.
void nk_post(uintptr_t id);

#ifdef __cplusplus
}
#endif
