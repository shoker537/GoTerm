package ui

import (
	"fmt"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image/color"
)

func (a *App) openFolderMenu(g string) {
	a.showMenu(a.mouse, []*menuItem{
		{ic: icFolder, text: "Изменить цвет…", action: func() { a.openModal(&folderPalette{group: g}) }},
		{ic: icEdit, text: "Переименовать…", action: func() {
			d := &folderDialog{rename: g}
			d.name.SingleLine = true
			d.name.SetText(g)
			a.openModal(d)
		}},
		{sep: true},
		{ic: icDelete, text: "Удалить папку…", action: func() {
			d := &deleteFolderDialog{group: g}
			for _, h := range a.st.Hosts {
				if h.Group == g {
					d.count++
				}
			}
			a.openModal(d)
		}},
	})
}

type deleteFolderDialog struct {
	group            string
	count            int
	remove           widget.Bool
	confirm, dismiss widget.Clickable
	closed           bool
}

func (d *deleteFolderDialog) title() string { return "Удалить папку?" }
func (d *deleteFolderDialog) done() bool    { return d.closed }
func (d *deleteFolderDialog) cancel()       { d.closed = true }

func (d *deleteFolderDialog) body(gtx layout.Context, a *App) layout.Dimensions {
	if d.dismiss.Clicked(gtx) {
		d.cancel()
	}
	if !d.closed && d.confirm.Clicked(gtx) {
		if d.remove.Value {
			hosts := a.st.Hosts
			kept := hosts[:0]
			for _, h := range hosts {
				if h.Group != d.group {
					kept = append(kept, h)
				}
			}
			clear(hosts[len(kept):])
			a.st.Hosts = kept
		}
		a.changeFolder(d.group, "")
		d.closed = true
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := label(a.th, 14, "Папка «"+d.group+"» будет удалена.", colMuted, font.Normal)
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.count == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				c := material.CheckBox(a.th, &d.remove, fmt.Sprintf("Удалить подключения из папки (%d)", d.count))
				c.IconColor = colBlue
				c.TextSize = 14
				return c.Layout(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.count == 0 {
				return layout.Dimensions{}
			}
			msg := "Подключения останутся в разделе «Без папки»."
			if d.remove.Value {
				msg = "Восстановить удалённые подключения будет нельзя."
			}
			l := label(a.th, 13, msg, colMuted, font.Normal)
			l.MaxLines = 0
			return l.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: 18}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.button(gtx, &d.dismiss, nil, "Отмена", 0) }),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					txt := "Удалить папку"
					if d.remove.Value {
						txt = "Удалить всё"
					}
					return a.button(gtx, &d.confirm, nil, txt, 2)
				}),
			)
		}),
	)
}

// An empty destination removes the folder and ungroups its hosts.
func (a *App) changeFolder(old, next string) {
	if old == "" || old == next {
		return
	}
	set := &a.st.Settings
	for _, h := range a.st.Hosts {
		if h.Group == old {
			h.Group = next
		}
	}
	for _, list := range []*[]string{&set.Folders, &set.Collapsed} {
		out := (*list)[:0]
		for _, g := range *list {
			if g == old {
				if next == "" {
					continue
				}
				g = next
			}
			out = append(out, g)
		}
		*list = out
	}
	if next != "" {
		a.st.RememberFolder(next)
		if c, ok := set.FolderColors[old]; ok {
			set.FolderColors[next] = c
		}
		if an := a.sb.groupAnim[old]; an != nil {
			a.sb.groupAnim[next] = an
		}
		a.sb.revealFolder = &next
	}
	delete(set.FolderColors, old)
	delete(a.sb.groupAnim, old)
	delete(a.sb.groupClk, old)
	a.save()
	a.w.Invalidate()
}

var folderColors = [...]struct {
	key, label string
	tint       color.NRGBA
}{
	{"", "Системный акцент", color.NRGBA{}},
	{"red", "Красный", color.NRGBA{255, 117, 123, 255}},
	{"orange", "Оранжевый", color.NRGBA{255, 165, 94, 255}},
	{"yellow", "Жёлтый", color.NRGBA{249, 211, 103, 255}},
	{"green", "Зелёный", color.NRGBA{104, 211, 145, 255}},
	{"teal", "Бирюзовый", color.NRGBA{80, 211, 211, 255}},
	{"blue", "Синий", color.NRGBA{110, 170, 255, 255}},
	{"purple", "Фиолетовый", color.NRGBA{187, 146, 255, 255}},
	{"pink", "Розовый", color.NRGBA{249, 144, 198, 255}},
}

func (a *App) folderColor(g string) color.NRGBA {
	key := a.st.Settings.FolderColors[g]
	for _, c := range folderColors {
		if key != "" && c.key == key {
			return c.tint
		}
	}
	return colBlue
}

type folderPalette struct {
	group   string
	buttons [len(folderColors)]widget.Clickable
	list    layout.List
	closed  bool
}

func (d *folderPalette) title() string { return "Цвет папки" }
func (d *folderPalette) done() bool    { return d.closed }
func (d *folderPalette) cancel()       { d.closed = true }
func (d *folderPalette) body(gtx layout.Context, a *App) layout.Dimensions {
	set := &a.st.Settings
	for i := range d.buttons {
		if d.buttons[i].Clicked(gtx) {
			key := folderColors[i].key
			if key == "" {
				delete(set.FolderColors, d.group)
			} else {
				if set.FolderColors == nil {
					set.FolderColors = make(map[string]string)
				}
				set.FolderColors[d.group] = key
			}
			a.save()
			d.closed = true
			a.w.Invalidate()
			break
		}
	}
	d.list.Axis = layout.Vertical
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(38)*len(folderColors))
	return d.list.Layout(gtx, len(folderColors), func(gtx layout.Context, i int) layout.Dimensions {
		c := folderColors[i]
		if c.key == "" {
			c.tint = colBlue
		}
		return a.navItem(gtx, &d.buttons[i], icFolder, c.tint, c.label, set.FolderColors[d.group] == c.key, nil)
	})
}
