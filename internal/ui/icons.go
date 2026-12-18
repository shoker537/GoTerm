package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

func mustIcon(b []byte) *widget.Icon {
	ic, err := widget.NewIcon(b)
	if err != nil {
		panic(err)
	}
	return ic
}

var (
	icSearch    = mustIcon(icons.ActionSearch)
	icDashboard = mustIcon(icons.ActionDashboard)
	icSettings  = mustIcon(icons.ActionSettings)
	icFolder    = mustIcon(icons.FileFolder)
	icNewFolder = mustIcon(icons.FileCreateNewFolder)
	icAdd       = mustIcon(icons.ContentAdd)
	icClose     = mustIcon(icons.NavigationClose)
	icDrop      = mustIcon(icons.NavigationArrowDropDown)
	icRight     = mustIcon(icons.NavigationChevronRight)
	icUnfold    = mustIcon(icons.NavigationUnfoldMore)
	icComputer  = mustIcon(icons.HardwareComputer)
	icServer    = mustIcon(icons.ActionDNS)
	icHistory   = mustIcon(icons.ActionHistory)
	icImport    = mustIcon(icons.FileFileDownload)
	icCopy      = mustIcon(icons.ContentContentCopy)
	icPaste     = mustIcon(icons.ContentContentPaste)
	icSelectAll = mustIcon(icons.ContentSelectAll)
	icFind      = mustIcon(icons.ActionFindInPage)
	icRefresh   = mustIcon(icons.NavigationRefresh)
	icSend      = mustIcon(icons.ContentSend)
	icDelete    = mustIcon(icons.ActionDelete)
	icEdit      = mustIcon(icons.EditorModeEdit)
	icBolt      = mustIcon(icons.ImageFlashOn)
	icPlay      = mustIcon(icons.AVPlayArrow)
	icStop      = mustIcon(icons.AVStop)
	icClear     = mustIcon(icons.ContentClear)
	icUp        = mustIcon(icons.HardwareKeyboardArrowUp)
	icDown      = mustIcon(icons.HardwareKeyboardArrowDown)
	icAttach    = mustIcon(icons.EditorAttachFile)
	icChat      = mustIcon(icons.CommunicationChat)
	icTerminal  = mustIcon(icons.HardwareKeyboard)
	icCheck     = mustIcon(icons.NavigationCheck)
	icLock      = mustIcon(icons.ActionLock)
	icPanel     = mustIcon(icons.NavigationLastPage)
	icNewChat   = mustIcon(icons.ContentAddCircleOutline)
	icSparkle   = mustIcon(icons.ActionLightbulbOutline)
)

// drawClaude paints the Claude starburst.
func drawClaude(gtx layout.Context, size unit.Dp, c color.NRGBA) layout.Dimensions {
	s := float32(gtx.Dp(size))
	cx, cy := s/2, s/2
	w := s * 0.11
	for i := 0; i < 8; i++ {
		a := float64(i) * math.Pi / 4
		l := s * 0.46
		if i%2 == 1 {
			l = s * 0.34
		}
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(cx, cy))
		p.LineTo(f32.Pt(cx+float32(math.Cos(a))*l, cy+float32(math.Sin(a))*l))
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: w}.Op())
	}
	fillCircle(gtx.Ops, cx, cy, w*0.9, c)
	sz := int(s)
	return layout.Dimensions{Size: image.Pt(sz, sz)}
}

// drawGPT paints a simplified OpenAI knot (three rotated rounded rings).
func drawGPT(gtx layout.Context, size unit.Dp, c color.NRGBA) layout.Dimensions {
	s := float32(gtx.Dp(size))
	cx, cy := s/2, s/2
	for i := 0; i < 6; i++ {
		a := float64(i)*math.Pi/3 + math.Pi/6
		px := cx + float32(math.Cos(a))*s*0.2
		py := cy + float32(math.Sin(a))*s*0.2
		r := s * 0.2
		var p clip.Path
		p.Begin(gtx.Ops)
		for k := 0; k <= 24; k++ {
			t := float64(k) / 24 * 2 * math.Pi
			pt := f32.Pt(px+float32(math.Cos(t))*r, py+float32(math.Sin(t))*r)
			if k == 0 {
				p.MoveTo(pt)
			} else {
				p.LineTo(pt)
			}
		}
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: s * 0.07}.Op())
	}
	sz := int(s)
	return layout.Dimensions{Size: image.Pt(sz, sz)}
}

// crab pixel art, 13x9. 1 = body, 2 = eye.
var crabFrames = [2][]string{
	{
		"..1.......1..",
		"..1.......1..",
		".111.....111.",
		"..1111111111.",
		"...1121121...",
		"11.1111111.11",
		"...1111111...",
		"...1.1.1.1...",
		"..1..1.1..1..",
	},
	{
		"..1.......1..",
		".111.....111.",
		"..1.......1..",
		"..1111111111.",
		"...1121121...",
		"11.1111111.11",
		"...1111111...",
		"..1.1.1.1.1..",
		"...1..1..1...",
	},
}

// drawCrab paints the Clawd pixel crab. frame selects leg pose.
func drawCrab(ops *op.Ops, x, y, px float32, frame int, body color.NRGBA) {
	eye := rgb(0x1A1A1C)
	for r, row := range crabFrames[frame%2] {
		for c, ch := range row {
			if ch == '.' {
				continue
			}
			col := body
			if ch == '2' {
				col = eye
			}
			x0, y0 := x+float32(c)*px, y+float32(r)*px
			fillRect(ops, image.Rect(int(x0), int(y0), int(x0+px+0.5), int(y0+px+0.5)), col)
		}
	}
}

func crabIcon(gtx layout.Context, size unit.Dp, c color.NRGBA) layout.Dimensions {
	s := float32(gtx.Dp(size))
	px := s / 13
	drawCrab(gtx.Ops, 0, (s-9*px)/2, px, 0, c)
	return layout.Dimensions{Size: image.Pt(int(s), int(s))}
}

// window control glyphs
func drawWinGlyph(gtx layout.Context, kind int, c color.NRGBA) {
	s := float32(gtx.Dp(10))
	w := float32(gtx.Dp(1)) * 1.2
	var p clip.Path
	p.Begin(gtx.Ops)
	switch kind {
	case 0: // minimize
		p.MoveTo(f32.Pt(0, s/2))
		p.LineTo(f32.Pt(s, s/2))
	case 1: // maximize
		p.MoveTo(f32.Pt(0, 0))
		p.LineTo(f32.Pt(s, 0))
		p.LineTo(f32.Pt(s, s))
		p.LineTo(f32.Pt(0, s))
		p.Close()
	case 2: // close
		p.MoveTo(f32.Pt(0, 0))
		p.LineTo(f32.Pt(s, s))
		p.MoveTo(f32.Pt(s, 0))
		p.LineTo(f32.Pt(0, s))
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: w}.Op())
}
