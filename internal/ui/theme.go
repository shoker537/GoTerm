package ui

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"time"

	"gioui.org/f32"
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

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255}
}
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

// Keep terminal ANSI colors independent of the Windows UI accent.
var (
	colWindow                           = rgb(0x171A1B)
	colSidebar                          = alpha(rgb(0x292E30), .72)
	colMain                             = rgb(0x242829)
	colCard                             = alpha(rgb(0x303435), .71)
	colCardHi                           = alpha(rgb(0x494D4E), .80)
	colControl                          = alpha(rgb(0xFFFFFF), .075)
	colBorder                           = alpha(rgb(0xFFFFFF), .095)
	colText                             = rgb(0xF5F5F6)
	colMuted                            = rgb(0xCFD4D5)
	colDim                              = rgb(0xACB5B8)
	colYellow                           = rgb(0xEAC37A)
	colGreen                            = rgb(0x69CDA0)
	colRed                              = rgb(0xFF8884)
	colOrange                           = rgb(0xE9A775)
	colTermBg                           = rgb(0x19191B)
	colTermFg                           = rgb(0xEBEBEE)
	colBlue, colAccentFill, colSelected color.NRGBA
)

func updateAccent() {
	c := systemAccent()
	// Light icons on dark surfaces, dark enough button fills for white type.
	l := (.2126*float32(c.R) + .7152*float32(c.G) + .0722*float32(c.B)) / 255
	colBlue = mix(c, rgb(0xFFFFFF), (.72-l)/max(.01, 1-l))
	colAccentFill = mix(c, rgb(0), 1-.39/max(.01, l))
	colSelected = alpha(mix(rgb(0x414647), colBlue, .14), .88)
}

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
	updateAccent()
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(loadFonts()))
	th.Face = "UI"
	th.Palette = material.Palette{Bg: colMain, Fg: colText, ContrastBg: colAccentFill, ContrastFg: colText}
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
	if r.Empty() || w <= 0 || c.A == 0 {
		return
	}
	if rad <= 0 {
		paint.FillShape(ops, c, clip.Stroke{Path: clip.UniformRRect(r, 0).Path(ops), Width: w}.Op())
		return
	}
	rad = min(rad, r.Dx()/2, r.Dy()/2)
	width := max(1, int(math.Round(float64(w))))
	// Fill an inset ring so a clipped half-stroke cannot thin the straight edges.
	var path clip.Path
	path.Begin(ops)
	borderContour(&path, r, rad, false)
	if inner := r.Inset(width); !inner.Empty() {
		borderContour(&path, inner, max(0, rad-width), true)
	}
	paint.FillShape(ops, c, clip.Outline{Path: path.End()}.Op())
}

// Mirror the inner contour to give it opposite winding. Match Gio's RRect curves.
func borderContour(p *clip.Path, r image.Rectangle, radius int, reverse bool) {
	left, right := float32(r.Min.X), float32(r.Max.X)
	top, bottom := float32(r.Min.Y), float32(r.Max.Y)
	d := float32(radius)
	dx := d
	if reverse {
		left, right = right, left
		dx = -d
	}
	const k = 1 - 4*(math.Sqrt2-1)/3
	p.MoveTo(f32.Pt(left+dx, top))
	p.LineTo(f32.Pt(right-dx, top))
	if d > 0 {
		p.CubeTo(f32.Pt(right-k*dx, top), f32.Pt(right, top+k*d), f32.Pt(right, top+d))
	}
	p.LineTo(f32.Pt(right, bottom-d))
	if d > 0 {
		p.CubeTo(f32.Pt(right, bottom-k*d), f32.Pt(right-k*dx, bottom), f32.Pt(right-dx, bottom))
	}
	p.LineTo(f32.Pt(left+dx, bottom))
	if d > 0 {
		p.CubeTo(f32.Pt(left+k*dx, bottom), f32.Pt(left, bottom-k*d), f32.Pt(left, bottom-d))
	}
	p.LineTo(f32.Pt(left, top+d))
	if d > 0 {
		p.CubeTo(f32.Pt(left, top+k*d), f32.Pt(left+k*dx, top), f32.Pt(left+dx, top))
	}
	p.Close()
}

func fillCircle(ops *op.Ops, cx, cy, r float32, c color.NRGBA) {
	rr := image.Rect(int(cx-r), int(cy-r), int(cx+r), int(cy+r))
	fillRR(ops, rr, int(r), c)
}

// card draws a rounded panel behind w.
func card(gtx layout.Context, bg color.NRGBA, rad unit.Dp, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	call := m.Stop()
	r := image.Rectangle{Max: dims.Size}
	fillRR(gtx.Ops, r, gtx.Dp(rad), bg)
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
