package ui

import (
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type settingsPage struct {
	init                                   bool
	list                                   widget.List
	fontSize, scrollback                   widget.Editor
	claudeURL, claudeKey, claudeModel      widget.Editor
	openaiURL, openaiKey, openaiModel      widget.Editor
	families                               [3]widget.Clickable
	cursors                                [3]widget.Clickable
	blink, copySel, yolo                   widget.Bool
	saveC, clawdLogout, clawdLogin         widget.Clickable
}

var fontFamilies = []string{"Consolas", "Cascadia Mono", "Go Mono"}
var cursorNames = []string{"Блок", "Черта", "Подчёркивание"}

func (p *settingsPage) load(a *App) {
	s := a.st.Settings
	p.list.Axis = layout.Vertical
	for _, e := range []*widget.Editor{&p.fontSize, &p.scrollback, &p.claudeURL, &p.claudeKey, &p.claudeModel, &p.openaiURL, &p.openaiKey, &p.openaiModel} {
		e.SingleLine = true
	}
	p.claudeKey.Mask, p.openaiKey.Mask = '•', '•'
	p.fontSize.SetText(strconv.Itoa(int(s.FontSize)))
	p.scrollback.SetText(strconv.Itoa(s.Scrollback))
	p.claudeURL.SetText(s.AI.ClaudeURL)
	p.claudeKey.SetText(string(s.AI.ClaudeKey))
	p.claudeModel.SetText(s.AI.ClaudeModel)
	p.openaiURL.SetText(s.AI.OpenAIURL)
	p.openaiKey.SetText(string(s.AI.OpenAIKey))
	p.openaiModel.SetText(s.AI.OpenAIModel)
	p.blink.Value, p.copySel.Value, p.yolo.Value = s.CursorBlink, s.CopyOnSelect, s.AI.ClawdYolo
	p.init = true
}

func (p *settingsPage) apply(a *App) {
	s := &a.st.Settings
	if v, err := strconv.Atoi(strings.TrimSpace(p.fontSize.Text())); err == nil && v >= 8 && v <= 40 {
		s.FontSize = float32(v)
	}
	if v, err := strconv.Atoi(strings.TrimSpace(p.scrollback.Text())); err == nil && v >= 100 {
		s.Scrollback = v
	}
	s.CursorBlink, s.CopyOnSelect = p.blink.Value, p.copySel.Value
	yoloChanged := s.AI.ClawdYolo != p.yolo.Value
	s.AI.ClawdYolo = p.yolo.Value
	s.AI.ClaudeURL = strings.TrimSpace(p.claudeURL.Text())
	s.AI.ClaudeKey = storeSecret(p.claudeKey.Text())
	s.AI.ClaudeModel = strings.TrimSpace(p.claudeModel.Text())
	s.AI.OpenAIURL = strings.TrimSpace(p.openaiURL.Text())
	s.AI.OpenAIKey = storeSecret(p.openaiKey.Text())
	s.AI.OpenAIModel = strings.TrimSpace(p.openaiModel.Text())
	for _, t := range a.tabs {
		a.applyViewSettings(t.View)
		t.T.MaxSB = s.Scrollback
	}
	a.save()
	if yoloChanged {
		a.ai.clawdRestart()
	}
	a.toast("Настройки сохранены")
}

func (p *settingsPage) layout(gtx layout.Context, a *App) layout.Dimensions {
	if !p.init {
		p.load(a)
	}
	s := &a.st.Settings
	for i := range p.families {
		for p.families[i].Clicked(gtx) {
			s.FontFamily = fontFamilies[i]
			p.apply(a)
		}
	}
	for i := range p.cursors {
		for p.cursors[i].Clicked(gtx) {
			s.CursorStyle = i
			p.apply(a)
		}
	}
	if p.blink.Update(gtx) || p.copySel.Update(gtx) || p.yolo.Update(gtx) {
		p.apply(a)
	}
	for p.saveC.Clicked(gtx) {
		p.apply(a)
	}
	for p.clawdLogout.Clicked(gtx) {
		a.ai.clawdLogout()
	}
	for p.clawdLogin.Clicked(gtx) {
		a.ai.toggle(aiClawd)
	}
	field := func(cap string, ed *widget.Editor, hint string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.labeled(gtx, cap, func(gtx layout.Context) layout.Dimensions { return a.field(gtx, ed, hint, nil) })
			})
		}
	}
	choice := func(clks []widget.Clickable, names []string, cur int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			var ch []layout.FlexChild
			for i := range names {
				i := i
				ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					k := 0
					if i == cur {
						k = 1
					}
					return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return a.button(gtx, &clks[i], nil, names[i], k)
					})
				}))
			}
			return layout.Inset{Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Flex{}.Layout(gtx, ch...) })
		}
	}
	sw := func(b *widget.Bool, txt string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return hrow(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						st := material.Switch(a.th, b, txt)
						st.Color.Enabled, st.Color.Disabled, st.Color.Track = colBlue, colDim, rgb(0x2A2A2E)
						return st.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: 12}.Layout),
					layout.Rigid(label(a.th, 14, txt, colText, font.Normal).Layout),
				)
			})
		}
	}
	curFam := 0
	for i, f := range fontFamilies {
		if f == s.FontFamily {
			curFam = i
		}
	}
	clawdState := "Не выполнен вход"
	if a.ai.clawdAuthed() {
		clawdState = "Вход выполнен" + a.ai.clawdWho() + " · " + a.ai.clawdStatusText()
	}
	secs := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			return a.section(gtx, "Терминал", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(label(a.th, 12, "Шрифт", colMuted, font.Medium).Layout),
					layout.Rigid(layout.Spacer{Height: 6}.Layout),
					layout.Rigid(choice(p.families[:], fontFamilies, curFam)),
					layout.Rigid(label(a.th, 12, "Курсор", colMuted, font.Medium).Layout),
					layout.Rigid(layout.Spacer{Height: 6}.Layout),
					layout.Rigid(choice(p.cursors[:], cursorNames, s.CursorStyle)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{}.Layout(gtx,
							layout.Flexed(1, field("Размер шрифта (Ctrl +/−)", &p.fontSize, "14")),
							layout.Rigid(layout.Spacer{Width: 12}.Layout),
							layout.Flexed(1, field("Строк истории", &p.scrollback, "10000")),
						)
					}),
					layout.Rigid(sw(&p.blink, "Мигающий курсор")),
					layout.Rigid(sw(&p.copySel, "Копировать при выделении")),
				)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.section(gtx, "Claude", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(field("URL API", &p.claudeURL, "https://api.anthropic.com")),
					layout.Rigid(field("API-ключ", &p.claudeKey, "sk-ant-…")),
					layout.Rigid(field("Модель", &p.claudeModel, "claude-opus-5-5")),
				)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.section(gtx, "ChatGPT (OpenAI-совместимый API)", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(field("URL API", &p.openaiURL, "https://api.openai.com/v1")),
					layout.Rigid(field("API-ключ", &p.openaiKey, "sk-…")),
					layout.Rigid(field("Модель", &p.openaiModel, "gpt-5")),
				)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return a.section(gtx, "Clawd", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(label(a.th, 14, clawdState, colMuted, font.Normal).Layout),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					layout.Rigid(sw(&p.yolo, "Не спрашивать разрешения на действия с ПК (yolo)")),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if a.ai.clawdAuthed() {
							return a.button(gtx, &p.clawdLogout, nil, "Выйти", 2)
						}
						return a.button(gtx, &p.clawdLogin, nil, "Войти через Telegram", 1)
					}),
				)
			})
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.button(gtx, &p.saveC, icCheck, "Сохранить", 1)
			}))
		},
	}
	return p.list.Layout(gtx, len(secs), func(gtx layout.Context, i int) layout.Dimensions {
		top := 16
		if i == 0 {
			top = 32
		}
		return layout.Inset{Left: 32, Right: 32, Top: unitDp(top), Bottom: bottomPad(i, len(secs))}.Layout(gtx, secs[i])
	})
}
