// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

// Lo que hay que pedir a GTK y GNOME en C: Pango y cairo (nombres), GIO (archivos, ajustes, metadatos) y AT-SPI (dónde tiene
// Caja cada icono). Los textos devueltos se liberan con free.
#pragma once

typedef struct {
    int width, height, entire, layout;   // lo que se dibuja (recortado) y los altos enteros
} cj_size;

void cj_font(const char *font, double dpi, const char *antialias, const char *hinting, const char *order, void **ctx, void **desc);
void cj_font_free(void *ctx, void *desc);
cj_size cj_measure(void *ctx, void *desc, const char *text, int width, int limit);
void cj_render(void *ctx, void *desc, const char *text, int width, int limit, unsigned char *pix, int w, int h, int y, double shadow);

char *cj_setting(const char *schema, const char *key);   // NULL si no existe; las listas, separadas por saltos de línea
void cj_settings_watch(const char *schema);              // avisa con cjSettingsChanged

void *cj_file_info(const char *path);                    // NULL si no se puede leer
char *cj_file_name(void *info);
char *cj_file_icons(void *info);                         // separados por «|»
char *cj_file_position(void *info);
int cj_file_is_text(void *info);
char *cj_file_caption(void *info, const char *kind, int iso, int iec);   // NULL si no sabe hacerlo
void cj_file_free(void *info);
int cj_file_set_position(const char *path, const char *value);
int cj_trash_full(void);

char *cj_key_get(const char *file, const char *group, const char *key);
int cj_key_set(const char *file, const char *group, const char *key, const char *value);

char *cj_translate(const char *domain, const char *text);
char *cj_item_count(unsigned n);
char *cj_collate(const char *name);
void cj_caja_icons(void);                                // llama a cjIcon por cada icono de Caja
