package main

/*
#cgo CFLAGS: -I${SRCDIR}/include
#include "cargadgetd/cg_shell.h"
#include <stdint.h>
#include <stdlib.h>

static void cg_basic_draw(void *fn, uint32_t *rgba, int w, int h, int stride, int context) {
	if (fn && rgba)
		((cargadgetd_app_draw_fn)fn)(rgba, w, h, stride, context);
}

static void cg_basic_touch(void *fn, int x, int y, int action) {
	if (fn)
		((cargadgetd_app_touch_fn)fn)(x, y, action);
}

static void cg_basic_ctrl(void *fn) {
	if (fn)
		((cargadgetd_app_ctrl_fn)fn)();
}
*/
import "C"

import (
	"image"
	"time"
	"unsafe"
)

var basic = New(1280, 720)

func wrapDraw(fn unsafe.Pointer) func(*image.RGBA, int) {
	if fn == nil {
		return nil
	}
	return func(dst *image.RGBA, context int) {
		if dst == nil || len(dst.Pix) == 0 {
			return
		}
		b := dst.Bounds()
		C.cg_basic_draw(fn, (*C.uint32_t)(unsafe.Pointer(&dst.Pix[0])), C.int(b.Dx()), C.int(b.Dy()), C.int(dst.Stride), C.int(context))
	}
}

func wrapTouch(fn unsafe.Pointer) func(int, int, int) {
	if fn == nil {
		return nil
	}
	return func(x, y, action int) {
		C.cg_basic_touch(fn, C.int(x), C.int(y), C.int(action))
	}
}

func wrapCtrl(fn unsafe.Pointer) func() {
	if fn == nil {
		return nil
	}
	return func() { C.cg_basic_ctrl(fn) }
}

func copyIcon(p *C.uint8_t, w, h, stride int) *image.RGBA {
	if p == nil || w < 1 || h < 1 {
		return nil
	}
	if stride < w*4 {
		stride = w * 4
	}
	src := unsafe.Slice((*byte)(unsafe.Pointer(p)), h*stride)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		copy(dst.Pix[y*dst.Stride:y*dst.Stride+w*4], src[y*stride:y*stride+w*4])
	}
	return dst
}

//export cargadgetd_shell_basic_init
func cargadgetd_shell_basic_init(frameMS, w, h C.int) {
	basic.Init(int(frameMS), int(w), int(h))
}

//export cargadgetd_shell_basic_app
func cargadgetd_shell_basic_app(id, name *C.char, icon *C.uint8_t, iconW, iconH, iconStride C.int, draw, touch, pause, resume unsafe.Pointer) {
	basic.Add(&App{
		ID:     C.GoString(id),
		Name:   C.GoString(name),
		Icon:   copyIcon(icon, int(iconW), int(iconH), int(iconStride)),
		draw:   wrapDraw(draw),
		touch:  wrapTouch(touch),
		pause:  wrapCtrl(pause),
		resume: wrapCtrl(resume),
	})
}

//export cargadgetd_shell_basic_notif
func cargadgetd_shell_basic_notif(title, body *C.char, icon *C.uint8_t, iconW, iconH, iconStride C.int) {
	basic.showNote(C.GoString(title), C.GoString(body), copyIcon(icon, int(iconW), int(iconH), int(iconStride)), time.Now())
}

//export cargadgetd_shell_basic_draw
func cargadgetd_shell_basic_draw(rgba *C.uint32_t, w, h, stride C.int, nowMS C.int64_t) {
	if rgba == nil || w < 1 || h < 1 || stride < w*4 {
		return
	}
	pix := unsafe.Slice((*byte)(unsafe.Pointer(rgba)), int(h)*int(stride))
	dst := &image.RGBA{
		Pix:    pix,
		Stride: int(stride),
		Rect:   image.Rect(0, 0, int(w), int(h)),
	}
	basic.Draw(dst, time.UnixMilli(int64(nowMS)))
}

//export cargadgetd_shell_basic_touch
func cargadgetd_shell_basic_touch(x, y, action C.int) {
	basic.Touch(int(x), int(y), int(action))
}

//export cargadgetd_shell_basic_huinput
func cargadgetd_shell_basic_huinput(event *C.char, pressed C.int) {
	basic.HuInput(C.GoString(event), int(pressed))
}

//export cargadgetd_shell_basic_stop
func cargadgetd_shell_basic_stop() {
	basic.Stop()
}

//export cargadgetd_shell_basic_attention
func cargadgetd_shell_basic_attention(id *C.char, kind C.int) {
	basic.Attention(C.GoString(id), int(kind))
}

func main() {}
