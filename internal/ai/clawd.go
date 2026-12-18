package ai

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	clawdAuthBase = "https://link.chai69.lol/link/buddy/auth/"
	clawdWS       = "wss://link.chai69.lol/link/buddy/ws"
	clawdUA       = "clawd-goterm/1.0"
)

// ClawdUser is the logged-in Telegram user.
type ClawdUser struct {
	ID       FlexID `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
}

// ClawdAuth is the token + user pair.
type ClawdAuth struct {
	Token string    `json:"token"`
	User  ClawdUser `json:"user"`
}

func clawdPost(ctx context.Context, path string, in, out any) error {
	b, _ := json.Marshal(in)
	req, err := http.NewRequestWithContext(ctx, "POST", clawdAuthBase+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", clawdUA)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		var e struct{ Error, Text string }
		json.Unmarshal(body, &e)
		msg := e.Error + e.Text
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	return json.Unmarshal(body, out)
}

// ClawdLogin is a pending Telegram login.
type ClawdLogin struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
	Bot    string `json:"bot"`
}

// Link is the Telegram deep link to open.
func (l *ClawdLogin) Link() string { return "https://t.me/" + l.Bot + "?start=cb_" + l.ID }

// ClawdStartLogin begins the device login flow.
func ClawdStartLogin(ctx context.Context) (*ClawdLogin, error) {
	host, _ := os.Hostname()
	var l ClawdLogin
	err := clawdPost(ctx, "new", map[string]string{"device": "GoTerm · " + host}, &l)
	return &l, err
}

// Poll returns sent | denied | expired | "" (waiting).
func (l *ClawdLogin) Poll(ctx context.Context) (string, error) {
	var r struct {
		State string `json:"state"`
	}
	err := clawdPost(ctx, "poll", map[string]string{"id": l.ID, "secret": l.Secret}, &r)
	return r.State, err
}

// Code finishes login with the code from the bot.
func (l *ClawdLogin) Code(ctx context.Context, code string) (*ClawdAuth, error) {
	var a ClawdAuth
	err := clawdPost(ctx, "code", map[string]string{"id": l.ID, "secret": l.Secret, "code": strings.TrimSpace(code)}, &a)
	if err == nil && a.Token == "" {
		err = errors.New("сервер не вернул ключ")
	}
	return &a, err
}

// ClawdPCID reads the ChaiLink id of this PC.
func ClawdPCID() string {
	la := os.Getenv("LOCALAPPDATA")
	for _, p := range []string{filepath.Join(la, "ChaiLink", "id"), filepath.Join(la, "Clawd", "link-id")} {
		if b, err := os.ReadFile(p); err == nil {
			return strings.TrimSpace(string(b))
		}
	}
	return ""
}

// ClawdWinID is a stable per-app window id (16 hex).
func ClawdWinID() string {
	h, _ := os.Hostname()
	s := sha256.Sum256([]byte("GoTerm|" + h))
	return hex.EncodeToString(s[:8])
}

// ---- websocket client ----

// ClawdEvent is any server message.
type ClawdEvent struct {
	T    string          `json:"t"`
	Raw  json.RawMessage `json:"-"`
	Text string          `json:"text"`
	S    string          `json:"s"`
	ID   string          `json:"id"`
	Busy bool            `json:"busy"`

	Items     json.RawMessage `json:"items"`
	Questions []ClawdQuestion `json:"questions"`
	Model     string          `json:"model"`
}

// ClawdQuestion is one question of an ask.
type ClawdQuestion struct {
	Question string `json:"question"`
	Header   string `json:"header"`
	Multi    bool   `json:"multi"`
	Other    bool   `json:"other"`
	Options  []struct {
		Label       string `json:"label"`
		Description string `json:"description"`
	} `json:"options"`
}

// ClawdHistoryItem is a history entry.
type ClawdHistoryItem struct {
	Who  string `json:"who"`
	Text string `json:"text"`
}

// ClawdPlanItem is a plan entry.
type ClawdPlanItem struct {
	Text   string `json:"text"`
	Status string `json:"status"`
}

// ClawdAnswer answers one question.
type ClawdAnswer struct {
	Question string   `json:"question"`
	Selected []string `json:"selected"`
	Text     string   `json:"text"`
}

// Clawd keeps a websocket to the Clawd server with auto-reconnect.
type Clawd struct {
	Token string
	Yolo  bool
	// OnEvent is called from the reader goroutine.
	OnEvent func(ClawdEvent)
	// OnStatus reports connection state: "connecting", "online", "offline: ...", "denied".
	OnStatus func(string)

	mu     sync.Mutex
	conn   *websocket.Conn
	cancel context.CancelFunc
}

// Start connects in the background.
func (c *Clawd) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	go c.loop(ctx)
}

// Stop disconnects.
func (c *Clawd) Stop() {
	if c.cancel != nil {
		c.cancel()
	}
	c.mu.Lock()
	if c.conn != nil {
		c.conn.Close()
	}
	c.mu.Unlock()
}

func (c *Clawd) status(s string) {
	if c.OnStatus != nil {
		c.OnStatus(s)
	}
}

func (c *Clawd) loop(ctx context.Context) {
	delay := time.Second
	for ctx.Err() == nil {
		c.status("connecting")
		err := c.run(ctx)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errDenied) {
			c.status("denied")
			return
		}
		c.status("offline: " + err.Error())
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		if delay < 5*time.Second {
			delay += time.Second
		}
	}
}

var errDenied = errors.New("ключ не принят")

func (c *Clawd) run(ctx context.Context) error {
	q := "?role=cli&win=" + ClawdWinID()
	if pc := ClawdPCID(); pc != "" {
		q += "&pc=" + pc
	}
	if c.Yolo {
		q += "&yolo=1"
	}
	h := http.Header{}
	h.Set("X-K", c.Token)
	h.Set("User-Agent", clawdUA)
	d := websocket.Dialer{HandshakeTimeout: 15 * time.Second, Proxy: http.ProxyFromEnvironment}
	conn, resp, err := d.DialContext(ctx, clawdWS+q, h)
	if err != nil {
		if resp != nil && (resp.StatusCode == 403 || resp.StatusCode == 401) {
			return errDenied
		}
		return err
	}
	conn.SetReadLimit(64 << 20)
	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.conn = nil
		c.mu.Unlock()
		conn.Close()
	}()
	c.status("online")
	c.Send(map[string]any{"t": "history", "n": 60})
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		if mt != websocket.TextMessage {
			continue
		}
		var ev ClawdEvent
		if json.Unmarshal(data, &ev) != nil {
			continue
		}
		ev.Raw = data
		if c.OnEvent != nil {
			c.OnEvent(ev)
		}
	}
}

// Send writes a JSON message; returns false when offline.
func (c *Clawd) Send(v any) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return false
	}
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return c.conn.WriteJSON(v) == nil
}

// SendText sends a user message.
func (c *Clawd) SendText(text string) bool {
	return c.Send(map[string]any{"t": "text", "text": text, "via": "text", "speak": false})
}

// Answer replies to an ask.
func (c *Clawd) Answer(id string, answers []ClawdAnswer) bool {
	return c.Send(map[string]any{"t": "appres", "id": id, "ok": true, "data": map[string]any{"answers": answers}})
}

// Skip declines an ask.
func (c *Clawd) Skip(id string) bool {
	return c.Send(map[string]any{"t": "appres", "id": id, "ok": true, "data": map[string]any{"skipped": true, "why": "пропущено"}})
}


// FlexID accepts an id sent either as a JSON number or a string.
type FlexID string

func (f *FlexID) UnmarshalJSON(b []byte) error {
	*f = FlexID(strings.Trim(string(b), `"`))
	return nil
}
