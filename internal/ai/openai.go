package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

// OpenAI streams replies from any OpenAI-compatible chat/completions endpoint,
// with function calling for the terminal tools.
type OpenAI struct {
	URL, Key, Model string
}

type oaCall struct {
	ID, Name string
	Args     strings.Builder
}

func (o *OpenAI) Stream(ctx context.Context, history []Msg, tools Tools, onDelta func(string)) error {
	if o.Key == "" {
		return errors.New("не задан API-ключ ChatGPT — укажите его в настройках")
	}
	u := strings.TrimRight(strings.TrimSpace(o.URL), "/")
	if u == "" {
		u = "https://api.openai.com/v1"
	}
	if !strings.HasSuffix(u, "/chat/completions") {
		u += "/chat/completions"
	}
	model := o.Model
	if model == "" {
		model = "gpt-5"
	}
	msgs := []any{map[string]any{"role": "system", "content": systemPrompt(tools)}}
	for _, h := range mergeHistory(history) {
		msgs = append(msgs, map[string]any{"role": h.Role, "content": h.Text})
	}
	var toolDefs []any
	if tools != nil {
		for _, t := range toolSpecs {
			toolDefs = append(toolDefs, map[string]any{"type": "function", "function": map[string]any{
				"name": t.Name, "description": t.Desc, "parameters": t.Schema}})
		}
	}
	for round := 0; round < maxToolRounds; round++ {
		body := map[string]any{"model": model, "messages": msgs, "stream": true}
		if len(toolDefs) > 0 {
			body["tools"] = toolDefs
		}
		text, calls, err := o.once(ctx, u, body, onDelta)
		if err != nil {
			return err
		}
		if len(calls) == 0 {
			return nil
		}
		var tc []any
		for _, c := range calls {
			tc = append(tc, map[string]any{"id": c.ID, "type": "function",
				"function": map[string]any{"name": c.Name, "arguments": c.Args.String()}})
		}
		am := map[string]any{"role": "assistant", "tool_calls": tc, "content": nil}
		if text != "" {
			am["content"] = text
		}
		msgs = append(msgs, am)
		for _, c := range calls {
			out, isErr := callTool(ctx, tools, c.Name, c.Args.String())
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if isErr {
				out = "ERROR: " + out
			}
			msgs = append(msgs, map[string]any{"role": "tool", "tool_call_id": c.ID, "content": out})
		}
	}
	onDelta("\n\n_(остановлено: слишком много шагов подряд)_")
	return nil
}

// once performs one streaming request and returns the text and tool calls.
func (o *OpenAI) once(ctx context.Context, u string, body map[string]any, onDelta func(string)) (string, []*oaCall, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", u, bytes.NewReader(b))
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.Key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		var e struct {
			Error struct{ Message string } `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
			return "", nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, e.Error.Message)
		}
		return "", nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var text strings.Builder
	calls := map[int]*oaCall{}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(line[5:])
		if data == "[DONE]" {
			break
		}
		var ch struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(data), &ch) != nil {
			continue
		}
		for _, c := range ch.Choices {
			if c.Delta.Content != "" {
				text.WriteString(c.Delta.Content)
				onDelta(c.Delta.Content)
			}
			for _, t := range c.Delta.ToolCalls {
				cl := calls[t.Index]
				if cl == nil {
					cl = &oaCall{}
					calls[t.Index] = cl
				}
				if t.ID != "" {
					cl.ID = t.ID
				}
				if t.Function.Name != "" {
					cl.Name = t.Function.Name
				}
				cl.Args.WriteString(t.Function.Arguments)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "", nil, err
	}
	idx := make([]int, 0, len(calls))
	for i := range calls {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	var out []*oaCall
	for _, i := range idx {
		out = append(out, calls[i])
	}
	return text.String(), out, nil
}
