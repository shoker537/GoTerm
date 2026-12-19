package ui

import (
	"image"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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

	tabs        []*Tab
	closing     []*Tab
	settingsTab *Tab
	tabStrip    layout.List
	revealTab   *Tab
	active      *Tab
	nextTab     int
	page        int

	clipText        string
	acrylic         bool
	nextAccentCheck time.Time
	maximized       bool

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
		case app.Win32ViewEvent:
			a.acrylic = false
			if e.Valid() {
				// Theme changes send synchronous messages to the HWND owner.
				// Run them on that thread while Gio delivers the view event.
				a.w.Run(func() { a.acrylic = enableAcrylic(e.HWND) })
			}
		case app.ConfigEvent:
			a.maximized = e.Config.Mode == app.Maximized
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if !gtx.Now.Before(a.nextAccentCheck) {
				updateAppearance(a.st.Settings.Theme, a.st.Settings.Accent)
				a.th.Palette.Bg, a.th.Palette.Fg = colMain, colText
				a.th.Palette.ContrastBg = colAccentFill
				a.nextAccentCheck = gtx.Now.Add(time.Second)
			}
			if optionIndex(modes, a.st.Settings.Theme) == 0 || optionIndex(accents, a.st.Settings.Accent) == 0 {
				gtx.Execute(op.InvalidateCmd{At: a.nextAccentCheck})
			}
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
		if t := a.selectedTab(); t != nil {
			a.closeTab(t)
		}
	case "ctrl+shift+f":
		a.openSearch()
	case "nexttab", "prevtab":
		tabs := a.visibleTabs()
		if a.selectedTab() == nil && len(tabs) > 0 {
			i := 0
			if name == "prevtab" {
				i = len(tabs) - 1
			}
			a.selectTab(tabs[i])
			return
		}
		for i, t := range tabs {
			if t == a.selectedTab() {
				d := 1
				if name == "prevtab" {
					d = len(tabs) - 1
				}
				a.selectTab(tabs[(i+d)%len(tabs)])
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
	if a.acrylic && a.st.Settings.Theme != "oled" {
		opacity := float32(.42)
		if colWindow.R < colText.R {
			opacity = .90
		}
		paint.Fill(gtx.Ops, alpha(colWindow, opacity))
		paintAcrylicGrain(gtx.Ops, sz)
	} else {
		paint.Fill(gtx.Ops, colWindow)
	}
	layout.Flex{}.Layout(gtx,
		layout.Rigid(a.sb.layout),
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

// ---- header with tabs and window controls ----

func (a *App) layoutHeader(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(40)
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
		a.openNewTabMenu(image.Pt(a.mouse.X, h))
	}
	return layout.Inset{Left: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return hrow(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = h
				// Keep a draggable area even when the tab strip overflows.
				width := gtx.Constraints.Max.X
				gtx.Constraints.Min.X = 0
				gtx.Constraints.Max.X = max(0, width-gtx.Dp(80))
				tabs := layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, a.layoutTabs)
				drag := clip.Rect(image.Rect(tabs.Size.X, 0, width, h)).Push(gtx.Ops)
				system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
				drag.Pop()
				return layout.Dimensions{Size: image.Pt(width, h)}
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
		sz := image.Pt(gtx.Dp(46), gtx.Dp(40))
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

// Keep terminal-only operations and the last active session independent of settings.
func (a *App) visibleTabs() []*Tab {
	if a.settingsTab == nil {
		return a.tabs
	}
	return append(a.tabs[:len(a.tabs):len(a.tabs)], a.settingsTab)
}
func (a *App) selectedTab() *Tab {
	switch a.page {
	case pageSettings:
		return a.settingsTab
	case pageTerminal:
		return a.active
	}
	return nil
}
func (a *App) openSettings() {
	if a.settingsTab == nil {
		a.settingsTab = &Tab{Title: "Настройки"}
		a.settingsTab.appear.from(0)
	}
	a.selectTab(a.settingsTab)
}
func (a *App) selectTab(t *Tab) {
	a.revealTab = t
	if t == nil {
		a.page = pageHome
		return
	}
	if t == a.settingsTab {
		a.page = pageSettings
		return
	}
	a.active = t
	a.page = pageTerminal
	t.View.Focus()
}
func (a *App) layoutTabs(gtx layout.Context) layout.Dimensions {
	if a.page != pageTerminal && len(a.visibleTabs()) > 0 && a.modal == nil && a.menu == nil {
		for {
			ev, ok := gtx.Event(key.Filter{Name: "W", Required: key.ModCtrl | key.ModShift}, key.Filter{Name: key.NameTab, Required: key.ModCtrl, Optional: key.ModShift})
			if !ok {
				break
			}
			if k, ok := ev.(key.Event); ok && k.State == key.Press {
				switch {
				case k.Name == "W":
					a.onShortcut("ctrl+shift+w")
				case k.Modifiers.Contain(key.ModShift):
					a.onShortcut("prevtab")
				default:
					a.onShortcut("nexttab")
				}
				break
			}
		}
	}
	for _, t := range a.visibleTabs() {
		if t.closeClk.Clicked(gtx) {
			a.closeTab(t)
			break
		}
		if t.tabClk.Clicked(gtx) {
			a.selectTab(t)
		}
	}
	tabs := a.tabStripItems(gtx)
	l := &a.tabStrip
	l.ScrollAnyAxis = true
	l.Alignment = layout.Middle
	l.Gap = gtx.Dp(3)
	if a.revealTab != nil {
		for i, t := range tabs {
			if t == a.revealTab {
				if i <= l.Position.First || i >= l.Position.First+l.Position.Count-1 {
					l.ScrollTo(i)
				}
				break
			}
		}
		a.revealTab = nil
	}
	return l.Layout(gtx, len(tabs), func(gtx layout.Context, i int) layout.Dimensions { return a.layoutTab(gtx, tabs[i]) })
}

func (a *App) layoutTab(gtx layout.Context, t *Tab) layout.Dimensions {
	act := a.selectedTab() == t
	var width float32
	if t.exit != nil {
		gtx = gtx.Disabled()
		act = t.exit.selected
		width = t.exit.width
		defer paint.PushOpacity(gtx.Ops, t.exit.remaining).Pop()
	} else {
		width = easeOut(t.appear.to(gtx, 1, 10))
	}
	return t.tabClk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		h := a.hov(&t.tabClk).to(gtx, b2f(t.tabClk.Hovered()), 18)
		m := op.Record(gtx.Ops)
		gtx.Constraints.Max.X = gtx.Dp(220)
		dims := layout.Inset{Left: 10, Right: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return hrow(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if t == a.settingsTab || (t.exit != nil && t.exit.settings) {
						return icon(gtx, icSettings, 14, colMuted)
					}
					s := gtx.Dp(7)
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
				layout.Rigid(layout.Spacer{Width: 7}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					c := mix(colMuted, colText, max(h, b2f(act)))
					return label(a.th, 13, t.Title, c, font.Medium).Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: 4}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.iconBtn(gtx, &t.closeClk, icClose, 12, alpha(colMuted, max(h, b2f(act))))
				}),
			)
		})
		call := m.Stop()
		w := int(float32(dims.Size.X) * width)
		r := image.Rect(0, 0, w, dims.Size.Y)
		defer clip.Rect(r).Push(gtx.Ops).Pop()
		if act {
			fillRR(gtx.Ops, r, gtx.Dp(6), colSelected)
		} else {
			fillRR(gtx.Ops, r, gtx.Dp(6), alpha(colCardHi, h*0.65))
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
