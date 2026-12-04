package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"sync"
	"time"
)

// Shell is the head-unit chrome: left recents rail, home grid, clock, and one banner.
// The daemon owns app loading, audio, touch mapping, letterboxing, and encode.
type Shell struct {
	mu       sync.Mutex
	w, h     int
	frameMS  int
	apps     []*App
	byID     map[string]*App
	recent   []string
	fg       string
	homePage int
	tapX     int
	swiping  bool
	note     *banner

	overlays    []overlaySlot
	forcedID    string
	attnLeft    bool
	attnForce   bool
	overlayOut  bool
	overlayGrab string
}

// App is one loaded plugin. draw/touch/pause/resume run on the video-tick thread.
type App struct {
	ID, Name   string
	Icon       *image.RGBA
	iconScaled *image.RGBA
	iconN      int
	draw       func(dst *image.RGBA, context int)
	touch      func(x, y, action int)
	pause      func()
	resume     func()
	resumed    bool
	buf        *image.RGBA
}

func New(w, h int) *Shell {
	if w < 1 {
		w = 1280
	}
	if h < 1 {
		h = 720
	}
	return &Shell{
		w:    w,
		h:    h,
		byID: make(map[string]*App),
	}
}

func (s *Shell) Init(frameMS, w, h int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if frameMS > 0 {
		s.frameMS = frameMS
	}
	if w > 0 {
		s.w = w
	}
	if h > 0 {
		s.h = h
	}
}

func (s *Shell) Add(a *App) {
	if a == nil || a.ID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byID[a.ID]; ok {
		return
	}
	cp := *a
	cp.Icon = cloneRGBA(a.Icon)
	cp.iconScaled = nil
	cp.iconN = 0
	cp.buf = nil
	cp.resumed = false
	s.apps = append(s.apps, &cp)
	s.byID[cp.ID] = &cp
}

// HuInput is a head-unit key. Home and back leave the foreground app.
// Media and navigation open those apps when they are loaded.
func (s *Shell) HuInput(event string, pressed int) {
	if pressed == 0 || event == "" {
		return
	}
	switch event {
	case "home", "back":
		s.mu.Lock()
		s.attnLeft = true
		kept := s.overlays[:0]
		for _, o := range s.overlays {
			if o.permanent {
				kept = append(kept, o)
			}
		}
		s.overlays = kept
		s.forcedID = ""
		s.attnForce = false
		s.overlayOut = false
		s.overlayGrab = ""
		s.mu.Unlock()
		s.goHome()
	case "media":
		s.open("music")
	case "navigation":
		s.open("maps")
	}
}

func (s *Shell) Stop() {}

func (s *Shell) RailWidth() int {
	s.mu.Lock()
	w := s.w
	s.mu.Unlock()
	return railWidth(w)
}

func railWidth(w int) int {
	rw := w / 10
	if rw < 96 {
		rw = 96
	}
	if w > 0 && rw > w/4 {
		rw = w / 4
	}
	return rw
}

func (s *Shell) Foreground() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fg
}

// Draw paints the whole framebuffer. An overlay attention is composited
// on top of the grid or the open app, in the rect to the right of the rail.
func (s *Shell) Draw(dst *image.RGBA, now time.Time) {
	if dst == nil {
		return
	}
	b := dst.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 1 || h < 1 {
		return
	}
	bg := color.RGBA{R: 0x18, G: 0x1c, B: 0x24, A: 0xff}
	draw.Draw(dst, b, &image.Uniform{C: bg}, image.Point{}, draw.Src)

	s.mu.Lock()
	s.w, s.h = w, h
	s.mu.Unlock()

	rw := railWidth(w)
	railBg := color.RGBA{R: 0x10, G: 0x12, B: 0x18, A: 0xff}
	draw.Draw(dst, image.Rect(0, 0, rw, h), &image.Uniform{C: railBg}, image.Point{}, draw.Src)

	s.mu.Lock()
	fg := s.fg
	apps := append([]*App(nil), s.apps...)
	recent := append([]string(nil), s.recent...)
	homePage := s.homePage
	s.mu.Unlock()

	tile := rw * 3 / 4
	if tile < 48 {
		tile = 48
	}
	pad := (rw - tile) / 2
	homeR := image.Rect(pad, pad, pad+tile, pad+tile)
	drawHomeIcon(dst, homeR)

	y := pad + tile + pad
	for _, id := range recent {
		a := appByID(apps, id)
		if a == nil {
			continue
		}
		ir := image.Rect(pad, y, pad+tile, y+tile)
		drawAppIcon(dst, a, ir)
		y += tile + pad
		if y+tile > h-h/12 {
			break
		}
	}

	content := image.Rect(rw, 0, w, h)
	if fg == "" {
		s.drawGrid(dst, content, apps, homePage)
	} else if a := appByID(apps, fg); a != nil {
		s.ensureResumed(a)
		cw, ch := w-rw, h
		if cw < 1 {
			cw = 1
		}
		if fr := a.paint(cw, ch, 0); fr != nil {
			draw.Draw(dst, content, fr, fr.Bounds().Min, draw.Over)
		}
	}

	ms := now.Nanosecond() / 1e6
	clock := now.Format("15:04:05") + fmt.Sprintf(".%03d", ms)
	drawString(dst, clock, rw/2, h-h/18, 1, color.RGBA{R: 0xc0, G: 0xc8, B: 0xd0, A: 0xff}, true)
	s.drawBanner(dst, now)
	s.paintOverlay(dst, content)
}

func (a *App) paint(w, h, context int) *image.RGBA {
	if a == nil {
		return nil
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if a.buf == nil || a.buf.Bounds().Dx() != w || a.buf.Bounds().Dy() != h {
		a.buf = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	if a.draw != nil {
		a.draw(a.buf, context)
	}
	return a.buf
}

func (s *Shell) drawGrid(dst *image.RGBA, area image.Rectangle, apps []*App, page int) {
	_, _, _, _, _, per := gridFit(area)
	n := len(apps)
	pages := gridPages(n, per)
	if page < 0 {
		page = 0
	}
	if pages < 1 {
		pages = 1
	}
	if page >= pages {
		page = pages - 1
	}
	if pageIsHelp(page, n, per) {
		if n == 0 {
			drawHelp(dst, area, "No apps", []string{
				"Install libcargadgetd_app_<id>.so",
				"in /usr/lib/cargadgetd/plugins",
			})
		} else {
			drawHelp(dst, area, "Apps", []string{
				"Plugins are libcargadgetd_app_<id>.so.",
				"Drop them in",
				"/usr/lib/cargadgetd/plugins",
				"Swipe or tap arrows to page.",
			})
		}
	} else {
		slice := pageItems(apps, page, per)
		cells := gridCells(area, len(slice))
		nameCol := color.RGBA{R: 0xe8, G: 0xee, B: 0xf4, A: 0xff}
		for i, a := range slice {
			c := cells[i]
			drawAppIcon(dst, a, c.Icon)
			scale := 1
			if c.Icon.Dx() >= 96 {
				scale = 2
			}
			drawString(dst, a.Name, (c.Icon.Min.X+c.Icon.Max.X)/2, c.Icon.Max.Y+12, scale, nameCol, true)
		}
	}
	drawPager(dst, area, page, pages)
}

func appByID(apps []*App, id string) *App {
	for _, a := range apps {
		if a.ID == id {
			return a
		}
	}
	return nil
}

// Touch is in canvas space. action: 0 up, 1 down, 2 move.
// A foreground app receives coordinates in its own buffer.
func (s *Shell) Touch(x, y, action int) {
	if s.touchOverlay(x, y, action) {
		return
	}
	rw := s.RailWidth()
	if x < rw {
		if action != 1 {
			return
		}
		s.hitRail(y)
		return
	}
	s.mu.Lock()
	fg := s.fg
	apps := append([]*App(nil), s.apps...)
	s.mu.Unlock()
	if fg == "" {
		s.touchHome(x-rw, y, action, apps)
		return
	}
	a := appByID(apps, fg)
	if a != nil && a.touch != nil {
		a.touch(x-rw, y, action)
	}
}

func (s *Shell) touchHome(x, y, action int, apps []*App) {
	s.mu.Lock()
	w, h := s.w, s.h
	page := s.homePage
	s.mu.Unlock()
	rw := railWidth(w)
	area := image.Rect(0, 0, w-rw, h)
	_, _, _, _, _, per := gridFit(area)
	pages := gridPages(len(apps), per)

	if action == 1 {
		s.mu.Lock()
		s.tapX = x
		s.swiping = false
		s.mu.Unlock()
		return
	}
	if action == 2 {
		s.mu.Lock()
		if abs(x-s.tapX) > 24 {
			s.swiping = true
		}
		s.mu.Unlock()
		return
	}
	if action != 0 {
		return
	}

	s.mu.Lock()
	sw := s.swiping
	dx := x - s.tapX
	s.swiping = false
	s.mu.Unlock()
	if sw && abs(dx) > area.Dx()/8 {
		if dx < 0 {
			page++
		} else {
			page--
		}
		s.setHomePage(page, pages)
		return
	}

	prev, next := pagerButtons(area)
	pt := image.Pt(x, y)
	if pt.In(prev) {
		s.setHomePage(page-1, pages)
		return
	}
	if pt.In(next) {
		s.setHomePage(page+1, pages)
		return
	}
	if pageIsHelp(page, len(apps), per) {
		return
	}
	slice := pageItems(apps, page, per)
	cells := gridCells(area, len(slice))
	for i, a := range slice {
		if pt.In(cells[i].Hit) {
			s.open(a.ID)
			return
		}
	}
}

func (s *Shell) setHomePage(page, pages int) {
	if pages < 1 {
		pages = 1
	}
	if page < 0 {
		page = 0
	}
	if page >= pages {
		page = pages - 1
	}
	s.mu.Lock()
	s.homePage = page
	s.mu.Unlock()
}

func (s *Shell) hitRail(y int) {
	rw := s.RailWidth()
	tile := rw * 3 / 4
	if tile < 48 {
		tile = 48
	}
	pad := (rw - tile) / 2
	if y >= pad && y < pad+tile {
		s.goHome()
		return
	}
	yy := pad + tile + pad
	s.mu.Lock()
	recent := append([]string(nil), s.recent...)
	s.mu.Unlock()
	for _, id := range recent {
		if y >= yy && y < yy+tile {
			s.open(id)
			return
		}
		yy += tile + pad
	}
}

func (s *Shell) goHome() {
	s.mu.Lock()
	prev := s.fg
	s.fg = ""
	s.mu.Unlock()
	if prev != "" {
		if a := s.app(prev); a != nil {
			s.pauseApp(a)
		}
	}
}

func (s *Shell) open(id string) {
	s.mu.Lock()
	a, ok := s.byID[id]
	if !ok {
		s.mu.Unlock()
		return
	}
	prev := s.fg
	s.fg = id
	rec := make([]string, 0, len(s.recent)+1)
	rec = append(rec, id)
	for _, r := range s.recent {
		if r != id {
			rec = append(rec, r)
		}
	}
	s.recent = rec
	s.mu.Unlock()
	if prev != "" && prev != id {
		if p := s.app(prev); p != nil {
			s.pauseApp(p)
		}
	}
	s.ensureResumed(a)
}

func (s *Shell) ensureResumed(a *App) {
	if a == nil || a.resumed {
		return
	}
	if a.resume != nil {
		a.resume()
	}
	a.resumed = true
}

func (s *Shell) pauseApp(a *App) {
	if a == nil || !a.resumed {
		return
	}
	if a.pause != nil {
		a.pause()
	}
	a.resumed = false
}

func (s *Shell) app(id string) *App {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byID[id]
}
