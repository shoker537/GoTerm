package gesture

import (
	"gioui.org/io/input"
	"gioui.org/op"
	"math"
	"time"
)

// Wheel eases accumulated wheel pixels without changing the total distance.
type Wheel struct {
	pending int
	last    time.Time
}

func (w *Wheel) Add(pixels int) { w.pending += pixels }
func (w *Wheel) Tick(now time.Time, q input.Source) int {
	if w.pending == 0 {
		w.last = time.Time{}
		return 0
	}
	dt := now.Sub(w.last).Seconds()
	if w.last.IsZero() {
		dt = 1.0 / 60
	}
	if dt <= 0 {
		q.Execute(op.InvalidateCmd{})
		return 0
	}
	step := int(math.Round(float64(w.pending) * (-math.Expm1(-dt / 0.055))))
	if step == 0 && dt >= 0.008 {
		if w.pending < 0 {
			step = -1
		} else {
			step = 1
		}
	}
	if step != 0 {
		w.last = now
	}
	w.pending -= step
	if w.pending != 0 {
		q.Execute(op.InvalidateCmd{})
	} else {
		w.last = time.Time{}
	}
	return step
}
