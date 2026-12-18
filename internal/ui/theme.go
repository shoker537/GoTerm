package ui

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"time"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func rgb(c uint32) color.NRGBA { return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255} }
func alpha(c color.NRGBA, a float32) color.NRGBA {
	c.A = uint8(float32(c.A) * clamp01(a))
	return c
}
func mix(a, b color.NRGBA, t float32) color.NRGBA {
	t = clamp01(t)
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}
func clamp01(v float32) float32 { return float32(math.Max(0, math.Min(1, float64(v)))) }

// Palette following the dark design mockup.
var (
	colWindow  = rgb(0x0B0B0C)
	colSidebar = rgb(0x0F0F10)
	colMain    = rgb(0x141415)
	colCard    = rgb(0x1A1A1C)
	colCardHi  = rgb(0x222225)
	colBorder  = rgb(0x26262A)
	colText    = rgb(0xEDEDEF)
	colMuted   = rgb(0x8B8B92)
	colDim     = rgb(0x55555C)
	colBlue    = rgb(0x2F6FEB)
	colYellow  = rgb(0xE5B814)
	colGreen   = rgb(0x22C55E)
	colRed     = rgb(0xEF4444)
	colOrange  = rgb(0xE8743B)
	colClaude  = rgb(0xD97757)
	colGPT     = rgb(0x10A37F)
	colTermBg  = rgb(0x141415)
	colTermFg  = rgb(0xDEDEE3)
)

var termPalette = [16]color.NRGBA{
	rgb(0x000000), rgb(0xCD3131), rgb(0x0DBC79), rgb(0xE5E510), rgb(0x2472C8), rgb(0xBC3FBC), rgb(0x11A8CD), rgb(0xE5E5E5),
	rgb(0x666666), rgb(0xF14C4C), rgb(0x23D18B), rgb(0xF5F543), rgb(0x3B8EEA), rgb(0xD670D6), rgb(0x29B8DB), rgb(0xFFFFFF),
}

var uiFont = font.Font{Typeface: "UI"}

// loadFonts builds the font collection: Segoe UI for UI, monospace faces, fallbacks.
func loadFonts() []font.FontFace {
	dir := filepath.Join(os.Getenv("WINDIR"), "Fonts")
	var coll []font.FontFace
	add := func(file, typeface string) bool {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return false
		}
		faces, err := opentype.ParseCollection(b)
		if err != nil {
			return false
		}
		for _, f := range faces {
			if typeface != "" {
				f.Font.Typeface = font.Typeface(typeface)
			}
			coll = append(coll, f)
		}
		return true
	}
	haveUI := add("segoeui.ttf", "UI")
	add("seguisb.ttf", "UI")
	add("segoeuib.ttf", "UI")
	add("segoeuii.ttf", "UI")
	for _, f := range []string{"consola.ttf", "consolab.ttf", "consolai.ttf", "consolaz.ttf"} {
		add(f, "Consolas")
	}
	add("CascadiaMono.ttf", "Cascadia Mono")
	for _, f := range gofont.Collection() {
		coll = append(coll, f)
		if !haveUI && f.Font.Typeface == "Go" {
			f.Font.Typeface = "UI"
			coll = append(coll, f)
		}
	}
	add("seguisym.ttf", "")
	add("seguiemj.ttf", "")
	return coll
}

func newTheme() *material.Theme {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(loadFonts()))
	th.Face = "UI"
	th.Palette = material.Palette{Bg: colMain, Fg: colText, ContrastBg: colBlue, ContrastFg: colText}
	th.TextSize = 14
	return th
}

// ---- drawing helpers ----

func fillRect(ops *op.Ops, r image.Rectangle, c color.NRGBA) {
	defer clip.Rect(r).Push(ops).Pop()
	paint.ColorOp{Color: c}.Add(ops)
	paint.PaintOp{}.Add(ops)
}

func fillRR(ops *op.Ops, r image.Rectangle, rad int, c color.NRGBA) {
	defer clip.UniformRRect(r, rad).Push(ops).Pop()
	paint.ColorOp{Color: c}.Add(ops)
	paint.PaintOp{}.Add(ops)
}

func strokeRR(ops *op.Ops, r image.Rectangle, rad int, w float32, c color.NRGBA) {
	paint.FillShape(ops, c, clip.Stroke{Path: clip.UniformRRect(r, rad).Path(ops), Width: w}.Op())
}

func fillCircle(ops *op.Ops, cx, cy, r float32, c color.NRGBA) {
	rr := image.Rect(int(cx-r), int(cy-r), int(cx+r), int(cy+r))
	fillRR(ops, rr, int(r), c)
}

// card draws a rounded panel with border behind w.
func card(gtx layout.Context, bg color.NRGBA, rad unit.Dp, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	fillRR(gtx.Ops, r, gtx.Dp(rad), bg)
	strokeRR(gtx.Ops, r, gtx.Dp(rad), float32(gtx.Dp(1)), colBorder)
	call.Add(gtx.Ops)
	return dims
}

func label(th *material.Theme, size unit.Sp, txt string, c color.NRGBA, w font.Weight) material.LabelStyle {
	l := material.Label(th, size, txt)
	l.Color = c
	l.Font = uiFont
	l.Font.Weight = w
	l.MaxLines = 1
	return l
}

func icon(gtx layout.Context, ic *widget.Icon, size unit.Dp, c color.NRGBA) layout.Dimensions {
	s := gtx.Dp(size)
	gtx.Constraints = layout.Exact(image.Pt(s, s))
	return ic.Layout(gtx, c)
}

// ---- animation ----

// anim smoothly approaches a target value (exponential easing).
type anim struct {
	v    float32
	last time.Time
	set  bool
}

func (a *anim) to(gtx layout.Context, target, speed float32) float32 {
	if !a.set {
		a.v, a.set, a.last = target, true, gtx.Now
		return a.v
	}
	dt := float32(gtx.Now.Sub(a.last).Seconds())
	a.last = gtx.Now
	if dt > 0.1 {
		dt = 1.0 / 60
	}
	a.v += (target - a.v) * (1 - float32(math.Exp(float64(-speed*dt))))
	if math.Abs(float64(target-a.v)) < 0.002 {
		a.v = target
	} else {
		gtx.Execute(op.InvalidateCmd{})
	}
	return a.v
}

// from forces the start value (for appear animations).
func (a *anim) from(v float32) { a.v, a.set = v, true; a.last = time.Now() }

func easeOut(t float32) float32 { t = clamp01(t); return 1 - (1-t)*(1-t)*(1-t) }
