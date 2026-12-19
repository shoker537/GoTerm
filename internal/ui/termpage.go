package ui

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
)

func focusCmd(tag event.Tag) key.FocusCmd { return key.FocusCmd{Tag: tag} }

type searchBar struct {
	open               bool
	ed                 widget.Editor
	prev, next, closeC widget.Clickable
	appear             anim
	focusNext          bool
	lastQ              string
}

func (a *App) openSearch() {
	s := &a.search
	s.open = true
	s.ed.SingleLine, s.ed.Submit = true, true
	s.focusNext = true
	if a.active != nil {
		if sel := a.active.View.SelectedText(); sel != "" && len(sel) < 200 {
			s.ed.SetText(sel)
		}
	}
}

func (a *App) closeSearch() {
	a.search.open = false
	if a.active != nil {
		a.active.View.Matches = nil
		a.active.View.Focus()
	}
}

func (a *App) runSearch(t *Tab, dir int) {
	q := a.search.ed.Text()
	v := t.View
	if q != a.search.lastQ || dir == 0 {
		a.search.lastQ = q
		t.T.Lock()
		v.Matches = t.T.Find(q)
		t.T.Unlock()
		v.MatchIdx = len(v.Matches) - 1
	} else if len(v.Matches) > 0 {
		v.MatchIdx = (v.MatchIdx + dir + len(v.Matches)) % len(v.Matches)
	}
	if v.MatchIdx >= 0 && v.MatchIdx < len(v.Matches) {
		v.ScrollTo(v.Matches[v.MatchIdx].Row)
	}
}

func (a *App) layoutTerminal(gtx layout.Context, t *Tab) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			sz := gtx.Constraints.Max
			corner := clip.RRect{Rect: image.Rectangle{Max: sz}, NW: min(gtx.Dp(12), sz.X/2, sz.Y/2)}
			defer corner.Push(gtx.Ops).Pop()
			a.termOrigin = image.Pt(gtx.Dp(268)+gtx.Dp(1), gtx.Dp(57))
			dims := t.View.Layout(gtx)
			if t.state == tabConnecting || t.state == tabError || (t.Host != nil && gtx.Now.Sub(t.onlineAt).Seconds() < 0.7) {
				a.layoutConnAnim(gtx, t, sz)
			}
			if a.search.open {
				a.layoutSearch(gtx, t, sz)
			}
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.layoutStatus(gtx, t) }),
	)
}

func (a *App) layoutStatus(gtx layout.Context, t *Tab) layout.Dimensions {
	sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(28))
	gtx.Constraints = layout.Exact(sz)
	fillRect(gtx.Ops, image.Rectangle{Max: sz}, alpha(colTermBg, .55))
	c, r := t.View.GridSize()
	left := "Локальный · " + t.Title
	if t.Host != nil {
		left = "SSH · " + t.Host.Address()
	}
	state := map[tabState]string{tabConnecting: "подключение…", tabOnline: "подключено", tabClosed: "завершено", tabError: "ошибка"}[t.state]
	right := itoa(c) + "×" + itoa(r) + "  ·  UTF-8  ·  xterm-256color"
	return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return hrow(gtx,
			layout.Rigid(label(a.th, 12, left, colMuted, font.Normal).Layout),
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(label(a.th, 12, state, colDim, font.Normal).Layout),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(label(a.th, 12, right, colDim, font.Normal).Layout),
		)
	})
}

func (a *App) layoutSearch(gtx layout.Context, t *Tab, area image.Point) {
	s := &a.search
	if s.focusNext {
		s.focusNext = false
		gtx.Execute(focusCmd(&s.ed))
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &s.ed, Name: key.NameEscape}, key.Filter{Focus: &s.ed, Name: key.NameReturn, Optional: key.ModShift})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			switch e.Name {
			case key.NameEscape:
				a.closeSearch()
				return
			case key.NameReturn:
				if e.Modifiers.Contain(key.ModShift) {
					a.runSearch(t, 1)
				} else {
					a.runSearch(t, -1)
				}
			}
		}
	}
	for {
		e, ok := s.ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := e.(widget.ChangeEvent); ok {
			a.runSearch(t, 0)
		}
	}
	for s.prev.Clicked(gtx) {
		a.runSearch(t, -1)
	}
	for s.next.Clicked(gtx) {
		a.runSearch(t, 1)
	}
	for s.closeC.Clicked(gtx) {
		a.closeSearch()
		return
	}
	v := s.appear.to(gtx, 1, 16)
	w := gtx.Dp(400)
	m := op.Record(gtx.Ops)
	g2 := gtx
	g2.Constraints = layout.Exact(image.Pt(w, gtx.Dp(48)))
	layout.Inset{Left: 8, Right: 6}.Layout(g2, func(gtx layout.Context) layout.Dimensions {
		return hrow(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return a.field(gtx, &s.ed, "Найти в терминале", icSearch)
			}),
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				n := len(t.View.Matches)
				txt := "0/0"
				if n > 0 {
					txt = itoa(n-t.View.MatchIdx) + "/" + itoa(n)
				}
				return label(a.th, 12, txt, colMuted, font.Normal).Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.iconBtn(gtx, &s.prev, icUp, 16, colMuted) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.iconBtn(gtx, &s.next, icDown, 16, colMuted) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.iconBtn(gtx, &s.closeC, icClose, 16, colMuted) }),
		)
	})
	call := m.Stop()
	p := image.Pt(area.X-w-gtx.Dp(24), gtx.Dp(12)-int((1-easeOut(v))*float32(gtx.Dp(12))))
	st := op.Offset(p).Push(gtx.Ops)
	r := image.Rect(0, 0, w, gtx.Dp(48))
	shadow(gtx, r, gtx.Dp(10), v)
	fillRR(gtx.Ops, r, gtx.Dp(10), alpha(rgb(0x1A1A1D), v))
	cl := clip.Rect(r).Push(gtx.Ops)
	pointer.CursorDefault.Add(gtx.Ops)
	call.Add(gtx.Ops)
	cl.Pop()
	st.Pop()
}
