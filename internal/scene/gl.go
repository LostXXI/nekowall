// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0
// Copyright © 2026 Lost (LostXXI) — WLSelector — https://github.com/LostXXI/wlselector

package scene

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// OpenGL sin ventana: EGL con la plataforma «surfaceless» de Mesa (no hace falta pantalla, ni X11 ni Wayland) y las
// funciones de OpenGL cargadas con purego (sin cgo, como la detección de vídeo de internal/hw). Contexto de compatibilidad
// 3.0+: los shaders de Wallpaper Engine están escritos en el GLSL antiguo (attribute, varying, gl_FragColor).

// Constantes de OpenGL que se usan.
const (
	glTexture2D          = 0x0DE1
	glTextureMinFilter   = 0x2801
	glTextureMagFilter   = 0x2800
	glTextureWrapS       = 0x2802
	glTextureWrapT       = 0x2803
	glLinear             = 0x2601
	glNearest            = 0x2600
	glLinearMipmapLinear = 0x2703
	glRepeat             = 0x2901
	glClampToEdge        = 0x812F
	glRGBA               = 0x1908
	glBGRA               = 0x80E1
	glRGBA8              = 0x8058
	glRGBA16F            = 0x881A
	glHalfFloat          = 0x140B
	glRed                = 0x1903
	glRG                 = 0x8227
	glR8                 = 0x8229
	glRG8                = 0x822B
	glUnsignedByte       = 0x1401
	glFloat              = 0x1406
	glFramebuffer        = 0x8D40
	glColorAttachment0   = 0x8CE0
	glFramebufferDone    = 0x8CD5
	glVertexShader       = 0x8B31
	glFragmentShader     = 0x8B30
	glCompileStatus      = 0x8B81
	glLinkStatus         = 0x8B82
	glTriangleStrip      = 0x0005
	glTriangles          = 0x0004
	glColorBufferBit     = 0x4000
	glBlend              = 0x0BE2
	glSrcAlpha           = 0x0302
	glOneMinusSrcAlpha   = 0x0303
	glOne                = 1
	glZero               = 0
	glTexture0           = 0x84C0
	glUnpackAlignment    = 0x0CF5
	glPackAlignment      = 0x0D05
	glRenderer           = 0x1F01
	glVersion            = 0x1F02
	glArrayBuffer        = 0x8892
	glElementArrayBuffer = 0x8893
	glStaticDraw         = 0x88E4
	glStreamDraw         = 0x88E0
	glUnsignedInt        = 0x1405
	glDepthTest          = 0x0B71
	glDepthBufferBit     = 0x0100
	glLess               = 0x0201
	glLequal             = 0x0203
	glRenderbuffer       = 0x8D41
	glDepthComponent24   = 0x81A6
	glDepthAttachment    = 0x8D00
)

// gl son las funciones de OpenGL (se cargan una vez).
var gl struct {
	GetString                func(name uint32) string
	GenTextures              func(n int32, ids *uint32)
	DeleteTextures           func(n int32, ids *uint32)
	BindTexture              func(target, id uint32)
	TexImage2D               func(target uint32, level, internal, w, h, border int32, format, typ uint32, data unsafe.Pointer)
	TexSubImage2D            func(target uint32, level, x, y, w, h int32, format, typ uint32, data unsafe.Pointer)
	TexParameteri            func(target, pname uint32, param int32)
	GenerateMipmap           func(target uint32)
	PixelStorei              func(pname uint32, param int32)
	GenFramebuffers          func(n int32, ids *uint32)
	DeleteFramebuffers       func(n int32, ids *uint32)
	BindFramebuffer          func(target, id uint32)
	FramebufferTexture2D     func(target, attach, textarget, tex uint32, level int32)
	CheckFramebufferStatus   func(target uint32) uint32
	Viewport                 func(x, y, w, h int32)
	CreateShader             func(t uint32) uint32
	DeleteShader             func(s uint32)
	ShaderSource             func(s uint32, n int32, src **byte, lens *int32)
	CompileShader            func(s uint32)
	GetShaderiv              func(s, p uint32, v *int32)
	GetShaderInfoLog         func(s uint32, max int32, l *int32, log *byte)
	CreateProgram            func() uint32
	DeleteProgram            func(p uint32)
	AttachShader             func(p, s uint32)
	BindAttribLocation       func(p, i uint32, name *byte)
	LinkProgram              func(p uint32)
	GetProgramiv             func(p, n uint32, v *int32)
	GetProgramInfoLog        func(p uint32, max int32, l *int32, log *byte)
	UseProgram               func(p uint32)
	GetUniformLocation       func(p uint32, name *byte) int32
	Uniform1f                func(l int32, v float32)
	Uniform2f                func(l int32, a, b float32)
	Uniform3f                func(l int32, a, b, c float32)
	Uniform4f                func(l int32, a, b, c, d float32)
	Uniform1i                func(l int32, v int32)
	Uniform1fv               func(l int32, n int32, v *float32)
	UniformMatrix4fv         func(l int32, n int32, transpose uint8, v *float32)
	VertexAttribPointer      func(i uint32, size int32, typ uint32, norm uint8, stride int32, ptr unsafe.Pointer)
	EnableVertexAttribArray  func(i uint32)
	DisableVertexAttribArray func(i uint32)
	DrawArrays               func(mode uint32, first, count int32)
	ReadPixels               func(x, y, w, h int32, format, typ uint32, data unsafe.Pointer)
	ActiveTexture            func(t uint32)
	Clear                    func(mask uint32)
	ClearColor               func(r, g, b, a float32)
	Enable                   func(cap uint32)
	Disable                  func(cap uint32)
	BlendFuncSeparate        func(srcRGB, dstRGB, srcA, dstA uint32)
	Finish                   func()
	GenBuffers               func(n int32, ids *uint32)
	DeleteBuffers            func(n int32, ids *uint32)
	BindBuffer               func(target, id uint32)
	BufferData               func(target uint32, size int, data unsafe.Pointer, usage uint32)
	DrawElements             func(mode uint32, count int32, typ uint32, offset uintptr)
	DepthFunc                func(f uint32)
	DepthMask                func(on uint8)
	GenRenderbuffers         func(n int32, ids *uint32)
	DeleteRenderbuffers      func(n int32, ids *uint32)
	BindRenderbuffer         func(target, id uint32)
	RenderbufferStorage      func(target, format uint32, w, h int32)
	FramebufferRenderbuffer  func(target, attach, rbTarget, rb uint32)
}

var egl struct {
	GetProcAddress     func(name string) uintptr
	GetPlatformDisplay func(platform uint32, native uintptr, attrs *int32) uintptr
	Initialize         func(d uintptr, maj, min *int32) uint32
	Terminate          func(d uintptr) uint32
	BindAPI            func(api uint32) uint32
	ChooseConfig       func(d uintptr, attrs *int32, cfg *uintptr, n int32, num *int32) uint32
	CreateContext      func(d, cfg, share uintptr, attrs *int32) uintptr
	DestroyContext     func(d, ctx uintptr) uint32
	MakeCurrent        func(d, draw, read, ctx uintptr) uint32
	GetError           func() int32
}

var loadOnce = sync.OnceValue(func() error {
	libEGL, err := purego.Dlopen("libEGL.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		return fmt.Errorf("falta libEGL (Mesa): %w", err)
	}
	libGL, err := purego.Dlopen("libOpenGL.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		if libGL, err = purego.Dlopen("libGL.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return fmt.Errorf("falta libOpenGL: %w", err)
		}
	}
	reg := func(lib uintptr, fn any, name string) (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("falta %s", name)
			}
		}()
		purego.RegisterLibFunc(fn, lib, name)
		return nil
	}
	for name, fn := range map[string]any{
		"eglGetProcAddress": &egl.GetProcAddress, "eglInitialize": &egl.Initialize, "eglTerminate": &egl.Terminate,
		"eglBindAPI": &egl.BindAPI, "eglChooseConfig": &egl.ChooseConfig, "eglCreateContext": &egl.CreateContext,
		"eglDestroyContext": &egl.DestroyContext, "eglMakeCurrent": &egl.MakeCurrent, "eglGetError": &egl.GetError,
	} {
		if err := reg(libEGL, fn, name); err != nil {
			return err
		}
	}
	// eglGetPlatformDisplay es de EGL 1.5; en las anteriores, la extensión EXT.
	if reg(libEGL, &egl.GetPlatformDisplay, "eglGetPlatformDisplay") != nil {
		p := egl.GetProcAddress("eglGetPlatformDisplayEXT")
		if p == 0 {
			return errors.New("EGL no permite dibujar sin ventana (falta eglGetPlatformDisplay)")
		}
		purego.RegisterFunc(&egl.GetPlatformDisplay, p)
	}
	fns := map[string]any{
		"glGetString": &gl.GetString, "glGenTextures": &gl.GenTextures, "glDeleteTextures": &gl.DeleteTextures,
		"glBindTexture": &gl.BindTexture, "glTexImage2D": &gl.TexImage2D, "glTexSubImage2D": &gl.TexSubImage2D, "glTexParameteri": &gl.TexParameteri,
		"glGenerateMipmap": &gl.GenerateMipmap, "glPixelStorei": &gl.PixelStorei, "glGenFramebuffers": &gl.GenFramebuffers,
		"glDeleteFramebuffers": &gl.DeleteFramebuffers, "glBindFramebuffer": &gl.BindFramebuffer,
		"glFramebufferTexture2D": &gl.FramebufferTexture2D, "glCheckFramebufferStatus": &gl.CheckFramebufferStatus,
		"glViewport": &gl.Viewport, "glCreateShader": &gl.CreateShader, "glDeleteShader": &gl.DeleteShader,
		"glShaderSource": &gl.ShaderSource, "glCompileShader": &gl.CompileShader, "glGetShaderiv": &gl.GetShaderiv,
		"glGetShaderInfoLog": &gl.GetShaderInfoLog, "glCreateProgram": &gl.CreateProgram, "glDeleteProgram": &gl.DeleteProgram,
		"glAttachShader": &gl.AttachShader, "glBindAttribLocation": &gl.BindAttribLocation, "glLinkProgram": &gl.LinkProgram,
		"glGetProgramiv": &gl.GetProgramiv, "glGetProgramInfoLog": &gl.GetProgramInfoLog, "glUseProgram": &gl.UseProgram,
		"glGetUniformLocation": &gl.GetUniformLocation, "glUniform1f": &gl.Uniform1f, "glUniform2f": &gl.Uniform2f,
		"glUniform3f": &gl.Uniform3f, "glUniform4f": &gl.Uniform4f, "glUniform1i": &gl.Uniform1i, "glUniform1fv": &gl.Uniform1fv,
		"glUniformMatrix4fv": &gl.UniformMatrix4fv, "glVertexAttribPointer": &gl.VertexAttribPointer,
		"glEnableVertexAttribArray": &gl.EnableVertexAttribArray, "glDisableVertexAttribArray": &gl.DisableVertexAttribArray,
		"glDrawArrays": &gl.DrawArrays, "glReadPixels": &gl.ReadPixels, "glActiveTexture": &gl.ActiveTexture,
		"glClear": &gl.Clear, "glClearColor": &gl.ClearColor, "glEnable": &gl.Enable, "glDisable": &gl.Disable,
		"glBlendFuncSeparate": &gl.BlendFuncSeparate, "glFinish": &gl.Finish,
		"glGenBuffers": &gl.GenBuffers, "glDeleteBuffers": &gl.DeleteBuffers, "glBindBuffer": &gl.BindBuffer,
		"glBufferData": &gl.BufferData, "glDrawElements": &gl.DrawElements, "glDepthFunc": &gl.DepthFunc,
		"glDepthMask": &gl.DepthMask, "glGenRenderbuffers": &gl.GenRenderbuffers,
		"glDeleteRenderbuffers": &gl.DeleteRenderbuffers, "glBindRenderbuffer": &gl.BindRenderbuffer,
		"glRenderbufferStorage": &gl.RenderbufferStorage, "glFramebufferRenderbuffer": &gl.FramebufferRenderbuffer,
	}
	for name, fn := range fns {
		if err := reg(libGL, fn, name); err != nil {
			return err
		}
	}
	return nil
})

// glContext es un contexto de OpenGL sin ventana. Hay que usarlo siempre desde el mismo hilo (LockOSThread).
type glContext struct {
	display, ctx uintptr
	Renderer     string
}

// newContext crea el contexto y lo deja activo en este hilo, que queda fijo (runtime.LockOSThread).
func newContext() (c *glContext, err error) {
	if err := loadOnce(); err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer func() {
		if err != nil {
			runtime.UnlockOSThread()
		}
	}()
	const (
		platformSurfaceless = 0x31DD
		openGLAPI           = 0x30A2
		surfaceType         = 0x3033
		renderableType      = 0x3040
		openGLBit           = 0x0008
		none                = 0x3038
		contextMajor        = 0x3098
		contextMinor        = 0x30FB
		contextProfile      = 0x30FD
		compatibilityBit    = 0x2
	)
	d := egl.GetPlatformDisplay(platformSurfaceless, 0, nil)
	var maj, min int32
	if d == 0 || egl.Initialize(d, &maj, &min) == 0 {
		return nil, fmt.Errorf("tu gráfica no permite dibujar sin ventana (EGL %#x)", egl.GetError())
	}
	if egl.BindAPI(openGLAPI) == 0 {
		egl.Terminate(d)
		return nil, errors.New("EGL no tiene OpenGL")
	}
	attrs := []int32{surfaceType, 0, renderableType, openGLBit, none}
	var cfg uintptr
	var n int32
	if egl.ChooseConfig(d, &attrs[0], &cfg, 1, &n) == 0 || n == 0 {
		egl.Terminate(d)
		return nil, fmt.Errorf("EGL no tiene una configuración para OpenGL (%#x)", egl.GetError())
	}
	ctxAttrs := []int32{contextMajor, 3, contextMinor, 0, contextProfile, compatibilityBit, none}
	ctx := egl.CreateContext(d, cfg, 0, &ctxAttrs[0])
	if ctx == 0 {
		egl.Terminate(d)
		return nil, fmt.Errorf("no se pudo crear el contexto de OpenGL 3.0 (%#x): la gráfica es demasiado antigua", egl.GetError())
	}
	if egl.MakeCurrent(d, 0, 0, ctx) == 0 {
		egl.DestroyContext(d, ctx)
		egl.Terminate(d)
		return nil, fmt.Errorf("EGL no permite dibujar sin superficie (%#x)", egl.GetError())
	}
	gl.PixelStorei(glUnpackAlignment, 1)
	gl.PixelStorei(glPackAlignment, 1)
	return &glContext{display: d, ctx: ctx, Renderer: gl.GetString(glRenderer) + " · OpenGL " + gl.GetString(glVersion)}, nil
}

func (c *glContext) close() {
	egl.MakeCurrent(c.display, 0, 0, 0)
	egl.DestroyContext(c.display, c.ctx)
	egl.Terminate(c.display)
	runtime.UnlockOSThread()
}

func cstr(s string) *byte { b := append([]byte(s), 0); return &b[0] }

// ── Texturas y búferes ──────────────────────────────────────────────────────

// glTex es una textura en la gráfica.
type glTex struct {
	id            uint32
	width, height int
}

// upload sube píxeles (1, 2 o 4 canales) a una textura nueva.
func upload(pix []byte, w, h, channels int, smooth, clamp, mipmaps bool) *glTex {
	t := &glTex{width: w, height: h}
	gl.GenTextures(1, &t.id)
	gl.BindTexture(glTexture2D, t.id)
	internal, format := int32(glRGBA8), uint32(glRGBA)
	switch channels {
	case 1:
		internal, format = glR8, glRed
	case 2:
		internal, format = glRG8, glRG
	}
	var p unsafe.Pointer
	if len(pix) > 0 {
		p = unsafe.Pointer(&pix[0])
	}
	gl.TexImage2D(glTexture2D, 0, internal, int32(w), int32(h), 0, format, glUnsignedByte, p)
	runtime.KeepAlive(pix)
	t.params(smooth, clamp, mipmaps)
	return t
}

func (t *glTex) params(smooth, clamp, mipmaps bool) {
	gl.BindTexture(glTexture2D, t.id)
	filter, minFilter := int32(glLinear), int32(glLinear)
	if !smooth {
		filter, minFilter = glNearest, glNearest
	}
	if mipmaps {
		gl.GenerateMipmap(glTexture2D)
		if smooth {
			minFilter = glLinearMipmapLinear
		}
	}
	wrap := int32(glRepeat)
	if clamp {
		wrap = glClampToEdge
	}
	gl.TexParameteri(glTexture2D, glTextureMinFilter, minFilter)
	gl.TexParameteri(glTexture2D, glTextureMagFilter, filter)
	gl.TexParameteri(glTexture2D, glTextureWrapS, wrap)
	gl.TexParameteri(glTexture2D, glTextureWrapT, wrap)
}

func (t *glTex) free() {
	if t != nil && t.id != 0 {
		gl.DeleteTextures(1, &t.id)
		t.id = 0
	}
}

// target es un búfer donde dibujar (framebuffer con su textura).
type target struct {
	fbo   uint32
	tex   *glTex
	depth uint32 // búfer de profundidad (solo si se dibujan modelos 3D)
}

// withDepth le añade un búfer de profundidad (para los modelos 3D) si aún no lo tiene.
func (t *target) withDepth() error {
	if t.depth != 0 {
		return nil
	}
	gl.GenRenderbuffers(1, &t.depth)
	gl.BindRenderbuffer(glRenderbuffer, t.depth)
	gl.RenderbufferStorage(glRenderbuffer, glDepthComponent24, int32(t.tex.width), int32(t.tex.height))
	gl.BindFramebuffer(glFramebuffer, t.fbo)
	gl.FramebufferRenderbuffer(glFramebuffer, glDepthAttachment, glRenderbuffer, t.depth)
	if s := gl.CheckFramebufferStatus(glFramebuffer); s != glFramebufferDone {
		return fmt.Errorf("no se pudo añadir profundidad al búfer (%#x)", s)
	}
	return nil
}

func newTarget(w, h int) (*target, error) { return newTargetOf(w, h, false) }

// newTargetOf crea un búfer; hdr: de coma flotante (16 bits por canal), donde lo que brilla más que el blanco no se
// recorta (las escenas con «hdr» y su resplandor).
func newTargetOf(w, h int, hdr bool) (*target, error) {
	w, h = max(w, 1), max(h, 1)
	t := &target{}
	if hdr {
		t.tex = &glTex{width: w, height: h}
		gl.GenTextures(1, &t.tex.id)
		gl.BindTexture(glTexture2D, t.tex.id)
		gl.TexImage2D(glTexture2D, 0, glRGBA16F, int32(w), int32(h), 0, glRGBA, glHalfFloat, nil)
		t.tex.params(true, true, false)
	} else {
		t.tex = upload(nil, w, h, 4, true, true, false)
	}
	gl.GenFramebuffers(1, &t.fbo)
	gl.BindFramebuffer(glFramebuffer, t.fbo)
	gl.FramebufferTexture2D(glFramebuffer, glColorAttachment0, glTexture2D, t.tex.id, 0)
	if s := gl.CheckFramebufferStatus(glFramebuffer); s != glFramebufferDone {
		t.free()
		return nil, fmt.Errorf("no se pudo crear un búfer de %d×%d (%#x)", w, h, s)
	}
	return t, nil
}

func (t *target) bind() {
	gl.BindFramebuffer(glFramebuffer, t.fbo)
	gl.Viewport(0, 0, int32(t.tex.width), int32(t.tex.height))
}

func (t *target) free() {
	if t == nil {
		return
	}
	if t.fbo != 0 {
		gl.DeleteFramebuffers(1, &t.fbo)
		t.fbo = 0
	}
	if t.depth != 0 {
		gl.DeleteRenderbuffers(1, &t.depth)
		t.depth = 0
	}
	t.tex.free()
}

// read lee los píxeles RGBA del búfer (fila 0 = arriba de la imagen, ver scene.go).
func (t *target) read(pix []byte) { t.readAs(pix, glRGBA) }

// readAs lee los píxeles en ese orden (glRGBA o glBGRA: el de las texturas de Qt, que así no tiene que convertirlos).
func (t *target) readAs(pix []byte, format uint32) {
	t.bind()
	gl.ReadPixels(0, 0, int32(t.tex.width), int32(t.tex.height), format, glUnsignedByte, unsafe.Pointer(&pix[0]))
	runtime.KeepAlive(pix)
}
