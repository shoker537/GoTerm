package ui

import (
	"image"
	"time"

	"GoTerm/internal/store"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

type hostDrag struct {
	rows                  []hostRow
	bounds                image.Rectangle
	first, offset, height int
	host                  *store.Host
	id                    pointer.ID
	start, pos            image.Point
	active                bool
	next                  time.Time
}

// Hit-test against the last painted list, even if the source scrolled away.
func (d *hostDrag) hit(p image.Point) (hostRow, int, bool) {
	if !p.In(d.bounds) || d.height <= 0 {
		return hostRow{}, 0, false
	}
	y := -d.offset
	for i := d.first; i < len(d.rows) && y <= p.Y; i++ {
		r := d.rows[i]
		if r.idx < 0 {
			break
		}
		if r.host == nil {
			r.height = d.height
		}
		if p.Y < y+r.height {
			return r, y, true
		}
		y += r.height
	}
	return hostRow{}, 0, false
}

func (s *sidebar) updateDrag(gtx layout.Context) {
	d := &s.drag
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: d, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		if e.Kind == pointer.Cancel {
			d.host = nil
			d.active = false
			continue
		}
		if e.Source != pointer.Mouse {
			continue
		}
		p := e.Position.Round()
		if e.Kind == pointer.Press && e.Buttons == pointer.ButtonPrimary {
			if r, _, ok := d.hit(p); ok && r.host != nil && p.X >= gtx.Dp(22) {
				d.host, d.id, d.start = r.host, e.PointerID, p
			}
			continue
		}
		if d.host == nil || d.id != e.PointerID {
			continue
		}
		d.pos = p
		switch e.Kind {
		case pointer.Drag:
			delta := p.Sub(d.start)
			threshold := gtx.Dp(5)
			if !d.active && delta.X*delta.X+delta.Y*delta.Y >= threshold*threshold {
				d.active = true
				gtx.Execute(pointer.GrabCmd{Tag: d, ID: d.id})
			}
		case pointer.Release:
			if d.active {
				if r, _, ok := d.hit(p); ok && r.group != d.host.Group {
					(&folderDialog{host: d.host}).apply(s.a, r.group)
				}
			}
			d.host = nil
			d.active = false
		}
	}
}

func (s *sidebar) drawDrag(gtx layout.Context, rows []hostRow, size image.Point) {
	d := &s.drag
	pos := s.list.List.Position
	d.rows, d.first, d.offset, d.height = rows, pos.First, pos.Offset, gtx.Dp(38)
	d.bounds = image.Rectangle{Max: size}
	defer clip.Rect(d.bounds).Push(gtx.Ops).Pop()
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, d)
	pass.Pop()
	if !d.active {
		return
	}
	pointer.CursorGrabbing.Add(gtx.Ops)
	if r, y, ok := d.hit(d.pos); ok && r.group != d.host.Group {
		rect := image.Rect(0, y, size.X, y+r.height)
		fillRR(gtx.Ops, rect, gtx.Dp(8), alpha(colBlue, 0.32))
	}
	if !d.pos.In(d.bounds) {
		return
	}
	edge := min(gtx.Dp(18), size.Y/4)
	step := 0
	if d.pos.Y < edge && (pos.First > 0 || pos.Offset > 0) {
		step = -1
	}
	if d.pos.Y >= size.Y-edge && (pos.First+pos.Count < len(rows) || pos.OffsetLast < 0) {
		step = 1
	}
	if step != 0 {
		if !gtx.Now.Before(d.next) {
			s.list.List.Position.Offset += step * gtx.Dp(8)
			d.next = gtx.Now.Add(24 * time.Millisecond)
		}
		gtx.Execute(op.InvalidateCmd{At: d.next})
	}
}
