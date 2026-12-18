package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
)

// hrow is a horizontal flex whose children are vertically centred inside
// the available height. Plain layout.Flex passes the cross-axis minimum to
// every child, so labels in fixed-height rows stretch and stick to the top.
func hrow(gtx layout.Context, children ...layout.FlexChild) layout.Dimensions {
	h := gtx.Constraints.Min.Y
	gtx.Constraints.Min.Y = 0
	m := op.Record(gtx.Ops)
	d := layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	c := m.Stop()
	off := 0
	if h > d.Size.Y {
		off = (h - d.Size.Y) / 2
		d.Size.Y = h
	}
	st := op.Offset(image.Pt(0, off)).Push(gtx.Ops)
	c.Add(gtx.Ops)
	st.Pop()
	d.Baseline = 0
	return d
}
