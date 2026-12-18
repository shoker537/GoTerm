package ai

import (
	"context"
	"errors"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Claude streams replies from the Anthropic Messages API, running the
// terminal tools in a manual loop (so each command can be approved).
type Claude struct {
	URL, Key, Model string
}

const maxToolRounds = 40

func (c *Claude) Stream(ctx context.Context, history []Msg, tools Tools, onDelta func(string)) error {
	if c.Key == "" {
		return errors.New("не задан API-ключ Claude — укажите его в настройках")
	}
	opts := []option.RequestOption{option.WithAPIKey(c.Key)}
	if u := strings.TrimRight(strings.TrimSpace(c.URL), "/"); u != "" {
		opts = append(opts, option.WithBaseURL(strings.TrimSuffix(u, "/v1")+"/"))
	}
	client := anthropic.NewClient(opts...)
	model := c.Model
	if model == "" {
		model = "claude-opus-5-5"
	}
	var msgs []anthropic.MessageParam
	for _, m := range mergeHistory(history) {
		if m.Role == "assistant" {
			msgs = append(msgs, anthropic.NewAssistantMessage(anthropic.NewTextBlock(m.Text)))
		} else {
			msgs = append(msgs, anthropic.NewUserMessage(anthropic.NewTextBlock(m.Text)))
		}
	}
	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(model),
		MaxTokens: 64000,
		System:    []anthropic.TextBlockParam{{Text: systemPrompt(tools)}},
		Messages:  msgs,
	}
	if tools != nil {
		for _, t := range toolSpecs {
			props, _ := t.Schema["properties"].(map[string]any)
			req, _ := t.Schema["required"].([]string)
			params.Tools = append(params.Tools, anthropic.ToolUnionParam{OfTool: &anthropic.ToolParam{
				Name:        t.Name,
				Description: anthropic.String(t.Desc),
				InputSchema: anthropic.ToolInputSchemaParam{Properties: props, Required: req},
			}})
		}
	}

	for round := 0; round < maxToolRounds; round++ {
		stream := client.Messages.NewStreaming(ctx, params)
		msg := anthropic.Message{}
		for stream.Next() {
			ev := stream.Current()
			if err := msg.Accumulate(ev); err != nil {
				return err
			}
			if e, ok := ev.AsAny().(anthropic.ContentBlockDeltaEvent); ok {
				if d, ok := e.Delta.AsAny().(anthropic.TextDelta); ok {
					onDelta(d.Text)
				}
			}
		}
		if err := stream.Err(); err != nil {
			return err
		}
		switch msg.StopReason {
		case anthropic.StopReasonToolUse:
		case "refusal":
			onDelta("\n\n_(модель отказалась отвечать на этот запрос)_")
			return nil
		case anthropic.StopReasonMaxTokens:
			onDelta("\n\n_(ответ обрезан: достигнут лимит длины)_")
			return nil
		default:
			return nil
		}
		// Keep the whole assistant turn (thinking + tool_use blocks) in history.
		params.Messages = append(params.Messages, msg.ToParam())
		var results []anthropic.ContentBlockParamUnion
		for _, b := range msg.Content {
			if tu, ok := b.AsAny().(anthropic.ToolUseBlock); ok {
				out, isErr := callTool(ctx, tools, tu.Name, tu.JSON.Input.Raw())
				if ctx.Err() != nil {
					return ctx.Err()
				}
				results = append(results, anthropic.NewToolResultBlock(tu.ID, out, isErr))
			}
		}
		params.Messages = append(params.Messages, anthropic.NewUserMessage(results...))
	}
	onDelta("\n\n_(остановлено: слишком много шагов подряд)_")
	return nil
}
