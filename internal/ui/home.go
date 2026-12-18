package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"GoTerm/internal/store"
)

type homePage struct {
	list    widget.List
	recent  map[string]*widget.Clickable
	actions [5]widget.Clickable
	appear  anim
}

func ago(t time.Time) string {
	if t.IsZero() {
		return "ещё не подключались"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "только что"
	case d < time.Hour:
		return itoa(int(d.Minutes())) + " мин назад"
	case d < 24*time.Hour:
		return itoa(int(d.Hours())) + " ч назад"
	}
	return itoa(int(d.Hours()/24)) + " дн назад"
}

func (p *homePage) layout(gtx layout.Context, a *App) layout.Dimensions {
	if p.recent == nil {
		p.recent = map[string]*widget.Clickable{}
		p.list.Axis = layout.Vertical
		p.appear.from(0)
	}
	shells := localShells()
	acts := []struct {
		ic   iconT
		t, d string
		f    func()
	}{
		{icTerminal, shells[0][0], "Локальная оболочка", func() { a.openLocal(shells[0][0], shells[0][1]) }},
		{icBolt, "Быстрое подключение", "user@host:port", a.openQuickConnect},
		{icAdd, "Новый хост", "Сохранить профиль SSH", func() { a.openHostEditor(nil) }},
		{icImport, "Импорт XShell", "Перенести сессии и пароли", a.importXShell},
		{icChat, "Спросить ИИ", "Claude, ChatGPT или Clawd", func() { a.ai.toggle(a.ai.cur) }},
	}
	for i := range acts {
		for p.actions[i].Clicked(gtx) {
			acts[i].f()
		}
	}
	v := easeOut(p.appear.to(gtx, 1, 6))
	st := op.Offset(image.Pt(0, int((1-v)*float32(gtx.Dp(16))))).Push(gtx.Ops)
	defer st.Pop()

	online := 0
	for _, t := range a.tabs {
		if t.state == tabOnline {
			online++
		}
	}
	recent := a.st.Recent(6)
	last := "—"
	if len(recent) > 0 && !recent[0].LastUsed.IsZero() {
		last = recent[0].Title()
	}
	name := a.userName
	if name == "" {
		name = "друг"
	}
	sections := []layout.Widget{
		label(a.th, 26, "С возвращением, "+name+"!", colText, font.Medium).Layout,
		layout.Spacer{Height: 24}.Layout,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.statCard(gtx, icServer, "Хосты", itoa(len(a.st.Hosts)), itoa(len(a.st.Groups()))+" групп")
				}),
				layout.Rigid(layout.Spacer{Width: 16}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.statCard(gtx, icComputer, "Активные сессии", itoa(online), "всего вкладок: "+itoa(len(a.tabs)))
				}),
				layout.Rigid(layout.Spacer{Width: 16}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.statCard(gtx, icHistory, "Последнее подключение", last, func() string {
						if len(recent) > 0 {
							return ago(recent[0].LastUsed)
						}
						return ""
					}())
				}),
			)
		},
		layout.Spacer{Height: 16}.Layout,
		func(gtx layout.Context) layout.Dimensions {
			return a.section(gtx, "Быстрые действия", func(gtx layout.Context) layout.Dimensions {
				var ch []layout.FlexChild
				for i, ac := range acts {
					i, ac := i, ac
					if i > 0 {
						ch = append(ch, layout.Rigid(layout.Spacer{Width: 12}.Layout))
					}
					ch = append(ch, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return a.tile(gtx, &p.actions[i], ac.ic, colText, ac.t, ac.d)
					}))
				}
				return layout.Flex{}.Layout(gtx, ch...)
			})
		},
		layout.Spacer{Height: 16}.Layout,
		func(gtx layout.Context) layout.Dimensions {
			return a.section(gtx, "Недавние хосты", func(gtx layout.Context) layout.Dimensions {
				if len(recent) == 0 {
					return label(a.th, 14, "Пока нет хостов — добавьте новый или импортируйте из XShell", colMuted, font.Normal).Layout(gtx)
				}
				return a.hostGrid(gtx, p, recent)
			})
		},
	}
	return p.list.Layout(gtx, len(sections), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: 32, Right: 32, Top: topPad(i), Bottom: bottomPad(i, len(sections))}.Layout(gtx, sections[i])
	})
}

func topPad(i int) unit.Dp {
	if i == 0 {
		return 32
	}
	return 0
}
func bottomPad(i, n int) unit.Dp {
	if i == n-1 {
		return 32
	}
	return 0
}

func (a *App) hostGrid(gtx layout.Context, p *homePage, hosts []*store.Host) layout.Dimensions {
	const perRow = 3
	var rows []layout.FlexChild
	for i := 0; i < len(hosts); i += perRow {
		i := i
		if i > 0 {
			rows = append(rows, layout.Rigid(layout.Spacer{Height: 12}.Layout))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var ch []layout.FlexChild
			for j := 0; j < perRow; j++ {
				if j > 0 {
					ch = append(ch, layout.Rigid(layout.Spacer{Width: 12}.Layout))
				}
				if i+j >= len(hosts) {
					ch = append(ch, layout.Flexed(1, layout.Spacer{}.Layout))
					continue
				}
				h := hosts[i+j]
				clk := clkFor(p.recent, h.ID)
				for clk.Clicked(gtx) {
					a.openHost(h)
				}
				ch = append(ch, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return a.tile(gtx, clk, icServer, colBlue, h.Title(), h.Address()+" · "+ago(h.LastUsed))
				}))
			}
			return layout.Flex{}.Layout(gtx, ch...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (a *App) section(gtx layout.Context, title string, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return card(gtx, colCard, 14, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(label(a.th, 15, title, colText, font.Medium).Layout),
				layout.Rigid(layout.Spacer{Height: 16}.Layout),
				layout.Rigid(w),
			)
		})
	})
}

func (a *App) statCard(gtx layout.Context, ic iconT, title, value, sub string) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return card(gtx, colCard, 14, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return hrow(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return icon(gtx, ic, 18, colMuted) }),
						layout.Rigid(layout.Spacer{Width: 10}.Layout),
						layout.Rigid(label(a.th, 13, title, colMuted, font.Normal).Layout),
					)
				}),
				layout.Rigid(layout.Spacer{Height: 16}.Layout),
				layout.Rigid(label(a.th, 26, value, colText, font.SemiBold).Layout),
				layout.Rigid(layout.Spacer{Height: 4}.Layout),
				layout.Rigid(label(a.th, 12, sub, colDim, font.Normal).Layout),
			)
		})
	})
}

func (a *App) tile(gtx layout.Context, clk *widget.Clickable, ic iconT, ic_col color.NRGBA, title, sub string) layout.Dimensions {
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(clk).to(gtx, b2f(clk.Hovered()), 16)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		m := op.Record(gtx.Ops)
		dims := layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return icon(gtx, ic, 20, mix(colMuted, ic_col, h)) }),
				layout.Rigid(layout.Spacer{Height: 12}.Layout),
				layout.Rigid(label(a.th, 14, title, colText, font.Medium).Layout),
				layout.Rigid(layout.Spacer{Height: 3}.Layout),
				layout.Rigid(label(a.th, 12, sub, colDim, font.Normal).Layout),
			)
		})
		call := m.Stop()
		lift := 0
		r := image.Rectangle{Max: dims.Size}.Sub(image.Pt(0, lift))
		fillRR(gtx.Ops, r, gtx.Dp(10), mix(rgb(0x161618), colCardHi, h))
		strokeRR(gtx.Ops, r, gtx.Dp(10), float32(gtx.Dp(1)), mix(colBorder, rgb(0x3A3A40), h))
		pointer.CursorPointer.Add(gtx.Ops)
		st := op.Offset(image.Pt(0, -lift)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		return dims
	})
}
