package ui

import (
	"image"
	"math"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type segment struct {
	code       bool
	lang, text string
	sel        widget.Selectable
	copyC, run widget.Clickable
}

func materialEditor(a *App, ed *widget.Editor, hint string) material.EditorStyle {
	e := material.Editor(a.th, ed, hint)
	e.Font = uiFont
	e.TextSize = 14
	e.Color = colText
	e.HintColor = colDim
	e.SelectionColor = alpha(colBlue, 0.5)
	return e
}

// parse splits markdown text into prose and fenced code segments, reusing widgets.
func (m *chatMsg) parse() {
	if m.parsedLen == len(m.text) && m.segs != nil {
		return
	}
	m.parsedLen = len(m.text)
	var out []*segment
	add := func(code bool, lang, text string) {
		if !code {
			text = strings.Trim(text, "\n")
			if strings.TrimSpace(text) == "" {
				return
			}
			text = cleanMarkdown(text)
		}
		var s *segment
		if i := len(out); i < len(m.segs) {
			s = m.segs[i]
		} else {
			s = &segment{}
		}
		s.code, s.lang, s.text = code, lang, strings.TrimRight(text, "\n")
		out = append(out, s)
	}
	rest := m.text
	for {
		i := strings.Index(rest, "```")
		if i < 0 {
			add(false, "", rest)
			break
		}
		add(false, "", rest[:i])
		rest = rest[i+3:]
		nl := strings.IndexByte(rest, '\n')
		lang := ""
		if nl >= 0 {
			lang = strings.TrimSpace(rest[:nl])
			rest = rest[nl+1:]
		}
		j := strings.Index(rest, "```")
		if j < 0 {
			add(true, lang, rest)
			break
		}
		add(true, lang, rest[:j])
		rest = rest[j+3:]
	}
	m.segs = out
}

func cleanMarkdown(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		t := strings.TrimLeft(l, " ")
		switch {
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* "):
			l = strings.Repeat(" ", len(l)-len(t)) + "• " + t[2:]
		case strings.HasPrefix(t, "#"):
			l = strings.TrimSpace(strings.TrimLeft(t, "#"))
		}
		l = strings.ReplaceAll(l, "**", "")
		l = strings.ReplaceAll(l, "`", "")
		lines[i] = l
	}
	return strings.Join(lines, "\n")
}

func (p *aiPanel) layoutMessages(gtx layout.Context, c *chat) layout.Dimensions {
	a := p.a
	if len(c.msgs) == 0 {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					switch p.cur {
					case aiClaude:
						return drawClaude(gtx, 44, colBlue)
					case aiGPT:
						return drawGPT(gtx, 44, colBlue)
					}
					now := float32(gtx.Now.UnixMilli()%100000) / 1000
					gtx.Execute(op.InvalidateCmd{})
					s := float32(gtx.Dp(4))
					drawCrab(gtx.Ops, 0, -float32(math.Abs(math.Sin(float64(now)*4)))*s, s, int(now*3)%2, colBlue)
					return layout.Dimensions{Size: image.Pt(int(13*s), int(9*s))}
				}),
				layout.Rigid(layout.Spacer{Height: 16}.Layout),
				layout.Rigid(label(a.th, 15, "Чем помочь?", colText, font.Medium).Layout),
				layout.Rigid(layout.Spacer{Height: 6}.Layout),
				layout.Rigid(label(a.th, 12, "«Вывод терминала» прикрепляет последние строки консоли", colDim, font.Normal).Layout),
			)
		})
	}
	return c.list.Layout(gtx, len(c.msgs), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 14, Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return p.layoutMsg(gtx, c, c.msgs[i])
		})
	})
}

func (p *aiPanel) layoutMsg(gtx layout.Context, c *chat, m *chatMsg) layout.Dimensions {
	a := p.a
	switch m.role {
	case "cmd":
		return p.layoutCmd(gtx, c, m)
	case "user":
		return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = gtx.Constraints.Max.X * 85 / 100
			mc := op.Record(gtx.Ops)
			d := layout.Inset{Top: 9, Bottom: 9, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := label(a.th, 14, m.text, colText, font.Normal)
						l.MaxLines = 0
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if m.ctxLines == 0 {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: 6}.Layout(gtx, label(a.th, 11, "+ вывод терминала, строк: "+itoa(m.ctxLines), colBlue, font.Normal).Layout)
					}),
				)
			})
			call := mc.Stop()
			fillRR(gtx.Ops, image.Rectangle{Max: d.Size}, gtx.Dp(12), rgb(0x232327))
			call.Add(gtx.Ops)
			return d
		})
	case "error":
		return card(gtx, rgb(0x2A1414), 10, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := label(a.th, 13, strings.TrimSpace(m.text), rgb(0xF5A3A3), font.Normal)
				l.MaxLines = 0
				return l.Layout(gtx)
			})
		})
	case "ask":
		return p.cw.layoutAsk(gtx, m.ask)
	}
	m.parse()
	var ch []layout.FlexChild
	if len(m.plan) > 0 {
		ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return p.layoutPlan(gtx, m) }))
	}
	for _, s := range m.segs {
		s := s
		ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return p.layoutSeg(gtx, s) })
		}))
	}
	if m.streaming {
		ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return hrow(gtx,
				layout.Rigid(typingDots),
				layout.Rigid(layout.Spacer{Width: 8}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if len(m.steps) == 0 {
						return layout.Dimensions{}
					}
					return label(a.th, 12, m.steps[len(m.steps)-1], colDim, font.Normal).Layout(gtx)
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
}

func typingDots(gtx layout.Context) layout.Dimensions {
	gtx.Execute(op.InvalidateCmd{})
	t := float64(gtx.Now.UnixMilli()%100000) / 1000
	r := float32(gtx.Dp(3))
	for i := 0; i < 3; i++ {
		v := float32(0.5 + 0.5*math.Sin(t*6-float64(i)*0.8))
		fillCircle(gtx.Ops, r+float32(i)*r*3.2, r+(1-v)*r, r, alpha(colMuted, 0.35+0.65*v))
	}
	return layout.Dimensions{Size: image.Pt(int(r*9), int(r*3))}
}

func (p *aiPanel) layoutSeg(gtx layout.Context, s *segment) layout.Dimensions {
	a := p.a
	if !s.code {
		l := material.Label(a.th, 14, s.text)
		l.Color = rgb(0xD6D6DB)
		l.Font = uiFont
		l.State = &s.sel
		l.LineHeightScale = 1.25
		return l.Layout(gtx)
	}
	for s.copyC.Clicked(gtx) {
		a.clipText = s.text
		a.toast("Скопировано")
	}
	for s.run.Clicked(gtx) {
		if a.active == nil {
			a.toast("Нет открытой сессии")
		} else {
			a.page = pageTerminal
			a.active.View.PasteText(s.text)
			a.active.View.Focus()
			a.toast("Команда вставлена — нажмите Enter, чтобы выполнить")
		}
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return card(gtx, rgb(0x0E0E10), 10, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 4, Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					lang := s.lang
					if lang == "" {
						lang = "code"
					}
					return hrow(gtx,
						layout.Flexed(1, label(a.th, 11, lang, colDim, font.Medium).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.iconBtn(gtx, &s.copyC, icCopy, 14, colMuted) }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.iconBtn(gtx, &s.run, icPlay, 14, colGreen) }),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := material.Label(a.th, 13, s.text)
					l.Font.Typeface = "Consolas"
					l.Color = rgb(0xCFE3C8)
					l.State = &s.sel
					return l.Layout(gtx)
				})
			}),
		)
	})
}

func (p *aiPanel) layoutPlan(gtx layout.Context, m *chatMsg) layout.Dimensions {
	a := p.a
	var ch []layout.FlexChild
	for _, it := range m.plan {
		it := it
		ch = append(ch, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				mark, col := "○", colDim
				switch it.Status {
				case "completed":
					mark, col = "✓", colGreen
				case "in_progress":
					mark, col = "◐", colYellow
				}
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(label(a.th, 12, mark+" ", col, font.Bold).Layout),
					layout.Flexed(1, label(a.th, 12, it.Text, colMuted, font.Normal).Layout),
				)
			})
		}))
	}
	return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return card(gtx, rgb(0x151517), 10, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
			})
		})
	})
}
