package term

import "unicode/utf8"

const (
	sGround = iota
	sEsc
	sEscInt
	sCSI
	sOSC
	sStr
)

type parser struct {
	state   int
	inter   []byte
	prefix  byte
	groups  [][]int
	cur     []int
	num     int
	hasNum  bool
	osc     []byte
	strEsc  bool
	utf8buf []byte
}

// Write feeds output from the program into the terminal.
func (t *Terminal) Write(data []byte) (int, error) {
	n := len(data)
	t.mu.Lock()
	if len(t.p.utf8buf) > 0 {
		data = append(t.p.utf8buf, data...)
		t.p.utf8buf = nil
	}
	for len(data) > 0 {
		b := data[0]
		if b < 0x80 {
			t.feed(rune(b))
			data = data[1:]
			continue
		}
		if !utf8.FullRune(data) {
			t.p.utf8buf = append([]byte(nil), data...)
			break
		}
		r, sz := utf8.DecodeRune(data)
		data = data[sz:]
		t.feed(r)
	}
	replies := t.replies
	t.replies = nil
	ev := t.events
	t.events = nil
	t.mu.Unlock()
	for _, r := range replies {
		if t.Reply != nil {
			t.Reply(r)
		}
	}
	for _, e := range ev {
		e()
	}
	if t.Changed != nil {
		t.Changed()
	}
	return n, nil
}

func (t *Terminal) reply(s string) { t.replies = append(t.replies, []byte(s)) }

func (t *Terminal) feed(r rune) {
	p := &t.p
	switch p.state {
	case sOSC:
		if r == 0x07 {
			p.state = sGround
			t.oscDispatch(string(p.osc))
			return
		}
		if p.strEsc {
			p.strEsc = false
			if r == '\\' {
				p.state = sGround
				t.oscDispatch(string(p.osc))
				return
			}
			p.state = sEsc
			p.inter = p.inter[:0]
			t.feed(r)
			return
		}
		switch r {
		case 0x1b:
			p.strEsc = true
		case 0x18, 0x1a:
			p.state = sGround
		default:
			if len(p.osc) < 8<<20 {
				p.osc = utf8.AppendRune(p.osc, r)
			}
		}
		return
	case sStr:
		if p.strEsc {
			p.strEsc = false
			if r == '\\' {
				p.state = sGround
			}
			return
		}
		switch r {
		case 0x1b:
			p.strEsc = true
		case 0x18, 0x1a, 0x07:
			p.state = sGround
		}
		return
	}
	if r == 0x1b {
		p.state = sEsc
		p.inter = p.inter[:0]
		return
	}
	if r < 0x20 {
		if r == 0x18 || r == 0x1a {
			p.state = sGround
			return
		}
		t.execute(r)
		return
	}
	switch p.state {
	case sGround:
		if r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return
		}
		t.print(r)
	case sEsc:
		switch {
		case r == '[':
			p.state = sCSI
			p.prefix = 0
			p.groups = nil
			p.cur = nil
			p.num, p.hasNum = 0, false
		case r == ']':
			p.state = sOSC
			p.osc = p.osc[:0]
			p.strEsc = false
		case r == 'P' || r == 'X' || r == '^' || r == '_':
			p.state = sStr
			p.strEsc = false
		case r >= 0x20 && r <= 0x2f:
			p.inter = append(p.inter, byte(r))
			p.state = sEscInt
		default:
			p.state = sGround
			t.escDispatch(r)
		}
	case sEscInt:
		if r >= 0x20 && r <= 0x2f {
			p.inter = append(p.inter, byte(r))
			return
		}
		p.state = sGround
		t.escDispatch(r)
	case sCSI:
		switch {
		case r >= '0' && r <= '9':
			if p.num < 100000 {
				p.num = p.num*10 + int(r-'0')
			}
			p.hasNum = true
		case r == ';':
			p.pushNum()
			p.pushGroup()
		case r == ':':
			p.pushNum()
		case r >= '<' && r <= '?':
			if len(p.groups) == 0 && len(p.cur) == 0 && !p.hasNum {
				p.prefix = byte(r)
			}
		case r >= 0x20 && r <= 0x2f:
			p.inter = append(p.inter, byte(r))
		case r >= 0x40 && r <= 0x7e:
			if p.hasNum || len(p.cur) > 0 || len(p.groups) > 0 {
				p.pushNum()
				p.pushGroup()
			}
			p.state = sGround
			t.csiDispatch(byte(r))
		default:
			p.state = sGround
		}
	}
}

func (p *parser) pushNum() {
	v := -1
	if p.hasNum {
		v = p.num
	}
	p.cur = append(p.cur, v)
	p.num, p.hasNum = 0, false
}

func (p *parser) pushGroup() {
	if len(p.groups) < 64 {
		p.groups = append(p.groups, p.cur)
	}
	p.cur = nil
}

// param returns parameter i or def when missing/default.
func (t *Terminal) param(i, def int) int {
	g := t.p.groups
	if i < len(g) && len(g[i]) > 0 && g[i][0] >= 0 {
		return g[i][0]
	}
	return def
}

// count returns parameter i treating 0 as 1.
func (t *Terminal) count(i int) int {
	v := t.param(i, 1)
	if v < 1 {
		v = 1
	}
	return v
}
