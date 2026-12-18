package term

import (
	"fmt"
	"strings"
	"unicode"
)

// Pos is an absolute position: Row counts from the oldest line ever kept.
type Pos struct {
	Row int64
	Col int
}

func (a Pos) Less(b Pos) bool { return a.Row < b.Row || (a.Row == b.Row && a.Col < b.Col) }

// Match is a search hit.
type Match struct {
	Row      int64
	Col, Len int
}

// --- all methods below require the caller to hold the lock ---

func (t *Terminal) Size() (cols, rows int) { return t.cols, t.rows }
func (t *Terminal) Cursor() (x, y int)     { return t.cx, t.cy }
func (t *Terminal) AltScreen() bool        { return t.alt }
func (t *Terminal) ScrollbackLen() int     { return len(t.sb) }
func (t *Terminal) ViewOffset() int        { return t.view }
func (t *Terminal) Version() uint64        { return t.ver }

// SetViewOffset scrolls the viewport n lines into history (0 = live).
func (t *Terminal) SetViewOffset(n int) {
	if t.alt {
		n = 0
	}
	t.view = max(0, min(n, len(t.sb)))
}

// FirstAbs is the absolute row of the oldest available line.
func (t *Terminal) FirstAbs() int64 { return t.sbBase }

// ScreenAbs is the absolute row of screen line 0.
func (t *Terminal) ScreenAbs() int64 { return t.sbBase + int64(len(t.sb)) }

// TopAbs is the absolute row shown at the top of the viewport.
func (t *Terminal) TopAbs() int64 { return t.ScreenAbs() - int64(t.view) }

// LastAbs is the absolute row of the last screen line.
func (t *Terminal) LastAbs() int64 { return t.ScreenAbs() + int64(t.rows) - 1 }

// LineAt returns the line at an absolute row or nil.
func (t *Terminal) LineAt(abs int64) *Line {
	i := abs - t.sbBase
	if i < 0 {
		return nil
	}
	if i < int64(len(t.sb)) {
		return t.sb[i]
	}
	i -= int64(len(t.sb))
	if i < int64(len(t.lines)) {
		return t.lines[i]
	}
	return nil
}

// ViewLine returns viewport row i.
func (t *Terminal) ViewLine(i int) *Line { return t.LineAt(t.TopAbs() + int64(i)) }

// ClearScrollbackLocked drops history.
func (t *Terminal) ClearScrollbackLocked() {
	t.sbBase += int64(len(t.sb))
	t.sb = nil
	t.view = 0
}

// ClearScreen erases scrollback and screen, keeping the cursor line at top.
func (t *Terminal) ClearScreen() {
	t.ClearScrollbackLocked()
	cur := t.lines[t.cy]
	for i := range t.lines {
		if i != t.cy {
			t.lines[i] = t.newLine()
		}
	}
	t.lines[0], t.lines[t.cy] = cur, t.lines[0]
	t.cy = 0
	t.touch(cur)
}

// lineText returns the text of a line and, for each rune, its column.
func lineText(l *Line) (string, []int) {
	var sb strings.Builder
	cols := make([]int, 0, len(l.Cells))
	for x, c := range l.Cells {
		if c.W == 0 {
			continue
		}
		r := c.R
		if r == 0 {
			r = ' '
		}
		sb.WriteRune(r)
		cols = append(cols, x)
		if s, ok := l.Comb[x]; ok {
			for _, cr := range s {
				sb.WriteRune(cr)
				cols = append(cols, x)
			}
		}
	}
	return sb.String(), cols
}

// LineString returns line text with trailing spaces trimmed.
func LineString(l *Line) string {
	s, _ := lineText(l)
	return strings.TrimRight(s, " ")
}

// Text returns the text between two positions (inclusive start, exclusive end col).
func (t *Terminal) Text(a, b Pos) string {
	if b.Less(a) {
		a, b = b, a
	}
	var out strings.Builder
	for r := a.Row; r <= b.Row; r++ {
		l := t.LineAt(r)
		if l == nil {
			continue
		}
		from, to := 0, len(l.Cells)
		if r == a.Row {
			from = a.Col
		}
		if r == b.Row {
			to = min(b.Col, len(l.Cells))
		}
		var sb strings.Builder
		for x := max(from, 0); x < to; x++ {
			c := l.Cells[x]
			if c.W == 0 {
				continue
			}
			if c.R == 0 {
				sb.WriteByte(' ')
			} else {
				sb.WriteRune(c.R)
			}
			sb.WriteString(l.Comb[x])
		}
		s := sb.String()
		if r != b.Row || !l.Wrapped {
			s = strings.TrimRight(s, " ")
		}
		out.WriteString(s)
		if r != b.Row && !l.Wrapped {
			out.WriteString("\r\n")
		}
	}
	return out.String()
}

// AllText returns all history + screen text.
func (t *Terminal) AllText() string {
	return t.Text(Pos{t.FirstAbs(), 0}, Pos{t.LastAbs(), t.cols})
}

// LastLines returns the last n non-empty-trailing lines of screen+history as text.
func (t *Terminal) LastLines(n int) string {
	last := t.ScreenAbs() + int64(t.cy)
	first := max(last-int64(n)+1, t.FirstAbs())
	return t.Text(Pos{first, 0}, Pos{last, t.cols})
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_-./~:@%+=?&#", r)
}

// WordAt returns word bounds around p (end exclusive).
func (t *Terminal) WordAt(p Pos) (Pos, Pos) {
	l := t.LineAt(p.Row)
	if l == nil || p.Col >= len(l.Cells) {
		return p, p
	}
	if !isWordRune(l.Cells[p.Col].R) {
		return p, Pos{p.Row, p.Col + 1}
	}
	s, e := p.Col, p.Col
	for s > 0 && (l.Cells[s-1].W == 0 || isWordRune(l.Cells[s-1].R)) {
		s--
	}
	for e < len(l.Cells) && (l.Cells[e].W == 0 || isWordRune(l.Cells[e].R)) {
		e++
	}
	return Pos{p.Row, s}, Pos{p.Row, e}
}

// LineBounds returns the logical (unwrapped) line around row.
func (t *Terminal) LineBounds(row int64) (Pos, Pos) {
	s, e := row, row
	for s > t.FirstAbs() {
		if pl := t.LineAt(s - 1); pl != nil && pl.Wrapped {
			s--
		} else {
			break
		}
	}
	for {
		l := t.LineAt(e)
		if l == nil || !l.Wrapped || e >= t.LastAbs() {
			break
		}
		e++
	}
	return Pos{s, 0}, Pos{e, t.cols}
}

// Find searches all lines case-insensitively.
func (t *Terminal) Find(q string) []Match {
	if q == "" {
		return nil
	}
	q = strings.ToLower(q)
	qr := []rune(q)
	var out []Match
	for r := t.FirstAbs(); r <= t.LastAbs(); r++ {
		l := t.LineAt(r)
		if l == nil {
			continue
		}
		s, cols := lineText(l)
		rs := []rune(strings.ToLower(s))
		if len(rs) != len(cols) {
			continue
		}
		for i := 0; i+len(qr) <= len(rs); i++ {
			ok := true
			for j := range qr {
				if rs[i+j] != qr[j] {
					ok = false
					break
				}
			}
			if ok {
				end := cols[i+len(qr)-1] + 1
				out = append(out, Match{Row: r, Col: cols[i], Len: end - cols[i]})
				i += len(qr) - 1
			}
		}
		if len(out) > 5000 {
			break
		}
	}
	return out
}

// URLAt finds an http(s) URL or OSC 8 link under p.
func (t *Terminal) URLAt(p Pos) string {
	l := t.LineAt(p.Row)
	if l == nil || p.Col < 0 || p.Col >= len(l.Cells) {
		return ""
	}
	if id := l.Cells[p.Col].Link; id != 0 {
		return t.LinkURI(id)
	}
	s, cols := lineText(l)
	rs := []rune(s)
	idx := -1
	for i, c := range cols {
		if c == p.Col {
			idx = i
			break
		}
	}
	if idx < 0 || len(rs) != len(cols) {
		return ""
	}
	start := idx
	for start > 0 && !unicode.IsSpace(rs[start-1]) && !strings.ContainsRune("\"'<>()[]{}", rs[start-1]) {
		start--
	}
	end := idx
	for end < len(rs) && !unicode.IsSpace(rs[end]) && !strings.ContainsRune("\"'<>[]{}", rs[end]) {
		end++
	}
	w := strings.TrimRight(string(rs[start:end]), ".,;:!?)")
	if i := strings.Index(w, "http://"); i >= 0 {
		return w[i:]
	}
	if i := strings.Index(w, "https://"); i >= 0 {
		return w[i:]
	}
	return ""
}

// MouseReport encodes a mouse event. button: 0 left,1 middle,2 right,3 release,64/65 wheel.
func (t *Terminal) MouseReport(button, col, row int, press, motion bool, mods int) []byte {
	b := button | mods
	if motion {
		b |= 32
	}
	if t.MouseSGR {
		c := 'M'
		if !press {
			c = 'm'
		}
		return []byte(fmt.Sprintf("\x1b[<%d;%d;%d%c", b, col+1, row+1, c))
	}
	if !press {
		b = 3 | mods
		if motion {
			b |= 32
		}
	}
	if col > 222 || row > 222 {
		return nil
	}
	return []byte{0x1b, '[', 'M', byte(32 + b), byte(33 + col), byte(33 + row)}
}
