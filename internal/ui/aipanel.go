package ui

import (
	"context"
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"GoTerm/internal/ai"
)

const (
	aiClaude = iota
	aiGPT
	aiClawd
)

var aiNames = []string{"Claude", "ChatGPT", "Clawd"}

type chatMsg struct {
	role      string // user | assistant | error | ask
	text      string
	apiText   string
	ctxLines  int
	streaming bool
	steps     []string
	plan      []ai.ClawdPlanItem
	ask       *askCard
	segs      []*segment
	parsedLen int
}

type chat struct {
	msgs      []*chatMsg
	busy      bool
	cancel    context.CancelFunc
	input     widget.Editor
	send      widget.Clickable
	attach    widget.Clickable
	attachCtx bool
	list      widget.List
	focus     bool
}

type aiPanel struct {
	a       *App
	cur     int
	open    bool
	width   anim
	sl      slide
	chats   [3]*chat
	rail    [3]widget.Clickable
	railSet widget.Clickable
	collap  widget.Clickable
	newChat widget.Clickable
	cw      clawdState
}

func newAIPanel(a *App) *aiPanel {
	p := &aiPanel{a: a, cur: aiClawd}
	for i := range p.chats {
		c := &chat{}
		c.input.Submit = true
		c.list.Axis = layout.Vertical
		c.list.ScrollToEnd = true
		p.chats[i] = c
	}
	p.width.from(0)
	p.cw.init(p)
	return p
}

func (p *aiPanel) toggle(i int) {
	if p.open && p.cur == i {
		p.open = false
		return
	}
	p.open, p.cur = true, i
	p.chats[i].focus = true
	if i == aiClawd {
		p.cw.ensure()
	}
}

func (p *aiPanel) terminalContext() (string, int) {
	t := p.a.active
	if t == nil {
		return "", 0
	}
	t.T.Lock()
	s := t.T.LastLines(80)
	t.T.Unlock()
	s = strings.TrimSpace(s)
	return s, strings.Count(s, "\n") + 1
}

// askAbout prefills the input with a selection.
func (p *aiPanel) askAbout(sel string) {
	if !p.open {
		p.toggle(p.cur)
	}
	c := p.chats[p.cur]
	c.input.SetText("Объясни:\n```\n" + strings.TrimSpace(sel) + "\n```\n")
	c.input.SetCaret(c.input.Len(), c.input.Len())
	c.focus = true
}

func (p *aiPanel) explainOutput(t *Tab) {
	if !p.open {
		p.toggle(p.cur)
	}
	c := p.chats[p.cur]
	c.attachCtx = true
	p.submit(c, "Объясни, что происходит в терминале, и подскажи, что делать дальше.")
}

func (p *aiPanel) submit(c *chat, text string) {
	text = strings.TrimSpace(text)
	if text == "" || c.busy {
		return
	}
	m := &chatMsg{role: "user", text: text, apiText: text}
	if c.attachCtx {
		if ctxText, n := p.terminalContext(); ctxText != "" {
			m.apiText = text + "\n\nВывод терминала (последние строки):\n```\n" + ctxText + "\n```"
			m.ctxLines = n
		}
	}
	c.msgs = append(c.msgs, m)
	c.input.SetText("")
	if p.cur == aiClawd {
		p.cw.send(m.apiText)
		return
	}
	var s ai.Streamer
	st := p.a.st.Settings.AI
	if p.cur == aiClaude {
		s = &ai.Claude{URL: st.ClaudeURL, Key: string(st.ClaudeKey), Model: st.ClaudeModel}
	} else {
		s = &ai.OpenAI{URL: st.OpenAIURL, Key: string(st.OpenAIKey), Model: st.OpenAIModel}
	}
	var hist []ai.Msg
	for _, x := range c.msgs {
		switch x.role {
		case "user":
			hist = append(hist, ai.Msg{Role: "user", Text: x.apiText})
		case "assistant":
			hist = append(hist, ai.Msg{Role: "assistant", Text: x.text})
		}
	}
	reply := &chatMsg{role: "assistant", streaming: true}
	c.msgs = append(c.msgs, reply)
	c.busy = true
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	a := p.a
	go func() {
		err := s.Stream(ctx, hist, func(d string) { a.post(func() { reply.text += d }) })
		a.post(func() {
			reply.streaming = false
			c.busy = false
			if err != nil && ctx.Err() == nil {
				if reply.text == "" {
					reply.role = "error"
				}
				reply.text += "\n" + err.Error()
			}
		})
	}()
}

func (p *aiPanel) stop(c *chat) {
	if p.cur == aiClawd {
		p.cw.stop()
		return
	}
	if c.cancel != nil {
		c.cancel()
	}
}

// ---- right icon rail ----

func (p *aiPanel) layoutRail(gtx layout.Context) layout.Dimensions {
	a := p.a
	for i := range p.rail {
		for p.rail[i].Clicked(gtx) {
			p.toggle(i)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	for p.railSet.Clicked(gtx) {
		a.page = pageSettings
	}
	w := gtx.Dp(56)
	sz := image.Pt(w, gtx.Constraints.Max.Y)
	gtx.Constraints = layout.Exact(sz)
	fillRect(gtx.Ops, image.Rectangle{Max: sz}, colSidebar)
	fillRect(gtx.Ops, image.Rect(0, 0, gtx.Dp(1), sz.Y), colBorder)
	y := gtx.Dp(12)
	for i := range p.rail {
		st := op.Offset(image.Pt(gtx.Dp(8), y)).Push(gtx.Ops)
		p.railBtn(gtx, i)
		st.Pop()
		y += gtx.Dp(48)
	}
	st := op.Offset(image.Pt(gtx.Dp(8), sz.Y-gtx.Dp(52))).Push(gtx.Ops)
	p.railButton(gtx, &p.railSet, false, colMuted, "Настройки", func(gtx layout.Context, c colorNRGBA) { icon(gtx, icSettings, 22, c) })
	st.Pop()
	return layout.Dimensions{Size: sz}
}

func (p *aiPanel) railBtn(gtx layout.Context, i int) {
	cols := []colorNRGBA{colClaude, colGPT, colOrange}
	active := p.open && p.cur == i
	p.railButton(gtx, &p.rail[i], active, cols[i], aiNames[i], func(gtx layout.Context, c colorNRGBA) {
		switch i {
		case aiClaude:
			drawClaude(gtx, 22, c)
		case aiGPT:
			drawGPT(gtx, 22, c)
		default:
			crabIcon(gtx, 22, c)
		}
	})
	if i == aiClawd && p.cw.online {
		fillCircle(gtx.Ops, float32(gtx.Dp(34)), float32(gtx.Dp(6)), float32(gtx.Dp(3.5)), colGreen)
	}
}

func (p *aiPanel) railButton(gtx layout.Context, clk *widget.Clickable, active bool, col colorNRGBA, tip string, draw func(layout.Context, colorNRGBA)) {
	a := p.a
	s := gtx.Dp(40)
	gtx.Constraints = layout.Exact(image.Pt(s, s))
	clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(clk).to(gtx, b2f(clk.Hovered()), 18)
		act := a.hov(hk{clk}).to(gtx, b2f(active), 14)
		r := image.Rect(0, 0, s, s)
		fillRR(gtx.Ops, r, gtx.Dp(10), alpha(colCard, max(h, act)))
		if act > 0.01 {
			strokeRR(gtx.Ops, r, gtx.Dp(10), float32(gtx.Dp(1)), alpha(colBorder, act))
			fillRR(gtx.Ops, image.Rect(-gtx.Dp(8), gtx.Dp(10), -gtx.Dp(5), s-gtx.Dp(10)), gtx.Dp(2), alpha(col, act))
		}
		pointer.CursorPointer.Add(gtx.Ops)
		c := mix(mix(colMuted, col, 0.55), col, max(h, act))
		st := op.Offset(image.Pt(gtx.Dp(9), gtx.Dp(9))).Push(gtx.Ops)
		draw(gtx, c)
		st.Pop()
		if h > 0.05 { // tooltip to the left
			m := op.Record(gtx.Ops)
			g2 := gtx
			g2.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(200), gtx.Dp(40))}
			d := layout.Inset{Top: 6, Bottom: 6, Left: 10, Right: 10}.Layout(g2, label(a.th, 12, tip, alpha(colText, h), font.Medium).Layout)
			call := m.Stop()
			st := op.Offset(image.Pt(-d.Size.X-gtx.Dp(14)+int((1-h)*6), (s-d.Size.Y)/2)).Push(gtx.Ops)
			fillRR(gtx.Ops, image.Rectangle{Max: d.Size}, gtx.Dp(6), alpha(rgb(0x26262A), h))
			call.Add(gtx.Ops)
			st.Pop()
		}
		return layout.Dimensions{Size: r.Max}
	})
}

// ---- sliding panel ----

func (p *aiPanel) layoutPanel(gtx layout.Context) layout.Dimensions {
	a := p.a
	full := gtx.Dp(400)
	v := p.sl.value(gtx, b2f(p.open), 280)
	w := int(float32(full) * v)
	if w < 1 {
		return layout.Dimensions{}
	}
	for p.collap.Clicked(gtx) {
		p.open = false
	}
	c := p.chats[p.cur]
	for p.newChat.Clicked(gtx) {
		p.stop(c)
		c.msgs = nil
		if p.cur == aiClawd {
			p.cw.reset()
		}
	}
	sz := image.Pt(w, gtx.Constraints.Max.Y)
	defer clip.Rect{Max: sz}.Push(gtx.Ops).Pop()
	fillRect(gtx.Ops, image.Rectangle{Max: sz}, rgb(0x111113))
	fillRect(gtx.Ops, image.Rect(0, 0, gtx.Dp(1), sz.Y), colBorder)
	gtx.Constraints = layout.Exact(image.Pt(full, sz.Y))
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			h := gtx.Dp(56)
			gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
			return layout.Inset{Left: 18, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return hrow(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch p.cur {
						case aiClaude:
							return drawClaude(gtx, 20, colClaude)
						case aiGPT:
							return drawGPT(gtx, 20, colGPT)
						}
						return crabIcon(gtx, 20, colOrange)
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Rigid(label(a.th, 16, aiNames[p.cur], colText, font.SemiBold).Layout),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						return label(a.th, 12, p.subtitle(), colDim, font.Normal).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.iconBtn(gtx, &p.newChat, icNewChat, 18, colMuted) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.iconBtn(gtx, &p.collap, icPanel, 18, colMuted) }),
				)
			})
		}),
		layout.Rigid(divider),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if p.cur == aiClawd && !p.cw.authed() {
				return p.cw.layoutLogin(gtx)
			}
			if p.cur != aiClawd && p.keyMissing() {
				return p.layoutNoKey(gtx)
			}
			return p.layoutMessages(gtx, c)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutInput(gtx, c) }),
	)
	return layout.Dimensions{Size: sz}
}

func (p *aiPanel) subtitle() string {
	st := p.a.st.Settings.AI
	switch p.cur {
	case aiClaude:
		return st.ClaudeModel
	case aiGPT:
		return st.OpenAIModel
	}
	return p.cw.statusText()
}

func (p *aiPanel) keyMissing() bool {
	st := p.a.st.Settings.AI
	if p.cur == aiClaude {
		return st.ClaudeKey == ""
	}
	return st.OpenAIKey == ""
}

var noKeyBtn widget.Clickable

func (p *aiPanel) layoutNoKey(gtx layout.Context) layout.Dimensions {
	a := p.a
	for noKeyBtn.Clicked(gtx) {
		a.page = pageSettings
	}
	return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(label(a.th, 16, "Нужен API-ключ", colText, font.SemiBold).Layout),
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := label(a.th, 13, "Укажите URL и ключ "+aiNames[p.cur]+" в настройках — ключ хранится зашифрованным.", colMuted, font.Normal)
				l.MaxLines = 0
				return l.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: 16}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.button(gtx, &noKeyBtn, icSettings, "Открыть настройки", 1) }),
		)
	})
}

func (p *aiPanel) layoutInput(gtx layout.Context, c *chat) layout.Dimensions {
	a := p.a
	if c.focus {
		c.focus = false
		gtx.Execute(key.FocusCmd{Tag: &c.input})
	}
	for {
		e, ok := c.input.Update(gtx)
		if !ok {
			break
		}
		if _, ok := e.(widget.SubmitEvent); ok {
			p.submit(c, c.input.Text())
		}
	}
	for c.send.Clicked(gtx) {
		if c.busy {
			p.stop(c)
		} else {
			p.submit(c, c.input.Text())
		}
	}
	for c.attach.Clicked(gtx) {
		c.attachCtx = !c.attachCtx
	}
	return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return card(gtx, rgb(0x18181B), 12, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						gtx.Constraints.Max.Y = gtx.Dp(160)
						e := materialEditor(a, &c.input, "Спросите "+aiNames[p.cur]+"…")
						return layout.Inset{Left: 4, Right: 4, Top: 2, Bottom: 8}.Layout(gtx, e.Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return hrow(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.chip(gtx, c) }),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								ic := icSend
								if c.busy {
									ic = icStop
								}
								return p.sendBtn(gtx, &c.send, ic)
							}),
						)
					}),
				)
			})
		})
	})
}

func (p *aiPanel) chip(gtx layout.Context, c *chat) layout.Dimensions {
	a := p.a
	return c.attach.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(&c.attach).to(gtx, b2f(c.attach.Hovered()), 18)
		on := c.attachCtx
		m := op.Record(gtx.Ops)
		col := mix(colMuted, colText, h)
		if on {
			col = rgb(0x8AB4FF)
		}
		d := layout.Inset{Top: 5, Bottom: 5, Left: 8, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return hrow(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return icon(gtx, icAttach, 14, col) }),
				layout.Rigid(layout.Spacer{Width: 4}.Layout),
				layout.Rigid(label(a.th, 12, "Вывод терминала", col, font.Normal).Layout),
			)
		})
		call := m.Stop()
		bg := alpha(colCardHi, h)
		if on {
			bg = alpha(colBlue, 0.22)
		}
		fillRR(gtx.Ops, image.Rectangle{Max: d.Size}, d.Size.Y/2, bg)
		pointer.CursorPointer.Add(gtx.Ops)
		call.Add(gtx.Ops)
		return d
	})
}

func (p *aiPanel) sendBtn(gtx layout.Context, clk *widget.Clickable, ic iconT) layout.Dimensions {
	a := p.a
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(clk).to(gtx, b2f(clk.Hovered()), 18)
		s := gtx.Dp(32)
		fillRR(gtx.Ops, image.Rect(0, 0, s, s), gtx.Dp(8), mix(rgb(0xE6E6EA), rgb(0xFFFFFF), h))
		pointer.CursorPointer.Add(gtx.Ops)
		st := op.Offset(image.Pt(gtx.Dp(8), gtx.Dp(8))).Push(gtx.Ops)
		icon(gtx, ic, 16, rgb(0x111113))
		st.Pop()
		return layout.Dimensions{Size: image.Pt(s, s)}
	})
}

var _ = unit.Dp(0)
