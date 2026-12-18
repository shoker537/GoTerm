package ui

import (
	"image"
	"os"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/io/event"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"GoTerm/internal/store"
)

type imagePoint = image.Point

const (
	pageHome = iota
	pageTerminal
	pageSettings
)

// App is the whole UI.
type App struct {
	w     *app.Window
	th    *material.Theme
	st    *store.Store
	anims map[any]*anim

	qmu   sync.Mutex
	queue []func()

	tabs    []*Tab
	active  *Tab
	nextTab int
	page    int

	clipText  string
	maximized bool
	userName  string

	sb   sidebar
	home homePage
	set  settingsPage

	minClk, maxClk, closeClk, addTabClk widget.Clickable

	menu  *ctxMenu
	modal modal
	ai    *aiPanel

	toastText string
	toastAt   time.Time

	search       searchBar
	mouse        image.Point
	termOrigin   image.Point
	lastPointerY int
}

// New creates the app for window w.
func New(w *app.Window) *App {
	a := &App{w: w, th: newTheme(), st: store.Load(), anims: map[any]*anim{}}
	a.userName = os.Getenv("USERNAME")
	a.sb.init(a)
	a.ai = newAIPanel(a)
	return a
}

// post runs f on the UI goroutine.
func (a *App) post(f func()) {
	a.qmu.Lock()
	a.queue = append(a.queue, f)
	a.qmu.Unlock()
	a.w.Invalidate()
}

func (a *App) drain() {
	a.qmu.Lock()
	q := a.queue
	a.queue = nil
	a.qmu.Unlock()
	for _, f := range q {
		f()
	}
}

func (a *App) save() {
	if err := a.st.Save(); err != nil {
		a.toast("Не удалось сохранить: " + err.Error())
	}
}

func (a *App) toast(s string) {
	a.toastText, a.toastAt = s, time.Now()
	a.w.Invalidate()
}

// Run is the event loop.
func (a *App) Run() error {
	var ops op.Ops
	for {
		switch e := a.w.Event().(type) {
		case app.DestroyEvent:
			a.save()
			return e.Err
		case app.ConfigEvent:
			a.maximized = e.Config.Mode == app.Maximized
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			a.drain()
			a.layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

func (a *App) onShortcut(name string) {
	switch name {
	case "ctrl+shift+t":
		sh := localShells()[0]
		a.openLocal(sh[0], sh[1])
	case "ctrl+shift+w":
		if a.active != nil {
			a.closeTab(a.active)
		}
	case "ctrl+shift+f":
		a.openSearch()
	case "nexttab", "prevtab":
		for i, t := range a.tabs {
			if t == a.active {
				d := 1
				if name == "prevtab" {
					d = len(a.tabs) - 1
				}
				a.active = a.tabs[(i+d)%len(a.tabs)]
				a.active.View.Focus()
				break
			}
		}
	case "zoomin", "zoomout", "zoomreset":
		s := &a.st.Settings
		switch name {
		case "zoomin":
			s.FontSize = min(s.FontSize+1, 40)
		case "zoomout":
			s.FontSize = max(s.FontSize-1, 8)
		default:
			s.FontSize = 14
		}
		for _, t := range a.tabs {
			a.applyViewSettings(t.View)
		}
		a.toast("Размер шрифта: " + itoa(int(s.FontSize)))
		a.save()
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func (a *App) layout(gtx layout.Context) {
	sz := gtx.Constraints.Max
	paint.Fill(gtx.Ops, colWindow) // unbounded: also covers area exposed while resizing
	layout.Flex{}.Layout(gtx,
		layout.Rigid(a.sb.layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			s := image.Pt(gtx.Dp(1), gtx.Constraints.Max.Y)
			fillRect(gtx.Ops, image.Rectangle{Max: s}, colBorder)
			return layout.Dimensions{Size: s}
		}),
		layout.Flexed(1, a.layoutBody),
	)
	if a.menu != nil {
		a.menu.layout(gtx, a)
	}
	if a.modal != nil {
		a.layoutModal(gtx)
	}
	a.layoutToast(gtx)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &a.mouse, Kinds: pointer.Move | pointer.Press | pointer.Drag})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			a.mouse = e.Position.Round()
		}
	}
	ms := clip.Rect{Max: sz}.Push(gtx.Ops)
	pp := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &a.mouse)
	pp.Pop()
	ms.Pop()
	if a.clipText != "" {
		writeClipboard(gtx, a.clipText)
		a.clipText = ""
	}
}

func (a *App) layoutMain(gtx layout.Context) layout.Dimensions {
	fillRect(gtx.Ops, image.Rectangle{Max: gtx.Constraints.Max}, colMain)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(a.layoutHeader),
		layout.Rigid(divider),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch {
			case a.page == pageSettings:
				return a.set.layout(gtx, a)
			case a.page == pageTerminal && a.active != nil:
				return a.layoutTerminal(gtx, a.active)
			}
			return a.home.layout(gtx, a)
		}),
	)
}

// ---- header with tabs and window controls ----

func (a *App) layoutHeader(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(56)
	sz := image.Pt(gtx.Constraints.Max.X, h)
	gtx.Constraints = layout.Exact(sz)
	st := clip.Rect{Max: sz}.Push(gtx.Ops)
	system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
	st.Pop()
	for a.minClk.Clicked(gtx) {
		a.w.Perform(system.ActionMinimize)
	}
	for a.maxClk.Clicked(gtx) {
		if a.maximized {
			a.w.Perform(system.ActionUnmaximize)
		} else {
			a.w.Perform(system.ActionMaximize)
		}
	}
	for a.closeClk.Clicked(gtx) {
		a.w.Perform(system.ActionClose)
	}
	for a.addTabClk.Clicked(gtx) {
		a.openNewTabMenu(image.Pt(gtx.Dp(300), gtx.Dp(52)))
	}
	return layout.Inset{Left: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return hrow(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = h
				if a.page == pageTerminal && len(a.tabs) > 0 {
					return a.layoutTabs(gtx)
				}
				ic, title := icDashboard, "Главная"
				if a.page == pageSettings {
					ic, title = icSettings, "Настройки"
				}
				return hrow(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return icon(gtx, ic, 22, colMuted) }),
					layout.Rigid(layout.Spacer{Width: 12}.Layout),
					layout.Rigid(label(a.th, 17, title, rgb(0xB8B8BE), font.Medium).Layout),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return a.iconBtn(gtx, &a.addTabClk, icAdd, 18, colMuted)
			}),
			layout.Rigid(layout.Spacer{Width: 12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.winBtn(gtx, &a.minClk, 0) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.winBtn(gtx, &a.maxClk, 1) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.winBtn(gtx, &a.closeClk, 2) }),
		)
	})
}

func (a *App) winBtn(gtx layout.Context, clk *widget.Clickable, kind int) layout.Dimensions {
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(clk).to(gtx, b2f(clk.Hovered()), 20)
		sz := image.Pt(gtx.Dp(46), gtx.Dp(56))
		bg := alpha(colCardHi, h)
		if kind == 2 {
			bg = alpha(rgb(0xC42B1C), h)
		}
		fillRect(gtx.Ops, image.Rectangle{Max: sz}, bg)
		st := op.Offset(image.Pt((sz.X-gtx.Dp(10))/2, (sz.Y-gtx.Dp(10))/2)).Push(gtx.Ops)
		drawWinGlyph(gtx, kind, mix(colMuted, colText, h))
		st.Pop()
		return layout.Dimensions{Size: sz}
	})
}

func (a *App) layoutTabs(gtx layout.Context) layout.Dimensions {
	var children []layout.FlexChild
	for _, t := range a.tabs {
		t := t
		for t.tabClk.Clicked(gtx) {
			a.active = t
			t.View.Focus()
		}
		for t.closeClk.Clicked(gtx) {
			defer a.closeTab(t)
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.layoutTab(gtx, t) }))
		children = append(children, layout.Rigid(layout.Spacer{Width: 6}.Layout))
	}
	return hrow(gtx, children...)
}

func (a *App) layoutTab(gtx layout.Context, t *Tab) layout.Dimensions {
	ap := t.appear.to(gtx, 1, 10)
	act := a.active == t
	return t.tabClk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(&t.tabClk).to(gtx, b2f(t.tabClk.Hovered()), 18)
		m := op.Record(gtx.Ops)
		gtx.Constraints.Max.X = gtx.Dp(220)
		dims := layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return hrow(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					s := gtx.Dp(8)
					c := colGreen
					switch t.state {
					case tabConnecting:
						ph := float32(gtx.Now.Sub(t.started).Seconds())
						c = alpha(colOrange, 0.5+0.5*float32(sin(ph*6)))
						gtx.Execute(op.InvalidateCmd{})
					case tabClosed:
						c = colDim
					case tabError:
						c = colRed
					}
					fillCircle(gtx.Ops, float32(s)/2, float32(s)/2, float32(s)/2, c)
					return layout.Dimensions{Size: image.Pt(s, s)}
				}),
				layout.Rigid(layout.Spacer{Width: 9}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					c := mix(colMuted, colText, max(h, b2f(act)))
					return label(a.th, 13, t.Title, c, font.Medium).Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: 4}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.iconBtn(gtx, &t.closeClk, icClose, 13, alpha(colMuted, max(h, b2f(act))))
				}),
			)
		})
		call := m.Stop()
		w := int(float32(dims.Size.X) * easeOut(ap))
		r := image.Rect(0, 0, w, dims.Size.Y)
		defer clip.Rect(r).Push(gtx.Ops).Pop()
		if act {
			fillRR(gtx.Ops, r, gtx.Dp(8), colCard)
			strokeRR(gtx.Ops, r, gtx.Dp(8), float32(gtx.Dp(1)), colBorder)
		} else {
			fillRR(gtx.Ops, r, gtx.Dp(8), alpha(colCard, h*0.6))
		}
		pointer.CursorPointer.Add(gtx.Ops)
		call.Add(gtx.Ops)
		return layout.Dimensions{Size: image.Pt(w, dims.Size.Y)}
	})
}

// ---- prompter (called from background goroutines) ----

func (a *App) Secret(title, message string) (string, bool) {
	ch := make(chan promptResult, 1)
	a.post(func() { a.openPrompt(title, message, true, ch) })
	r := <-ch
	return r.text, r.ok
}

func (a *App) Confirm(title, message string) bool {
	ch := make(chan promptResult, 1)
	a.post(func() { a.openPrompt(title, message, false, ch) })
	return (<-ch).ok
}

var _ = unit.Dp(0)
