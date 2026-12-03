//go:build caja

// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — NekoWall — https://github.com/LostXXI/nekowall

#include "gtk.h"

#include <atspi/atspi.h>
#include <gio/gio.h>
#include <glib/gi18n.h>
#include <pango/pangocairo.h>
#include <stdlib.h>
#include <string.h>

extern void cjSettingsChanged(void);
extern void cjIcon(char *name, int x, int y);

static char *copy(const char *s) { return s ? strdup(s) : NULL; }
static char *take(gchar *s) { char *r = copy(s); g_free(s); return r; }

// ── Nombres ─────────────────────────────────────────────────────────────────

void cj_font(const char *font, double dpi, const char *aa, const char *hint, const char *order, void **ctx, void **desc)
{
    PangoContext *c = pango_font_map_create_context(pango_cairo_font_map_get_default());
    cairo_font_options_t *o = cairo_font_options_create();
    cairo_font_options_set_antialias(o, !strcmp(aa, "none") ? CAIRO_ANTIALIAS_NONE
                                      : !strcmp(aa, "grayscale") ? CAIRO_ANTIALIAS_GRAY : CAIRO_ANTIALIAS_SUBPIXEL);
    cairo_font_options_set_hint_style(o, !strcmp(hint, "none") ? CAIRO_HINT_STYLE_NONE
                                       : !strcmp(hint, "slight") ? CAIRO_HINT_STYLE_SLIGHT
                                       : !strcmp(hint, "medium") ? CAIRO_HINT_STYLE_MEDIUM : CAIRO_HINT_STYLE_FULL);
    cairo_font_options_set_subpixel_order(o, !strcmp(order, "bgr") ? CAIRO_SUBPIXEL_ORDER_BGR
                                           : !strcmp(order, "vrgb") ? CAIRO_SUBPIXEL_ORDER_VRGB
                                           : !strcmp(order, "vbgr") ? CAIRO_SUBPIXEL_ORDER_VBGR : CAIRO_SUBPIXEL_ORDER_RGB);
    pango_cairo_context_set_font_options(c, o);
    cairo_font_options_destroy(o);
    pango_cairo_context_set_resolution(c, dpi);
    *ctx = c;
    *desc = pango_font_description_from_string(font);
}

void cj_font_free(void *ctx, void *desc)
{
    g_object_unref(ctx);
    pango_font_description_free(desc);
}

// create_label_layout de Caja.
static PangoLayout *label(PangoContext *ctx, void *desc, const char *text, int width)
{
    PangoLayout *l = pango_layout_new(ctx);
    pango_layout_set_text(l, text, -1);
    pango_layout_set_auto_dir(l, FALSE);
    pango_layout_set_alignment(l, PANGO_ALIGN_CENTER);
    pango_layout_set_spacing(l, 0);
    pango_layout_set_wrap(l, PANGO_WRAP_WORD_CHAR);
    PangoAttrList *attrs = pango_attr_list_new();
    pango_attr_list_insert(attrs, pango_attr_insert_hyphens_new(FALSE));
    pango_layout_set_attributes(l, attrs);
    pango_attr_list_unref(attrs);
    pango_layout_set_font_description(l, desc);
    pango_layout_set_width(l, width * PANGO_SCALE);
    pango_layout_set_ellipsize(l, PANGO_ELLIPSIZE_END);
    return l;
}

static int pixels(int n) { return (n + PANGO_SCALE / 2) / PANGO_SCALE; }

cj_size cj_measure(void *ctx, void *desc, const char *text, int width, int limit)
{
    cj_size s = {0};
    PangoRectangle r;
    PangoLayout *l = label(ctx, desc, text, width);
    pango_layout_set_height(l, G_MININT);   // entero
    pango_layout_get_extents(l, NULL, &r);
    s.entire = s.layout = pixels(r.height);
    if (limit > 0 && pango_layout_get_line_count(l) > limit) {
        s.layout = 0;
        PangoLayoutIter *it = pango_layout_get_iter(l);
        for (int i = 0; i < limit; ++i) {
            pango_layout_iter_get_line_extents(it, NULL, &r);
            s.layout += pixels(r.height);
            if (!pango_layout_iter_next_line(it))
                break;
        }
        pango_layout_iter_free(it);
    }
    pango_layout_set_height(l, limit > 0 ? -limit : G_MININT);   // lo que se dibuja
    pango_layout_get_extents(l, NULL, &r);
    s.width = pixels(r.width);
    s.height = pixels(r.height);
    g_object_unref(l);
    return s;
}

// draw_label_text: centrado, con la sombra de caja-desktop.css («text-shadow: 1px 1px alpha(#000000, 0.8)») si no es 0.
void cj_render(void *ctx, void *desc, const char *text, int width, int limit, unsigned char *pix, int w, int h, int y, double shadow)
{
    cairo_surface_t *surface = cairo_image_surface_create_for_data(pix, CAIRO_FORMAT_ARGB32, w, h, w * 4);
    cairo_t *cr = cairo_create(surface);
    PangoLayout *l = label(ctx, desc, text, width);
    pango_layout_set_height(l, limit > 0 ? -limit : G_MININT);
    const int x = (w - width) / 2;
    if (shadow > 0) {
        cairo_set_source_rgba(cr, 0, 0, 0, shadow);
        cairo_move_to(cr, x + 1, y + 1);
        pango_cairo_show_layout(cr, l);
    }
    cairo_set_source_rgb(cr, 1, 1, 1);
    cairo_move_to(cr, x, y);
    pango_cairo_show_layout(cr, l);
    g_object_unref(l);
    cairo_destroy(cr);
    cairo_surface_destroy(surface);
}

// ── Ajustes (GSettings) ─────────────────────────────────────────────────────

static GSettingsSchema *schema_of(const char *name)
{
    GSettingsSchemaSource *src = g_settings_schema_source_get_default();
    return src ? g_settings_schema_source_lookup(src, name, TRUE) : NULL;
}

char *cj_setting(const char *name, const char *key)
{
    GSettingsSchema *schema = schema_of(name);
    char *out = NULL;
    if (schema && g_settings_schema_has_key(schema, key)) {
        GSettings *s = g_settings_new(name);
        GVariant *v = g_settings_get_value(s, key);
        if (g_variant_is_of_type(v, G_VARIANT_TYPE_STRING)) {
            out = copy(g_variant_get_string(v, NULL));
        } else if (g_variant_is_of_type(v, G_VARIANT_TYPE_STRING_ARRAY)) {
            const gchar **l = g_variant_get_strv(v, NULL);
            out = take(g_strjoinv("\n", (gchar **)l));
            g_free(l);
        } else {
            out = take(g_variant_print(v, FALSE));
        }
        g_variant_unref(v);
        g_object_unref(s);
    }
    if (schema)
        g_settings_schema_unref(schema);
    return out;
}

static void changed(GSettings *s, gchar *key, gpointer data) { (void)s; (void)key; (void)data; cjSettingsChanged(); }

// GSettings solo avisa de las claves que ya se han leído con ese objeto, que vive mientras el proceso.
void cj_settings_watch(const char *name)
{
    GSettingsSchema *schema = schema_of(name);
    if (!schema)
        return;
    GSettings *s = g_settings_new(name);
    g_signal_connect(s, "changed", G_CALLBACK(changed), NULL);
    gchar **keys = g_settings_schema_list_keys(schema);
    for (int i = 0; keys[i]; ++i)
        g_variant_unref(g_settings_get_value(s, keys[i]));
    g_strfreev(keys);
    g_settings_schema_unref(schema);
}

// ── Archivos ────────────────────────────────────────────────────────────────

#define POSITION "metadata::caja-icon-position"

void *cj_file_info(const char *path)
{
    GFile *f = g_file_new_for_path(path);
    GFileInfo *i = g_file_query_info(f, "standard::*,time::*,owner::*,unix::mode," POSITION, G_FILE_QUERY_INFO_NONE, NULL, NULL);
    g_object_unref(f);
    return i;
}

void cj_file_free(void *info) { g_object_unref(info); }
char *cj_file_name(void *info) { return copy(g_file_info_get_display_name(info)); }
char *cj_file_position(void *info) { return copy(g_file_info_get_attribute_string(info, POSITION)); }

char *cj_file_icons(void *info)
{
    GIcon *icon = g_file_info_get_icon(info);
    return icon && G_IS_THEMED_ICON(icon) ? take(g_strjoinv("|", (gchar **)g_themed_icon_get_names(G_THEMED_ICON(icon)))) : NULL;
}

int cj_file_is_text(void *info)
{
    const char *type = g_file_info_get_content_type(info);
    return type && g_content_type_is_a(type, "text/plain");
}

// caja_file_get_string_attribute.
char *cj_file_caption(void *info, const char *kind, int iso, int iec)
{
    const char *type = g_file_info_get_content_type(info);
    if (!strcmp(kind, "size"))
        return take(g_format_size_full(g_file_info_get_size(info), iec ? G_FORMAT_SIZE_IEC_UNITS : G_FORMAT_SIZE_DEFAULT));
    if (!strcmp(kind, "type") && type)
        return take(g_content_type_get_description(type));
    if (!strcmp(kind, "mime_type") && type)
        return take(g_content_type_get_mime_type(type));
    if (!strcmp(kind, "owner"))
        return copy(g_file_info_get_attribute_string(info, G_FILE_ATTRIBUTE_OWNER_USER));
    if (!strcmp(kind, "group"))
        return copy(g_file_info_get_attribute_string(info, G_FILE_ATTRIBUTE_OWNER_GROUP));
    if (!strncmp(kind, "date_", 5)) {
        const char *key = !strcmp(kind, "date_accessed") ? G_FILE_ATTRIBUTE_TIME_ACCESS
                        : !strcmp(kind, "date_changed") ? G_FILE_ATTRIBUTE_TIME_CHANGED : G_FILE_ATTRIBUTE_TIME_MODIFIED;
        GDateTime *d = g_date_time_new_from_unix_local(g_file_info_get_attribute_uint64(info, key));
        char *r = take(g_date_time_format(d, iso ? "%Y-%m-%d %H:%M:%S" : "%c"));
        g_date_time_unref(d);
        return r;
    }
    return NULL;
}

int cj_file_set_position(const char *path, const char *value)
{
    GFile *f = g_file_new_for_path(path);
    const int ok = g_file_set_attribute_string(f, POSITION, value, G_FILE_QUERY_INFO_NONE, NULL, NULL);
    g_object_unref(f);
    return ok;
}

int cj_trash_full(void)
{
    GFile *t = g_file_new_for_uri("trash:///");
    GFileInfo *i = g_file_query_info(t, "trash::item-count", G_FILE_QUERY_INFO_NONE, NULL, NULL);
    const int full = i && g_file_info_get_attribute_uint32(i, "trash::item-count") > 0;
    if (i)
        g_object_unref(i);
    g_object_unref(t);
    return full;
}

// ~/.config/caja/desktop-metadata.

char *cj_key_get(const char *file, const char *group, const char *key)
{
    GKeyFile *k = g_key_file_new();
    char *v = g_key_file_load_from_file(k, file, G_KEY_FILE_NONE, NULL) ? take(g_key_file_get_string(k, group, key, NULL)) : NULL;
    g_key_file_free(k);
    return v;
}

int cj_key_set(const char *file, const char *group, const char *key, const char *value)
{
    GKeyFile *k = g_key_file_new();
    g_key_file_load_from_file(k, file, G_KEY_FILE_KEEP_COMMENTS, NULL);
    g_key_file_set_string(k, group, key, value);
    const int ok = g_key_file_save_to_file(k, file, NULL);
    g_key_file_free(k);
    return ok;
}

// ── Textos ──────────────────────────────────────────────────────────────────

char *cj_translate(const char *domain, const char *text)
{
    bind_textdomain_codeset("caja", "UTF-8");
    return copy(g_dgettext(domain, text));
}

char *cj_item_count(unsigned n)
{
    bind_textdomain_codeset("caja", "UTF-8");
    return take(g_strdup_printf(g_dngettext("caja", "%'u item", "%'u items", n), n));
}

char *cj_collate(const char *name) { return take(g_utf8_collate_key_for_filename(name, -1)); }

// ── Accesibilidad ───────────────────────────────────────────────────────────

static void walk(AtspiAccessible *o, int depth)
{
    if (!o || depth > 8)
        return;
    gchar *role = atspi_accessible_get_role_name(o, NULL), *name = atspi_accessible_get_name(o, NULL);
    if (role && name && !strcmp(role, "icon") && *name) {
        AtspiComponent *c = atspi_accessible_get_component_iface(o);
        AtspiRect *r = c ? atspi_component_get_extents(c, ATSPI_COORD_TYPE_SCREEN, NULL) : NULL;
        if (r)
            cjIcon(name, r->x, r->y);
        g_free(r);
        if (c)
            g_object_unref(c);
    }
    g_free(role);
    g_free(name);
    const int n = MIN(atspi_accessible_get_child_count(o, NULL), 2000);
    for (int i = 0; i < n; ++i) {
        AtspiAccessible *child = atspi_accessible_get_child_at_index(o, i, NULL);
        walk(child, depth + 1);
        if (child)
            g_object_unref(child);
    }
}

void cj_caja_icons(void)
{
    if (atspi_init() > 1)
        return;
    AtspiAccessible *desk = atspi_get_desktop(0);
    const int n = atspi_accessible_get_child_count(desk, NULL);
    for (int i = 0; i < n; ++i) {
        AtspiAccessible *app = atspi_accessible_get_child_at_index(desk, i, NULL);
        gchar *name = app ? atspi_accessible_get_name(app, NULL) : NULL;
        if (name && !strcmp(name, "caja"))
            walk(app, 0);
        g_free(name);
        if (app)
            g_object_unref(app);
    }
    g_object_unref(desk);
}
