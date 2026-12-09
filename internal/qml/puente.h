// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

#pragma once
// Lo único de WLSelector que no es Go: lo justo de Qt para abrir las ventanas QML y hablar con ellas. Los datos cruzan como
// texto JSON. Todo se llama desde el hilo principal, salvo nk_post. Los char* que se devuelven se liberan con free().

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// ── Programa ──
void nk_settings_home(const char *dir);                  // carpeta base de QSettings (versión portable); antes de nk_init
void nk_init(int argc, char **argv, int widgets);
int nk_exec(void);
// Ejecuta la tarea id en el hilo principal. Se puede llamar desde cualquier hilo.
void nk_post(uintptr_t id);

// ── Lo que solo sabe Qt ──
char *nk_info(void);                                     // plataforma, pantallas, desenfoque, modo oscuro
int nk_cursor_screen(void);
char *nk_clipboard(void);
int nk_trash(const char *path);                          // manda un archivo a la papelera
int nk_render_icon(const void *data, int64_t len, const char *format, const char *out, int size); // icono → PNG
char *nk_setting(const char *key);                       // ajustes de la interfaz (~/.config/wlselector/wlselector.conf)
void nk_set_setting(const char *key, const char *json);

char *nk_files(const char *paths);                       // tipo de cada archivo: [{mime, icon, generic, image}, …]
char *nk_mime(const char *name);                         // {comment, ancestors}
char *nk_ranks(const char *texts);                       // puesto de cada texto en orden alfabético natural (sin mayúsculas)
char *nk_describe(int64_t size, int64_t modified, int64_t accessed);   // {size, modified, accessed} en el idioma del usuario
char *nk_font(const char *font, const char *family, int size);         // {text, family, size, average, line}
char *nk_fonts(void);
char *nk_ini(const char *file);                          // archivo de QSettings: {groups: […], values: {clave: valor}}
void nk_ini_write(const char *file, int clear, const char *values);    // [[clave, tipo, valor], …]
void nk_copy_text(const char *text);
void nk_copy_files(const char *urls, int cut);
char *nk_copied_files(void);                             // {urls, cut}
void nk_clear_clipboard(void);

// ── Iconos del tema ──
int nk_has_icon(const char *name);
void nk_icon_theme(const char *name);                    // elige el tema
char *nk_icon_paths(void);                               // carpetas donde hay temas

// ── Aspecto ──
void nk_style(const char *name);                         // estilo de los controles; antes de abrir nada
void nk_palette(const char *json);                       // [[grupo, papel, "#color"], …]
int nk_has_module(const char *path);

// ── Objetos, listas y ventanas QML ──
void nk_network_cache(const char *dir, int64_t bytes);   // caché en disco de las imágenes https de QML
void nk_context(const char *name, const char *json);     // un valor con ese nombre para todas las ventanas
void *nk_object(const char *file);                       // crea el objeto de ese archivo (deriva de Conexion.qml)
void nk_expose(void *object, const char *name);          // lo da a todas las ventanas con ese nombre
void nk_send(void *object, const char *json);            // entrega un mensaje a su función receive()
void *nk_model(const char *roles);                       // lista para vistas; roles = ["nombre", …]
void nk_attach_model(void *object, const char *property, void *model);
void nk_model_reset(void *model, const char *rows);      // rows = [{rol: valor, …}, …]
void nk_model_append(void *model, const char *rows);
void nk_set_font(void *object, const char *property, const char *font);
void nk_images(void);                                    // «image://icono/nombre» y «image://dibujo/…» (los da Go)
void *nk_window(const char *file);
void *nk_desktop_window(const char *file, void *model, const char *screen);   // con «dm» = model; screen "" = X11, toda la pantalla
uint32_t nk_window_id(void *window);
void nk_window_cover(void *window, int all);                      // X11: ocupa todas las pantallas
void nk_window_close(void *window);
void nk_window_call(void *window, const char *method);   // llama a una función sin argumentos de la ventana
void nk_blur_behind(void *window);

#ifdef __cplusplus
}
#endif
