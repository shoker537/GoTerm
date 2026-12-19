package ui

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"

	"GoTerm/internal/store"
)

func (a *App) openNewTabMenu(p image.Point) {
	var items []*menuItem
	for _, sh := range localShells() {
		sh := sh
		items = append(items, &menuItem{ic: icTerminal, text: sh[0], action: func() { a.openLocal(sh[0], sh[1]) }})
	}
	items = append(items, &menuItem{sep: true},
		&menuItem{ic: icBolt, text: "Быстрое подключение", action: a.openQuickConnect},
		&menuItem{ic: icAdd, text: "Новый хост", action: func() { a.openHostEditor(nil) }},
	)
	for _, h := range a.st.Recent(5) {
		if h.LastUsed.IsZero() {
			continue
		}
		h := h
		if len(items) == len(localShells())+3 {
			items = append(items, &menuItem{sep: true})
		}
		items = append(items, &menuItem{ic: icHistory, text: h.Title(), hint: h.Host, action: func() { a.openHost(h) }})
	}
	a.showMenu(p, items)
}

func (a *App) openTermMenu(t *Tab, p image.Point) {
	v := t.View
	sel := v.HasSelection()
	items := []*menuItem{
		{ic: icCopy, text: "Копировать", hint: "Ctrl+Shift+C", disabled: !sel, action: v.Copy},
		{ic: icPaste, text: "Вставить", hint: "Ctrl+V", action: v.Paste},
		{ic: icSelectAll, text: "Выделить всё", action: v.SelectAll},
		{sep: true},
		{ic: icFind, text: "Найти", hint: "Ctrl+Shift+F", action: a.openSearch},
		{ic: icSparkle, text: "Спросить ИИ о выделенном", disabled: !sel, action: func() { a.ai.askAbout(v.SelectedText()) }},
		{ic: icChat, text: "Объяснить последний вывод", action: func() { a.ai.explainOutput(t) }},
		{sep: true},
		{ic: icClear, text: "Очистить экран", action: func() {
			t.T.Lock()
			t.T.ClearScreen()
			t.T.Unlock()
			v.ClearSelection()
		}},
	}
	if t.Host != nil || t.state != tabOnline {
		items = append(items, &menuItem{ic: icRefresh, text: "Переподключить", action: func() { a.connect(t) }})
	}
	items = append(items, &menuItem{ic: icClose, text: "Закрыть вкладку", hint: "Ctrl+Shift+W", action: func() { a.closeTab(t) }})
	a.showMenu(a.mouse, items)
}

func (a *App) openHostMenu(h *store.Host, p image.Point) {
	a.showMenu(a.mouse, []*menuItem{
		{ic: icPlay, text: "Подключиться", action: func() { a.openHost(h) }},
		{ic: icFolder, text: "Переместить в папку…", action: func() { a.openFolderDialog(h) }},
		{ic: icEdit, text: "Изменить", action: func() { a.openHostEditor(h) }},
		{ic: icCopy, text: "Копировать адрес", hint: h.Address(), action: func() { a.clipText = h.Address() }},
		{sep: true},
		{ic: icDelete, text: "Удалить", action: func() {
			ch := make(chan promptResult, 1)
			a.openPrompt("Удалить хост?", "«"+h.Title()+"» будет удалён из списка.", false, ch)
			go func() {
				if (<-ch).ok {
					a.post(func() { a.st.Remove(h.ID); a.save() })
				}
			}()
		}},
	})
}

func (a *App) importXShell() {
	go func() {
		hosts, withPass, err := store.ImportXShell(store.XShellDirs())
		a.post(func() {
			if err != nil {
				a.toast("Ошибка импорта: " + err.Error())
				return
			}
			n := a.st.Merge(hosts)
			a.save()
			a.st.Settings.HideImport = true
			a.toast("Импортировано сессий: " + itoa(n) + " · с паролем: " + itoa(withPass))
		})
	}()
}

// ---- host editor ----

type hostEditor struct {
	h                                        *store.Host
	name, group, host, port, user, pass, key widget.Editor
	saveC, connC, cancelC                    widget.Clickable
	closed                                   bool
	list                                     widget.List
}

func (a *App) openHostEditor(h *store.Host) {
	e := &hostEditor{h: h}
	for _, ed := range []*widget.Editor{&e.name, &e.group, &e.host, &e.port, &e.user, &e.pass, &e.key} {
		ed.SingleLine = true
	}
	e.pass.Mask = '•'
	e.port.SetText("22")
	e.list.Axis = layout.Vertical
	if h != nil {
		e.name.SetText(h.Name)
		e.group.SetText(h.Group)
		e.host.SetText(h.Host)
		e.port.SetText(strconv.Itoa(h.Port))
		e.user.SetText(h.User)
		e.pass.SetText(string(h.Password))
		e.key.SetText(h.KeyPath)
	}
	a.openModal(e)
}

func (e *hostEditor) title() string {
	if e.h == nil {
		return "Новый хост"
	}
	return "Изменить хост"
}
func (e *hostEditor) done() bool { return e.closed }
func (e *hostEditor) cancel()    { e.closed = true }

func (e *hostEditor) apply(a *App) *store.Host {
	host := strings.TrimSpace(e.host.Text())
	if host == "" {
		a.toast("Укажите адрес хоста")
		return nil
	}
	h := e.h
	if h == nil {
		h = &store.Host{ID: store.NewID()}
		a.st.Hosts = append(a.st.Hosts, h)
	}
	h.Name = strings.TrimSpace(e.name.Text())
	a.st.RememberFolder(h.Group)
	h.Group = strings.TrimSpace(e.group.Text())
	a.st.RememberFolder(h.Group)
	h.Host = host
	h.Port, _ = strconv.Atoi(strings.TrimSpace(e.port.Text()))
	if h.Port == 0 {
		h.Port = 22
	}
	h.User = strings.TrimSpace(e.user.Text())
	h.Password = store.Secret(e.pass.Text())
	h.KeyPath = strings.TrimSpace(e.key.Text())
	a.save()
	e.closed = true
	return h
}

func (e *hostEditor) body(gtx layout.Context, a *App) layout.Dimensions {
	for e.cancelC.Clicked(gtx) {
		e.closed = true
	}
	for e.saveC.Clicked(gtx) {
		e.apply(a)
	}
	for e.connC.Clicked(gtx) {
		if h := e.apply(a); h != nil {
			a.openHost(h)
		}
	}
	f := func(cap string, ed *widget.Editor, hint string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.labeled(gtx, cap, func(gtx layout.Context) layout.Dimensions { return a.field(gtx, ed, hint, nil) })
			})
		})
	}
	two := func(l, r layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx, layout.Flexed(1, l), layout.Rigid(layout.Spacer{Width: 12}.Layout), layout.Flexed(0.45, r))
		})
	}
	col := func(cap string, ed *widget.Editor, hint string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.labeled(gtx, cap, func(gtx layout.Context) layout.Dimensions { return a.field(gtx, ed, hint, nil) })
			})
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		two(col("Название", &e.name, "Мой сервер"), col("Папка", &e.group, "Без папки")),
		two(col("Хост", &e.host, "example.com или IP"), col("Порт", &e.port, "22")),
		two(col("Пользователь", &e.user, "root"), col("Пароль", &e.pass, "необязательно")),
		f("Приватный ключ (путь)", &e.key, `C:\Users\…\.ssh\id_ed25519 — или пусто`),
		layout.Rigid(label(a.th, 12, "Пароли хранятся зашифрованными (Windows DPAPI)", colDim, font.Normal).Layout),
		layout.Rigid(layout.Spacer{Height: 18}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return hrow(gtx,
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.button(gtx, &e.cancelC, nil, "Отмена", 0) }),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.button(gtx, &e.saveC, nil, "Сохранить", 0)
				}),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.button(gtx, &e.connC, icPlay, "Подключиться", 1)
				}),
			)
		}),
	)
}

// ---- quick connect ----

type quickConnect struct {
	ed        widget.Editor
	go_, canc widget.Clickable
	closed    bool
	focused   bool
}

func (a *App) openQuickConnect() {
	q := &quickConnect{}
	q.ed.SingleLine, q.ed.Submit = true, true
	a.openModal(q)
}

func (q *quickConnect) title() string { return "Быстрое подключение" }
func (q *quickConnect) done() bool    { return q.closed }
func (q *quickConnect) cancel()       { q.closed = true }

func parseTarget(s string) *store.Host {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "ssh "))
	if s == "" {
		return nil
	}
	h := &store.Host{Port: 22, ID: store.NewID()}
	if u, rest, ok := strings.Cut(s, "@"); ok {
		h.User, s = u, rest
	}
	if hp, p, ok := strings.Cut(s, ":"); ok && !strings.Contains(p, ":") {
		s = hp
		h.Port, _ = strconv.Atoi(p)
	}
	h.Host = s
	return h
}

func (q *quickConnect) body(gtx layout.Context, a *App) layout.Dimensions {
	if !q.focused {
		q.focused = true
		gtx.Execute(focusCmd(&q.ed))
	}
	submit := false
	for {
		e, ok := q.ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := e.(widget.SubmitEvent); ok {
			submit = true
		}
	}
	for q.go_.Clicked(gtx) {
		submit = true
	}
	for q.canc.Clicked(gtx) {
		q.closed = true
	}
	if submit {
		if h := parseTarget(q.ed.Text()); h != nil {
			q.closed = true
			h.Name = h.Address()
			a.openHost(h)
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.field(gtx, &q.ed, "user@host:port", icBolt)
		}),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(label(a.th, 12, "Например: root@192.168.0.2 или admin@server.ru:2222", colDim, font.Normal).Layout),
		layout.Rigid(layout.Spacer{Height: 18}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return hrow(gtx,
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.button(gtx, &q.canc, nil, "Отмена", 0) }),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.button(gtx, &q.go_, icPlay, "Подключиться", 1)
				}),
			)
		}),
	)
}
