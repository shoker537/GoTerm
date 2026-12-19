package ui

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"

	"GoTerm/internal/term"
)

type rowCache struct {
	ops        op.Ops
	call       op.CallOp
	ver        uint64
	mgen       int
	cols       int
	gen        int
	valid      bool
	background color.NRGBA
}

func xterm256(i uint8) color.NRGBA {
	if i < 16 {
		return termPalette[i]
	}
	if i < 232 {
		i -= 16
		lv := [6]uint8{0, 95, 135, 175, 215, 255}
		return color.NRGBA{lv[i/36], lv[(i/6)%6], lv[i%6], 255}
	}
	g := 8 + 10*(i-232)
	return color.NRGBA{g, g, g, 255}
}

func resolveColor(c term.Color, fg, bold bool) color.NRGBA {
	switch c.Kind() {
	case 1:
		i := c.Index()
		if fg && bold && i < 8 {
			i += 8
		}
		return xterm256(i)
	case 2:
		r, g, b := c.RGB()
		return color.NRGBA{r, g, b, 255}
	}
	if fg {
		return colTermFg
	}
	return colTermBg
}

// cellColors returns fg, bg and whether bg is the default background.
func cellColors(c term.Cell) (color.NRGBA, color.NRGBA, bool) {
	fg := resolveColor(c.Fg, true, c.Attr&term.AttrBold != 0)
	bg := resolveColor(c.Bg, false, false)
	def := c.Bg == term.ColorDefault
	if c.Attr&term.AttrReverse != 0 {
		fg, bg, def = bg, fg, false
	}
	if c.Attr&term.AttrDim != 0 {
		fg = mix(bg, fg, 0.6)
	}
	return fg, bg, def
}

func (tv *TermView) font(attr term.Attr) font.Font {
	f := font.Font{Typeface: font.Typeface(tv.Family)}
	if attr&term.AttrBold != 0 {
		f.Weight = font.Bold
	}
	if attr&term.AttrItalic != 0 {
		f.Style = font.Italic
	}
	return f
}

func (tv *TermView) pxPerEm(gtx layout.Context) float32 { return tv.Size * gtx.Metric.PxPerSp }

func (tv *TermView) metrics(gtx layout.Context) {
	px := tv.pxPerEm(gtx)
	key := tv.Family + "|" + strconv.FormatFloat(float64(px), 'f', 2, 32)
	if key == tv.mkey {
		return
	}
	tv.mkey = key
	sh := tv.th.Shaper
	sh.LayoutString(text.Parameters{Font: tv.font(0), PxPerEm: fixed.Int26_6(px * 64), MaxWidth: 1 << 20, Locale: gtx.Locale}, "M")
	g, ok := sh.NextGlyph()
	for more := ok; more; _, more = sh.NextGlyph() {
	}
	asc, desc := float32(g.Ascent)/64, float32(g.Descent)/64
	tv.cellW = float32(g.Advance) / 64
	if tv.cellW < 2 {
		tv.cellW = px * 0.55
	}
	if asc+desc < 2 {
		asc, desc = px*0.8, px*0.2
	}
	tv.cellH = float32(math.Ceil(float64((asc + desc) * 1.12)))
	tv.base = float32(math.Round(float64(asc + (tv.cellH-(asc+desc))/2)))
	tv.mgen++
	tv.cache = map[*term.Line]*rowCache{}
}

func (tv *TermView) colX(c int) int { return tv.pad + int(math.Round(float64(float32(c)*tv.cellW))) }

// recordRow returns cached ops painting line l with origin at row top.
func (tv *TermView) recordRow(gtx layout.Context, l *term.Line) op.CallOp {
	rc := tv.cache[l]
	if rc == nil {
		rc = &rowCache{}
		tv.cache[l] = rc
	}
	rc.gen = tv.gen
	if rc.valid && rc.background == colTermBg && rc.ver == l.Ver && rc.mgen == tv.mgen && rc.cols == tv.cols {
		return rc.call
	}
	rc.ops.Reset()
	ops := &rc.ops
	m := op.Record(ops)
	n := min(tv.cols, len(l.Cells))
	h := int(tv.cellH)
	for x := 0; x < n; { // backgrounds
		_, bg, def := cellColors(l.Cells[x])
		if def {
			x++
			continue
		}
		s := x
		for x < n {
			_, b2, d2 := cellColors(l.Cells[x])
			if d2 || b2 != bg {
				break
			}
			x++
		}
		fillRect(ops, image.Rect(tv.colX(s), 0, tv.colX(x), h), bg)
	}
	runes := make([]rune, 0, n)
	cols := make([]int, 0, n)
	for x := 0; x < n; { // text runs
		c := l.Cells[x]
		if c.W == 0 || c.R == 0 || c.R == ' ' || c.Attr&term.AttrHidden != 0 {
			x++
			continue
		}
		fg, _, _ := cellColors(c)
		if drawBoxChar(ops, c.R, float32(tv.colX(x)), 0, float32(tv.colX(x+1)-tv.colX(x)), tv.cellH, fg) {
			x++
			continue
		}
		style := c.Attr & (term.AttrBold | term.AttrItalic)
		runes, cols = runes[:0], cols[:0]
		for x < n {
			c2 := l.Cells[x]
			if c2.W == 0 {
				x++
				continue
			}
			f2, _, _ := cellColors(c2)
			if c2.R == 0 || c2.Attr&term.AttrHidden != 0 || f2 != fg || c2.Attr&(term.AttrBold|term.AttrItalic) != style || isBoxChar(c2.R) {
				break
			}
			runes = append(runes, c2.R)
			cols = append(cols, x)
			for _, cr := range l.Comb[x] {
				runes = append(runes, cr)
				cols = append(cols, x)
			}
			x++
		}
		tv.drawRun(gtx, ops, string(runes), cols, tv.font(style), fg)
	}
	lw := max(1, int(tv.cellH/16)) // decorations
	for x := 0; x < n; x++ {
		c := l.Cells[x]
		if c.Attr&(term.AttrUnderline|term.AttrDoubleUnderline|term.AttrCurlyUnderline|term.AttrStrike|term.AttrOverline) == 0 {
			continue
		}
		fg, _, _ := cellColors(c)
		x0, x1 := tv.colX(x), tv.colX(x+1)
		uy := int(tv.base) + lw + 1
		if c.Attr&(term.AttrUnderline|term.AttrCurlyUnderline|term.AttrDoubleUnderline) != 0 {
			fillRect(ops, image.Rect(x0, uy, x1, uy+lw), fg)
		}
		if c.Attr&term.AttrDoubleUnderline != 0 {
			fillRect(ops, image.Rect(x0, uy+2*lw, x1, uy+3*lw), fg)
		}
		if c.Attr&term.AttrStrike != 0 {
			sy := int(tv.cellH / 2)
			fillRect(ops, image.Rect(x0, sy, x1, sy+lw), fg)
		}
		if c.Attr&term.AttrOverline != 0 {
			fillRect(ops, image.Rect(x0, 0, x1, lw), fg)
		}
	}
	rc.call = m.Stop()
	rc.background = colTermBg
	rc.ver, rc.mgen, rc.cols, rc.valid = l.Ver, tv.mgen, tv.cols, true
	return rc.call
}

// drawRun shapes s and snaps each glyph cluster onto the cell grid.
func (tv *TermView) drawRun(gtx layout.Context, ops *op.Ops, s string, cols []int, f font.Font, c color.NRGBA) {
	if s == "" {
		return
	}
	sh := tv.th.Shaper
	sh.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.Int26_6(tv.pxPerEm(gtx) * 64), MaxWidth: 1 << 24, Locale: gtx.Locale}, s)
	var line, cluster []text.Glyph
	runeIdx := 0
	for g, ok := sh.NextGlyph(); ok; g, ok = sh.NextGlyph() {
		cluster = append(cluster, g)
		if g.Flags&text.FlagClusterBreak == 0 {
			continue
		}
		if runeIdx < len(cols) {
			dx := fixed.Int26_6(float32(tv.colX(cols[runeIdx]))*64) - cluster[0].X
			for i := range cluster {
				cluster[i].X += dx
				cluster[i].Y = int32(tv.base)
			}
			line = append(line, cluster...)
		}
		runeIdx += int(g.Runes)
		cluster = cluster[:0]
	}
	if len(line) == 0 {
		return
	}
	origin := op.Offset(image.Pt(line[0].X.Round(), int(tv.base))).Push(ops)
	defer origin.Pop()
	outline := clip.Outline{Path: sh.Shape(line)}.Op().Push(ops)
	paint.ColorOp{Color: c}.Add(ops)
	paint.PaintOp{}.Add(ops)
	paint.PaintOp{}.Add(ops) // second pass thickens anti-aliased edges (gamma-like boost)
	outline.Pop()
	if call := sh.Bitmaps(line); call != (op.CallOp{}) {
		call.Add(ops)
	}
}
