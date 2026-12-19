package ui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"GoTerm/internal/store"
)

type sidebar struct {
	drag                               hostDrag
	a                                  *App
	newFolder                          widget.Clickable
	revealFolder                       *string
	brand, navHome, navLocal, navQuick widget.Clickable
	navSessions, navSettings, newHost  widget.Clickable
	importClk, importClose             widget.Clickable
	search                             widget.Editor
	list                               widget.List
	groupClk                           map[string]*widget.Clickable
	groupAnim                          map[string]*anim
	hostClk                            map[string]*widget.Clickable
	hostMenu                           map[string]*widget.Clickable
	xshellCount                        int
}

func (s *sidebar) init(a *App) {
	s.a = a
	s.search.SingleLine = true
	s.list.Axis = layout.Vertical
	s.groupClk, s.groupAnim = map[string]*widget.Clickable{}, map[string]*anim{}
	s.hostClk, s.hostMenu = map[string]*widget.Clickable{}, map[string]*widget.Clickable{}
	go func() {
		n := store.CountXShell()
		a.post(func() { s.xshellCount = n })
	}()
}

func clkFor(m map[string]*widget.Clickable, k string) *widget.Clickable {
	c := m[k]
	if c == nil {
		c = &widget.Clickable{}
		m[k] = c
	}
	return c
}

func (s *sidebar) collapsed(g string) bool {
	for _, c := range s.a.st.Settings.Collapsed {
		if c == g {
			return true
		}
	}
	return false
}

func (s *sidebar) toggle(g string) {
	set := &s.a.st.Settings
	for i, c := range set.Collapsed {
		if c == g {
			set.Collapsed = append(set.Collapsed[:i], set.Collapsed[i+1:]...)
			s.a.save()
			return
		}
	}
	set.Collapsed = append(set.Collapsed, g)
	s.a.save()
}

func (s *sidebar) events(gtx layout.Context) {
	a := s.a
	for s.brand.Clicked(gtx) {
		a.openNewTabMenu(image.Pt(gtx.Dp(16), gtx.Dp(74)))
	}
	for s.navHome.Clicked(gtx) {
		a.selectTab(nil)
	}
	for s.navSessions.Clicked(gtx) {
		if a.active != nil {
			a.selectTab(a.active)
		} else {
			a.toast("Нет открытых сессий — выберите хост слева")
		}
	}
	for s.navLocal.Clicked(gtx) {
		sh := localShells()[0]
		a.openLocal(sh[0], sh[1])
	}
	for s.navQuick.Clicked(gtx) {
		a.openQuickConnect()
	}
	for s.navSettings.Clicked(gtx) {
		a.openSettings()
	}
	for s.newFolder.Clicked(gtx) {
		a.openFolderDialog(nil)
	}
	for s.newHost.Clicked(gtx) {
		a.openHostEditor(nil)
	}
	for s.importClk.Clicked(gtx) {
		a.importXShell()
	}
	for s.importClose.Clicked(gtx) {
		a.st.Settings.HideImport = true
		a.save()
	}
}

func (s *sidebar) layout(gtx layout.Context) layout.Dimensions {
	a := s.a
	s.events(gtx)
	w := gtx.Dp(268)
	sz := image.Pt(w, gtx.Constraints.Max.Y)
	gtx.Constraints = layout.Exact(sz)
	fillRect(gtx.Ops, image.Rectangle{Max: sz}, colSidebar)
	return layout.Inset{Top: 6, Left: 19, Right: 13, Bottom: 18}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(s.layoutBrand),
			layout.Rigid(layout.Spacer{Height: 16}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.field(gtx, &s.search, "Поиск хостов", icSearch)
			}),
			layout.Rigid(layout.Spacer{Height: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.navItem(gtx, &s.navLocal, icTerminal, colBlue, "Локальный терминал", false, func(gtx layout.Context) layout.Dimensions { return a.kbd(gtx, "Ctrl⇧T") })
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.navItem(gtx, &s.navQuick, icBolt, colBlue, "Быстрое подключение", false, nil)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, divider)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.navItem(gtx, &s.navHome, icDashboard, color.NRGBA{}, "Главная", a.page == pageHome, nil)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				var badge layout.Widget
				if n := len(a.tabs); n > 0 {
					badge = func(gtx layout.Context) layout.Dimensions { return a.kbd(gtx, itoa(n)) }
				}
				return a.navItem(gtx, &s.navSessions, icComputer, color.NRGBA{}, "Сессии", a.page == pageTerminal, badge)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 10, Bottom: 10}.Layout(gtx, divider)
			}),
			layout.Flexed(1, s.layoutHosts),
			layout.Rigid(s.layoutImportCard),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.navItem(gtx, &s.navSettings, icSettings, color.NRGBA{}, "Настройки", a.page == pageSettings, nil)
			}),
		)
	})
}

func (s *sidebar) layoutBrand(gtx layout.Context) layout.Dimensions {
	a := s.a
	return s.brand.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(&s.brand).to(gtx, b2f(s.brand.Hovered()), 18)
		sz := image.Pt(gtx.Constraints.Max.X, gtx.Dp(48))
		r := image.Rectangle{Max: sz}
		fillRR(gtx.Ops, r, gtx.Dp(12), alpha(colCardHi, h))
		pointer.CursorPointer.Add(gtx.Ops)
		gtx.Constraints = layout.Exact(sz)
		return layout.Inset{Left: 10, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return hrow(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					s := gtx.Dp(34)
					rr := image.Rect(0, 0, s, s)
					fillRR(gtx.Ops, rr, gtx.Dp(10), alpha(colBlue, .16))
					g2 := gtx
					g2.Constraints = layout.Exact(image.Pt(s, s))
					layout.Center.Layout(g2, label(a.th, 15, ">_", colBlue, font.Bold).Layout)
					return layout.Dimensions{Size: image.Pt(s, s)}
				}),
				layout.Rigid(layout.Spacer{Width: 12}.Layout),
				layout.Flexed(1, label(a.th, 18, "GoTerm", colText, font.Medium).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return icon(gtx, icUnfold, 18, colMuted) }),
			)
		})
	})
}

type folderTarget string

type hostRow struct {
	height int
	group  string
	idx    int
	host   *store.Host
}

func (s *sidebar) layoutHosts(gtx layout.Context) layout.Dimensions {
	a := s.a
	s.updateDrag(gtx)
	filter := strings.TrimSpace(s.search.Text())
	groups := a.st.Groups()
	if len(groups) == 0 || groups[len(groups)-1] != "" {
		groups = append(groups, "")
	}
	var rows []hostRow
	for gi, g := range groups {
		hosts := a.st.HostsIn(g, filter)
		if filter != "" && len(hosts) == 0 && !s.drag.active {
			continue
		}
		if s.revealFolder != nil && *s.revealFolder == g {
			s.list.List.ScrollTo(len(rows))
			s.revealFolder = nil
		}
		if g != "" {
			for {
				ev, ok := gtx.Event(pointer.Filter{Target: folderTarget(g), Kinds: pointer.Press})
				if !ok {
					break
				}
				if e, ok := ev.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
					a.openFolderMenu(g)
				}
			}
		}
		clk := clkFor(s.groupClk, g)
		for clk.Clicked(gtx) {
			s.toggle(g)
		}
		an := s.groupAnim[g]
		if an == nil {
			an = &anim{}
			s.groupAnim[g] = an
		}
		open := an.to(gtx, b2f(!s.collapsed(g) || filter != ""), 20)
		rows = append(rows, hostRow{group: g, idx: gi})
		// Reveal the list from the top, clipping only its last visible row.
		rowHeight := gtx.Dp(38)
		remaining := int(float32(len(hosts)*rowHeight)*open + 0.5)
		for _, h := range hosts {
			if remaining <= 0 {
				break
			}
			rows = append(rows, hostRow{group: g, idx: gi, host: h, height: min(rowHeight, remaining)})
			remaining -= rowHeight
		}
	}
	rows = append(rows, hostRow{idx: -1}, hostRow{idx: -2})
	dims := s.list.List.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.idx == -2 {
			return a.navItem(gtx, &s.newFolder, icNewFolder, color.NRGBA{}, "Новая папка", false, nil)
		}
		if r.idx == -1 {
			return a.navItem(gtx, &s.newHost, icAdd, color.NRGBA{}, "Новый хост", false, nil)
		}
		if r.host == nil {
			clk := clkFor(s.groupClk, r.group)
			name := r.group
			if name == "" {
				name = "Без папки"
			}
			rot := s.groupAnim[r.group].v
			d := a.navItem(gtx, clk, icFolder, a.folderColor(r.group), name, false, func(gtx layout.Context) layout.Dimensions {
				ic := icRight
				if rot > 0.5 {
					ic = icDrop
				}
				return icon(gtx, ic, 18, colDim)
			})
			if r.group != "" {
				st := clip.Rect{Max: d.Size}.Push(gtx.Ops)
				pass := pointer.PassOp{}.Push(gtx.Ops)
				event.Op(gtx.Ops, folderTarget(r.group))
				pass.Pop()
				st.Pop()
			}
			return d
		}
		h := r.host
		clk := clkFor(s.hostClk, h.ID)
		for clk.Clicked(gtx) {
			a.openHost(h)
		}
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: h, Kinds: pointer.Press})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Buttons.Contain(pointer.ButtonSecondary) {
				a.openHostMenu(h, image.Point{})
			}
		}
		defer clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, r.height)}.Push(gtx.Ops).Pop()
		dims := layout.Inset{Left: 22}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			online := false
			for _, t := range a.tabs {
				if t.Host == h && t.state == tabOnline {
					online = true
				}
			}
			d := a.navItem(gtx, clk, nil, color.NRGBA{}, h.Title(), false, func(gtx layout.Context) layout.Dimensions {
				if !online {
					return layout.Dimensions{}
				}
				d := gtx.Dp(7)
				fillCircle(gtx.Ops, float32(d)/2, float32(d)/2, float32(d)/2, colGreen)
				return layout.Dimensions{Size: image.Pt(d, d)}
			})
			st := clip.Rect{Max: d.Size}.Push(gtx.Ops)
			pp := pointer.PassOp{}.Push(gtx.Ops)
			event.Op(gtx.Ops, h)
			pp.Pop()
			st.Pop()
			return d
		})
		dims.Size.Y = r.height
		return dims
	})
	s.drawDrag(gtx, rows, dims.Size)
	return dims
}

func (s *sidebar) layoutImportCard(gtx layout.Context) layout.Dimensions {
	a := s.a
	if a.st.Settings.HideImport || s.xshellCount == 0 {
		return layout.Dimensions{}
	}
	return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return card(gtx, colCard, 12, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(16).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								sz := gtx.Dp(40)
								r := image.Rect(0, 0, sz, sz)
								fillRR(gtx.Ops, r, gtx.Dp(8), alpha(colWindow, .55))
								st := op.Offset(image.Pt(gtx.Dp(10), gtx.Dp(10))).Push(gtx.Ops)
								icon(gtx, icImport, 20, colText)
								st.Pop()
								return layout.Dimensions{Size: r.Max}
							}),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return a.iconBtn(gtx, &s.importClose, icClose, 14, colMuted)
							}),
						)
					}),
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(label(a.th, 16, "Импорт из XShell", colText, font.SemiBold).Layout),
					layout.Rigid(layout.Spacer{Height: 6}.Layout),
					layout.Rigid(label(a.th, 13, "Найдено сессий: "+itoa(s.xshellCount), colMuted, font.Normal).Layout),
					layout.Rigid(label(a.th, 13, "Пароли перенесутся тоже", colMuted, font.Normal).Layout),
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return a.button(gtx, &s.importClk, nil, "Импортировать", 0)
					}),
				)
			})
		})
	})
}

var _ = unit.Dp(0)
