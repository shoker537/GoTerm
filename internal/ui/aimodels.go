package ui

import (
	"GoTerm/internal/ai"
	"context"
	"encoding/json"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"
	"slices"
	"strings"
	"time"
)

type loginControls struct {
	action, back, next, mode, disconnect widget.Clickable
	pending                              bool
	message                              string
}

func (p *aiPanel) swapGPTChat() {
	if p.otherGPT == nil {
		p.otherGPT = &chat{}
		p.otherGPT.input.Submit = true
		p.otherGPT.list.Axis = layout.Vertical
		p.otherGPT.list.ScrollToEnd = true
	}
	p.chats[aiGPT], p.otherGPT = p.otherGPT, p.chats[aiGPT]
}
func (p *aiPanel) planChat() ai.Streamer {
	a := p.a
	st := a.st.Settings.AI
	return &ai.PlanChat{Session: ai.Session(string(st.PlanData)), Model: st.PlanModel, Save: func(s ai.PlanSession) {
		a.post(func() {
			if a.st.Settings.AI.PlanData == st.PlanData {
				a.st.Settings.AI.PlanData = storeSecret(s.Encode())
				a.save()
			}
		})
	}}
}
func (u *loginControls) auth(a *App, logout bool) {
	st := &a.st.Settings.AI
	if u.pending || a.ai.chats[aiGPT].busy {
		a.toast("Дождитесь завершения запроса")
		return
	}
	if st.PlanHost == "" {
		st.PlanHost = ai.NewHostID()
		a.save()
	}
	host := st.PlanHost
	prev := ai.Session(string(st.PlanData))
	u.pending = true
	u.message = "Завершаю сеанс…"
	if !logout {
		u.message = "Завершите вход в браузере…"
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		var session ai.PlanSession
		var err error
		if logout {
			err = prev.Revoke(ctx)
		} else {
			session, err = ai.SignIn(ctx, host, prev, openURL)
		}
		a.post(func() {
			u.pending = false
			u.message = ""
			if err != nil {
				u.message = err.Error()
				if session.Access == "" {
					return
				}
			}
			if logout {
				session.Registration = prev.Registration
				st.PlanModel = ""
			} else {
				if !st.UsePlan {
					a.ai.swapGPTChat()
				}
				st.UsePlan = true
				if !slices.Contains(session.Models, st.PlanModel) {
					st.PlanModel = ""
					if len(session.Models) > 0 {
						st.PlanModel = session.Models[0]
					}
				}
			}
			st.PlanData = storeSecret(session.Encode())
			a.save()
		})
	}()
}
func (u *loginControls) layout(gtx layout.Context, a *App) layout.Dimensions {
	st := &a.st.Settings.AI
	session := ai.Session(string(st.PlanData))
	connected := session.Access != ""
	locked := u.pending || a.ai.chats[aiGPT].busy
	if locked {
		gtx = gtx.Disabled()
	}
	for u.action.Clicked(gtx) {
		u.auth(a, false)
	}
	for u.disconnect.Clicked(gtx) {
		u.auth(a, true)
	}
	for u.mode.Clicked(gtx) {
		if connected || st.UsePlan {
			a.ai.swapGPTChat()
			st.UsePlan = !st.UsePlan
			a.save()
		}
	}
	for i, btn := range []*widget.Clickable{&u.back, &u.next} {
		for btn.Clicked(gtx) {
			if n := len(session.Models); n > 0 {
				idx := slices.Index(session.Models, st.PlanModel)
				st.PlanModel = session.Models[(idx+n+2*i-1)%n]
				a.save()
			}
		}
	}
	line := "Используется API-ключ"
	mode := "Использовать тариф"
	if st.UsePlan {
		line = "Лимиты ChatGPT · " + session.Email
		mode = "Выбрать API-ключ"
		if !connected {
			line = "Тариф ChatGPT · требуется вход"
		}
	}
	login := "Войти через ChatGPT"
	if connected {
		login = "Обновить вход"
	}
	button := func(b *widget.Clickable, name string, k int) layout.FlexChild {
		return layout.Rigid(func(g layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8, Bottom: 8}.Layout(g, func(g layout.Context) layout.Dimensions { return a.button(g, b, nil, name, k) })
		})
	}
	rows := []layout.FlexChild{layout.Rigid(label(a.th, 14, line, colText, font.SemiBold).Layout)}
	if u.message != "" {
		rows = append(rows, layout.Rigid(label(a.th, 13, u.message, colOrange, font.Normal).Layout))
	}
	rows = append(rows, button(&u.action, login, 1))
	if connected || st.UsePlan {
		rows = append(rows, button(&u.mode, mode, 0))
	}
	if connected {
		if st.UsePlan && len(session.Models) > 0 {
			rows = append(rows, layout.Rigid(func(g layout.Context) layout.Dimensions {
				return hrow(g, button(&u.back, "‹", 0), layout.Rigid(label(a.th, 14, st.PlanModel+"  ", colText, font.Normal).Layout), button(&u.next, "›", 0))
			}))
		}
		rows = append(rows, button(&u.disconnect, "Выйти из ChatGPT", 2))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

type enginePicker struct {
	engine, model, requested string
	requestID                int
	buttons                  [2]widget.Clickable
}

func (s *clawdState) readModel(e ai.ClawdEvent) {
	var info struct{ Engine, Model string }
	if json.Unmarshal(e.Raw, &info) != nil {
		return
	}
	if info.Engine == "" && info.Model != "" {
		if strings.HasPrefix(strings.ToLower(info.Model), "claude") {
			info.Engine = "claude"
		} else if strings.HasPrefix(strings.ToLower(info.Model), "gpt") || strings.Contains(strings.ToLower(info.Model), "codex") {
			info.Engine = "codex"
		}
	}
	if info.Engine != "" {
		if s.picker.requested != "" && s.picker.requested != info.Engine && e.T == "usage" {
			return
		}
		if s.picker.engine != info.Engine {
			s.picker.model = ""
		}
		s.picker.engine = info.Engine
		s.picker.requested = ""
	}
	if info.Model != "" {
		s.picker.model = info.Model
	}
}
func (s *clawdState) layoutPicker(gtx layout.Context) layout.Dimensions {
	a := s.p.a
	u := &s.picker
	if !s.online || s.chat().busy {
		gtx = gtx.Disabled()
	}
	var row []layout.FlexChild
	for i, id := range []string{"claude", "codex"} {
		b := &u.buttons[i]
		for b.Clicked(gtx) {
			if s.c != nil && s.c.Send(map[string]string{"t": "prefs", "engine": id}) {
				u.requested = id
				u.requestID++
				seq := u.requestID
				time.AfterFunc(8*time.Second, func() {
					a.post(func() {
						if u.requestID == seq && u.requested != "" {
							u.requested = ""
							a.toast("Clawd не подтвердил смену модели")
						}
					})
				})
				s.c.Send(map[string]string{"t": "usage"})
			} else {
				a.toast("Нет связи с Clawd")
			}
		}
		name := []string{"Claude", "Codex"}[i]
		k := 0
		if u.requested == id {
			name += "…"
		} else if u.engine == id {
			k = 1
		}
		row = append(row, layout.Rigid(func(g layout.Context) layout.Dimensions {
			return layout.Inset{Right: 6}.Layout(g, func(g layout.Context) layout.Dimensions { return a.button(g, b, nil, name, k) })
		}))
	}
	return layout.Inset{Left: 12, Top: 6, Bottom: 6}.Layout(gtx, func(g layout.Context) layout.Dimensions { return hrow(g, row...) })
}
