package ui

import (
	"GoTerm/internal/store"
	"gioui.org/layout"
	"gioui.org/widget"
	"strings"
)

type folderDialog struct {
	rename       string
	host         *store.Host
	name         widget.Editor
	create, back widget.Clickable
	list         layout.List
	groups       []string
	buttons      []widget.Clickable
	closed       bool
}

func (a *App) openFolderDialog(h *store.Host) {
	d := &folderDialog{host: h}
	d.name.SingleLine = true
	d.list.Axis = layout.Vertical
	if h != nil {
		for _, g := range a.st.Groups() {
			if g != "" {
				d.groups = append(d.groups, g)
			}
		}
		d.groups = append(d.groups, "")
		d.buttons = make([]widget.Clickable, len(d.groups))
	}
	a.openModal(d)
}
func (d *folderDialog) title() string {
	if d.rename != "" {
		return "Переименовать папку"
	}
	if d.host != nil {
		return "Переместить в папку"
	}
	return "Новая папка"
}
func (d *folderDialog) done() bool { return d.closed }
func (d *folderDialog) cancel()    { d.closed = true }
func (d *folderDialog) apply(a *App, g string) {
	if d.host != nil {
		a.st.RememberFolder(d.host.Group)
		d.host.Group = g
	}
	a.st.RememberFolder(g)
	if d.host == nil {
		// An empty folder cannot match a host search.
		a.sb.search.SetText("")
	}
	a.sb.revealFolder = &g
	if a.sb.collapsed(g) {
		a.sb.toggle(g)
	} else {
		a.save()
	}
	d.closed = true
	a.w.Invalidate()
}
func (d *folderDialog) body(gtx layout.Context, a *App) layout.Dimensions {
	if d.back.Clicked(gtx) {
		d.cancel()
	}
	if d.create.Clicked(gtx) {
		name := strings.TrimSpace(d.name.Text())
		exists := strings.EqualFold(name, "Без папки")
		for _, g := range a.st.Groups() {
			if g != d.rename && strings.EqualFold(name, g) {
				exists = true
			}
		}
		switch {
		case name == "":
			a.toast("Введите название папки")
		case exists:
			a.toast("Выберите другое название папки")
		case d.rename != "":
			if name != d.rename {
				a.changeFolder(d.rename, name)
			}
			d.closed = true
		default:
			d.apply(a, name)
		}
	}
	for i := range d.buttons {
		if d.buttons[i].Clicked(gtx) {
			d.apply(a, d.groups[i])
			break
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.field(gtx, &d.name, "Название папки", icFolder)
		}),
		layout.Rigid(layout.Spacer{Height: 12}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			title, ic := "Создать", icAdd
			if d.rename != "" {
				title, ic = "Переименовать", icEdit
			}
			if d.host != nil {
				title = "Создать и переместить"
			}
			return hrow(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.button(gtx, &d.create, ic, title, 0) }),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.button(gtx, &d.back, nil, "Отмена", 1) }))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if d.host == nil {
				return layout.Dimensions{}
			}
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(280))
			return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return d.list.Layout(gtx, len(d.groups), func(gtx layout.Context, i int) layout.Dimensions {
					g := d.groups[i]
					title := g
					if g == "" {
						title = "Без папки"
					}
					return a.navItem(gtx, &d.buttons[i], icFolder, a.folderColor(g), title, g == d.host.Group, nil)
				})
			})
		}))
}
