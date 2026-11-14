package main

import (
	"image"
	"testing"
	"time"
)

func TestNotifyBannerDrawAndExpire(t *testing.T) {
	s := New(1280, 720)
	dst := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	now := time.Now()
	s.Draw(dst, now)
	r := bannerRect(1280, 720)
	bg := dst.RGBAAt(r.Min.X+4, r.Min.Y+4)
	s.showNote("Hello", "World", nil, now)
	s.Draw(dst, now)
	got := dst.RGBAAt(r.Min.X+4, r.Min.Y+4)
	if got == bg || got != notifyBar {
		t.Fatalf("banner px=%v want %v (bg %v)", got, notifyBar, bg)
	}
	s.Draw(dst, now.Add(notifyHold+time.Second))
	expired := dst.RGBAAt(r.Min.X+4, r.Min.Y+4)
	if expired == notifyBar {
		t.Fatalf("banner still visible after hold: %v", expired)
	}
}

func TestNotifyBannerReplaces(t *testing.T) {
	s := New(800, 480)
	now := time.Now()
	s.showNote("One", "A", nil, now)
	s.showNote("Two", "B", nil, now)
	s.mu.Lock()
	n := s.note
	s.mu.Unlock()
	if n == nil || n.title != "Two" || n.body != "B" {
		t.Fatalf("want last note, got %+v", n)
	}
}

func TestFitText(t *testing.T) {
	if got := fitText("hi", 100, 1); got != "hi" {
		t.Fatalf("%q", got)
	}
	got := fitText("abcdefghijklmnop", notifyGlyphW*5, 1)
	if got != "ab..." {
		t.Fatalf("%q", got)
	}
}

func TestNotifyScaleFitsTwoLines(t *testing.T) {
	if g := notifyScale(66, true); g != 2 {
		t.Fatalf("720p-ish inner: scale=%d want 2", g)
	}
	if g := notifyScale(46, true); g != 1 {
		t.Fatalf("480p-ish inner: scale=%d want 1", g)
	}
}

func TestNotifyBannerLinesDoNotOverlap(t *testing.T) {
	s := New(1280, 720)
	dst := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	now := time.Now()
	s.showNote("HELLO", "world", nil, now)
	s.Draw(dst, now)
	r := bannerRect(1280, 720)
	titleMax, bodyMin := -1, dst.Bounds().Max.Y+1
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := dst.RGBAAt(x, y)
			switch c {
			case notifyInk:
				if y > titleMax {
					titleMax = y
				}
			case notifyMuted:
				if y < bodyMin {
					bodyMin = y
				}
			}
		}
	}
	if titleMax < 0 || bodyMin > dst.Bounds().Max.Y {
		t.Fatalf("missing text pixels titleMax=%d bodyMin=%d", titleMax, bodyMin)
	}
	if titleMax >= bodyMin {
		t.Fatalf("title overlaps body: titleMax=%d bodyMin=%d", titleMax, bodyMin)
	}
}
