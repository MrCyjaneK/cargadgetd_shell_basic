package main

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"
)

func tap(s *Shell, x, y int) {
	s.Touch(x, y, 1)
	s.Touch(x, y, 0)
}

func TestShellOpenFromGridAndHome(t *testing.T) {
	s := New(1280, 720)
	var resumes, pauses, draws int
	var dw, dh int
	s.Add(&App{
		ID:     "hello",
		Name:   "Hello",
		resume: func() { resumes++ },
		pause:  func() { pauses++ },
		draw: func(dst *image.RGBA, _ int) {
			draws++
			dw, dh = dst.Bounds().Dx(), dst.Bounds().Dy()
		},
	})

	rw := s.RailWidth()
	area := image.Rect(0, 0, 1280-rw, 720)
	cells := gridCells(area, 1)
	if len(cells) != 1 {
		t.Fatalf("cells=%d", len(cells))
	}
	hit := cells[0].Hit
	cx, cy := rw+hit.Min.X+hit.Dx()/2, hit.Min.Y+hit.Dy()/2
	s.Touch(cx, cy, 1)
	if s.Foreground() != "" {
		t.Fatalf("opened on down: fg=%q", s.Foreground())
	}
	s.Touch(cx, cy, 0)
	if s.Foreground() != "hello" {
		t.Fatalf("fg=%q want hello", s.Foreground())
	}
	if resumes < 1 {
		t.Fatalf("resume not called")
	}

	dst := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	s.Draw(dst, time.Now())
	if draws < 1 {
		t.Fatal("draw not called")
	}
	if dw != 1280-rw || dh != 720 {
		t.Fatalf("app buffer %dx%d want %dx%d", dw, dh, 1280-rw, 720)
	}

	s.Touch(rw/2, 20, 1) // home tile
	if s.Foreground() != "" {
		t.Fatalf("home: fg=%q", s.Foreground())
	}
	if pauses < 1 {
		t.Fatalf("pause not called")
	}
}

func TestHuInputHomeBackAndMedia(t *testing.T) {
	s := New(800, 480)
	s.Add(&App{ID: "hello", Name: "Hello"})
	s.Add(&App{ID: "music", Name: "Music"})
	s.Add(&App{ID: "maps", Name: "Maps"})
	s.open("hello")
	s.HuInput("home", 0)
	if s.Foreground() != "hello" {
		t.Fatalf("release closed the app: %q", s.Foreground())
	}
	s.HuInput("home", 1)
	if s.Foreground() != "" {
		t.Fatalf("home: %q", s.Foreground())
	}
	s.HuInput("media", 1)
	if s.Foreground() != "music" {
		t.Fatalf("media: %q", s.Foreground())
	}
	s.HuInput("back", 1)
	if s.Foreground() != "" {
		t.Fatalf("back: %q", s.Foreground())
	}
	s.HuInput("navigation", 1)
	if s.Foreground() != "maps" {
		t.Fatalf("navigation: %q", s.Foreground())
	}
}

func TestGridIconScale(t *testing.T) {
	for _, sz := range [][2]int{{800, 480}, {1280, 720}, {1920, 1080}} {
		s := New(sz[0], sz[1])
		rw := s.RailWidth()
		area := image.Rect(0, 0, sz[0]-rw, sz[1])
		cells := gridCells(area, 1)
		icon := cells[0].Icon.Dx()
		if icon > area.Dx()/3 {
			t.Fatalf("%dx%d icon %d too wide for content %d", sz[0], sz[1], icon, area.Dx())
		}
		if icon < 56 || icon > 168 {
			t.Fatalf("%dx%d icon %d out of range", sz[0], sz[1], icon)
		}
	}
}

// Five tiles must not print their labels on top of each other. Measured on a VW
// MIB3 in 720p: its content area is 1280x576, the icon-derived pitch was 130 px,
// and the labels are up to ~170 px wide, so "Settings" landed on "Sound test".
func TestGridCellsSpreadToFitLabels(t *testing.T) {
	area := image.Rect(0, 0, 1280, 576)
	cells := gridCells(area, 5)
	if len(cells) != 5 {
		t.Fatalf("cells=%d", len(cells))
	}
	const widest = 170 // the widest label at this font size
	for i := 1; i < len(cells); i++ {
		pitch := cells[i].Icon.Min.X - cells[i-1].Icon.Min.X
		if pitch < widest {
			t.Fatalf("pitch %d between tiles %d and %d is narrower than the widest label (%d)", pitch, i-1, i, widest)
		}
	}
	if last := cells[len(cells)-1].Icon.Max.X; last > area.Max.X {
		t.Fatalf("last tile ends at %d, past %d", last, area.Max.X)
	}
}

func TestGridPagesHelp(t *testing.T) {
	if n := gridPages(0, 6); n != 1 {
		t.Fatalf("empty pages=%d", n)
	}
	if !pageIsHelp(0, 0, 6) {
		t.Fatal("empty grid should be help")
	}
	if n := gridPages(6, 6); n != 2 {
		t.Fatalf("full page + help = %d", n)
	}
	if n := gridPages(7, 6); n != 3 {
		t.Fatalf("two app pages + help = %d", n)
	}
	items := []int{1, 2, 3, 4, 5, 6, 7}
	if got := pageItems(items, 0, 6); len(got) != 6 || got[0] != 1 {
		t.Fatalf("page0=%v", got)
	}
	if got := pageItems(items, 1, 6); len(got) != 1 || got[0] != 7 {
		t.Fatalf("page1=%v", got)
	}
	if got := pageItems(items, 2, 6); got != nil {
		t.Fatalf("help page items=%v", got)
	}
}

func TestHomePagerSwipeAndHelp(t *testing.T) {
	s := New(1280, 720)
	s.Add(&App{ID: "hello", Name: "Hello"})
	rw := s.RailWidth()
	cw := 1280 - rw
	area := image.Rect(0, 0, cw, 720)
	_, _, _, _, _, per := gridFit(area)
	if pages := gridPages(1, per); pages != 2 {
		t.Fatalf("pages=%d per=%d", pages, per)
	}

	x0 := cw / 2
	s.Touch(rw+x0, 200, 1)
	s.Touch(rw+x0-cw/4, 200, 2)
	s.Touch(rw+x0-cw/4, 200, 0)
	if s.Foreground() != "" {
		t.Fatalf("swipe launched fg=%q", s.Foreground())
	}
	if s.homePage != 1 {
		t.Fatalf("homePage=%d want 1", s.homePage)
	}

	prev, next := pagerButtons(area)
	tap(s, rw+(prev.Min.X+prev.Max.X)/2, (prev.Min.Y+prev.Max.Y)/2)
	if s.homePage != 0 {
		t.Fatalf("prev arrow: page=%d", s.homePage)
	}
	tap(s, rw+(next.Min.X+next.Max.X)/2, (next.Min.Y+next.Max.Y)/2)
	if s.homePage != 1 {
		t.Fatalf("next arrow: page=%d", s.homePage)
	}

	dst := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	s.Draw(dst, time.Now())
}

func TestEmptyHomeIsHelp(t *testing.T) {
	s := New(800, 480)
	if !pageIsHelp(0, 0, 6) {
		t.Fatal("expected help")
	}
	dst := image.NewRGBA(image.Rect(0, 0, 800, 480))
	s.Draw(dst, time.Now())
}

func TestHomeIconEmbedded(t *testing.T) {
	if homeIcon == nil || homeIcon.Bounds().Dx() < 32 {
		t.Fatal("missing home.png")
	}
}

func TestChevronPointsLeft(t *testing.T) {
	dst := image.NewRGBA(image.Rect(0, 0, 40, 40))
	drawChevron(dst, dst.Bounds(), true, color.RGBA{R: 0xff, A: 0xff})
	if !opaque(dst, 29, 7) || opaque(dst, 12, 7) {
		t.Fatalf("left chevron should point left (top-right ink, top-left empty)")
	}
}

func opaque(img *image.RGBA, x, y int) bool {
	_, _, _, a := img.At(x, y).RGBA()
	return a > 0
}

func TestDrawAppIconNoPlate(t *testing.T) {
	n := 64
	ic := image.NewRGBA(image.Rect(0, 0, n, n))
	draw.Draw(ic, image.Rect(16, 16, 48, 48), &image.Uniform{C: color.RGBA{R: 0xff, A: 0xff}}, image.Point{}, draw.Src)
	a := &App{ID: "x", Name: "X", Icon: ic}
	dst := image.NewRGBA(image.Rect(0, 0, 120, 120))
	bg := color.RGBA{G: 0x80, A: 0xff}
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	r := image.Rect(10, 10, 10+n, 10+n)
	drawAppIcon(dst, a, r)
	if dst.RGBAAt(10, 10) != bg {
		t.Fatalf("corner should show chrome, got %+v", dst.RGBAAt(10, 10))
	}
	c := dst.RGBAAt(10+n/2, 10+n/2)
	if c.R != 0xff {
		t.Fatalf("glyph %+v", c)
	}
}

func TestFirstCellCenter800x480(t *testing.T) {
	s := New(800, 480)
	rw := s.RailWidth()
	if rw != 96 {
		t.Fatalf("rail %d", rw)
	}
	cells := gridCells(image.Rect(0, 0, 800-rw, 480), 1)
	hit := cells[0].Hit
	cx := rw + hit.Min.X + hit.Dx()/2
	cy := hit.Min.Y + hit.Dy()/2
	if cx != 182 || cy != 88 {
		t.Fatalf("canvas hit %d,%d", cx, cy)
	}
}
