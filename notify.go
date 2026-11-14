package main

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
	"time"
	"unicode/utf8"

	xdraw "golang.org/x/image/draw"
)

const notifyHold = 8 * time.Second

var notifyBar = color.RGBA{R: 0x22, G: 0x28, B: 0x34, A: 0xff}
var notifyInk = color.RGBA{R: 0xe8, G: 0xee, B: 0xf4, A: 0xff}
var notifyMuted = color.RGBA{R: 0xb0, G: 0xb8, B: 0xc4, A: 0xff}

type banner struct {
	title, body string
	icon        *image.RGBA
	until       time.Time
}

func bannerRect(w, h int) image.Rectangle {
	bh := h / 8
	if bh < 56 {
		bh = 56
	}
	if bh > 88 {
		bh = 88
	}
	pad := w / 48
	if pad < 8 {
		pad = 8
	}
	return image.Rect(pad, pad, w-pad, pad+bh)
}

const (
	notifyGlyphW = 7
	notifyGlyphH = 15 // basicfont height 13 + drawString pad
)

func notifyLineH(scale int) int { return notifyGlyphH * scale }

func notifyScale(innerH int, twoLines bool) int {
	lines := 1
	if twoLines {
		lines = 2
	}
	for scale := 3; scale >= 1; scale-- {
		h := notifyLineH(scale) * lines
		if twoLines {
			h += 2 * scale
		}
		if h <= innerH {
			return scale
		}
	}
	return 1
}

func (s *Shell) drawBanner(dst *image.RGBA, now time.Time) {
	s.mu.Lock()
	n := s.note
	if n == nil || now.After(n.until) {
		s.mu.Unlock()
		return
	}
	title, body, ic := n.title, n.body, n.icon
	s.mu.Unlock()

	b := dst.Bounds()
	r := bannerRect(b.Dx(), b.Dy())
	draw.Draw(dst, r, &image.Uniform{C: notifyBar}, image.Point{}, draw.Src)

	inner := r.Inset(r.Dy() / 8)
	two := body != ""
	scale := notifyScale(inner.Dy(), two)
	lh := notifyLineH(scale)
	gap := 2 * scale
	blockH := lh
	if two {
		blockH = lh*2 + gap
	}
	y0 := inner.Min.Y + (inner.Dy()-blockH)/2
	if y0 < inner.Min.Y {
		y0 = inner.Min.Y
	}

	ix := inner.Min.X
	if ic != nil && blockH > 0 {
		ir := image.Rect(ix, y0, ix+blockH, y0+blockH)
		scaled := image.NewRGBA(image.Rect(0, 0, blockH, blockH))
		xdraw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), ic, ic.Bounds(), xdraw.Src, nil)
		draw.Draw(dst, ir, scaled, scaled.Bounds().Min, draw.Over)
		ix = ir.Max.X + scale*4
	}

	tx := ix
	tw := inner.Max.X - tx
	if tw < 8 {
		return
	}
	drawString(dst, fitText(title, tw, scale), tx, y0, scale, notifyInk, false)
	if two {
		drawString(dst, fitText(body, tw, scale), tx, y0+lh+gap, scale, notifyMuted, false)
	}
}

func fitText(s string, maxPx, scale int) string {
	s = strings.TrimSpace(s)
	if s == "" || maxPx < 8 {
		return s
	}
	if scale < 1 {
		scale = 1
	}
	max := maxPx / (notifyGlyphW * scale)
	if max < 1 {
		max = 1
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	if max <= 3 {
		return string(runes[:max])
	}
	return string(runes[:max-3]) + "..."
}

func (s *Shell) showNote(title, body string, icon *image.RGBA, now time.Time) {
	s.mu.Lock()
	s.note = &banner{title: title, body: body, icon: cloneRGBA(icon), until: now.Add(notifyHold)}
	s.mu.Unlock()
}
