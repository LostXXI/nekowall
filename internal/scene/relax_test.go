// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"strings"
	"testing"
)

func TestRelaxShader(t *testing.T) {
	src := "#version 130\n#line 1\nvarying vec2 v_TexCoord;\nuniform float g_A;\nvoid main() {\n" +
		"\tint i = 2.5 * g_A;\n\tconst float k = g_A * 2.0;\n\tvec2 p = 1.0;\n\tfloat m = g_A % 2.0 + f(x).y % (a + b);\n" +
		"\tv_TexCoord = v_TexCoord * 2.0;\n\tp += vec3(1.0);\n\tgl_FragColor = vec4(m);\n}\n" +
		"uniform vec4 g_R;\nconst vec2 ratio = g_R.xy * 2.0;\nfloat f(float hue) { if (hue < 0.0) hue += 1.0; return hue; }\n" +
		"vec3 g(vec3 hue) { vec4 q = vec4(1.0); vec2 uv = hue.xy * q; hue *= 2.0; return hue; }\n#endif\n"
	out := relaxShader(src, true, map[string]string{"v_TexCoord": "vec4"}, true)
	for _, want := range []string{"#version 400 compatibility", "int i = int(2.5 * g_A);", "float k = float(g_A * 2.0);",
		"vec2 p = vec2(1.0);", "nw_mod(g_A , 2.0)", "nw_mod(f(float(x)).y , (a + b))", "varying vec4 v_TexCoord;",
		"#define v_TexCoord nw_v_v_TexCoord", "nw_v_v_TexCoord = nw_read_v_TexCoord();", "p += vec2(vec3(1.0));",
		"#define ratio (vec2(g_R.xy * 2.0))", "hue += float(1.0);", "uv = vec2(hue.xy * vec2(q));", "hue *= 2.0;"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en:\n%s", want, out)
		}
	}
	if strings.Contains(out, "#endif") {
		t.Errorf("#endif sobrante sin quitar")
	}
	if strings.Contains(out, "const float k") {
		t.Errorf("const local sin quitar:\n%s", out)
	}
}
