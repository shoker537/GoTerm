package ui

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"GoTerm/internal/ai"
	"GoTerm/internal/store"
)

type askCard struct {
	id       string
	qs       []ai.ClawdQuestion
	picked   []map[string]bool
	other    []widget.Editor
	opts     [][]widget.Clickable
	send     widget.Clickable
	skip     widget.Clickable
	done     bool
	doneText string
}

type clawdState struct {
	turn    *clawdTurn
	picker  enginePicker
	p       *aiPanel
	c       *ai.Clawd
	online  bool
	status  string
	started bool
	cur     *chatMsg

	login      *ai.ClawdLogin
	loginState string
	loginErr   string
	code       widget.Editor
	startBtn   widget.Clickable
	codeBtn    widget.Clickable
	linkBtn    widget.Clickable
	pollCancel context.CancelFunc
}

func (s *clawdState) init(p *aiPanel) {
	s.p = p
	s.code.SingleLine, s.code.Submit = true, true
	s.status = "не подключён"
	st := &p.a.st.Settings.AI
	if st.ClawdToken == "" {
		if au, _ := ai.ClawdExistingAuth(); au != nil {
			st.ClawdToken = store.Secret(au.Token)
			st.ClawdUser = userName(au.User)
		}
	}
	if st.ClawdToken != "" {
		s.ensure()
	}
}

func userName(u ai.ClawdUser) string {
	if u.Username != "" {
		return "@" + u.Username
	}
	return u.Name
}

func (s *clawdState) authed() bool { return s.p.a.st.Settings.AI.ClawdToken != "" }

func (s *clawdState) statusText() string {
	switch {
	case !s.authed():
		return "нужен вход"
	case s.online:
		if s.picker.model != "" {
			return s.picker.model
		}
		return "онлайн"
	}
	return s.status
}

func (s *clawdState) ensure() {
	if s.started || !s.authed() {
		return
	}
	s.started = true
	a := s.p.a
	st := a.st.Settings.AI
	s.c = &ai.Clawd{Token: string(st.ClawdToken), Yolo: st.ClawdYolo}
	s.c.OnStatus = func(v string) {
		a.post(func() {
			s.online = v == "online"
			if !s.online {
				s.cancelTurn()
				s.picker.engine = ""
				s.picker.model = ""
				s.picker.requested = ""
			}
			switch {
			case v == "connecting":
				s.status = "подключение…"
			case v == "denied":
				s.status = "ключ не принят"
				a.st.Settings.AI.ClawdToken = ""
				s.started = false
				a.save()
			case strings.HasPrefix(v, "offline"):
				s.status = "нет связи, переподключаюсь…"
			}
		})
	}
	s.c.OnEvent = func(e ai.ClawdEvent) { a.post(func() { s.onEvent(e) }) }
	s.c.Start()
}

func (s *clawdState) chat() *chat { return s.p.chats[aiClawd] }

func (s *clawdState) current() *chatMsg {
	if s.cur == nil {
		s.cur = &chatMsg{role: "assistant", streaming: true}
		c := s.chat()
		c.msgs = append(c.msgs, s.cur)
	}
	return s.cur
}

func (s *clawdState) finish() {
	if s.cur != nil {
		s.cur.streaming = false
		if strings.TrimSpace(s.cur.text) == "" && len(s.cur.plan) == 0 {
			c := s.chat()
			for i, m := range c.msgs {
				if m == s.cur {
					c.msgs = append(c.msgs[:i], c.msgs[i+1:]...)
					break
				}
			}
		}
	}
	s.cur = nil
	s.chat().busy = false
}

func (s *clawdState) onEvent(e ai.ClawdEvent) {
	c := s.chat()
	switch e.T {
	case "me", "prefs", "usage":
		s.readModel(e)
	case "history":
		s.cancelTurn()
		var items []ai.ClawdHistoryItem
		json.Unmarshal(e.Items, &items)
		c.msgs = nil
		for _, it := range items {
			role := "assistant"
			if it.Who == "me" {
				role = "user"
			}
			c.msgs = append(c.msgs, &chatMsg{role: role, text: it.Text, apiText: it.Text})
		}
		c.busy = e.Busy
		s.cur = nil
	case "state":
		if e.S == "thinking" {
			c.busy = true
			s.current()
		} else if e.S == "idle" {
			s.completeReply()
		}
	case "delta":
		s.current().text += e.Text
	case "delta_reset":
		s.current().text = ""
	case "step":
		m := s.current()
		m.steps = append(m.steps, e.Text)
	case "plan":
		var items []ai.ClawdPlanItem
		json.Unmarshal(e.Items, &items)
		s.current().plan = items
	case "reply":
		m := s.current()
		m.text = e.Text
		m.streaming = false
	case "done":
		s.completeReply()
	case "ask":
		card := &askCard{id: e.ID, qs: e.Questions}
		card.picked = make([]map[string]bool, len(e.Questions))
		card.other = make([]widget.Editor, len(e.Questions))
		card.opts = make([][]widget.Clickable, len(e.Questions))
		for i, q := range e.Questions {
			card.picked[i] = map[string]bool{}
			card.other[i].SingleLine = true
			card.opts[i] = make([]widget.Clickable, len(q.Options))
		}
		c.msgs = append(c.msgs, &chatMsg{role: "ask", ask: card})
		if !s.p.open {
			s.p.toggle(aiClawd)
		}
	case "ask_end":
		for _, m := range c.msgs {
			if m.ask != nil && m.ask.id == e.ID && !m.ask.done {
				m.ask.done, m.ask.doneText = true, "Вопрос снят"
			}
		}
	case "error":
		s.cancelTurn()
		s.finish()
		s.picker.requested = ""
		c.msgs = append(c.msgs, &chatMsg{role: "error", text: e.Text})
	}
}

func (s *clawdState) send(text string) {
	s.ensure()
	if s.c == nil || !s.c.SendText(text) {
		s.cancelTurn()
		c := s.chat()
		c.msgs = append(c.msgs, &chatMsg{role: "error", text: "Нет связи с Clawd — попробуйте чуть позже"})
		return
	}
	s.chat().busy = true
	s.current()
}

func (s *clawdState) stop() {
	s.cancelTurn()
	if s.c != nil {
		s.c.Send(map[string]any{"t": "stop"})
	}
}

func (s *clawdState) reset() {
	s.cancelTurn()
	if s.c != nil {
		s.c.Send(map[string]any{"t": "reset"})
	}
	s.cur = nil
}

// ---- aiPanel helpers used by settings ----

func (p *aiPanel) clawdAuthed() bool       { return p.cw.authed() }
func (p *aiPanel) clawdStatusText() string { return p.cw.statusText() }
func (p *aiPanel) clawdWho() string {
	if u := p.a.st.Settings.AI.ClawdUser; u != "" {
		return " как " + u
	}
	return ""
}
func (p *aiPanel) clawdLogout() {
	p.cw.cancelTurn()
	if p.cw.c != nil {
		p.cw.c.Stop()
	}
	p.cw.c, p.cw.started, p.cw.online = nil, false, false
	p.a.st.Settings.AI.ClawdToken, p.a.st.Settings.AI.ClawdUser = "", ""
	p.chats[aiClawd].msgs = nil
	p.a.save()
}
func (p *aiPanel) clawdRestart() {
	p.cw.cancelTurn()
	if p.cw.c != nil {
		p.cw.c.Stop()
	}
	p.cw.c, p.cw.started, p.cw.online = nil, false, false
	p.cw.ensure()
}

// ---- login ----

func (s *clawdState) startLogin() {
	a := s.p.a
	s.loginState, s.loginErr = "starting", ""
	go func() {
		l, err := ai.ClawdStartLogin(context.Background())
		a.post(func() {
			if err != nil {
				s.loginState, s.loginErr = "", "Связь с сервером нарушена, попробуйте чуть позже"
				return
			}
			s.login, s.loginState = l, "wait"
			openURL(l.Link())
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			s.pollCancel = cancel
			go s.poll(ctx, l)
		})
	}()
}

func (s *clawdState) poll(ctx context.Context, l *ai.ClawdLogin) {
	a := s.p.a
	for ctx.Err() == nil {
		time.Sleep(1500 * time.Millisecond)
		st, err := l.Poll(ctx)
		if err != nil {
			continue
		}
		switch st {
		case "sent":
			a.post(func() { s.loginState = "code"; a.w.Invalidate() })
			return
		case "denied":
			a.post(func() {
				s.loginState, s.loginErr = "", "Этот Telegram-аккаунт не в белом списке бота"
			})
			return
		case "expired":
			a.post(func() { s.loginState, s.loginErr = "", "Ссылка устарела, начните заново" })
			return
		}
	}
}

func (s *clawdState) submitCode() {
	a := s.p.a
	code := strings.TrimSpace(s.code.Text())
	if code == "" || s.login == nil {
		return
	}
	s.loginState = "checking"
	l := s.login
	go func() {
		au, err := l.Code(context.Background(), code)
		a.post(func() {
			if err != nil {
				s.loginState, s.loginErr = "code", "Код не подошёл: "+err.Error()
				return
			}
			st := &a.st.Settings.AI
			st.ClawdToken, st.ClawdUser = store.Secret(au.Token), userName(au.User)
			a.save()
			s.loginState, s.login = "", nil
			s.code.SetText("")
			s.ensure()
			a.toast("Clawd подключён" + p0(st.ClawdUser))
		})
	}()
}

func p0(u string) string {
	if u == "" {
		return ""
	}
	return ": " + u
}

func (s *clawdState) layoutLogin(gtx layout.Context) layout.Dimensions {
	a := s.p.a
	for s.startBtn.Clicked(gtx) {
		s.startLogin()
	}
	for s.linkBtn.Clicked(gtx) {
		if s.login != nil {
			openURL(s.login.Link())
		}
	}
	for s.codeBtn.Clicked(gtx) {
		s.submitCode()
	}
	for {
		e, ok := s.code.Update(gtx)
		if !ok {
			break
		}
		if _, ok := e.(widget.SubmitEvent); ok {
			s.submitCode()
		}
	}
	txt := func(t string, c colorNRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := label(a.th, 13, t, c, font.Normal)
			l.MaxLines = 0
			return layout.Inset{Bottom: 8}.Layout(gtx, l.Layout)
		})
	}
	return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		ch := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return crabIcon(gtx, 48, colOrange) }),
			layout.Rigid(layout.Spacer{Height: 14}.Layout),
			layout.Rigid(label(a.th, 17, "Войдите в Clawd", colText, font.SemiBold).Layout),
			layout.Rigid(layout.Spacer{Height: 8}.Layout),
		}
		switch s.loginState {
		case "", "starting":
			ch = append(ch, txt("Вход через Telegram: откроется бот, нажмите «Старт» и введите сюда код из чата.", colMuted),
				layout.Rigid(layout.Spacer{Height: 8}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					t := "Войти через Telegram"
					if s.loginState == "starting" {
						t = "Открываю…"
					}
					return a.button(gtx, &s.startBtn, nil, t, 1)
				}))
		case "wait":
			ch = append(ch, txt("Откройте бота в Telegram и нажмите «Старт». Жду подтверждения…", colMuted),
				layout.Rigid(typingDots),
				layout.Rigid(layout.Spacer{Height: 12}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.button(gtx, &s.linkBtn, nil, "Открыть бота ещё раз", 0)
				}))
		case "code", "checking":
			ch = append(ch, txt("Код отправлен в бота — введите его:", colMuted),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.field(gtx, &s.code, "Код из Telegram", icLock)
				}),
				layout.Rigid(layout.Spacer{Height: 12}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.button(gtx, &s.codeBtn, icCheck, "Подтвердить", 1)
				}))
		}
		if s.loginErr != "" {
			ch = append(ch, layout.Rigid(layout.Spacer{Height: 12}.Layout), txt(s.loginErr, rgb(0xF5A3A3)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
	})
}

// ---- ask card ----

func (s *clawdState) layoutAsk(gtx layout.Context, c *askCard) layout.Dimensions {
	a := s.p.a
	if !c.done {
		for qi, q := range c.qs {
			for oi := range c.opts[qi] {
				for c.opts[qi][oi].Clicked(gtx) {
					lbl := q.Options[oi].Label
					if q.Multi {
						c.picked[qi][lbl] = !c.picked[qi][lbl]
					} else {
						c.picked[qi] = map[string]bool{lbl: true}
						if len(c.qs) == 1 {
							s.answer(c)
						}
					}
				}
			}
		}
		for c.send.Clicked(gtx) {
			s.answer(c)
		}
		for c.skip.Clicked(gtx) {
			if s.c != nil {
				s.c.Skip(c.id)
			}
			c.done, c.doneText = true, "Пропущено"
		}
	}
	return card(gtx, rgb(0x17171A), 12, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			var ch []layout.FlexChild
			for qi, q := range c.qs {
				qi, q := qi, q
				ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := label(a.th, 14, q.Question, colText, font.Medium)
					l.MaxLines = 0
					return layout.Inset{Bottom: 8}.Layout(gtx, l.Layout)
				}))
				if c.done {
					continue
				}
				for oi, o := range q.Options {
					oi, o := oi, o
					ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						k := 0
						if c.picked[qi][o.Label] {
							k = 1
						}
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return a.button(gtx, &c.opts[qi][oi], nil, o.Label, k)
						})
					}))
				}
				ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.field(gtx, &c.other[qi], "Свой ответ", nil)
					})
				}))
			}
			if c.done {
				ch = append(ch, layout.Rigid(label(a.th, 12, c.doneText, colDim, font.Normal).Layout))
			} else {
				ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.button(gtx, &c.send, nil, "Ответить", 1) }),
						layout.Rigid(layout.Spacer{Width: 8}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.button(gtx, &c.skip, nil, "Пропустить", 0)
						}),
					)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
		})
	})
}

func (s *clawdState) answer(c *askCard) {
	var ans []ai.ClawdAnswer
	var summary []string
	for qi, q := range c.qs {
		an := ai.ClawdAnswer{Question: q.Question, Selected: []string{}}
		if t := strings.TrimSpace(c.other[qi].Text()); t != "" {
			an.Text = t
			summary = append(summary, t)
		} else {
			for _, o := range q.Options {
				if c.picked[qi][o.Label] {
					an.Selected = append(an.Selected, o.Label)
				}
			}
			summary = append(summary, strings.Join(an.Selected, ", "))
		}
		ans = append(ans, an)
	}
	if s.c != nil {
		s.c.Answer(c.id, ans)
	}
	c.done, c.doneText = true, "Ответ: "+strings.Join(summary, "; ")
}
