package ui

import (
	"image"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget/material"

	"GoTerm/internal/term"
)

// TermView renders a terminal and handles its input.
type TermView struct {
	T    *term.Terminal
	Send func([]byte)
	th   *material.Theme

	Family      string
	Size        float32
	CursorStyle int
	CursorBlink bool
	CopyOnSel   bool

	cellW, cellH, base float32
	mkey               string
	mgen               int
	pad                int
	cache              map[*term.Line]*rowCache
	gen                int
	cols, rows         int

	OnResize   func(cols, rows int)
	OnMenu     func(p image.Point)
	OnShortcut func(name string)

	selA, selB   term.Pos
	selecting    bool
	lastClick    time.Time
	clicks       int
	lastClickPos term.Pos

	Matches  []term.Match
	MatchIdx int

	focused      bool
	wantFocus    bool
	blinkStart   time.Time
	scrollAcc    float32 // fractional lines for mouse reporting and alternate screens
	pixelAcc     float32 // fractional pixels for local scrollback
	wheel        gesture.Wheel
	pixelOffset  int
	size         image.Point
	pendingCopy  bool
	pendingPaste bool
	pendingText  string
}

// NewTermView creates a view for t.
func NewTermView(th *material.Theme, t *term.Terminal) *TermView {
	return &TermView{T: t, th: th, Family: "Consolas", Size: 14, CursorBlink: true,
		cache: map[*term.Line]*rowCache{}, blinkStart: time.Now(), wantFocus: true}
}

// Focus requests keyboard focus on the next frame.
func (tv *TermView) Focus() { tv.wantFocus = true }

// Copy / Paste are requested from menus; executed on the next frame.
func (tv *TermView) Copy()                { tv.pendingCopy = true }
func (tv *TermView) Paste()               { tv.pendingPaste = true }
func (tv *TermView) PasteText(s string)   { tv.pendingText = s }
func (tv *TermView) HasSelection() bool   { return tv.selA != tv.selB }
func (tv *TermView) ClearSelection()      { tv.selA, tv.selB = term.Pos{}, term.Pos{} }
func (tv *TermView) GridSize() (int, int) { return tv.cols, tv.rows }

// SelectAll selects history and screen.
func (tv *TermView) SelectAll() {
	tv.T.Lock()
	tv.selA = term.Pos{Row: tv.T.FirstAbs()}
	tv.selB = term.Pos{Row: tv.T.LastAbs(), Col: tv.cols}
	tv.T.Unlock()
}

// SelectedText returns the selection text.
func (tv *TermView) SelectedText() string {
	if !tv.HasSelection() {
		return ""
	}
	tv.T.Lock()
	defer tv.T.Unlock()
	return tv.T.Text(tv.selA, tv.selB)
}

// ScrollTo makes the absolute row visible.
func (tv *TermView) ScrollTo(row int64) {
	t := tv.T
	t.Lock()
	defer t.Unlock()
	tv.resetScroll()
	top := t.TopAbs()
	if row >= top && row < top+int64(tv.rows) {
		return
	}
	off := t.ScreenAbs() - row + int64(tv.rows/2)
	t.SetViewOffset(int(max(0, off)))
}

// Layout draws the terminal.
func (tv *TermView) Layout(gtx layout.Context) layout.Dimensions {
	tv.metrics(gtx)
	sz := gtx.Constraints.Max
	tv.size = sz
	tv.pad = gtx.Dp(10)
	cols := max(2, int(float32(sz.X-2*tv.pad-gtx.Dp(8))/tv.cellW))
	rows := max(1, int(float32(sz.Y-2*tv.pad)/tv.cellH))
	if cols != tv.cols || rows != tv.rows {
		tv.resetScroll()
		tv.cols, tv.rows = cols, rows
		tv.T.Resize(cols, rows)
		if tv.OnResize != nil {
			tv.OnResize(cols, rows)
		}
	}
	tv.update(gtx)
	defer clip.Rect{Max: sz}.Push(gtx.Ops).Pop()
	fillRect(gtx.Ops, image.Rectangle{Max: sz}, alpha(colTermBg, .55))

	tv.gen++
	t := tv.T
	t.Lock()
	ch := max(1, int(tv.cellH))
	tv.advanceScroll(gtx, ch)
	topAbs := t.TopAbs()
	viewport := clip.Rect(image.Rect(0, tv.pad, sz.X, tv.pad+rows*ch)).Push(gtx.Ops)
	shift := op.Offset(image.Pt(0, -tv.pixelOffset)).Push(gtx.Ops)
	visible := rows
	if tv.pixelOffset != 0 {
		visible++
	}
	for i := 0; i < visible; i++ {
		l := t.ViewLine(i)
		if l == nil {
			continue
		}
		call := tv.recordRow(gtx, l)
		st := op.Offset(image.Pt(0, tv.pad+i*ch)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
	}
	tv.drawHighlights(gtx, topAbs, visible)
	tv.drawCursor(gtx, t, rows)
	shift.Pop()
	viewport.Pop()
	view, sbLen := t.ViewOffset(), t.ScrollbackLen()
	t.Unlock()
	for l, rc := range tv.cache {
		if rc.gen < tv.gen-2 {
			delete(tv.cache, l)
		}
	}
	if sbLen > 0 && view > 0 { // scrollbar
		avail := float32(sz.Y - 2*tv.pad)
		h := max(avail*float32(rows)/float32(sbLen+rows), float32(gtx.Dp(24)))
		pos := (float32(sbLen-view) + float32(tv.pixelOffset)/float32(ch)) / float32(sbLen) * (avail - h)
		x := sz.X - gtx.Dp(7)
		fillRR(gtx.Ops, image.Rect(x, tv.pad+int(pos), x+gtx.Dp(4), tv.pad+int(pos+h)), gtx.Dp(2), alpha(colText, 0.28))
	}
	event.Op(gtx.Ops, tv)
	pointer.CursorText.Add(gtx.Ops)
	return layout.Dimensions{Size: sz}
}

func (tv *TermView) rowY(abs, topAbs int64) int { return tv.pad + int(abs-topAbs)*int(tv.cellH) }

func (tv *TermView) drawHighlights(gtx layout.Context, topAbs int64, rows int) {
	ch := int(tv.cellH)
	for i, m := range tv.Matches {
		if m.Row < topAbs || m.Row >= topAbs+int64(rows) {
			continue
		}
		c := alpha(colYellow, 0.35)
		if i == tv.MatchIdx {
			c = alpha(colOrange, 0.65)
		}
		y := tv.rowY(m.Row, topAbs)
		fillRect(gtx.Ops, image.Rect(tv.colX(m.Col), y, tv.colX(m.Col+m.Len), y+ch), c)
	}
	a, b := tv.selA, tv.selB
	if a == b {
		return
	}
	if b.Less(a) {
		a, b = b, a
	}
	for r := max(a.Row, topAbs); r <= b.Row && r < topAbs+int64(rows); r++ {
		x0, x1 := 0, tv.cols
		if r == a.Row {
			x0 = a.Col
		}
		if r == b.Row {
			x1 = b.Col
		}
		if x1 <= x0 {
			continue
		}
		y := tv.rowY(r, topAbs)
		fillRect(gtx.Ops, image.Rect(tv.colX(x0), y, tv.colX(x1), y+ch), alpha(colBlue, 0.42))
	}
}

func (tv *TermView) drawCursor(gtx layout.Context, t *term.Terminal, rows int) {
	if !t.CursorVisible || t.ViewOffset() != 0 {
		return
	}
	cx, cy := t.Cursor()
	if cy >= rows {
		return
	}
	style, blink := tv.CursorStyle, tv.CursorBlink
	switch t.CursorStyle {
	case 1, 2:
		style, blink = 0, t.CursorStyle == 1
	case 3, 4:
		style, blink = 2, t.CursorStyle == 3
	case 5, 6:
		style, blink = 1, t.CursorStyle == 5
	}
	if blink && tv.focused {
		const period = 530 * time.Millisecond
		el := gtx.Now.Sub(tv.blinkStart)
		phase := int(el / period)
		gtx.Execute(op.InvalidateCmd{At: tv.blinkStart.Add(time.Duration(phase+1) * period)})
		if phase%2 == 1 {
			return
		}
	}
	var cell term.Cell
	w := 1
	if l := t.ViewLine(cy); l != nil && cx < len(l.Cells) {
		cell = l.Cells[cx]
		if cell.W == 2 {
			w = 2
		}
	}
	x0, x1 := tv.colX(cx), tv.colX(cx+w)
	y0 := tv.pad + cy*int(tv.cellH)
	y1 := y0 + int(tv.cellH)
	cc := rgb(0xEDEDED)
	switch {
	case !tv.focused:
		strokeRR(gtx.Ops, image.Rect(x0, y0, x1, y1), 0, float32(gtx.Dp(1)), alpha(cc, 0.8))
	case style == 1:
		fillRect(gtx.Ops, image.Rect(x0, y0, x0+gtx.Dp(2), y1), cc)
	case style == 2:
		fillRect(gtx.Ops, image.Rect(x0, y1-gtx.Dp(2), x1, y1), cc)
	default:
		fillRect(gtx.Ops, image.Rect(x0, y0, x1, y1), cc)
		if cell.R != 0 && cell.R != ' ' && !isBoxChar(cell.R) {
			st := op.Offset(image.Pt(0, y0)).Push(gtx.Ops)
			tv.drawRun(gtx, gtx.Ops, string(cell.R), []int{cx}, tv.font(cell.Attr), colTermBg)
			st.Pop()
		}
	}
}
func (tv *TermView) resetScroll() {
	tv.wheel = gesture.Wheel{}
	tv.pixelOffset = 0
	tv.scrollAcc = 0
	tv.pixelAcc = 0
}

// Called with the terminal locked. The first visible row may be partly clipped.
func (tv *TermView) advanceScroll(gtx layout.Context, ch int) {
	t := tv.T
	if t.AltScreen() {
		tv.wheel = gesture.Wheel{}
		tv.pixelOffset = 0
		return
	}
	delta := tv.wheel.Tick(gtx.Now, gtx.Source)
	if t.ViewOffset() == 0 {
		tv.pixelOffset = 0
	}
	if delta == 0 {
		return
	}
	pixels := t.ViewOffset()*ch - tv.pixelOffset - delta
	limit := t.ScrollbackLen() * ch
	if pixels <= 0 || pixels >= limit {
		tv.wheel = gesture.Wheel{}
	}
	pixels = min(limit, max(0, pixels))
	view := (pixels + ch - 1) / ch
	t.SetViewOffset(view)
	tv.pixelOffset = view*ch - pixels
}
