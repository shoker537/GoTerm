package ui

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"

	"GoTerm/internal/ai"
	"GoTerm/internal/term"
)

const (
	cmdPending = iota
	cmdRunning
	cmdDone
	cmdDenied
	cmdFailed
)

// termTools binds the assistant to the one tab that was on screen when the
// message was sent. All chat mutations happen on the UI thread via a.post.
type termTools struct {
	p      *aiPanel
	c      *chat
	t      *Tab
	gen    int
	target string
	cur    *chatMsg // reply currently receiving text (UI thread only)
}

func newTermTools(p *aiPanel, c *chat, t *Tab) *termTools {
	target := "local Windows PowerShell «" + t.Title + "»"
	lc := strings.ToLower(t.LocalCmd)
	switch {
	case t.Host != nil:
		target = "SSH " + t.Host.Address() + " — «" + t.Title + "»"
	case strings.Contains(lc, "wsl"):
		target = "local WSL Linux shell «" + t.Title + "»"
	case strings.Contains(lc, "cmd.exe"):
		target = "local Windows cmd.exe «" + t.Title + "»"
	}
	return &termTools{p: p, c: c, t: t, gen: t.gen, target: target}
}

func (tt *termTools) Target() string { return tt.target }

func (tt *termTools) Screen(n int) string {
	tt.t.T.Lock()
	s := tt.t.T.LastLines(n)
	tt.t.T.Unlock()
	return tailText(strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n "), 16000)
}

// onUI runs f on the UI thread and waits for it.
func (tt *termTools) onUI(f func()) {
	done := make(chan struct{})
	tt.p.a.post(func() { f(); close(done) })
	<-done
}

// newReply starts a fresh assistant bubble below a command card.
func (tt *termTools) newReply() {
	r := &chatMsg{role: "assistant", streaming: true}
	tt.c.msgs = append(tt.c.msgs, r)
	tt.cur = r
}

func (tt *termTools) Run(ctx context.Context, cmd string, timeoutSec int) (string, error) {
	a := tt.p.a
	card := &chatMsg{role: "cmd", cmd: strings.TrimSpace(cmd), target: tt.target, approve: make(chan int, 1)}
	tt.onUI(func() {
		card.sessionID, card.generation = tt.t.ID, tt.gen
		tt.cur.streaming = false
		tt.c.msgs = append(tt.c.msgs, card)
		if tt.c != tt.p.chats[aiClawd] && tt.c.autoRun && tt.c.autoTabID == tt.t.ID && tt.c.autoGen == tt.gen {
			card.cmdState = cmdRunning
			card.approve <- 1
		}
	})
	var choice int
	select {
	case choice = <-card.approve:
	case <-ctx.Done():
		tt.onUI(func() { card.cmdState = cmdDenied })
		return "", ctx.Err()
	}
	if choice == 0 {
		tt.onUI(func() { card.cmdState = cmdDenied; tt.newReply() })
		return "", errors.New("the user declined to run this command")
	}

	// The tab must still exist and be connected.
	alive := false
	tt.onUI(func() {
		for _, x := range a.tabs {
			if x == tt.t && x.gen == tt.gen && x.state == tabOnline {
				alive = true
			}
		}
	})
	fail := func(msg string) (string, error) {
		tt.onUI(func() { card.cmdState, card.output = cmdFailed, msg; tt.newReply() })
		return "", errors.New(msg)
	}
	if !alive {
		return fail("the terminal session is closed or disconnected")
	}
	T := tt.t.T
	T.Lock()
	_, cy := T.Cursor()
	startRow := T.ScreenAbs() + int64(cy)
	alt := T.AltScreen()
	T.Unlock()
	if alt {
		return fail("the terminal is busy with a full-screen program (vim, htop, less...); ask the user to exit it first")
	}

	sent := time.Now()
	tt.onUI(func() {
		alive = ctx.Err() == nil && tt.t.gen == tt.gen && tt.t.state == tabOnline
		if alive {
			tt.t.send([]byte(card.cmd + "\r"))
		}
	})
	if !alive {
		return fail("the terminal session changed or the request was cancelled")
	}

	deadline := sent.Add(time.Duration(timeoutSec) * time.Second)
	var note string
	var endRow int64
	for {
		select {
		case <-ctx.Done():
			tt.onUI(func() { card.cmdState = cmdFailed; card.output = "остановлено" })
			return "", ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
		now := time.Now()
		last := time.Unix(0, tt.t.lastOut.Load())
		idle := now.Sub(last)
		if last.Before(sent) {
			idle = now.Sub(sent)
		}
		T.Lock()
		_, cy := T.Cursor()
		row := T.ScreenAbs() + int64(cy)
		line := ""
		if l := T.LineAt(row); l != nil {
			line = term.LineString(l)
		}
		alt := T.AltScreen()
		T.Unlock()
		endRow = row
		if !alt && row > startRow && idle > 400*time.Millisecond && promptLike(line) {
			break
		}
		if alt && idle > 2*time.Second {
			note = "[a full-screen program is now open in the terminal; its screen is shown]"
			break
		}
		if now.After(deadline) {
			note = "[still running after the timeout - it may be long-running or waiting for input; output so far is shown. Use read_terminal later to check.]"
			break
		}
	}

	T.Lock()
	if startRow < T.FirstAbs() {
		startRow = T.FirstAbs()
	}
	cols, _ := T.Size()
	var out string
	if T.AltScreen() {
		out = T.LastLines(60)
	} else {
		out = T.Text(term.Pos{Row: startRow, Col: 0}, term.Pos{Row: endRow, Col: cols})
	}
	T.Unlock()
	out = tailText(strings.TrimRight(strings.ReplaceAll(out, "\r\n", "\n"), "\n "), 16000)
	if note != "" {
		out += "\n" + note
	}
	tt.onUI(func() { card.cmdState, card.output = cmdDone, out; tt.newReply() })
	return out, nil
}

// promptLike reports whether a line looks like a shell prompt waiting for input.
func promptLike(line string) bool {
	s := strings.TrimRight(line, " \u00a0")
	if s == "" {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(s)
	return strings.ContainsRune("$#>%❯»➜", r)
}

// tailText keeps the last n bytes of s, on a rune boundary.
func tailText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := len(s) - n
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return "[...earlier output truncated...]\n" + s[i:]
}

func lastLinesOf(s string, n int) string {
	ls := strings.Split(s, "\n")
	if len(ls) > n {
		ls = append([]string{"…"}, ls[len(ls)-n:]...)
	}
	return strings.Join(ls, "\n")
}

// history converts the chat into API messages, including what commands did.
func (p *aiPanel) history(c *chat) []ai.Msg {
	var h []ai.Msg
	for _, x := range c.msgs {
		switch x.role {
		case "user":
			h = append(h, ai.Msg{Role: "user", Text: x.apiText})
		case "assistant":
			h = append(h, ai.Msg{Role: "assistant", Text: x.text})
		case "cmd":
			switch x.cmdState {
			case cmdDone:
				h = append(h, ai.Msg{Role: "assistant", Text: "[I ran in " + x.target + ": " + x.cmd + "]\n```\n" + tailText(x.output, 3000) + "\n```"})
			case cmdDenied:
				h = append(h, ai.Msg{Role: "assistant", Text: "[The user declined the command: " + x.cmd + "]"})
			}
		}
	}
	return h
}

func (p *aiPanel) submit(c *chat, text string) {
	if p.cur == aiGPT && p.a.set.plan.pending {
		p.a.toast("Дождитесь завершения входа в ChatGPT")
		return
	}
	text = strings.TrimSpace(text)
	if text == "" || c.busy {
		return
	}
	m := &chatMsg{role: "user", text: text, apiText: text}
	if c.attachCtx {
		if ctxText, n := p.terminalContext(); ctxText != "" {
			m.apiText = text + "\n\nВывод терминала (последние строки):\n```\n" + ctxText + "\n```"
			m.ctxLines = n
		}
	}
	c.msgs = append(c.msgs, m)
	c.input.SetText("")
	// Only the session that is on screen right now is given to the assistant.
	var tools ai.Tools
	var tt *termTools
	if t := p.a.active; t != nil && p.a.page == pageTerminal && t.state == tabOnline {
		tt = newTermTools(p, c, t)
		tools = tt
	}
	if p.cur == aiClawd {
		p.cw.beginTurn(tt, m.apiText)
		return
	}
	var s ai.Streamer
	st := p.a.st.Settings.AI
	if p.cur == aiClaude {
		s = &ai.Claude{URL: st.ClaudeURL, Key: string(st.ClaudeKey), Model: st.ClaudeModel}
	} else if st.UsePlan {
		s = p.planChat()
	} else {
		s = &ai.OpenAI{URL: st.OpenAIURL, Key: string(st.OpenAIKey), Model: st.OpenAIModel}
	}
	hist := p.history(c)

	reply := &chatMsg{role: "assistant", streaming: true}
	c.msgs = append(c.msgs, reply)
	if tt != nil {
		tt.cur = reply
	}
	current := func() *chatMsg {
		if tt != nil {
			return tt.cur
		}
		return reply
	}
	c.busy = true
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	a := p.a
	go func() {
		err := s.Stream(ctx, hist, tools, func(d string) { a.post(func() { current().text += d }) })
		a.post(func() {
			last := current()
			last.streaming = false
			c.busy = false
			if err != nil && ctx.Err() == nil {
				if strings.TrimSpace(last.text) == "" {
					last.role = "error"
				}
				last.text += "\n" + err.Error()
			}
			kept := c.msgs[:0]
			for _, x := range c.msgs {
				if x.role == "assistant" && strings.TrimSpace(x.text) == "" {
					continue
				}
				kept = append(kept, x)
			}
			c.msgs = kept
		})
	}()
}

// ---- command card ----

func (p *aiPanel) decide(m *chatMsg, v int) {
	if m.cmdState != cmdPending {
		return
	}
	if v == 1 {
		m.cmdState = cmdRunning
	} else {
		m.cmdState = cmdDenied
	}
	select {
	case m.approve <- v:
	default:
	}
}

func (p *aiPanel) layoutCmd(gtx layout.Context, c *chat, m *chatMsg) layout.Dimensions {
	a := p.a
	for m.runC.Clicked(gtx) {
		p.decide(m, 1)
	}
	for c != p.chats[aiClawd] && m.alwaysC.Clicked(gtx) {
		c.autoRun = true
		c.autoTabID, c.autoGen = m.sessionID, m.generation
		p.decide(m, 1)
	}
	for m.denyC.Clicked(gtx) {
		p.decide(m, 0)
	}
	status, scol := "ждёт подтверждения", colYellow
	switch m.cmdState {
	case cmdRunning:
		status, scol = "выполняется", colBlue
	case cmdDone:
		status, scol = "готово", colGreen
	case cmdDenied:
		status, scol = "отклонено", colRed
	case cmdFailed:
		status, scol = "не выполнено", colRed
	}
	mono := func(size float32, s string, col colorNRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			l := label(a.th, unit.Sp(size), s, col, font.Normal)
			l.Font.Typeface = "Consolas"
			l.MaxLines = 0
			return l.Layout(gtx)
		}
	}
	return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return card(gtx, rgb(0x0E0E10), 10, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ch := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return hrow(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return icon(gtx, icTerminal, 14, colMuted) }),
							layout.Rigid(layout.Spacer{Width: 6}.Layout),
							layout.Flexed(1, label(a.th, 12, "Команда · "+m.target, colMuted, font.Medium).Layout),
							layout.Rigid(layout.Spacer{Width: 8}.Layout),
							layout.Rigid(label(a.th, 11, status, scol, font.Medium).Layout),
						)
					}),
					layout.Rigid(layout.Spacer{Height: 8}.Layout),
					layout.Rigid(mono(13, "$ "+m.cmd, rgb(0xCFE3C8))),
				}
				switch m.cmdState {
				case cmdPending:
					ch = append(ch,
						layout.Rigid(layout.Spacer{Height: 10}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return hrow(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.button(gtx, &m.runC, icPlay, "Выполнить", 1)
								}),
								layout.Rigid(layout.Spacer{Width: 8}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if c == p.chats[aiClawd] {
										return layout.Dimensions{}
									}
									return a.button(gtx, &m.alwaysC, nil, "Всегда", 0)
								}),
								layout.Rigid(layout.Spacer{Width: 8}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return a.button(gtx, &m.denyC, nil, "Отклонить", 2)
								}),
							)
						}),
						layout.Rigid(layout.Spacer{Height: 6}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							hint := "«Всегда» — выполнять без вопросов в этой сессии до конца чата"
							if c == p.chats[aiClawd] {
								hint = "После запуска вывод команды будет отправлен Clawd"
							}
							return label(a.th, 11, hint, colDim, font.Normal).Layout(gtx)
						}),
					)
				case cmdRunning:
					ch = append(ch,
						layout.Rigid(layout.Spacer{Height: 8}.Layout),
						layout.Rigid(typingDots),
					)
				}
				if m.output != "" {
					ch = append(ch,
						layout.Rigid(layout.Spacer{Height: 8}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return card(gtx, rgb(0x08080A), 8, func(gtx layout.Context) layout.Dimensions {
								return layout.UniformInset(8).Layout(gtx, mono(12, lastLinesOf(m.output, 14), colMuted))
							})
						}),
					)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ch...)
			})
		})
	})
}
