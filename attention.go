package main

import (
	"image"
	"image/draw"
)

type overlaySlot struct {
	id        string
	dismissed bool
	permanent bool
}

const attnPermanent = 2

func (s *Shell) Attention(id string, kind int) {
	if id == "" {
		return
	}
	if kind >= 0 && s.app(id) == nil {
		return
	}
	if kind < 0 {
		s.mu.Lock()
		s.dropOverlayLocked(id)
		forced := s.attnForce && s.forcedID == id
		fg := s.fg
		if forced {
			s.attnForce = false
			s.forcedID = ""
		}
		if s.overlayGrab == id {
			s.overlayGrab = ""
		}
		s.mu.Unlock()
		if forced && fg == id {
			s.goHome()
		}
		return
	}
	s.mu.Lock()
	if kind == 1 && s.attnLeft {
		s.mu.Unlock()
		return
	}
	if kind != attnPermanent {
		s.attnLeft = false
	}
	s.overlayOut = false
	s.overlayGrab = ""
	if kind == 0 {
		s.attnForce = true
		s.forcedID = id
		s.mu.Unlock()
		s.open(id)
		return
	}
	s.raiseOverlayLocked(id, kind == attnPermanent)
	s.mu.Unlock()
}

func (s *Shell) raiseOverlayLocked(id string, permanent bool) {
	s.dropOverlayLocked(id)
	s.overlays = append(s.overlays, overlaySlot{id: id, permanent: permanent})
}

func (s *Shell) dropOverlayLocked(id string) {
	for i, o := range s.overlays {
		if o.id != id {
			continue
		}
		s.overlays = append(s.overlays[:i], s.overlays[i+1:]...)
		return
	}
}

func (s *Shell) liveOverlaysLocked() []*App {
	var out []*App
	for _, o := range s.overlays {
		if o.dismissed {
			continue
		}
		if a := s.byID[o.id]; a != nil {
			out = append(out, a)
		}
	}
	return out
}

func (s *Shell) paintOverlay(dst *image.RGBA, content image.Rectangle) {
	if dst == nil || content.Dx() < 1 || content.Dy() < 1 {
		return
	}
	s.mu.Lock()
	live := s.liveOverlaysLocked()
	s.mu.Unlock()
	for _, a := range live {
		s.ensureResumed(a)
		if fr := a.paint(content.Dx(), content.Dy(), 1); fr != nil {
			draw.Draw(dst, content, fr, fr.Bounds().Min, draw.Over)
		}
	}
}

func (s *Shell) touchOverlay(x, y, action int) bool {
	if x < s.RailWidth() {
		return false
	}
	s.mu.Lock()
	out := s.overlayOut
	grab := s.overlayGrab
	var grabApp *App
	if grab != "" {
		grabApp = s.byID[grab]
	}
	live := s.liveOverlaysLocked()
	s.mu.Unlock()
	for i, j := 0, len(live)-1; i < j; i, j = i+1, j-1 {
		live[i], live[j] = live[j], live[i]
	}
	if len(live) == 0 && !out && grabApp == nil {
		return false
	}
	lx, ly := x-s.RailWidth(), y
	if out {
		if action == 0 {
			s.mu.Lock()
			s.overlayOut = false
			s.mu.Unlock()
		}
		return true
	}
	if action != 1 && grabApp != nil {
		if grabApp.touch != nil {
			grabApp.touch(lx, ly, action)
		}
		if action == 0 {
			s.mu.Lock()
			s.overlayGrab = ""
			s.mu.Unlock()
		}
		return true
	}
	if action != 1 {
		return false
	}
	var hit *App
	for _, a := range live {
		if opaqueAt(a.buf, lx, ly) {
			hit = a
			break
		}
	}
	if hit == nil {
		s.mu.Lock()
		dropped := s.dismissTransientLocked()
		if dropped {
			s.overlayOut = true
			s.attnLeft = true
			s.overlayGrab = ""
		}
		s.mu.Unlock()
		return dropped
	}
	s.mu.Lock()
	s.overlayOut = false
	s.overlayGrab = hit.ID
	s.mu.Unlock()
	if hit.touch != nil {
		hit.touch(lx, ly, action)
	}
	return true
}

func (s *Shell) dismissTransientLocked() bool {
	dropped := false
	for i := range s.overlays {
		if s.overlays[i].permanent || s.overlays[i].dismissed {
			continue
		}
		s.overlays[i].dismissed = true
		dropped = true
	}
	return dropped
}

func opaqueAt(img *image.RGBA, x, y int) bool {
	if img == nil || x < 0 || y < 0 {
		return false
	}
	b := img.Bounds()
	if x >= b.Dx() || y >= b.Dy() {
		return false
	}
	return img.RGBAAt(b.Min.X+x, b.Min.Y+y).A != 0
}

func (s *Shell) overlayVisible(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.overlays {
		if o.id == id && !o.dismissed {
			return true
		}
	}
	return false
}
