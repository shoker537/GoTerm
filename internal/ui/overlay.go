package ui

import (
	"image"
	"math"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"GoTerm/internal/sess"
)

func sin(x float32) float64 { return math.Sin(float64(x)) }

func localShells() [][2]string { return sess.LocalShells() }

// ---- context menu ----

type menuItem struct {
	ic       *widget.Icon
	text     string
	hint     string
	disabled bool
	sep      bool
	action   func()
	clk      widget.Clickable
}

type ctxMenu struct {
	pos       image.Point
	items     []*menuItem
	progress  float32
	lastFrame time.Time
	closing   bool
	bg        widget.Clickable
}

func (a *App) showMenu(p image.Point, items []*menuItem) {
	m := &ctxMenu{pos: p, items: items}
	a.menu = m
}

func (m *ctxMenu) advance(now time.Time) float32 {
	if !m.lastFrame.IsZero() {
		dt := max(now.Sub(m.lastFrame), 0)
		if m.closing {
			m.progress -= float32(dt) / float32(140*time.Millisecond)
		} else {
			m.progress += float32(dt) / float32(180*time.Millisecond)
		}
		m.progress = clamp01(m.progress)
	}
	m.lastFrame = now
	t := m.progress
	return t * t * (3 - 2*t)
}

func (m *ctxMenu) layout(gtx layout.Context, a *App) {
	v := m.advance(gtx.Now)
	for !m.closing && m.bg.Clicked(gtx) {
		m.closing = true
	}
	for _, it := range m.items {
		for !m.closing && it.clk.Clicked(gtx) {
			if !it.disabled && it.action != nil {
				defer it.action()
			}
			m.closing = true
		}
	}
	if m.closing && m.progress == 0 {
		a.menu = nil
		return
	}
	if m.closing || m.progress < 1 {
		gtx.Execute(op.InvalidateCmd{})
	}
	// full-screen catcher
	m.bg.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	mc := op.Record(gtx.Ops)
	gtx2 := gtx
	gtx2.Constraints = layout.Constraints{Min: image.Pt(gtx.Dp(230), 0), Max: image.Pt(gtx.Dp(300), gtx.Constraints.Max.Y)}
	dims := layout.UniformInset(6).Layout(gtx2, func(gtx layout.Context) layout.Dimensions {
		var ch []layout.FlexChild
		for _, it := range m.items {
			it := it
			if it.sep {
				ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, divider)
				}))
				continue
			}
			ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.menuRow(gtx, it) }))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
	})
	call := mc.Stop()
	p := m.pos
	max := gtx.Constraints.Max
	if p.X+dims.Size.X > max.X {
		p.X = max.X - dims.Size.X - gtx.Dp(8)
	}
	if p.Y+dims.Size.Y > max.Y {
		p.Y = max.Y - dims.Size.Y - gtx.Dp(8)
	}
	// Translate the entire menu by whole pixels without rescaling its icons.
	p.Y += int(math.Round(float64(1-v) * float64(min(gtx.Dp(8), max.Y-p.Y-dims.Size.Y))))
	defer op.Offset(p).Push(gtx.Ops).Pop()
	if v < 1 {
		defer paint.PushOpacity(gtx.Ops, v).Pop()
	}
	r := image.Rectangle{Max: dims.Size}
	shadow(gtx, r, gtx.Dp(10), 1)
	fillRR(gtx.Ops, r, gtx.Dp(10), colMain)
	cl := clip.UniformRRect(r, gtx.Dp(10)).Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	call.Add(gtx.Ops)
	pass.Pop()
	cl.Pop()
}

func shadow(gtx layout.Context, r image.Rectangle, rad int, v float32) {
	for i := 1; i <= 4; i++ {
		d := gtx.Dp(unit.Dp(i * 3))
		fillRR(gtx.Ops, r.Inset(-d).Add(image.Pt(0, d/2)), rad+d, alpha(rgb(0x000000), 0.08*v))
	}
}

func (a *App) menuRow(gtx layout.Context, it *menuItem) layout.Dimensions {
	return it.clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(&it.clk).to(gtx, b2f(it.clk.Hovered() && !it.disabled), 25)
		sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(34))
		fillRR(gtx.Ops, image.Rectangle{Max: sz}, gtx.Dp(6), alpha(colCardHi, h))
		if !it.disabled {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		gtx.Constraints = layout.Exact(sz)
		tc := mix(rgb(0xC8C8CE), colText, h)
		if it.disabled {
			tc = colDim
		}
		return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return hrow(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if it.ic == nil {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(16), 0)}
					}
					return icon(gtx, it.ic, 16, tc)
				}),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Flexed(1, label(a.th, 13, it.text, tc, font.Normal).Layout),
				layout.Rigid(label(a.th, 12, it.hint, colDim, font.Normal).Layout),
			)
		})
	})
}

// ---- modal dialogs ----

type modal interface {
	title() string
	body(gtx layout.Context, a *App) layout.Dimensions
	// done reports whether the modal wants to close.
	done() bool
	cancel()
}

type modalHost struct {
	appear  anim
	bg      widget.Clickable
	current modal
}

var mh modalHost

func (a *App) openModal(m modal) {
	if a.modal != nil {
		a.modal.cancel()
	}
	a.modal = m
	mh.current = m
	mh.appear.from(0)
}

func (a *App) layoutModal(gtx layout.Context) {
	m := a.modal
	if m.done() {
		a.modal = nil
		if a.active != nil && a.page == pageTerminal {
			a.active.View.Focus()
		}
		return
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			m.cancel()
		}
	}
	v := mh.appear.to(gtx, 1, 14)
	fillRect(gtx.Ops, image.Rectangle{Max: gtx.Constraints.Max}, alpha(rgb(0x000000), 0.55*v))
	mh.bg.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Max} })
	w := min(gtx.Dp(460), gtx.Constraints.Max.X-gtx.Dp(40))
	c := op.Record(gtx.Ops)
	g2 := gtx
	g2.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y-gtx.Dp(40))}
	dims := layout.UniformInset(24).Layout(g2, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(label(a.th, 18, m.title(), colText, font.SemiBold).Layout),
			layout.Rigid(layout.Spacer{Height: 16}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return m.body(gtx, a) }),
		)
	})
	call := c.Stop()
	ev := easeOut(v)
	p := image.Pt((gtx.Constraints.Max.X-dims.Size.X)/2, (gtx.Constraints.Max.Y-dims.Size.Y)/2+int((1-ev)*float32(gtx.Dp(16))))
	st := op.Offset(p).Push(gtx.Ops)
	r := image.Rectangle{Max: dims.Size}
	shadow(gtx, r, gtx.Dp(14), v)
	fillRR(gtx.Ops, r, gtx.Dp(14), alpha(colMain, v))
	call.Add(gtx.Ops)
	st.Pop()
}

// promptModal asks for a secret or a yes/no answer.
type promptResult struct {
	text string
	ok   bool
}

type promptModal struct {
	t, msg   string
	secret   bool
	ed       widget.Editor
	okC, noC widget.Clickable
	ch       chan promptResult
	finished bool
	focused  bool
}

func (a *App) openPrompt(title, msg string, secret bool, ch chan promptResult) {
	p := &promptModal{t: title, msg: msg, secret: secret, ch: ch}
	p.ed.SingleLine, p.ed.Submit = true, true
	if secret && title != "Имя пользователя" {
		p.ed.Mask = '•'
	}
	a.openModal(p)
}

func (p *promptModal) title() string { return p.t }
func (p *promptModal) done() bool    { return p.finished }
func (p *promptModal) finish(r promptResult) {
	if !p.finished {
		p.finished = true
		p.ch <- r
	}
}
func (p *promptModal) cancel() { p.finish(promptResult{}) }

func (p *promptModal) body(gtx layout.Context, a *App) layout.Dimensions {
	if !p.focused && p.secret {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.ed})
	}
	for {
		e, ok := p.ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := e.(widget.SubmitEvent); ok {
			p.finish(promptResult{p.ed.Text(), true})
		}
	}
	for p.okC.Clicked(gtx) {
		p.finish(promptResult{p.ed.Text(), true})
	}
	for p.noC.Clicked(gtx) {
		p.finish(promptResult{})
	}
	okText := "Продолжить"
	if !p.secret {
		okText = "Да, продолжить"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := label(a.th, 14, p.msg, colMuted, font.Normal)
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: 14}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !p.secret {
				return layout.Dimensions{}
			}
			return a.field(gtx, &p.ed, "", icLock)
		}),
		layout.Rigid(layout.Spacer{Height: 18}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.button(gtx, &p.noC, nil, "Отмена", 0) }),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					k := 1
					if !p.secret {
						k = 2
					}
					return a.button(gtx, &p.okC, nil, okText, k)
				}),
			)
		}),
	)
}

// ---- toast ----

func (a *App) layoutToast(gtx layout.Context) {
	if a.toastText == "" {
		return
	}
	el := gtx.Now.Sub(a.toastAt)
	if el > 3*time.Second {
		a.toastText = ""
		return
	}
	v := clamp01(float32(el.Seconds()) * 5)
	if el > 2600*time.Millisecond {
		v = clamp01(float32((3*time.Second - el).Seconds()) * 2.5)
	}
	gtx.Execute(op.InvalidateCmd{})
	gtx.Constraints.Min = image.Point{}
	c := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 10, Bottom: 10, Left: 16, Right: 16}.Layout(gtx, label(a.th, 13, a.toastText, colText, font.Medium).Layout)
	call := c.Stop()
	p := image.Pt((gtx.Constraints.Max.X-dims.Size.X)/2, gtx.Constraints.Max.Y-dims.Size.Y-gtx.Dp(24)+int((1-easeOut(v))*float32(gtx.Dp(20))))
	st := op.Offset(p).Push(gtx.Ops)
	r := image.Rectangle{Max: dims.Size}
	shadow(gtx, r, gtx.Dp(10), v)
	fillRR(gtx.Ops, r, gtx.Dp(10), alpha(rgb(0x333336), v))
	call.Add(gtx.Ops)
	st.Pop()
}
