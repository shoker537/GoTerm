package term

import "sync"

type savedCursor struct {
	x, y     int
	tmpl     Cell
	origin   bool
	charsets [2]byte
	gl       int
	wrapNext bool
}

// Terminal is the emulator state. Methods that do not lock document it;
// UI code must call Lock/Unlock around reads.
type Terminal struct {
	mu sync.Mutex
	p  parser

	cols, rows int
	lines      []*Line
	mainLines  []*Line
	alt        bool
	sb         []*Line
	sbBase     int64
	MaxSB      int
	view       int

	cx, cy   int
	wrapNext bool
	tmpl     Cell
	top, bot int
	saved    [2]savedCursor
	tabs     []bool

	autowrap, origin, insert, lnm bool
	AppCursor, AppKeypad          bool
	BracketedPaste, FocusEvents   bool
	MouseMode                     int
	MouseSGR                      bool
	CursorVisible                 bool
	CursorStyle                   int
	SyncOutput                    bool
	charsets                      [2]byte
	gl                            int
	lastRune                      rune

	Title string
	Cwd   string
	links []string
	lnk   map[string]uint16

	ver     uint64
	replies [][]byte
	events  []func()

	Reply       func([]byte)
	OnTitle     func(string)
	OnClipboard func(string)
	OnBell      func()
	Changed     func()
}

// New creates a terminal of the given size.
func New(cols, rows int) *Terminal {
	t := &Terminal{MaxSB: 10000}
	t.reset(cols, rows)
	return t
}

func (t *Terminal) reset(cols, rows int) {
	if cols < 2 {
		cols = 2
	}
	if rows < 1 {
		rows = 1
	}
	t.cols, t.rows = cols, rows
	t.alt = false
	t.mainLines = nil
	t.tmpl = Cell{W: 1}
	t.lines = make([]*Line, rows)
	for i := range t.lines {
		t.lines[i] = t.newLine()
	}
	t.cx, t.cy, t.wrapNext = 0, 0, false
	t.top, t.bot = 0, rows-1
	t.autowrap, t.origin, t.insert, t.lnm = true, false, false, false
	t.AppCursor, t.AppKeypad, t.BracketedPaste, t.FocusEvents = false, false, false, false
	t.MouseMode, t.MouseSGR = 0, false
	t.CursorVisible, t.CursorStyle = true, 0
	t.charsets = [2]byte{'B', 'B'}
	t.gl = 0
	t.resetTabs()
}

func (t *Terminal) resetTabs() {
	t.tabs = make([]bool, t.cols)
	for i := 8; i < t.cols; i += 8 {
		t.tabs[i] = true
	}
}

func (t *Terminal) Lock()   { t.mu.Lock() }
func (t *Terminal) Unlock() { t.mu.Unlock() }

func (t *Terminal) touch(l *Line) {
	t.ver++
	l.Ver = t.ver
}

func (t *Terminal) blank() Cell { return Cell{W: 1, Bg: t.tmpl.Bg} }

func (t *Terminal) newLine() *Line {
	l := &Line{Cells: make([]Cell, t.cols)}
	b := t.blank()
	for i := range l.Cells {
		l.Cells[i] = b
	}
	t.touch(l)
	return l
}

// ---- printing & controls ----

func (t *Terminal) execute(r rune) {
	switch r {
	case 0x07:
		if t.OnBell != nil {
			t.events = append(t.events, t.OnBell)
		}
	case 0x08:
		if t.cx > 0 {
			if t.wrapNext {
				t.wrapNext = false
			} else {
				t.cx--
			}
		}
	case 0x09:
		t.tabForward(1)
	case 0x0a, 0x0b, 0x0c:
		t.linefeed()
		if t.lnm {
			t.cx = 0
		}
	case 0x0d:
		t.cx = 0
		t.wrapNext = false
	case 0x0e:
		t.gl = 1
	case 0x0f:
		t.gl = 0
	}
}

func (t *Terminal) print(r rune) {
	if t.charsets[t.gl] == '0' {
		if m, ok := decGraphics[r]; ok {
			r = m
		}
	}
	w := RuneWidth(r)
	if w == 0 {
		x := t.cx
		if !t.wrapNext {
			x--
		}
		if x >= 0 {
			l := t.lines[t.cy]
			if x > 0 && l.Cells[x].W == 0 {
				x--
			}
			if l.Comb == nil {
				l.Comb = map[int]string{}
			}
			if len(l.Comb[x]) < 32 {
				l.Comb[x] += string(r)
			}
			t.touch(l)
		}
		return
	}
	if t.wrapNext && t.autowrap {
		t.lines[t.cy].Wrapped = true
		t.cx = 0
		t.linefeed()
	}
	t.wrapNext = false
	if w == 2 && t.cx >= t.cols-1 {
		if t.autowrap {
			l := t.lines[t.cy]
			l.Cells[t.cx] = t.blank()
			l.Wrapped = true
			t.touch(l)
			t.cx = 0
			t.linefeed()
		} else {
			t.cx = t.cols - 2
		}
	}
	l := t.lines[t.cy]
	if t.insert {
		t.insertCells(l, t.cx, w)
	}
	t.clearWide(l, t.cx)
	if w == 2 {
		t.clearWide(l, t.cx+1)
	}
	c := t.tmpl
	c.R = r
	c.W = uint8(w)
	l.Cells[t.cx] = c
	if l.Comb != nil {
		delete(l.Comb, t.cx)
	}
	if w == 2 {
		c2 := t.tmpl
		c2.R = 0
		c2.W = 0
		l.Cells[t.cx+1] = c2
	}
	t.touch(l)
	t.lastRune = r
	t.cx += w
	if t.cx >= t.cols {
		t.cx = t.cols - 1
		t.wrapNext = true
	}
}

// clearWide fixes up a wide-char pair broken by overwriting cell x.
func (t *Terminal) clearWide(l *Line, x int) {
	if x < 0 || x >= len(l.Cells) {
		return
	}
	c := l.Cells[x]
	if c.W == 0 && x > 0 {
		l.Cells[x-1] = Cell{W: 1, Bg: l.Cells[x-1].Bg}
	} else if c.W == 2 && x+1 < len(l.Cells) {
		l.Cells[x+1] = Cell{W: 1, Bg: l.Cells[x+1].Bg}
	}
}

func (t *Terminal) linefeed() {
	t.wrapNext = false
	if t.cy == t.bot {
		t.scrollUp(1)
	} else if t.cy < t.rows-1 {
		t.cy++
	}
}

func (t *Terminal) reverseIndex() {
	t.wrapNext = false
	if t.cy == t.top {
		t.scrollDown(1)
	} else if t.cy > 0 {
		t.cy--
	}
}

func (t *Terminal) scrollUp(n int) {
	if n > t.bot-t.top+1 {
		n = t.bot - t.top + 1
	}
	for i := 0; i < n; i++ {
		gone := t.lines[t.top]
		copy(t.lines[t.top:t.bot], t.lines[t.top+1:t.bot+1])
		t.lines[t.bot] = t.newLine()
		if !t.alt && t.top == 0 {
			t.pushScrollback(gone)
		}
	}
}

func (t *Terminal) pushScrollback(l *Line) {
	t.sb = append(t.sb, l)
	if t.view > 0 {
		t.view++
	}
	if max := t.MaxSB; max > 0 && len(t.sb) > max+512 {
		drop := len(t.sb) - max
		n := copy(t.sb, t.sb[drop:])
		for i := n; i < len(t.sb); i++ {
			t.sb[i] = nil
		}
		t.sb = t.sb[:n]
		t.sbBase += int64(drop)
	}
	if t.view > len(t.sb) {
		t.view = len(t.sb)
	}
}

func (t *Terminal) scrollDown(n int) {
	if n > t.bot-t.top+1 {
		n = t.bot - t.top + 1
	}
	for i := 0; i < n; i++ {
		copy(t.lines[t.top+1:t.bot+1], t.lines[t.top:t.bot])
		t.lines[t.top] = t.newLine()
	}
}

func (t *Terminal) insertCells(l *Line, x, n int) {
	if x >= t.cols {
		return
	}
	if n > t.cols-x {
		n = t.cols - x
	}
	copy(l.Cells[x+n:], l.Cells[x:t.cols-n])
	for i := x; i < x+n; i++ {
		l.Cells[i] = t.blank()
	}
	l.Comb = nil
	t.touch(l)
}

func (t *Terminal) deleteCells(l *Line, x, n int) {
	if x >= t.cols {
		return
	}
	if n > t.cols-x {
		n = t.cols - x
	}
	copy(l.Cells[x:], l.Cells[x+n:])
	for i := t.cols - n; i < t.cols; i++ {
		l.Cells[i] = t.blank()
	}
	l.Comb = nil
	t.touch(l)
}

func (t *Terminal) eraseCells(l *Line, from, to int) {
	if from < 0 {
		from = 0
	}
	if to > len(l.Cells) {
		to = len(l.Cells)
	}
	t.clearWide(l, from)
	t.clearWide(l, to-1)
	b := t.blank()
	for i := from; i < to; i++ {
		l.Cells[i] = b
		if l.Comb != nil {
			delete(l.Comb, i)
		}
	}
	t.touch(l)
}

func (t *Terminal) eraseLine(i int) {
	l := t.lines[i]
	t.eraseCells(l, 0, t.cols)
	l.Wrapped = false
}

func (t *Terminal) tabForward(n int) {
	for ; n > 0; n-- {
		x := t.cx + 1
		for x < t.cols-1 && !t.tabs[x] {
			x++
		}
		if x > t.cols-1 {
			x = t.cols - 1
		}
		t.cx = x
	}
	t.wrapNext = false
}

func (t *Terminal) tabBack(n int) {
	for ; n > 0; n-- {
		x := t.cx - 1
		for x > 0 && !t.tabs[x] {
			x--
		}
		if x < 0 {
			x = 0
		}
		t.cx = x
	}
	t.wrapNext = false
}

func (t *Terminal) moveTo(x, y int) {
	minY, maxY := 0, t.rows-1
	if t.origin {
		y += t.top
		minY, maxY = t.top, t.bot
	}
	if x < 0 {
		x = 0
	}
	if x > t.cols-1 {
		x = t.cols - 1
	}
	if y < minY {
		y = minY
	}
	if y > maxY {
		y = maxY
	}
	t.cx, t.cy, t.wrapNext = x, y, false
}

func (t *Terminal) saveCursor() {
	i := 0
	if t.alt {
		i = 1
	}
	t.saved[i] = savedCursor{t.cx, t.cy, t.tmpl, t.origin, t.charsets, t.gl, t.wrapNext}
}

func (t *Terminal) restoreCursor() {
	i := 0
	if t.alt {
		i = 1
	}
	s := t.saved[i]
	if s.tmpl.W == 0 {
		s.tmpl.W = 1
		s.charsets = [2]byte{'B', 'B'}
	}
	t.tmpl, t.origin, t.charsets, t.gl = s.tmpl, s.origin, s.charsets, s.gl
	t.cx, t.cy = min(s.x, t.cols-1), min(s.y, t.rows-1)
	t.wrapNext = s.wrapNext
}

func (t *Terminal) setAlt(on, clear bool) {
	if on == t.alt {
		if on && clear {
			for i := range t.lines {
				t.eraseLine(i)
			}
		}
		return
	}
	if on {
		t.mainLines = t.lines
		t.lines = make([]*Line, t.rows)
		for i := range t.lines {
			t.lines[i] = t.newLine()
		}
		t.alt = true
		t.view = 0
	} else {
		t.lines = t.mainLines
		t.mainLines = nil
		t.alt = false
		for _, l := range t.lines {
			t.touch(l)
		}
	}
}

// Resize changes the grid size. Locks internally.
func (t *Terminal) Resize(cols, rows int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if cols < 2 {
		cols = 2
	}
	if rows < 1 {
		rows = 1
	}
	if cols == t.cols && rows == t.rows {
		return
	}
	t.resizeScreen(&t.lines, cols, rows, !t.alt)
	if t.mainLines != nil {
		cy := t.cy
		t.resizeScreen(&t.mainLines, cols, rows, true)
		t.cy = cy
	}
	t.cols, t.rows = cols, rows
	t.top, t.bot = 0, rows-1
	t.cx = min(t.cx, cols-1)
	t.cy = max(0, min(t.cy, rows-1))
	t.wrapNext = false
	t.resetTabs()
	if t.view > len(t.sb) {
		t.view = len(t.sb)
	}
}

func (t *Terminal) resizeScreen(lp *[]*Line, cols, rows int, main bool) {
	lines := *lp
	for _, l := range lines {
		if len(l.Cells) != cols {
			nc := make([]Cell, cols)
			copy(nc, l.Cells)
			for i := len(l.Cells); i < cols; i++ {
				nc[i] = Cell{W: 1}
			}
			if cols < len(l.Cells) && nc[cols-1].W == 2 {
				nc[cols-1] = Cell{W: 1}
			}
			l.Cells = nc
			t.touch(l)
		}
	}
	if d := len(lines) - rows; d > 0 {
		// drop empty lines below the cursor first
		for d > 0 && len(lines)-1 > t.cy && lineEmpty(lines[len(lines)-1]) {
			lines = lines[:len(lines)-1]
			d--
		}
		for d > 0 {
			if main {
				t.pushScrollback(lines[0])
			}
			lines = lines[1:]
			t.cy--
			d--
		}
		if len(lines) > rows {
			lines = lines[:rows]
		}
	} else if d < 0 {
		need := -d
		saveCols := t.cols
		t.cols = cols
		if main {
			for need > 0 && len(t.sb) > 0 {
				l := t.sb[len(t.sb)-1]
				t.sb = t.sb[:len(t.sb)-1]
				if len(l.Cells) != cols {
					nc := make([]Cell, cols)
					copy(nc, l.Cells)
					for i := len(l.Cells); i < cols; i++ {
						nc[i] = Cell{W: 1}
					}
					l.Cells = nc
				}
				t.touch(l)
				lines = append([]*Line{l}, lines...)
				t.cy++
				need--
			}
		}
		for ; need > 0; need-- {
			lines = append(lines, t.newLine())
		}
		t.cols = saveCols
	}
	*lp = lines
}

func lineEmpty(l *Line) bool {
	for _, c := range l.Cells {
		if (c.R != 0 && c.R != ' ') || c.Bg != 0 {
			return false
		}
	}
	return true
}
