package ui

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"gioui.org/widget"

	"GoTerm/internal/sess"
	"GoTerm/internal/store"
	"GoTerm/internal/term"
)

type tabState int

const (
	tabConnecting tabState = iota
	tabOnline
	tabClosed
	tabError
)

// Tab is one terminal session.
type Tab struct {
	lastOut  atomic.Int64
	ID       int
	Title    string
	Host     *store.Host
	LocalCmd string
	T        *term.Terminal
	View     *TermView
	s        sess.Session
	out      chan []byte
	state    tabState
	stage    sess.Stage
	err      string
	started  time.Time
	onlineAt time.Time
	cancel   context.CancelFunc
	gen      int

	tabClk, closeClk, retryClk, dismissClk widget.Clickable
	appear                                 anim
	exit                                   *tabExit
}

func (a *App) newTab(title string) *Tab {
	a.nextTab++
	t := &Tab{ID: a.nextTab, Title: title}
	t.T = term.New(120, 30)
	t.T.MaxSB = a.st.Settings.Scrollback
	t.View = NewTermView(a.th, t.T)
	a.applyViewSettings(t.View)
	t.View.Send = t.send
	t.View.OnResize = func(c, r int) {
		if t.s != nil {
			go t.s.Resize(c, r)
		}
	}
	t.View.OnMenu = func(p imagePoint) { a.openTermMenu(t, p) }
	t.View.OnShortcut = a.onShortcut
	t.T.Reply = t.send
	t.T.Changed = a.w.Invalidate
	t.T.OnClipboard = func(s string) { a.post(func() { a.clipText = s }) }
	t.T.OnTitle = func(s string) {
		if t.Host == nil && s != "" {
			a.post(func() { t.Title = s })
		}
	}
	t.appear.from(0)
	a.tabs = append(a.tabs, t)
	a.selectTab(t)
	return t
}

func (a *App) applyViewSettings(v *TermView) {
	s := a.st.Settings
	v.Family = s.FontFamily
	if v.Family == "" {
		v.Family = "Consolas"
	}
	v.Size = s.FontSize
	v.CursorStyle = s.CursorStyle
	v.CursorBlink = s.CursorBlink
	v.CopyOnSel = s.CopyOnSelect
}

func (t *Tab) send(b []byte) {
	if t.out == nil {
		return
	}
	cp := append([]byte(nil), b...)
	select {
	case t.out <- cp:
	default:
	}
}

// startIO pumps data between the session and the terminal.
func (a *App) startIO(t *Tab, s sess.Session) {
	t.s = s
	out := make(chan []byte, 1024)
	t.out = out
	gen := t.gen
	go func() {
		for b := range out {
			if _, err := s.Write(b); err != nil {
				return
			}
		}
	}()
	if c, r := t.View.GridSize(); c > 0 {
		go s.Resize(c, r)
	}
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, err := s.Read(buf)
			if n > 0 {
				t.lastOut.Store(time.Now().UnixNano())
				t.T.Write(buf[:n])
			}
			if err != nil {
				a.post(func() {
					if t.gen != gen {
						return
					}
					t.state = tabClosed
					t.T.Write([]byte("\r\n\x1b[0m\x1b[38;5;244m── сеанс завершён ── нажмите «Переподключить» в меню или закройте вкладку\x1b[0m\r\n"))
				})
				return
			}
		}
	}()
}

// connect (re)starts the tab's session.
func (a *App) connect(t *Tab) {
	t.gen++
	if t.cancel != nil {
		t.cancel()
	}
	if t.s != nil {
		t.s.Close()
		t.s = nil
	}
	if t.out != nil {
		close(t.out)
		t.out = nil
	}
	t.err = ""
	t.started = time.Now()
	t.stage = sess.StageDial
	if t.Host == nil {
		c, r := t.View.GridSize()
		if c == 0 {
			c, r = 120, 30
		}
		l, err := sess.StartLocal(t.LocalCmd, c, r)
		if err != nil {
			t.state, t.err = tabError, err.Error()
			return
		}
		t.state, t.onlineAt = tabOnline, time.Now()
		a.startIO(t, l)
		return
	}
	t.state = tabConnecting
	h := *t.Host
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.cancel = cancel
	gen := t.gen
	c, r := t.View.GridSize()
	cfg := sess.SSHConfig{Host: h.Host, Port: h.Port, User: h.User, Password: string(h.Password), KeyPath: h.KeyPath,
		Passphrase: string(h.Passphrase), KnownHosts: a.st.KnownHostsPath(), Cols: max(c, 80), Rows: max(r, 24)}
	go func() {
		start := time.Now()
		ss, err := sess.DialSSH(ctx, cfg, func(s sess.Stage) {
			a.post(func() {
				if t.gen == gen {
					t.stage = s
				}
			})
		}, a)
		// let the animation breathe a little
		if d := time.Since(start); err == nil && d < 900*time.Millisecond {
			time.Sleep(900*time.Millisecond - d)
		}
		a.post(func() {
			if t.gen != gen {
				if ss != nil {
					ss.Close()
				}
				return
			}
			if err != nil {
				t.state, t.err = tabError, err.Error()
				return
			}
			t.state, t.onlineAt = tabOnline, time.Now()
			t.stage = sess.StageReady
			if ss.Notice != "" {
				t.T.Write([]byte("\x1b[38;5;244m" + ss.Notice + "\x1b[0m\r\n"))
			}
			t.Host.LastUsed = time.Now()
			if cfg.User != h.User && t.Host.User == "" {
				t.Host.User = cfg.User
			}
			a.save()
			a.startIO(t, ss)
			t.View.Focus()
		})
	}()
}

func (a *App) closeTab(t *Tab) {
	if t == nil || t.exit != nil {
		return
	}
	if t == a.settingsTab {
		a.beginTabExit(t, len(a.tabs))
		a.settingsTab = nil
		if a.page == pageSettings {
			a.selectTab(a.active)
		}
		return
	}
	t.gen++
	if t.cancel != nil {
		t.cancel()
	}
	if t.s != nil {
		go t.s.Close()
	}
	if t.out != nil {
		close(t.out)
		t.out = nil
	}
	for i, x := range a.tabs {
		if x == t {
			a.beginTabExit(t, i)
			a.tabs = append(a.tabs[:i], a.tabs[i+1:]...)
			if a.active == t {
				a.active = nil
				if len(a.tabs) > 0 {
					a.active = a.tabs[min(i, len(a.tabs)-1)]
					if a.page == pageTerminal {
						a.selectTab(a.active)
					}
				} else {
					if a.page == pageTerminal {
						a.selectTab(a.settingsTab)
					}
				}
			}
			break
		}
	}
}

// openHost starts an SSH tab.
func (a *App) openHost(h *store.Host) {
	t := a.newTab(h.Title())
	t.Host = h
	a.connect(t)
}

// openLocal starts a local shell tab.
func (a *App) openLocal(name, cmd string) {
	t := a.newTab(name)
	t.LocalCmd = cmd
	a.connect(t)
}

var _ = fmt.Sprint
