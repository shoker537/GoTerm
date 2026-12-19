package ui

import (
	"io"
	"os/exec"
	"strings"
	"time"
	"unicode"

	"gioui.org/f32"
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"

	"GoTerm/internal/term"
)

func openURL(u string) { exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start() }

func (tv *TermView) focus(gtx layout.Context) { gtx.Execute(key.FocusCmd{Tag: tv}) }

func (tv *TermView) input(b []byte) {
	if len(b) == 0 || tv.Send == nil {
		return
	}
	tv.T.Lock()
	tv.resetScroll()
	tv.T.SetViewOffset(0)
	tv.T.Unlock()
	tv.blinkStart = time.Now()
	tv.Send(b)
}

func (tv *TermView) paste(s string) {
	if s == "" {
		return
	}
	s = strings.ReplaceAll(s, "\r\n", "\r")
	s = strings.ReplaceAll(s, "\n", "\r")
	tv.T.Lock()
	bp := tv.T.BracketedPaste
	tv.T.Unlock()
	if bp {
		s = "\x1b[200~" + strings.ReplaceAll(s, "\x1b", "") + "\x1b[201~"
	}
	tv.input([]byte(s))
}

func (tv *TermView) doCopy(gtx layout.Context) {
	if s := tv.SelectedText(); s != "" {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
	}
}

// WriteClipboard is used for OSC 52.
func writeClipboard(gtx layout.Context, s string) {
	gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(s))})
}

// posAt converts a point to a cell boundary position (rounded) and the cell (floored).
func (tv *TermView) posAt(p f32.Point) (bound term.Pos, cell term.Pos, col, row int) {
	x := (p.X - float32(tv.pad)) / tv.cellW
	y := (p.Y - float32(tv.pad-tv.pixelOffset)) / tv.cellH
	row = int(y)
	if y < 0 {
		row = -1
	}
	col = max(0, min(int(x), tv.cols-1))
	bc := max(0, min(int(x+0.5), tv.cols))
	tv.T.Lock()
	top := tv.T.TopAbs()
	tv.T.Unlock()
	r := top + int64(row)
	return term.Pos{Row: r, Col: bc}, term.Pos{Row: r, Col: col}, col, max(0, min(row, tv.rows-1))
}

func keyMods(m key.Modifiers) int {
	v := 0
	if m.Contain(key.ModShift) {
		v |= term.ModShift
	}
	if m.Contain(key.ModAlt) {
		v |= term.ModAlt
	}
	if m.Contain(key.ModCtrl) {
		v |= term.ModCtrl
	}
	return v
}

func (tv *TermView) update(gtx layout.Context) {
	if tv.wantFocus {
		tv.wantFocus = false
		tv.focus(gtx)
	}
	if tv.pendingCopy {
		tv.pendingCopy = false
		tv.doCopy(gtx)
	}
	if tv.pendingPaste {
		tv.pendingPaste = false
		gtx.Execute(clipboard.ReadCmd{Tag: tv})
	}
	if tv.pendingText != "" {
		tv.paste(tv.pendingText)
		tv.pendingText = ""
	}
	mods := key.ModCtrl | key.ModShift | key.ModAlt | key.ModSuper
	for {
		ev, ok := gtx.Event(
			key.FocusFilter{Target: tv},
			key.Filter{Focus: tv, Optional: mods},
			key.Filter{Focus: tv, Name: key.NameTab, Optional: mods},
			pointer.Filter{Target: tv, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Scroll | pointer.Move,
				ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}},
			transfer.TargetFilter{Target: tv, Type: "application/text"},
		)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			tv.focused = e.Focus
			tv.blinkStart = gtx.Now
			tv.T.Lock()
			fe := tv.T.FocusEvents
			tv.T.Unlock()
			if fe && tv.Send != nil {
				if e.Focus {
					tv.Send([]byte("\x1b[I"))
				} else {
					tv.Send([]byte("\x1b[O"))
				}
			}
		case key.EditEvent:
			tv.input([]byte(e.Text))
			gtx.Execute(key.SnippetCmd{Tag: tv})
			gtx.Execute(key.SelectionCmd{Tag: tv})
		case key.Event:
			if e.State == key.Press {
				tv.onKey(gtx, e)
			}
		case pointer.Event:
			tv.onPointer(gtx, e)
		case transfer.DataEvent:
			rc := e.Open()
			b, _ := io.ReadAll(io.LimitReader(rc, 16<<20))
			rc.Close()
			tv.paste(string(b))
		}
	}
}

func (tv *TermView) shortcut(name string) {
	if tv.OnShortcut != nil {
		tv.OnShortcut(name)
	}
}

func (tv *TermView) scrollBy(lines int) {
	tv.T.Lock()
	tv.resetScroll()
	tv.T.SetViewOffset(tv.T.ViewOffset() + lines)
	tv.T.Unlock()
}

func (tv *TermView) onKey(gtx layout.Context, e key.Event) {
	ctrl := e.Modifiers.Contain(key.ModCtrl)
	shift := e.Modifiers.Contain(key.ModShift)
	alt := e.Modifiers.Contain(key.ModAlt)
	n := string(e.Name)
	// app shortcuts
	switch {
	case ctrl && shift && n == "C", ctrl && n == string(key.NameDeleteForward) && false:
		tv.doCopy(gtx)
		return
	case ctrl && !shift && !alt && n == "C" && tv.HasSelection():
		tv.doCopy(gtx)
		tv.ClearSelection()
		return
	case ctrl && !alt && n == "V", shift && !ctrl && n == "Insert":
		gtx.Execute(clipboard.ReadCmd{Tag: tv})
		return
	case ctrl && shift && (n == "F" || n == "T" || n == "W"):
		tv.shortcut("ctrl+shift+" + strings.ToLower(n))
		return
	case ctrl && e.Name == key.NameTab:
		if shift {
			tv.shortcut("prevtab")
		} else {
			tv.shortcut("nexttab")
		}
		return
	case ctrl && !shift && (n == "=" || n == "+"):
		tv.shortcut("zoomin")
		return
	case ctrl && !shift && n == "-":
		tv.shortcut("zoomout")
		return
	case ctrl && !shift && n == "0":
		tv.shortcut("zoomreset")
		return
	case shift && e.Name == key.NamePageUp:
		tv.scrollBy(tv.rows - 1)
		return
	case shift && e.Name == key.NamePageDown:
		tv.scrollBy(-(tv.rows - 1))
		return
	case ctrl && shift && e.Name == key.NameHome:
		tv.scrollBy(1 << 30)
		return
	case ctrl && shift && e.Name == key.NameEnd:
		tv.scrollBy(-(1 << 30))
		return
	}
	k, fn := term.KeyNone, 0
	switch e.Name {
	case key.NameUpArrow:
		k = term.KeyUp
	case key.NameDownArrow:
		k = term.KeyDown
	case key.NameLeftArrow:
		k = term.KeyLeft
	case key.NameRightArrow:
		k = term.KeyRight
	case key.NameHome:
		k = term.KeyHome
	case key.NameEnd:
		k = term.KeyEnd
	case key.NamePageUp:
		k = term.KeyPageUp
	case key.NamePageDown:
		k = term.KeyPageDown
	case key.NameDeleteForward:
		k = term.KeyDelete
	case key.NameDeleteBackward:
		k = term.KeyBackspace
	case key.NameReturn, key.NameEnter:
		k = term.KeyEnter
	case key.NameEscape:
		k = term.KeyEscape
	case key.NameTab:
		k = term.KeyTab
	case "Insert":
		k = term.KeyInsert
	default:
		if len(n) >= 2 && n[0] == 'F' && n[1] >= '1' && n[1] <= '9' {
			fn = 0
			for _, d := range n[1:] {
				fn = fn*10 + int(d-'0')
			}
			k = term.KeyF1
		}
	}
	if k != term.KeyNone {
		tv.T.Lock()
		app := tv.T.AppCursor
		tv.T.Unlock()
		tv.input(term.EncodeKey(k, fn, keyMods(e.Modifiers), app))
		return
	}
	if e.Name == key.NameSpace {
		if ctrl {
			tv.input([]byte{0})
		} else if alt {
			tv.input([]byte("\x1b "))
		}
		return
	}
	r := []rune(n)
	if len(r) != 1 || (ctrl && alt) {
		return // plain text arrives via EditEvent; Ctrl+Alt is AltGr
	}
	ch := r[0]
	if ctrl {
		if b, ok := term.CtrlChar(ch); ok {
			tv.input([]byte{b})
		}
		return
	}
	if alt {
		if !shift {
			ch = unicode.ToLower(ch)
		}
		tv.input([]byte("\x1b" + string(ch)))
	}
}

func (tv *TermView) onPointer(gtx layout.Context, e pointer.Event) {
	shift := e.Modifiers.Contain(key.ModShift)
	ctrl := e.Modifiers.Contain(key.ModCtrl)
	bound, cell, col, row := tv.posAt(e.Position)
	t := tv.T
	t.Lock()
	mouseMode, alt := t.MouseMode, t.AltScreen()
	t.Unlock()
	report := func(btn int, press, motion bool) {
		m := 0
		if shift {
			m |= 4
		}
		if e.Modifiers.Contain(key.ModAlt) {
			m |= 8
		}
		if ctrl {
			m |= 16
		}
		t.Lock()
		b := t.MouseReport(btn, col, row, press, motion, m)
		t.Unlock()
		if b != nil && tv.Send != nil {
			tv.Send(b)
		}
	}
	btnOf := func(b pointer.Buttons) int {
		switch {
		case b.Contain(pointer.ButtonSecondary):
			return 2
		case b.Contain(pointer.ButtonTertiary):
			return 1
		}
		return 0
	}
	switch e.Kind {
	case pointer.Press:
		tv.focus(gtx)
		if e.Buttons.Contain(pointer.ButtonSecondary) {
			if tv.OnMenu != nil {
				tv.OnMenu(e.Position.Round())
			}
			return
		}
		if mouseMode != 0 && !shift {
			report(btnOf(e.Buttons), true, false)
			return
		}
		if e.Buttons.Contain(pointer.ButtonTertiary) {
			gtx.Execute(clipboard.ReadCmd{Tag: tv})
			return
		}
		if ctrl {
			t.Lock()
			u := t.URLAt(cell)
			t.Unlock()
			if u != "" {
				openURL(u)
				return
			}
		}
		if gtx.Now.Sub(tv.lastClick) < 400*time.Millisecond && cell == tv.lastClickPos {
			tv.clicks++
		} else {
			tv.clicks = 1
		}
		tv.lastClick, tv.lastClickPos = gtx.Now, cell
		t.Lock()
		switch tv.clicks {
		case 1:
			tv.selA, tv.selB = bound, bound
		case 2:
			tv.selA, tv.selB = t.WordAt(cell)
		default:
			tv.selA, tv.selB = t.LineBounds(cell.Row)
		}
		t.Unlock()
		tv.selecting = true
	case pointer.Drag:
		if mouseMode >= 1002 && !shift && !tv.selecting {
			report(btnOf(e.Buttons), true, true)
			return
		}
		if tv.selecting && tv.clicks == 1 {
			tv.selB = bound
			if e.Position.Y < 0 {
				tv.scrollBy(1)
			} else if int(e.Position.Y) > tv.size.Y {
				tv.scrollBy(-1)
			}
		}
	case pointer.Move:
		if mouseMode == 1003 {
			report(3, true, true)
		}
	case pointer.Release:
		if tv.selecting {
			tv.selecting = false
			if tv.CopyOnSel && tv.HasSelection() {
				tv.doCopy(gtx)
			}
			return
		}
		if mouseMode != 0 && !shift {
			report(0, false, false)
		}
	case pointer.Scroll:
		if (mouseMode == 0 || shift) && !alt {
			tv.pixelAcc += e.Scroll.Y
			pixels := int(tv.pixelAcc)
			tv.pixelAcc -= float32(pixels)
			tv.wheel.Add(pixels)
			gtx.Execute(op.InvalidateCmd{})
			return
		}
		tv.scrollAcc += e.Scroll.Y / tv.cellH
		lines := int(tv.scrollAcc)
		if lines == 0 {
			return
		}
		tv.scrollAcc -= float32(lines)
		switch {
		case mouseMode != 0 && !shift:
			btn := 65
			if lines < 0 {
				btn = 64
			}
			for i := 0; i < min(abs(lines), 10); i++ {
				report(btn, true, false)
			}
		case alt:
			k := term.KeyDown
			if lines < 0 {
				k = term.KeyUp
			}
			t.Lock()
			app := t.AppCursor
			t.Unlock()
			for i := 0; i < min(abs(lines), 10); i++ {
				tv.Send(term.EncodeKey(k, 0, 0, app))
			}

		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
