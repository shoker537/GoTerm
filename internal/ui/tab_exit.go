package ui

import (
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

const tabExitDuration = 180 * time.Millisecond

// before counts live tabs to the left, even during overlapping closes.
type tabExit struct {
	before             int
	start              time.Time
	selected, settings bool
	width, remaining   float32
}

func (a *App) beginTabExit(t *Tab, index int) {
	at := len(a.closing)
	for i, other := range a.closing {
		if other.exit.before > index {
			at = min(at, i)
			other.exit.before--
		}
	}
	if t.appear.v <= 0 {
		return
	}
	t.exit = &tabExit{before: index, selected: a.selectedTab() == t, settings: t == a.settingsTab}
	a.closing = slices.Insert(a.closing, at, t)
	if a.w != nil {
		a.w.Invalidate()
	}
}

// Only the strip retains closing tabs. Navigation and sessions update immediately.
func (a *App) tabStripItems(gtx layout.Context) []*Tab {
	live := a.visibleTabs()
	if len(a.closing) == 0 {
		return live
	}
	items := make([]*Tab, 0, len(live)+len(a.closing))
	pos := 0
	keep := a.closing[:0]
	for _, t := range a.closing {
		e := t.exit
		if e.start.IsZero() {
			e.start = gtx.Now
		}
		elapsed := gtx.Now.Sub(e.start)
		if elapsed >= tabExitDuration {
			delete(a.anims, &t.tabClk)
			delete(a.anims, &t.closeClk)
			continue
		}
		p := clamp01(float32(elapsed) / float32(tabExitDuration))
		e.remaining = 1 - p*p*(3-2*p)
		e.width = easeOut(t.appear.v) * e.remaining
		next := min(e.before, len(live))
		items = append(items, live[pos:next]...)
		pos = next
		items = append(items, t)
		keep = append(keep, t)
	}
	clear(a.closing[len(keep):])
	a.closing = keep
	if len(keep) > 0 {
		gtx.Execute(op.InvalidateCmd{})
	}
	return append(items, live[pos:]...)
}
