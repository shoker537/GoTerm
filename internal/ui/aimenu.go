package ui

import (
	"GoTerm/internal/ai"
	"encoding/json"
	"fmt"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"net/http"
	"sort"
	"strings"
	"time"
)

type modelMenu struct {
	button  widget.Clickable
	list    widget.List
	open    bool
	seq     int
	ids     []string
	buttons []widget.Clickable
	message string
}

func (p *aiPanel) modelCaption() string {
	if p.cur == aiClawd {
		switch p.cw.picker.engine {
		case "claude":
			return "Claude"
		case "codex":
			return "Codex"
		}
	} else if id := p.subtitle(); len(id) > 0 && len(id) <= 15 {
		return id
	}
	return "Модель"
}
func (m *modelMenu) populate(ids []string) {
	m.ids = ids
	m.buttons = make([]widget.Clickable, len(ids))
	m.list.Axis = layout.Vertical
	m.list.Position = layout.Position{}
	m.message = ""
	if len(ids) == 0 {
		m.message = "Нет доступных моделей"
	}
}
func (p *aiPanel) toggleModels(c *chat) {
	m := &c.models
	m.open = !m.open
	m.seq++
	if !m.open {
		return
	}
	a := p.a
	st := a.st.Settings.AI
	if c.busy {
		m.open = false
		return
	}
	if p.cur == aiClawd {
		m.populate([]string{"Claude", "Codex"})
		return
	}
	if p.cur == aiGPT && st.UsePlan {
		m.populate(ai.Session(string(st.PlanData)).Models)
		return
	}
	claude := p.cur == aiClaude
	endpoint, key := st.OpenAIURL, string(st.OpenAIKey)
	if claude {
		endpoint, key = st.ClaudeURL, string(st.ClaudeKey)
	}
	m.populate(nil)
	if key == "" {
		m.message = "Укажите API-ключ в настройках"
		return
	}
	m.message = "Загружаю модели…"
	seq := m.seq
	go func() {
		ids, err := fetchModelIDs(endpoint, key, claude)
		a.post(func() {
			if seq != m.seq {
				return
			}
			m.populate(ids)
			if err != nil {
				m.message = "Не удалось загрузить модели"
			}
		})
	}()
}
func fetchModelIDs(endpoint, key string, claude bool) ([]string, error) {
	u := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if claude {
		if u == "" {
			u = "https://api.anthropic.com"
		}
		u = strings.TrimSuffix(u, "/v1") + "/v1"
	} else {
		if u == "" {
			u = "https://api.openai.com/v1"
		}
		u = strings.TrimSuffix(u, "/chat/completions")
	}
	req, err := http.NewRequest("GET", u+"/models", nil)
	if err != nil {
		return nil, err
	}
	if claude {
		req.Header.Set("x-api-key", key)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("models: %s", resp.Status)
	}
	var page struct{ Data []struct{ ID string } }
	if err = json.NewDecoder(resp.Body).Decode(&page); err != nil {
		return nil, err
	}
	var ids []string
	for _, item := range page.Data {
		if item.ID != "" {
			ids = append(ids, item.ID)
		}
	}
	sort.Strings(ids)
	return ids, nil
}
func (p *aiPanel) layoutModels(g layout.Context, c *chat) layout.Dimensions {
	m := &c.models
	if !m.open || c.busy {
		return layout.Dimensions{}
	}
	a := p.a
	st := &a.st.Settings.AI
	return layout.Inset{Left: 16, Right: 16, Top: 4}.Layout(g, func(g layout.Context) layout.Dimensions {
		if m.message != "" {
			return label(a.th, 13, m.message, colMuted, font.Normal).Layout(g)
		}
		g.Constraints.Max.Y = min(g.Constraints.Max.Y/3, g.Dp(190))
		return material.List(a.th, &m.list).Layout(g, len(m.ids), func(g layout.Context, i int) layout.Dimensions {
			id, b := m.ids[i], &m.buttons[i]
			current := st.OpenAIModel
			if p.cur == aiClaude {
				current = st.ClaudeModel
			} else if p.cur == aiClawd {
				current = p.modelCaption()
			} else if st.UsePlan {
				current = st.PlanModel
			}
			for b.Clicked(g) {
				m.open = false
				switch {
				case p.cur == aiClawd:
					p.cw.selectEngine(strings.ToLower(id))
				case p.cur == aiClaude:
					st.ClaudeModel = id
					a.set.claudeModel.SetText(id)
					a.save()
				case st.UsePlan:
					st.PlanModel = id
					a.save()
				default:
					st.OpenAIModel = id
					a.set.openaiModel.SetText(id)
					a.save()
				}
			}
			k := 0
			if current == id {
				k = 1
			}
			return layout.Inset{Bottom: 3}.Layout(g, func(g layout.Context) layout.Dimensions { return a.button(g, b, nil, id, k) })
		})
	})
}
