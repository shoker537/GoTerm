package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// hov returns a persistent hover animation for a key.
func (a *App) hov(k any) *anim {
	if v, ok := a.anims[k]; ok {
		return v
	}
	v := &anim{}
	a.anims[k] = v
	return v
}

// navItem is a sidebar row: icon + text (+ optional trailing widget).
func (a *App) navItem(gtx layout.Context, clk *widget.Clickable, ic *widget.Icon, iconCol color.NRGBA, txt string, selected bool, trailing layout.Widget) layout.Dimensions {
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(clk).to(gtx, b2f(clk.Hovered()), 18)
		sel := a.hov(hk{clk}).to(gtx, b2f(selected), 14)
		sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(38))
		r := image.Rectangle{Max: sz}
		bg := alpha(colCard, max(h*0.7, sel))
		fillRR(gtx.Ops, r, gtx.Dp(8), bg)
		if sel > 0.01 {
			strokeRR(gtx.Ops, r, gtx.Dp(8), float32(gtx.Dp(1)), alpha(colBorder, sel))
		}
		pointer.CursorPointer.Add(gtx.Ops)
		gtx.Constraints = layout.Exact(sz)
		tc := mix(colMuted, colText, max(h, sel))
		return layout.Inset{Left: unit.Dp(12), Right: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return hrow(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if ic == nil {
						return layout.Dimensions{}
					}
					c := iconCol
					if c == (color.NRGBA{}) {
						c = tc
					}
					return icon(gtx, ic, 18, c)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(12)}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return label(a.th, 14, txt, tc, font.Normal).Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if trailing == nil {
						return layout.Dimensions{}
					}
					return trailing(gtx)
				}),
			)
		})
	})
}

func b2f(b bool) float32 {
	if b {
		return 1
	}
	return 0
}

// button draws a design-style button. kind: 0 dark outlined, 1 accent, 2 danger.
func (a *App) button(gtx layout.Context, clk *widget.Clickable, ic *widget.Icon, txt string, kind int) layout.Dimensions {
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(clk).to(gtx, b2f(clk.Hovered()), 18)
		p := a.hov(hk{clk}).to(gtx, b2f(clk.Pressed()), 30)
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Top: 9, Bottom: 9, Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return hrow(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if ic == nil {
						return layout.Dimensions{}
					}
					d := icon(gtx, ic, 16, colText)
					if txt != "" {
						d.Size.X += gtx.Dp(8)
					}
					return d
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if txt == "" {
						return layout.Dimensions{}
					}
					return label(a.th, 14, txt, colText, font.Medium).Layout(gtx)
				}),
			)
		})
		call := m.Stop()
		cw := dims.Size.X
		if gtx.Constraints.Min.X > dims.Size.X {
			dims.Size.X = gtx.Constraints.Min.X
		}
		r := image.Rectangle{Max: dims.Size}
		var bg, border color.NRGBA
		switch kind {
		case 1:
			bg, border = mix(colBlue, rgb(0x4A84F0), h), alpha(colBlue, 0)
		case 2:
			bg, border = mix(rgb(0x3A1618), rgb(0x52201F), h), rgb(0x5A2324)
		default:
			bg, border = mix(rgb(0x1E1E21), rgb(0x2A2A2E), h), mix(colBorder, rgb(0x3A3A40), h)
		}
		bg = mix(bg, colWindow, p*0.3)
		fillRR(gtx.Ops, r, gtx.Dp(8), bg)
		if border.A > 0 {
			strokeRR(gtx.Ops, r, gtx.Dp(8), float32(gtx.Dp(1)), border)
		}
		pointer.CursorPointer.Add(gtx.Ops)
		st := op.Offset(image.Pt((dims.Size.X-cw)/2, 0)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		return dims
	})
}

func callW(d layout.Dimensions, gtx layout.Context) int { return d.Size.X - (d.Size.X - d.Size.X) }

// iconBtn is a small square ghost button.
func (a *App) iconBtn(gtx layout.Context, clk *widget.Clickable, ic *widget.Icon, size unit.Dp, col color.NRGBA) layout.Dimensions {
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(clk).to(gtx, b2f(clk.Hovered()), 20)
		s := gtx.Dp(size + 12)
		fillRR(gtx.Ops, image.Rect(0, 0, s, s), gtx.Dp(6), alpha(colCardHi, h))
		pointer.CursorPointer.Add(gtx.Ops)
		off := (s - gtx.Dp(size)) / 2
		st := op.Offset(image.Pt(off, off)).Push(gtx.Ops)
		icon(gtx, ic, size, mix(col, colText, h))
		st.Pop()
		return layout.Dimensions{Size: image.Pt(s, s)}
	})
}

// field draws a rounded text input.
func (a *App) field(gtx layout.Context, ed *widget.Editor, hint string, lead *widget.Icon) layout.Dimensions {
	focused := gtx.Focused(ed)
	f := a.hov(ed).to(gtx, b2f(focused), 16)
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 9, Bottom: 9, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return hrow(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if lead == nil {
					return layout.Dimensions{}
				}
				d := icon(gtx, lead, 18, colMuted)
				d.Size.X += gtx.Dp(10)
				return d
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				e := material.Editor(a.th, ed, hint)
				e.Font = uiFont
				e.TextSize = 14
				e.Color = colText
				e.HintColor = colDim
				e.SelectionColor = alpha(colBlue, 0.5)
				return e.Layout(gtx)
			}),
		)
	})
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	fillRR(gtx.Ops, r, gtx.Dp(8), rgb(0x161618))
	strokeRR(gtx.Ops, r, gtx.Dp(8), float32(gtx.Dp(1)), mix(colBorder, colBlue, f))
	call.Add(gtx.Ops)
	return dims
}

// labeled stacks a caption above a widget.
func (a *App) labeled(gtx layout.Context, caption string, w layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(label(a.th, 12, caption, colMuted, font.Medium).Layout),
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
		layout.Rigid(w),
	)
}

// divider is a horizontal line.
func divider(gtx layout.Context) layout.Dimensions {
	sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))
	fillRect(gtx.Ops, image.Rectangle{Max: sz}, colBorder)
	return layout.Dimensions{Size: sz}
}

// kbd draws a keyboard hint badge.
func (a *App) kbd(gtx layout.Context, s string) layout.Dimensions {
	m := op.Record(gtx.Ops)
	d := layout.Inset{Top: 2, Bottom: 2, Left: 7, Right: 7}.Layout(gtx, label(a.th, 11, s, colMuted, font.Normal).Layout)
	c := m.Stop()
	fillRR(gtx.Ops, image.Rectangle{Max: d.Size}, gtx.Dp(5), colCardHi)
	c.Add(gtx.Ops)
	return d
}

// clickArea registers clk over a fixed size area without drawing.
func clipped(gtx layout.Context, sz image.Point, rad int, w func()) {
	defer clip.UniformRRect(image.Rectangle{Max: sz}, rad).Push(gtx.Ops).Pop()
	w()
}
