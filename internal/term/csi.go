package term

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func (t *Terminal) escDispatch(r rune) {
	inter := string(t.p.inter)
	if inter != "" {
		switch inter[0] {
		case '(', ')':
			i := 0
			if inter[0] == ')' {
				i = 1
			}
			if r == '0' {
				t.charsets[i] = '0'
			} else {
				t.charsets[i] = 'B'
			}
		case '#':
			if r == '8' { // DECALN
				for _, l := range t.lines {
					for i := range l.Cells {
						l.Cells[i] = Cell{R: 'E', W: 1}
					}
					t.touch(l)
				}
			}
		}
		return
	}
	switch r {
	case '7':
		t.saveCursor()
	case '8':
		t.restoreCursor()
	case 'D':
		t.linefeed()
	case 'E':
		t.linefeed()
		t.cx = 0
	case 'H':
		t.tabs[t.cx] = true
	case 'M':
		t.reverseIndex()
	case 'c':
		sb, base, maxsb := t.sb, t.sbBase, t.MaxSB
		t.reset(t.cols, t.rows)
		t.sb, t.sbBase, t.MaxSB = sb, base, maxsb
	case '=':
		t.AppKeypad = true
	case '>':
		t.AppKeypad = false
	}
}

func (t *Terminal) csiDispatch(f byte) {
	pre := t.p.prefix
	inter := string(t.p.inter)
	if pre == '?' {
		switch {
		case f == 'h' || f == 'l':
			for i := range t.p.groups {
				t.setDecMode(t.param(i, 0), f == 'h')
			}
		case f == 'p' && inter == "$":
			m := t.param(0, 0)
			t.reply(fmt.Sprintf("\x1b[?%d;%d$y", m, t.decModeState(m)))
		case f == 'n' && t.param(0, 0) == 6:
			t.reply(fmt.Sprintf("\x1b[?%d;%dR", t.cy+1, t.cx+1))
		case f == 'u':
			t.reply("\x1b[?0u")
		}
		return
	}
	if pre == '>' {
		if f == 'c' {
			t.reply("\x1b[>41;380;0c")
		} else if f == 'q' {
			t.reply("\x1bP>|GoTerm 1.0\x1b\\")
		}
		return
	}
	if pre != 0 {
		return
	}
	if inter == " " && f == 'q' {
		t.CursorStyle = t.param(0, 0)
		return
	}
	if inter == "!" && f == 'p' {
		t.tmpl = Cell{W: 1}
		t.insert, t.origin, t.autowrap = false, false, true
		t.AppCursor, t.AppKeypad, t.CursorVisible = false, false, true
		t.top, t.bot = 0, t.rows-1
		t.charsets = [2]byte{'B', 'B'}
		return
	}
	if inter != "" {
		return
	}
	l := t.lines[t.cy]
	switch f {
	case '@':
		t.insertCells(l, t.cx, t.count(0))
	case 'A':
		y := t.cy - t.count(0)
		if t.cy >= t.top && y < t.top {
			y = t.top
		}
		t.cy, t.wrapNext = max(y, 0), false
	case 'B', 'e':
		y := t.cy + t.count(0)
		if t.cy <= t.bot && y > t.bot {
			y = t.bot
		}
		t.cy, t.wrapNext = min(y, t.rows-1), false
	case 'C', 'a':
		t.cx, t.wrapNext = min(t.cx+t.count(0), t.cols-1), false
	case 'D':
		t.cx, t.wrapNext = max(t.cx-t.count(0), 0), false
	case 'E':
		t.csiCursorLine(t.count(0))
	case 'F':
		t.csiCursorLine(-t.count(0))
	case 'G', '`':
		t.cx, t.wrapNext = max(0, min(t.count(0)-1, t.cols-1)), false
	case 'H', 'f':
		t.moveTo(t.count(1)-1, t.count(0)-1)
	case 'I':
		t.tabForward(t.count(0))
	case 'Z':
		t.tabBack(t.count(0))
	case 'J':
		switch t.param(0, 0) {
		case 0:
			t.eraseCells(l, t.cx, t.cols)
			for i := t.cy + 1; i < t.rows; i++ {
				t.eraseLine(i)
			}
		case 1:
			t.eraseCells(l, 0, t.cx+1)
			for i := 0; i < t.cy; i++ {
				t.eraseLine(i)
			}
		case 2:
			if !t.alt {
				// keep content: push non-empty screen to scrollback like modern terminals
				last := -1
				for i, ln := range t.lines {
					if !lineEmpty(ln) {
						last = i
					}
				}
				for i := 0; i <= last; i++ {
					cp := &Line{Cells: append([]Cell(nil), t.lines[i].Cells...), Wrapped: t.lines[i].Wrapped}
					t.touch(cp)
					t.pushScrollback(cp)
				}
			}
			for i := range t.lines {
				t.eraseLine(i)
			}
		case 3:
			t.ClearScrollbackLocked()
		}
	case 'K':
		switch t.param(0, 0) {
		case 0:
			t.eraseCells(l, t.cx, t.cols)
		case 1:
			t.eraseCells(l, 0, t.cx+1)
		case 2:
			t.eraseCells(l, 0, t.cols)
		}
	case 'L':
		if t.cy >= t.top && t.cy <= t.bot {
			top := t.top
			t.top = t.cy
			t.scrollDown(t.count(0))
			t.top = top
			t.cx = 0
		}
	case 'M':
		if t.cy >= t.top && t.cy <= t.bot {
			top := t.top
			t.top = t.cy
			saveAlt := t.alt
			t.alt = true // never push to scrollback from DL
			t.scrollUp(t.count(0))
			t.alt = saveAlt
			t.top = top
			t.cx = 0
		}
	case 'P':
		t.deleteCells(l, t.cx, t.count(0))
	case 'S':
		t.scrollUp(t.count(0))
	case 'T':
		t.scrollDown(t.count(0))
	case 'X':
		t.eraseCells(l, t.cx, t.cx+t.count(0))
	case 'b':
		if t.lastRune != 0 {
			for n := min(t.count(0), 65535); n > 0; n-- {
				t.print(t.lastRune)
			}
		}
	case 'c':
		t.reply("\x1b[?62;22c")
	case 'd':
		t.moveTo(t.cx, t.count(0)-1)
		if t.origin {
			t.cy = max(t.top, min(t.cy, t.bot))
		}
	case 'g':
		switch t.param(0, 0) {
		case 0:
			t.tabs[t.cx] = false
		case 3:
			for i := range t.tabs {
				t.tabs[i] = false
			}
		}
	case 'h', 'l':
		for i := range t.p.groups {
			switch t.param(i, 0) {
			case 4:
				t.insert = f == 'h'
			case 20:
				t.lnm = f == 'h'
			}
		}
	case 'm':
		t.sgr()
	case 'n':
		switch t.param(0, 0) {
		case 5:
			t.reply("\x1b[0n")
		case 6:
			y := t.cy
			if t.origin {
				y -= t.top
			}
			t.reply(fmt.Sprintf("\x1b[%d;%dR", y+1, t.cx+1))
		}
	case 'r':
		top, bot := t.count(0)-1, t.param(1, t.rows)-1
		if bot <= 0 || bot >= t.rows {
			bot = t.rows - 1
		}
		if top < bot {
			t.top, t.bot = top, bot
			t.moveTo(0, 0)
		}
	case 's':
		t.saveCursor()
	case 'u':
		t.restoreCursor()
	case 't':
		switch t.param(0, 0) {
		case 18:
			t.reply(fmt.Sprintf("\x1b[8;%d;%dt", t.rows, t.cols))
		case 22, 23:
		}
	}
}

func (t *Terminal) csiCursorLine(d int) {
	y := t.cy + d
	if d < 0 && t.cy >= t.top && y < t.top {
		y = t.top
	}
	if d > 0 && t.cy <= t.bot && y > t.bot {
		y = t.bot
	}
	t.cy = max(0, min(y, t.rows-1))
	t.cx, t.wrapNext = 0, false
}

func (t *Terminal) setDecMode(m int, on bool) {
	switch m {
	case 1:
		t.AppCursor = on
	case 6:
		t.origin = on
		t.moveTo(0, 0)
	case 7:
		t.autowrap = on
	case 25:
		t.CursorVisible = on
	case 47, 1047:
		t.setAlt(on, m == 1047)
	case 1048:
		if on {
			t.saveCursor()
		} else {
			t.restoreCursor()
		}
	case 1049:
		if on {
			t.saveCursor()
			t.setAlt(true, true)
			t.saveCursor()
		} else {
			t.setAlt(false, false)
			t.restoreCursor()
		}
	case 9, 1000, 1002, 1003:
		if on {
			t.MouseMode = m
		} else {
			t.MouseMode = 0
		}
	case 1004:
		t.FocusEvents = on
	case 1006:
		t.MouseSGR = on
	case 2004:
		t.BracketedPaste = on
	case 2026:
		t.SyncOutput = on
	}
}

func (t *Terminal) decModeState(m int) int {
	b := func(v bool) int {
		if v {
			return 1
		}
		return 2
	}
	switch m {
	case 1:
		return b(t.AppCursor)
	case 6:
		return b(t.origin)
	case 7:
		return b(t.autowrap)
	case 25:
		return b(t.CursorVisible)
	case 1049, 47, 1047:
		return b(t.alt)
	case 1000, 1002, 1003:
		return b(t.MouseMode == m)
	case 1004:
		return b(t.FocusEvents)
	case 1006:
		return b(t.MouseSGR)
	case 2004:
		return b(t.BracketedPaste)
	case 2026:
		return b(t.SyncOutput)
	}
	return 0
}

func (t *Terminal) sgr() {
	g := t.p.groups
	if len(g) == 0 {
		t.tmpl = Cell{W: 1, Link: t.tmpl.Link}
		return
	}
	for i := 0; i < len(g); i++ {
		grp := g[i]
		v := 0
		if len(grp) > 0 && grp[0] > 0 {
			v = grp[0]
		}
		c := &t.tmpl
		switch {
		case v == 0:
			*c = Cell{W: 1, Link: c.Link}
		case v == 1:
			c.Attr |= AttrBold
		case v == 2:
			c.Attr |= AttrDim
		case v == 3:
			c.Attr |= AttrItalic
		case v == 4:
			c.Attr &^= AttrUnderline | AttrDoubleUnderline | AttrCurlyUnderline
			style := 1
			if len(grp) > 1 {
				style = grp[1]
			}
			switch style {
			case 0:
			case 2:
				c.Attr |= AttrDoubleUnderline
			case 3:
				c.Attr |= AttrCurlyUnderline
			default:
				c.Attr |= AttrUnderline
			}
		case v == 5 || v == 6:
			c.Attr |= AttrBlink
		case v == 7:
			c.Attr |= AttrReverse
		case v == 8:
			c.Attr |= AttrHidden
		case v == 9:
			c.Attr |= AttrStrike
		case v == 21:
			c.Attr |= AttrDoubleUnderline
		case v == 22:
			c.Attr &^= AttrBold | AttrDim
		case v == 23:
			c.Attr &^= AttrItalic
		case v == 24:
			c.Attr &^= AttrUnderline | AttrDoubleUnderline | AttrCurlyUnderline
		case v == 25:
			c.Attr &^= AttrBlink
		case v == 27:
			c.Attr &^= AttrReverse
		case v == 28:
			c.Attr &^= AttrHidden
		case v == 29:
			c.Attr &^= AttrStrike
		case v >= 30 && v <= 37:
			c.Fg = PaletteColor(uint8(v - 30))
		case v == 38, v == 48, v == 58:
			col, used := t.extColor(g, i)
			i += used
			if v == 38 {
				c.Fg = col
			} else if v == 48 {
				c.Bg = col
			}
		case v == 39:
			c.Fg = ColorDefault
		case v >= 40 && v <= 47:
			c.Bg = PaletteColor(uint8(v - 40))
		case v == 49:
			c.Bg = ColorDefault
		case v == 53:
			c.Attr |= AttrOverline
		case v == 55:
			c.Attr &^= AttrOverline
		case v >= 90 && v <= 97:
			c.Fg = PaletteColor(uint8(v - 90 + 8))
		case v >= 100 && v <= 107:
			c.Bg = PaletteColor(uint8(v - 100 + 8))
		}
	}
}

// extColor parses 38/48 color forms; returns the color and extra groups consumed.
func (t *Terminal) extColor(g [][]int, i int) (Color, int) {
	grp := g[i]
	clamp := func(v int) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}
	if len(grp) > 1 { // colon form
		switch grp[1] {
		case 5:
			if len(grp) > 2 {
				return PaletteColor(clamp(grp[2])), 0
			}
		case 2:
			v := grp[2:]
			if len(v) >= 4 {
				v = v[1:]
			}
			if len(v) >= 3 {
				return RGBColor(clamp(v[0]), clamp(v[1]), clamp(v[2])), 0
			}
		}
		return ColorDefault, 0
	}
	get := func(k int) int {
		if i+k < len(g) && len(g[i+k]) > 0 {
			return g[i+k][0]
		}
		return 0
	}
	switch get(1) {
	case 5:
		return PaletteColor(clamp(get(2))), 2
	case 2:
		return RGBColor(clamp(get(2)), clamp(get(3)), clamp(get(4))), 4
	}
	return ColorDefault, 1
}

func (t *Terminal) oscDispatch(s string) {
	cmd, arg, _ := strings.Cut(s, ";")
	switch cmd {
	case "0", "2":
		t.Title = arg
		if t.OnTitle != nil {
			f, title := t.OnTitle, arg
			t.events = append(t.events, func() { f(title) })
		}
	case "7":
		if u, err := url.Parse(arg); err == nil {
			t.Cwd = u.Path
		}
	case "8":
		_, uri, _ := strings.Cut(arg, ";")
		if uri == "" {
			t.tmpl.Link = 0
			return
		}
		if t.lnk == nil {
			t.lnk = map[string]uint16{}
		}
		id, ok := t.lnk[uri]
		if !ok && len(t.links) < 65000 {
			t.links = append(t.links, uri)
			id = uint16(len(t.links))
			t.lnk[uri] = id
		}
		t.tmpl.Link = id
	case "10", "11", "12":
		if arg == "?" {
			col := map[string]string{"10": "dede/dede/e3e3", "11": "1414/1414/1616", "12": "eded/eded/eded"}[cmd]
			t.reply("\x1b]" + cmd + ";rgb:" + col + "\x1b\\")
		}
	case "52":
		_, data, _ := strings.Cut(arg, ";")
		if data == "?" || t.OnClipboard == nil {
			return
		}
		if b, err := base64.StdEncoding.DecodeString(data); err == nil {
			f, txt := t.OnClipboard, string(b)
			t.events = append(t.events, func() { f(txt) })
		}
	}
}

// LinkURI returns the hyperlink URI for an OSC 8 id. Caller holds lock.
func (t *Terminal) LinkURI(id uint16) string {
	if id == 0 || int(id) > len(t.links) {
		return ""
	}
	return t.links[id-1]
}

var _ = strconv.Itoa
