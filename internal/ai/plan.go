package ai

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const issuer = "https://auth.openai.com"
const resource = "https://api.openai.com/v1"
const planScope = "chatgpt.tokens.use.direct"

type Registration struct{ Client, Subject string }
type PlanSession struct {
	Registration
	Access   string `json:"access_token"`
	Refresh  string `json:"refresh_token"`
	ID       string `json:"id_token"`
	Scope    string `json:"scope"`
	Lifetime int    `json:"expires_in"`
	Expiry   time.Time
	Email    string
	Models   []string
}

func (s PlanSession) Encode() string     { b, _ := json.Marshal(s); return string(b) }
func Session(raw string) (s PlanSession) { _ = json.Unmarshal([]byte(raw), &s); return }
func NewHostID() string {
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&15 | 64
	id[8] = id[8]&63 | 128
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", id[:4], id[4:6], id[6:8], id[8:10], id[10:])
}
func randomValue() string {
	var b [32]byte
	rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

var planHTTP = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func postForm(ctx context.Context, endpoint string, form url.Values, dest any) error {
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := planHTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("ChatGPT OAuth: HTTP %d. Повторите вход", res.StatusCode)
	}
	if dest == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(dest)
}
func (s *PlanSession) exchange(ctx context.Context, v url.Values) error {
	v.Set("client_id", s.Client)
	v.Set("resource", resource)
	n := *s
	n.Access = ""
	n.Lifetime = 0
	if err := postForm(ctx, issuer+"/api/accounts/oauth/token", v, &n); err != nil {
		return err
	}
	if n.Access == "" || n.Refresh == "" || n.Lifetime <= 0 || !slices.Contains(strings.Fields(n.Scope), planScope) {
		return errors.New("ChatGPT не предоставил доступ к лимитам тарифа")
	}
	n.Expiry = time.Now().Add(time.Duration(n.Lifetime) * time.Second)
	n.Registration = s.Registration
	*s = n
	return nil
}
func SignIn(ctx context.Context, host string, prev PlanSession, open func(string)) (PlanSession, error) {
	var zero PlanSession
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return zero, err
	}
	defer ln.Close()
	redirect := "http://" + ln.Addr().String() + "/auth/callback"
	state, nonce, verifier := randomValue(), randomValue(), oauth2.GenerateVerifier()
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{"response_type": {"code"}, "resource": {resource}, "ext_agent_host_id": {host}, "redirect_uri": {redirect}, "state": {state}, "nonce": {nonce}, "code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])}, "scope": {"openid profile email offline_access resource.invoke " + planScope}}
	if prev.Client == "" {
		q.Set("client_id", "dynamic_agent_client")
		q.Set("agent_name_hint", "GoTerm")
	} else {
		q.Set("client_id", prev.Client)
		if prev.ID != "" {
			q.Set("id_token_hint", prev.ID)
		}
	}
	cb := make(chan url.Values, 1)
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := r.URL.Query()
		if r.Method != "GET" || r.Host != ln.Addr().String() || r.URL.Path != "/auth/callback" || v.Get("state") != state {
			http.Error(w, "Invalid callback", 400)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		fmt.Fprint(w, "Return to GoTerm to check sign-in status.")
		select {
		case cb <- v:
		default:
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()
	open(issuer + "/api/accounts/authorize?" + q.Encode())
	var v url.Values
	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case v = <-cb:
	}
	client := v.Get("client_id")
	if client == "" {
		client = prev.Client
	}
	if v.Get("error") != "" || v.Get("code") == "" || client == "" || client == "dynamic_agent_client" || (prev.Client != "" && client != prev.Client) {
		return zero, errors.New("Вход отменён или регистрация не завершена")
	}
	s := PlanSession{Registration: Registration{Client: client}}
	if err = s.exchange(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {v.Get("code")}, "redirect_uri": {redirect}, "code_verifier": {verifier}}); err != nil {
		return zero, err
	}
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return zero, err
	}
	id, err := provider.Verifier(&oidc.Config{ClientID: client}).Verify(ctx, s.ID)
	if err != nil || id.Nonce != nonce || id.Subject == "" || (prev.Subject != "" && prev.Subject != id.Subject) {
		return zero, errors.New("Не удалось подтвердить аккаунт ChatGPT")
	}
	s.Subject = id.Subject
	var claims struct{ Email string }
	if id.Claims(&claims) == nil {
		s.Email = claims.Email
	}
	err = s.Catalog(ctx)
	return s, err
}
func (s PlanSession) Revoke(ctx context.Context) error {
	p, e := oidc.NewProvider(ctx, issuer)
	if e != nil {
		return e
	}
	var meta struct {
		URL string `json:"revocation_endpoint"`
	}
	if p.Claims(&meta) != nil || !strings.HasPrefix(meta.URL, issuer+"/") {
		return errors.New("Недоступен отзыв доступа ChatGPT")
	}
	return postForm(ctx, meta.URL, url.Values{"token": {s.Refresh}, "token_type_hint": {"refresh_token"}, "client_id": {s.Client}}, nil)
}
func (s PlanSession) request(ctx context.Context, path string, b []byte) (io.ReadCloser, error) {
	method := "GET"
	if b != nil {
		method = "POST"
	}
	req, err := http.NewRequestWithContext(ctx, method, resource+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.Access)
	req.Header.Set("Content-Type", "application/json")
	res, err := planHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("ChatGPT · HTTP %d. Проверьте доступ и лимиты тарифа", res.StatusCode)
	}
	return res.Body, nil
}
func (s *PlanSession) Catalog(ctx context.Context) error {
	body, err := s.request(ctx, "/models", nil)
	if err != nil {
		return err
	}
	defer body.Close()
	var list struct {
		Models []struct{ Slug, Visibility string }
	}
	if err = json.NewDecoder(body).Decode(&list); err != nil {
		return err
	}
	s.Models = nil
	for _, m := range list.Models {
		if m.Visibility == "list" && m.Slug != "" {
			s.Models = append(s.Models, m.Slug)
		}
	}
	if len(s.Models) == 0 {
		return errors.New("Нет доступных моделей ChatGPT")
	}
	return nil
}

type PlanChat struct {
	Session PlanSession
	Model   string
	Save    func(PlanSession)
}

func (p *PlanChat) Stream(ctx context.Context, h []Msg, tools Tools, delta func(string)) error {
	s := p.Session
	if s.Refresh == "" {
		return errors.New("Войдите в ChatGPT в настройках")
	}
	if time.Until(s.Expiry) < time.Minute {
		c, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		if err := s.exchange(c, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {s.Refresh}}); err != nil {
			return err
		}
		p.Save(s)
	}
	if !slices.Contains(s.Models, p.Model) {
		return errors.New("Выберите модель подписки в настройках")
	}
	input := []any{}
	for _, m := range h {
		if m.Text != "" {
			input = append(input, map[string]string{"role": m.Role, "content": m.Text})
		}
	}
	req := map[string]any{"model": p.Model, "instructions": systemPrompt(tools), "store": false, "stream": true}
	if tools != nil {
		var defs []any
		for _, t := range toolSpecs {
			defs = append(defs, map[string]any{"type": "function", "name": t.Name, "description": t.Desc, "parameters": t.Schema, "strict": false})
		}
		req["tools"] = defs
		req["parallel_tool_calls"] = false
		req["include"] = []string{"reasoning.encrypted_content"}
	}
	for round := 0; round < maxToolRounds; round++ {
		req["input"] = input
		b, err := json.Marshal(req)
		if err != nil {
			return err
		}
		body, err := s.request(ctx, "/responses", b)
		if err != nil {
			return err
		}
		items, err := readPlanResponse(body, delta)
		body.Close()
		if err != nil {
			return err
		}
		for _, item := range items {
			input = append(input, item)
		}
		called := false
		for _, item := range items {
			var call struct {
				Type, Name, Arguments string
				ID                    string `json:"call_id"`
			}
			if err := json.Unmarshal(item, &call); err != nil {
				return err
			}
			if call.Type != "function_call" {
				continue
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			called = true
			out, failed := callTool(ctx, tools, call.Name, call.Arguments)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if failed {
				out = "ERROR: " + out
			}
			input = append(input, map[string]string{"type": "function_call_output", "call_id": call.ID, "output": out})
		}
		if !called {
			return nil
		}
	}
	return errors.New("слишком много шагов подряд")
}

func readPlanResponse(body io.Reader, delta func(string)) ([]json.RawMessage, error) {
	scan := bufio.NewScanner(body)
	scan.Buffer(make([]byte, 65536), 16<<20)
	for scan.Scan() {
		data, ok := strings.CutPrefix(scan.Text(), "data:")
		if !ok {
			continue
		}
		var ev struct {
			Type, Delta string
			Response    struct{ Output []json.RawMessage }
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "response.output_text.delta":
			delta(ev.Delta)
		case "response.completed":
			return ev.Response.Output, nil
		case "error", "response.failed", "response.incomplete":
			return nil, errors.New("ChatGPT не завершил ответ. Проверьте лимиты подписки")
		}
	}
	if err := scan.Err(); err != nil {
		return nil, err
	}
	return nil, io.ErrUnexpectedEOF
}
