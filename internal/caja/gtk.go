// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package caja

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Las funciones de GTK y GNOME que hacen falta para verse como Caja: Pango y cairo (nombres), GIO (archivos, ajustes y metadatos) y
// AT-SPI (dónde tiene Caja cada icono). Se cargan al ejecutar, solo en MATE, que ya trae todas esas bibliotecas: así no hacen
// falta para compilar ni para los demás escritorios.
//
// Los tipos tienen que coincidir con los de C, y eso no lo comprueba el compilador: gboolean, gint y las enumeraciones son int32;
// guint, uint32; gssize, int; gulong, uint; gint64, int64; gdouble, float64. Los «string» se copian; los textos que hay que liberar llegan como ptr y se
// leen con take.
type ptr = unsafe.Pointer

// rect es PangoRectangle y AtspiRect.
type rect struct{ x, y, width, height int32 }

var (
	gFree             func(ptr)
	gObjectUnref      func(ptr)
	gTypeIs           func(instance ptr, kind uintptr) int32
	gSignalConnect    func(instance ptr, signal string, f uintptr, data, destroy ptr, flags int32) uint
	gDgettext         func(domain, text string) string
	gDngettext        func(domain, one, many string, n uint) string
	gPrintf           func(format string, n uint32) ptr // con un solo número, que en Linux se pasa igual que si no fuera variable
	gCollateKey       func(name string, length int) ptr
	gFormatSize       func(size uint64, flags int32) ptr
	gDateTimeNew      func(unix int64) ptr
	gDateTimeFormat   func(d ptr, format string) ptr
	gDateTimeUnref    func(ptr)
	gVariantIsType    func(v ptr, kind string) int32
	gVariantString    func(v, length ptr) string
	gVariantStrings   func(v, length ptr) ptr
	gVariantPrint     func(v ptr, annotate int32) ptr
	gVariantUnref     func(ptr)
	gKeyFileNew       func() ptr
	gKeyFileFree      func(ptr)
	gKeyFileLoad      func(k ptr, file string, flags int32, err ptr) int32
	gKeyFileSave      func(k ptr, file string, err ptr) int32
	gKeyFileGet       func(k ptr, group, key string, err ptr) ptr
	gKeyFileSet       func(k ptr, group, key, value string)
	bindCodeset       func(domain, codeset string) ptr
	schemaSource      func() ptr
	schemaLookup      func(source ptr, name string, recursive int32) ptr
	schemaHasKey      func(schema ptr, key string) int32
	schemaKeys        func(schema ptr) ptr
	schemaUnref       func(ptr)
	gStrfreev         func(ptr)
	settingsNew       func(schema string) ptr
	settingsValue     func(s ptr, key string) ptr
	fileForPath       func(path string) ptr
	fileForURI        func(uri string) ptr
	fileQueryInfo     func(f ptr, attributes string, flags int32, cancel, err ptr) ptr
	fileSetString     func(f ptr, attribute, value string, flags int32, cancel, err ptr) int32
	infoDisplayName   func(info ptr) string
	infoContentType   func(info ptr) string
	infoIcon          func(info ptr) ptr
	infoSize          func(info ptr) int64
	infoString        func(info ptr, attribute string) string
	infoUint32        func(info ptr, attribute string) uint32
	infoUint64        func(info ptr, attribute string) uint64
	themedIconType    func() uintptr
	themedIconNames   func(icon ptr) ptr
	contentTypeIsA    func(kind, parent string) int32
	contentTypeText   func(kind string) ptr
	contentTypeMime   func(kind string) ptr
	fontMapDefault    func() ptr
	fontMapContext    func(fontMap ptr) ptr
	contextOptions    func(ctx, options ptr)
	contextDpi        func(ctx ptr, dpi float64)
	showLayout        func(cr, layout ptr)
	fontDescription   func(font string) ptr
	fontDescFree      func(ptr)
	layoutNew         func(ctx ptr) ptr
	layoutText        func(l ptr, text string, length int32)
	layoutAutoDir     func(l ptr, on int32)
	layoutAlignment   func(l ptr, how int32)
	layoutSpacing     func(l ptr, n int32)
	layoutWrap        func(l ptr, how int32)
	layoutAttributes  func(l, attrs ptr)
	layoutFont        func(l, desc ptr)
	layoutWidth       func(l ptr, n int32)
	layoutHeight      func(l ptr, n int32)
	layoutEllipsize   func(l ptr, how int32)
	layoutExtents     func(l ptr, ink, logical *rect)
	layoutLineCount   func(l ptr) int32
	layoutIter        func(l ptr) ptr
	iterLineExtents   func(it ptr, ink, logical *rect)
	iterNextLine      func(it ptr) int32
	iterFree          func(ptr)
	attrListNew       func() ptr
	attrListInsert    func(list, attr ptr)
	attrListUnref     func(ptr)
	attrInsertHyphens func(on int32) ptr
	optionsNew        func() ptr
	optionsFree       func(ptr)
	optionsAntialias  func(o ptr, v int32)
	optionsHint       func(o ptr, v int32)
	optionsOrder      func(o ptr, v int32)
	surfaceForData    func(pix ptr, format, w, h, stride int32) ptr
	surfaceFree       func(ptr)
	cairoNew          func(surface ptr) ptr
	cairoFree         func(ptr)
	cairoColor        func(cr ptr, r, g, b, a float64)
	cairoMoveTo       func(cr ptr, x, y float64)
	atspiInit         func() int32
	atspiDesktop      func(i int32) ptr
	atspiName         func(o, err ptr) ptr
	atspiRole         func(o, err ptr) ptr
	atspiChildren     func(o, err ptr) int32
	atspiChild        func(o ptr, i int32, err ptr) ptr
	atspiComponent    func(o ptr) ptr
	atspiExtents      func(c ptr, coords int32, err ptr) ptr
)

type symbols map[string]any

var libraries = []struct {
	file string
	fns  symbols
}{
	{"libglib-2.0.so.0", symbols{
		"g_free": &gFree, "g_dgettext": &gDgettext, "g_dngettext": &gDngettext, "g_strdup_printf": &gPrintf, "g_utf8_collate_key_for_filename": &gCollateKey,
		"g_format_size_full": &gFormatSize, "g_date_time_new_from_unix_local": &gDateTimeNew, "g_date_time_format": &gDateTimeFormat,
		"g_date_time_unref": &gDateTimeUnref, "g_variant_is_of_type": &gVariantIsType, "g_variant_get_string": &gVariantString,
		"g_variant_get_strv": &gVariantStrings, "g_variant_print": &gVariantPrint, "g_variant_unref": &gVariantUnref,
		"g_key_file_new": &gKeyFileNew, "g_key_file_free": &gKeyFileFree, "g_key_file_load_from_file": &gKeyFileLoad,
		"g_key_file_save_to_file": &gKeyFileSave, "g_key_file_get_string": &gKeyFileGet, "g_key_file_set_string": &gKeyFileSet,
		"g_strfreev": &gStrfreev,
	}},
	{"libgobject-2.0.so.0", symbols{
		"g_object_unref": &gObjectUnref, "g_type_check_instance_is_a": &gTypeIs, "g_signal_connect_data": &gSignalConnect,
	}},
	{"libgio-2.0.so.0", symbols{
		"g_settings_schema_source_get_default": &schemaSource, "g_settings_schema_source_lookup": &schemaLookup,
		"g_settings_schema_has_key": &schemaHasKey, "g_settings_schema_list_keys": &schemaKeys, "g_settings_schema_unref": &schemaUnref,
		"g_settings_new": &settingsNew, "g_settings_get_value": &settingsValue,
		"g_file_new_for_path": &fileForPath, "g_file_new_for_uri": &fileForURI, "g_file_query_info": &fileQueryInfo,
		"g_file_set_attribute_string": &fileSetString, "g_file_info_get_display_name": &infoDisplayName,
		"g_file_info_get_content_type": &infoContentType, "g_file_info_get_icon": &infoIcon, "g_file_info_get_size": &infoSize,
		"g_file_info_get_attribute_string": &infoString, "g_file_info_get_attribute_uint32": &infoUint32,
		"g_file_info_get_attribute_uint64": &infoUint64, "g_themed_icon_get_type": &themedIconType,
		"g_themed_icon_get_names": &themedIconNames, "g_content_type_is_a": &contentTypeIsA,
		"g_content_type_get_description": &contentTypeText, "g_content_type_get_mime_type": &contentTypeMime,
	}},
	{"libcairo.so.2", symbols{
		"cairo_font_options_create": &optionsNew, "cairo_font_options_destroy": &optionsFree,
		"cairo_font_options_set_antialias": &optionsAntialias, "cairo_font_options_set_hint_style": &optionsHint,
		"cairo_font_options_set_subpixel_order": &optionsOrder, "cairo_image_surface_create_for_data": &surfaceForData,
		"cairo_surface_destroy": &surfaceFree, "cairo_create": &cairoNew, "cairo_destroy": &cairoFree,
		"cairo_set_source_rgba": &cairoColor, "cairo_move_to": &cairoMoveTo,
	}},
	{"libpango-1.0.so.0", symbols{
		"pango_font_map_create_context": &fontMapContext, "pango_font_description_from_string": &fontDescription,
		"pango_font_description_free": &fontDescFree, "pango_layout_new": &layoutNew, "pango_layout_set_text": &layoutText,
		"pango_layout_set_auto_dir": &layoutAutoDir, "pango_layout_set_alignment": &layoutAlignment, "pango_layout_set_spacing": &layoutSpacing,
		"pango_layout_set_wrap": &layoutWrap, "pango_layout_set_attributes": &layoutAttributes,
		"pango_layout_set_font_description": &layoutFont, "pango_layout_set_width": &layoutWidth, "pango_layout_set_height": &layoutHeight,
		"pango_layout_set_ellipsize": &layoutEllipsize, "pango_layout_get_extents": &layoutExtents,
		"pango_layout_get_line_count": &layoutLineCount, "pango_layout_get_iter": &layoutIter,
		"pango_layout_iter_get_line_extents": &iterLineExtents, "pango_layout_iter_next_line": &iterNextLine,
		"pango_layout_iter_free": &iterFree, "pango_attr_list_new": &attrListNew, "pango_attr_list_insert": &attrListInsert,
		"pango_attr_list_unref": &attrListUnref, "pango_attr_insert_hyphens_new": &attrInsertHyphens,
	}},
	{"libpangocairo-1.0.so.0", symbols{
		"pango_cairo_font_map_get_default": &fontMapDefault, "pango_cairo_context_set_font_options": &contextOptions,
		"pango_cairo_context_set_resolution": &contextDpi, "pango_cairo_show_layout": &showLayout,
	}},
}

var accessibility = symbols{
	"atspi_init": &atspiInit, "atspi_get_desktop": &atspiDesktop, "atspi_accessible_get_name": &atspiName,
	"atspi_accessible_get_role_name": &atspiRole, "atspi_accessible_get_child_count": &atspiChildren,
	"atspi_accessible_get_child_at_index": &atspiChild, "atspi_accessible_get_component_iface": &atspiComponent,
	"atspi_component_get_extents": &atspiExtents,
}

func load(file string, fns symbols) error {
	lib, err := purego.Dlopen(file, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return err
	}
	return bind(lib, file, fns)
}

func bind(lib uintptr, file string, fns symbols) error {
	for name, f := range fns {
		at, err := purego.Dlsym(lib, name)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		purego.RegisterFunc(f, at)
	}
	return nil
}

// Open carga las bibliotecas. Va antes que todo lo demás de este paquete (salvo Layout); si falla, aquí no se puede imitar a Caja.
var Open = sync.OnceValue(func() error {
	for _, l := range libraries {
		if err := load(l.file, l.fns); err != nil {
			return err
		}
	}
	return bind(purego.RTLD_DEFAULT, "libc", symbols{"bind_textdomain_codeset": &bindCodeset})
})

// openAccessibility solo hace falta al sustituir a Caja: si no está, los iconos se colocan sin saber dónde los tenía.
var openAccessibility = sync.OnceValue(func() error { return load("libatspi.so.0", accessibility) })

// take copia un texto de GLib y lo libera ("" si no hay).
func take(p ptr) string {
	if p == nil {
		return ""
	}
	defer gFree(p)
	return text(p)
}

// text copia un texto de C.
func text(p ptr) string {
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

// texts copia una lista de textos de C, que acaba en NULL.
func texts(list ptr) (out []string) {
	if list == nil {
		return nil
	}
	for i := 0; ; i++ {
		p := *(*ptr)(unsafe.Add(list, i*int(unsafe.Sizeof(list))))
		if p == nil {
			return out
		}
		out = append(out, text(p))
	}
}
