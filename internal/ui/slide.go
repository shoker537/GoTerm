package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

// slide is a time-based eased transition between 0 and 1.
type slide struct {
	from, to float32
	at       time.Time
	init     bool
}

func easeInOutCubic(t float32) float32 {
	t = clamp01(t)
	if t < 0.5 {
		return 4 * t * t * t
	}
	f := -2*t + 2
	return 1 - f*f*f/2
}

func (s *slide) cur(now time.Time, ms float32) float32 {
	t := float32(now.Sub(s.at).Seconds()*1000) / ms
	return s.from + (s.to-s.from)*easeInOutCubic(t)
}

// value returns the eased position moving towards target over ms milliseconds.
func (s *slide) value(gtx layout.Context, target, ms float32) float32 {
	if !s.init {
		s.from, s.to, s.at, s.init = target, target, gtx.Now, true
	}
	if target != s.to {
		c := s.cur(gtx.Now, ms)
		s.from, s.to, s.at = c, target, gtx.Now
	}
	if float32(gtx.Now.Sub(s.at).Seconds()*1000) >= ms {
		s.from = s.to
		return s.to
	}
	gtx.Execute(op.InvalidateCmd{})
	return s.cur(gtx.Now, ms)
}
