// Package ai contains assistant backends: Claude, OpenAI-compatible and Clawd.
package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// Msg is a chat message.
type Msg struct {
	Role string // "user" | "assistant"
	Text string
}

// Tools gives the assistant access to exactly one terminal session - the
// one that was on screen when the user sent the message.
type Tools interface {
	// Target describes the session, e.g. "SSH root@example.com:22 (Linux shell)".
	Target() string
	// Run types the command into the session, waits for it to finish (or for
	// timeoutSec) and returns what appeared in the terminal. The user approves
	// every command; a declined command returns an error.
	Run(ctx context.Context, command string, timeoutSec int) (string, error)
	// Screen returns the last n lines of the terminal (scrollback + screen).
	Screen(n int) string
}

// Streamer is a chat backend that streams a reply. tools may be nil.
type Streamer interface {
	Stream(ctx context.Context, history []Msg, tools Tools, onDelta func(string)) error
}

// SystemPrompt is the shared system prompt for API assistants.
const SystemPrompt = `You are an expert assistant embedded in GoTerm, an SSH/terminal client on Windows.
Help with shell commands, Linux administration, networking, debugging logs and errors.
Answer in the user's language, concisely. Put commands in fenced code blocks with a language tag
(bash, powershell, etc.) so the user can send them straight to the terminal with one click.
When terminal output is attached, use it as context. Warn clearly before destructive commands.`

const toolsPrompt = `

You are connected to ONE terminal session of the user: %s.
You can act in it yourself:
- run_command types a command into this live shell, waits until it finishes and returns the terminal output.
- read_terminal returns the last lines of the terminal screen and scrollback.
Use them to investigate and do the work instead of asking the user to copy output.
Rules: you have no access to any other session or machine. Each command is shown to the user and runs only
after they approve it; if a command is declined, do not retry it - explain or suggest an alternative.
Use non-interactive forms: no pagers (git --no-pager, systemctl --no-pager, | cat), no full-screen programs
(vim, top, htop, less - use top -bn1 and similar), no commands that wait for input. Prefer one focused command per call.
Ask in plain text before anything destructive or irreversible (deleting data, restarting services, changing firewall).`

// systemPrompt returns the system prompt, extended with the tool rules when a session is attached.
func systemPrompt(tools Tools) string {
	if tools == nil {
		return SystemPrompt
	}
	return SystemPrompt + fmt.Sprintf(toolsPrompt, tools.Target())
}

type toolSpec struct {
	Name, Desc string
	Schema     map[string]any
}

var toolSpecs = []toolSpec{
	{
		Name: "run_command",
		Desc: "Run a shell command in the user's currently open terminal session and return its output. " +
			"The user must approve each command before it runs.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"command":     map[string]any{"type": "string", "description": "The exact command line to type into the shell."},
				"timeout_sec": map[string]any{"type": "integer", "description": "How long to wait for the command to finish, 1-600 seconds. Default 30."},
			},
			"required": []string{"command"},
		},
	},
	{
		Name: "read_terminal",
		Desc: "Read the last lines of the user's terminal (what is on the screen plus recent scrollback).",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"lines": map[string]any{"type": "integer", "description": "Number of lines, 1-500. Default 60."},
			},
		},
	},
}

// callTool executes a tool call and returns the result text and whether it is an error.
func callTool(ctx context.Context, tools Tools, name, raw string) (string, bool) {
	if tools == nil {
		return "no terminal session is attached", true
	}
	switch name {
	case "run_command":
		var in struct {
			Command    string `json:"command"`
			TimeoutSec int    `json:"timeout_sec"`
		}
		if err := json.Unmarshal([]byte(raw), &in); err != nil || strings.TrimSpace(in.Command) == "" {
			return "invalid input: expected {\"command\": string}", true
		}
		if in.TimeoutSec <= 0 {
			in.TimeoutSec = 30
		}
		out, err := tools.Run(ctx, in.Command, min(in.TimeoutSec, 600))
		if err != nil {
			return err.Error(), true
		}
		if strings.TrimSpace(out) == "" {
			out = "(no output)"
		}
		return out, false
	case "read_terminal":
		var in struct {
			Lines int `json:"lines"`
		}
		_ = json.Unmarshal([]byte(raw), &in)
		if in.Lines <= 0 {
			in.Lines = 60
		}
		return tools.Screen(min(in.Lines, 500)), false
	}
	return "unknown tool " + name, true
}

// mergeHistory joins consecutive messages of the same role and drops empty ones.
func mergeHistory(h []Msg) []Msg {
	var out []Msg
	for _, m := range h {
		if strings.TrimSpace(m.Text) == "" {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Role == m.Role {
			out[n-1].Text += "\n\n" + m.Text
			continue
		}
		out = append(out, m)
	}
	return out
}
