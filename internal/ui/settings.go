package ui

import (
	"gioui.org/io/pointer"
	"gioui.org/unit"
	"image/color"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type settingsPage struct {
	plan                              loginControls
	page, family, cursor              int
	nav                               [5]widget.Clickable
	modeButtons                       [4]widget.Clickable
	accentButtons                     [8]widget.Clickable
	mode, accent                      int
	cancel                            widget.Clickable
	base                              settingsValues
	init                              bool
	list                              widget.List
	fontSize, scrollback              widget.Editor
	claudeURL, claudeKey, claudeModel widget.Editor
	openaiURL, openaiKey, openaiModel widget.Editor
	families                          [3]widget.Clickable
	cursors                           [3]widget.Clickable
	blink, copySel, yolo              widget.Bool
	saveC, clawdLogout, clawdLogin    widget.Clickable
}

var fontFamilies = []string{"Consolas", "Cascadia Mono", "Go Mono"}
var cursorNames = []string{"Блок", "Черта", "Подчёркивание"}

func (p *settingsPage) load(a *App) {
	s := a.st.Settings
	p.mode, p.accent = optionIndex(modes, s.Theme), optionIndex(accents, s.Accent)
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
	p.family = 0
	for i, f := range fontFamilies {
		if f == s.FontFamily {
			p.family = i
		}
	}
	p.cursor = s.CursorStyle
	p.base = p.values()
	p.init = true
}

func (p *settingsPage) apply(a *App) {
	before := a.st.Settings
	s := &a.st.Settings
	s.Theme, s.Accent = modes[p.mode], accents[p.accent]
	s.FontFamily = fontFamilies[p.family]
	s.CursorStyle = p.cursor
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
	if err := a.st.SaveSettings(); err != nil {
		a.st.Settings = before
		a.toast("Не удалось сохранить: " + err.Error())
		return
	}
	a.nextAccentCheck = time.Time{}
	a.w.Invalidate()
	p.load(a)
	for _, t := range a.tabs {
		a.applyViewSettings(t.View)
		t.T.MaxSB = s.Scrollback
	}

	if yoloChanged {
		a.ai.clawdRestart()
	}
	a.toast("Настройки сохранены")
}

type settingsValues struct {
	mode, accent                                                               int
	size, history, claudeURL, claudeKey, claudeModel, gptURL, gptKey, gptModel string
	family, cursor                                                             int
	blink, copySel, yolo                                                       bool
}

func (p *settingsPage) values() settingsValues {
	return settingsValues{p.mode, p.accent, p.fontSize.Text(), p.scrollback.Text(), p.claudeURL.Text(), p.claudeKey.Text(), p.claudeModel.Text(), p.openaiURL.Text(), p.openaiKey.Text(), p.openaiModel.Text(), p.family, p.cursor, p.blink.Value, p.copySel.Value, p.yolo.Value}
}

var settingsNames = []string{"Терминал", "Claude", "ChatGPT", "Clawd", "Оформление"}

func (p *settingsPage) selectPage(i int) {
	p.page = i
	p.list.Position = layout.Position{}
}
func (p *settingsPage) layout(gtx layout.Context, a *App) layout.Dimensions {
	if !p.init {
		p.load(a)
	}
	if n := strconv.Itoa(int(a.st.Settings.FontSize)); n != p.base.size {
		if p.fontSize.Text() == p.base.size {
			p.fontSize.SetText(n)
		}
		p.base.size = n
	}
	for i := range p.modeButtons {
		if p.modeButtons[i].Clicked(gtx) {
			p.mode = i
		}
	}
	for i := range p.accentButtons {
		if p.accentButtons[i].Clicked(gtx) {
			p.accent = i
		}
	}
	for i := range p.nav {
		if p.nav[i].Clicked(gtx) {
			p.selectPage(i)
		}
	}
	for i := range p.families {
		if p.families[i].Clicked(gtx) {
			p.family = i
		}
		if p.cursors[i].Clicked(gtx) {
			p.cursor = i
		}
	}
	p.blink.Update(gtx)
	p.copySel.Update(gtx)
	p.yolo.Update(gtx)
	for _, ed := range []*widget.Editor{&p.fontSize, &p.scrollback, &p.claudeURL, &p.claudeKey, &p.claudeModel, &p.openaiURL, &p.openaiKey, &p.openaiModel} {
		for {
			if _, ok := ed.Update(gtx); !ok {
				break
			}
		}
	}
	if p.cancel.Clicked(gtx) {
		p.load(a)
	}
	if p.clawdLogout.Clicked(gtx) {
		a.ai.clawdLogout()
	}
	if p.clawdLogin.Clicked(gtx) {
		a.ai.toggle(aiClawd)
	}
	v := p.values()
	dirty := v != p.base
	errs := map[*widget.Editor]string{}
	bad := -1
	invalid := func(page int, ed *widget.Editor, msg string) {
		errs[ed] = msg
		if bad < 0 {
			bad = page
		}
	}
	size, err := strconv.Atoi(strings.TrimSpace(v.size))
	if err != nil || size < 8 || size > 40 {
		invalid(0, &p.fontSize, "Введите целое число от 8 до 40")
		size = 14
	}
	if n, err := strconv.Atoi(strings.TrimSpace(v.history)); err != nil || n < 100 {
		invalid(0, &p.scrollback, "Введите не менее 100 строк")
	}
	checkAPI := func(i int, addr, key, model *widget.Editor) {
		raw := strings.TrimSpace(addr.Text())
		u, err := url.Parse(raw)
		if (raw != "" || strings.TrimSpace(key.Text()) != "") && (err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http")) {
			invalid(i, addr, "Укажите адрес API с https:// или http://")
		}
		if strings.TrimSpace(key.Text()) != "" && strings.TrimSpace(model.Text()) == "" {
			invalid(i, model, "Укажите название модели")
		}
	}
	checkAPI(1, &p.claudeURL, &p.claudeKey, &p.claudeModel)
	checkAPI(2, &p.openaiURL, &p.openaiKey, &p.openaiModel)
	if p.saveC.Clicked(gtx) && dirty {
		if bad >= 0 {
			p.selectPage(bad)
		} else {
			p.apply(a)
			dirty = p.values() != p.base
		}
	}
	note := func(txt string, c color.NRGBA) layout.Widget {
		l := label(a.th, 13, txt, c, font.Normal)
		l.MaxLines = 0
		return l.Layout
	}
	stack := func(gap unit.Dp, ws ...layout.Widget) layout.Widget {
		return func(g layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			for i, w := range ws {
				if i > 0 {
					rows = append(rows, layout.Rigid(layout.Spacer{Height: gap}.Layout))
				}
				rows = append(rows, layout.Rigid(w))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(g, rows...)
		}
	}
	panel := func(title string, ic *widget.Icon, ws ...layout.Widget) layout.Widget {
		return func(g layout.Context) layout.Dimensions {
			g.Constraints.Min.X = g.Constraints.Max.X
			head := func(g layout.Context) layout.Dimensions {
				return hrow(g,
					layout.Rigid(func(g layout.Context) layout.Dimensions { return icon(g, ic, 19, colBlue) }),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Flexed(1, label(a.th, 16, title, colText, font.SemiBold).Layout))
			}
			return card(g, alpha(colMain, .82), 14, func(g layout.Context) layout.Dimensions {
				return layout.UniformInset(18).Layout(g, stack(14, append([]layout.Widget{head}, ws...)...))
			})
		}
	}
	field := func(title string, e *widget.Editor, hint string) layout.Widget {
		w := func(g layout.Context) layout.Dimensions {
			var ic *widget.Icon
			if e.Mask != 0 {
				ic = icLock
			}
			return a.labeled(g, title, func(g layout.Context) layout.Dimensions { return a.field(g, e, hint, ic) })
		}
		if msg := errs[e]; msg != "" {
			return stack(4, w, note(msg, colRed))
		}
		return w
	}
	group := func(ws ...layout.Widget) layout.Widget {
		return func(g layout.Context) layout.Dimensions {
			var ch []layout.FlexChild
			for i, w := range ws {
				if i > 0 {
					ch = append(ch, layout.Rigid(layout.Spacer{Width: 8}.Layout))
				}
				ch = append(ch, layout.Flexed(1, w))
			}
			return layout.Flex{}.Layout(g, ch...)
		}
	}
	choice := func(btns []widget.Clickable, names []string, current int, nav bool) layout.Widget {
		var items []layout.Widget
		for i, name := range names {
			items = append(items, func(g layout.Context) layout.Dimensions {
				b := &btns[i]
				return b.Layout(g, func(g layout.Context) layout.Dimensions {
					pointer.CursorPointer.Add(g.Ops)
					bg, fg := colCard, colMuted
					if b.Hovered() {
						bg, fg = colCardHi, colText
					}
					if current == i {
						bg, fg = colSelected, colBlue
					}
					showCheck := false
					if p.page == 4 && !nav && (&btns[0] == &p.accentButtons[0] || &btns[0] == &p.accentButtons[4]) {
						idx := i
						if &btns[0] == &p.accentButtons[4] {
							idx += 4
						}
						c := rgb(accentRGB[idx])
						if idx == 0 {
							c = systemAccent()
						}
						bg = mix(bg, c, .18)
						if current == i {
							showCheck = true
							fg = colText
						}
					}
					return card(g, bg, 8, func(g layout.Context) layout.Dimensions {
						return layout.Inset{Top: 10, Bottom: 10}.Layout(g, func(g layout.Context) layout.Dimensions {
							title := label(a.th, 13, name, fg, font.SemiBold)
							if !showCheck {
								return layout.Center.Layout(g, title.Layout)
							}
							return layout.Center.Layout(g, func(g layout.Context) layout.Dimensions {
								return (layout.Flex{Alignment: layout.Middle}).Layout(g,
									layout.Rigid(func(g layout.Context) layout.Dimensions { return icon(g, icCheck, 16, fg) }),
									layout.Rigid(layout.Spacer{Width: 5}.Layout),
									layout.Rigid(title.Layout),
								)
							})
						})
					})
				})
			})
		}
		return func(g layout.Context) layout.Dimensions {
			if nav && g.Constraints.Max.X < g.Dp(530) {
				return stack(6, group(items[:2]...), group(items[2:]...))(g)
			}
			if !nav && g.Constraints.Max.X < g.Dp(345) {
				return stack(6, items...)(g)
			}
			return group(items...)(g)
		}
	}
	sw := func(b *widget.Bool, title, desc string) layout.Widget {
		return func(g layout.Context) layout.Dimensions {
			l := label(a.th, 14, title, colText, font.Medium)
			l.MaxLines = 0
			return hrow(g, layout.Flexed(1, stack(3, l.Layout, note(desc, colDim))), layout.Rigid(layout.Spacer{Width: 16}.Layout), layout.Rigid(func(g layout.Context) layout.Dimensions {
				st := material.Switch(a.th, b, title)
				st.Color.Enabled, st.Color.Disabled, st.Color.Track = colBlue, colMuted, colCardHi
				return st.Layout(g)
			}))
		}
	}

	var sections []layout.Widget
	switch p.page {
	case 0:
		preview := func(g layout.Context) layout.Dimensions {
			g.Constraints.Min.X = g.Constraints.Max.X
			return card(g, colTermBg, 9, func(g layout.Context) layout.Dimensions {
				line := func(txt string, c color.NRGBA) layout.Widget {
					l := label(a.th, unit.Sp(size), txt, c, font.Normal)
					l.Font.Typeface = font.Typeface(fontFamilies[p.family])
					return l.Layout
				}
				cursor := "█"
				if p.cursor == 1 {
					cursor = "│"
				} else if p.cursor == 2 {
					cursor = "_"
				}
				return layout.UniformInset(14).Layout(g, stack(3, line("dev@go:~$ pwd", colGreen), line("/home/dev", colTermFg), line("$ "+cursor, colTermFg)))
			})
		}
		numbers := func(g layout.Context) layout.Dimensions {
			x, y := field("Размер шрифта · 8–40", &p.fontSize, "14"), field("История · от 100 строк", &p.scrollback, "10000")
			if g.Constraints.Max.X < g.Dp(330) {
				return stack(10, x, y)(g)
			}
			return group(x, y)(g)
		}
		sections = []layout.Widget{
			panel("Шрифт и история", icTerminal, preview, choice(p.families[:], fontFamilies, p.family, false), numbers),
			panel("Курсор и выделение", icEdit, choice(p.cursors[:], cursorNames, p.cursor, false),
				sw(&p.blink, "Мигающий курсор", "Только в активном терминале"), divider,
				sw(&p.copySel, "Копировать при выделении", "Выделенный текст сразу попадает в буфер обмена.")),
		}
	case 4:
		sections = []layout.Widget{
			panel("Тема", icSettings, choice(p.modeButtons[:], []string{"Системная", "Светлая", "Тёмная", "OLED"}, p.mode, false), note("Системная тема следует настройкам Windows. OLED использует чёрный фон без прозрачности.", colDim)),
			panel("Цвет акцента", icEdit,
				choice(p.accentButtons[:4], []string{"Windows", "Синий", "Бирюзовый", "Зелёный"}, p.accent, false),
				choice(p.accentButtons[4:], []string{"Фиолетовый", "Розовый", "Оранжевый", "Красный"}, p.accent-4, false)),
		}
	case 1, 2:
		addr, k, m := &p.claudeURL, &p.claudeKey, &p.claudeModel
		hint := "https://api.anthropic.com"
		if p.page == 2 {
			sections = append(sections, panel("Аккаунт ChatGPT", icChat, note("Вход, выбор тарифа и модели действуют сразу.", colDim), func(g layout.Context) layout.Dimensions { return p.plan.layout(g, a) }))
			addr, k, m = &p.openaiURL, &p.openaiKey, &p.openaiModel
			hint = "https://api.openai.com/v1"
		}
		help := "Ключ хранится в зашифрованном виде в вашем профиле Windows."
		if p.page == 2 {
			help += " Тариф ChatGPT не покрывает запросы через API."
		}
		sections = append(sections, panel(settingsNames[p.page]+" API", icLock,
			field("Адрес API", addr, hint), field("API-ключ", k, "Вставьте ключ"), note(help, colDim), field("Модель", m, "Идентификатор модели")))
	case 3:
		state := "Войдите через Telegram, чтобы подключить Clawd."
		if a.ai.clawdAuthed() {
			state = "Вход выполнен" + a.ai.clawdWho() + " · " + a.ai.clawdStatusText()
		}
		sections = []layout.Widget{panel("Аккаунт Clawd", icChat, note(state, colMuted), func(g layout.Context) layout.Dimensions {
			if a.ai.clawdAuthed() {
				return a.button(g, &p.clawdLogout, nil, "Выйти", 2)
			}
			return a.button(g, &p.clawdLogin, nil, "Войти через Telegram", 1)
		}), panel("Доступ к компьютеру", icLock, sw(&p.yolo, "Действия без подтверждения", "Clawd сможет выполнять действия на ПК без запроса разрешения."))}
		if p.yolo.Value {
			sections = append(sections, note("При включённом доступе действия могут изменить файлы и настройки ПК.", colYellow))
		}
	}
	pad := unit.Dp(20)
	if gtx.Constraints.Max.X < gtx.Dp(520) {
		pad = 10
	}
	header := stack(12, label(a.th, 23, "Настройки", colText, font.SemiBold).Layout, choice(p.nav[:], settingsNames, p.page, true))
	footer := func(g layout.Context) layout.Dimensions {
		if !dirty {
			return layout.Dimensions{}
		}
		msg := "Есть изменения"
		c := colMuted
		if bad >= 0 {
			msg = "Проверьте поля · " + settingsNames[bad]
			c = colYellow
		}
		cancel := func(g layout.Context) layout.Dimensions { return a.button(g, &p.cancel, nil, "Отменить", 0) }
		save := func(g layout.Context) layout.Dimensions { return a.button(g, &p.saveC, nil, "Сохранить", 1) }
		buttons := func(g layout.Context) layout.Dimensions {
			return hrow(g, layout.Rigid(cancel), layout.Rigid(layout.Spacer{Width: 8}.Layout), layout.Rigid(save))
		}
		if g.Constraints.Max.X < g.Dp(440) {
			return stack(8, divider, note(msg, c), buttons)(g)
		}
		return stack(12, divider, func(g layout.Context) layout.Dimensions {
			return hrow(g, layout.Flexed(1, note(msg, c)), layout.Rigid(buttons))
		})(g)
	}
	return layout.Inset{Top: pad, Bottom: pad, Left: pad, Right: pad}.Layout(gtx, func(g layout.Context) layout.Dimensions {
		return layout.N.Layout(g, func(g layout.Context) layout.Dimensions {
			g.Constraints.Max.X = min(g.Constraints.Max.X, g.Dp(780))
			g.Constraints.Min = g.Constraints.Max
			return layout.Flex{Axis: layout.Vertical}.Layout(g,
				layout.Rigid(header), layout.Rigid(layout.Spacer{Height: 14}.Layout),
				layout.Flexed(1, func(g layout.Context) layout.Dimensions {
					return material.List(a.th, &p.list).Layout(g, len(sections), func(g layout.Context, i int) layout.Dimensions {
						return layout.Inset{Bottom: 12, Right: 4}.Layout(g, sections[i])
					})
				}), layout.Rigid(footer))
		})
	})
}
