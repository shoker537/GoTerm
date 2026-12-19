// Package store persists hosts and settings in %APPDATA%\GoTerm.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Host is a saved SSH profile.
type Host struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Group       string    `json:"group"`
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	User        string    `json:"user"`
	Password    Secret    `json:"password,omitempty"`
	KeyPath     string    `json:"key_path,omitempty"`
	Passphrase  Secret    `json:"passphrase,omitempty"`
	Description string    `json:"description,omitempty"`
	Source      string    `json:"source,omitempty"`
	LastUsed    time.Time `json:"last_used"`
}

// Title is a display name.
func (h *Host) Title() string {
	if h.Name != "" {
		return h.Name
	}
	return h.Host
}

// Address is user@host:port.
func (h *Host) Address() string {
	s := h.Host
	if h.User != "" {
		s = h.User + "@" + s
	}
	if h.Port != 0 && h.Port != 22 {
		s += ":" + itoa(h.Port)
	}
	return s
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// AISettings holds assistant credentials.
type AISettings struct {
	UsePlan     bool   `json:"use_chatgpt_plan"`
	PlanData    Secret `json:"chatgpt_session,omitempty"`
	PlanHost    string `json:"chatgpt_host,omitempty"`
	PlanModel   string `json:"chatgpt_model,omitempty"`
	ClaudeURL   string `json:"claude_url"`
	ClaudeKey   Secret `json:"claude_key"`
	ClaudeModel string `json:"claude_model"`
	OpenAIURL   string `json:"openai_url"`
	OpenAIKey   Secret `json:"openai_key"`
	OpenAIModel string `json:"openai_model"`
	ClawdToken  Secret `json:"clawd_token"`
	ClawdUser   string `json:"clawd_user"`
	ClawdYolo   bool   `json:"clawd_yolo"`
}

// Settings is the app configuration.
type Settings struct {
	Theme        string            `json:"theme"`
	Accent       string            `json:"accent"`
	FontFamily   string            `json:"font_family"`
	FontSize     float32           `json:"font_size"`
	Scrollback   int               `json:"scrollback"`
	CursorStyle  int               `json:"cursor_style"` // 0 block, 1 bar, 2 underline
	CursorBlink  bool              `json:"cursor_blink"`
	CopyOnSelect bool              `json:"copy_on_select"`
	HideImport   bool              `json:"hide_import_card"`
	FolderColors map[string]string `json:"folder_colors,omitempty"`
	Folders      []string          `json:"folders,omitempty"`
	Collapsed    []string          `json:"collapsed_groups"`
	AI           AISettings        `json:"ai"`
	AIPanelWidth float32           `json:"ai_panel_width"`
}

// Store is the persistent state.
type Store struct {
	mu       sync.Mutex
	dir      string
	Hosts    []*Host
	Settings Settings
}

// Dir returns the config directory.
func Dir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, "GoTerm")
}

// Load reads hosts and settings.
func Load() *Store {
	s := &Store{dir: Dir()}
	os.MkdirAll(s.dir, 0o700)
	s.Settings = Settings{FontFamily: "Consolas", FontSize: 14, Scrollback: 10000, CursorBlink: true}
	s.Settings.AI.ClaudeURL = "https://api.anthropic.com"
	s.Settings.AI.ClaudeModel = "claude-opus-5-5"
	s.Settings.AI.OpenAIURL = "https://api.openai.com/v1"
	s.Settings.AI.OpenAIModel = "gpt-5"
	if b, err := os.ReadFile(filepath.Join(s.dir, "settings.json")); err == nil {
		json.Unmarshal(b, &s.Settings)
	}
	if b, err := os.ReadFile(filepath.Join(s.dir, "hosts.json")); err == nil {
		json.Unmarshal(b, &s.Hosts)
	}
	if s.Settings.FontSize < 8 {
		s.Settings.FontSize = 14
	}
	return s
}

// KnownHostsPath is our known_hosts file.
func (s *Store) KnownHostsPath() string { return filepath.Join(s.dir, "known_hosts") }

// Save writes everything to disk.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeJSON(filepath.Join(s.dir, "settings.json"), s.Settings); err != nil {
		return err
	}
	return writeJSON(filepath.Join(s.dir, "hosts.json"), s.Hosts)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// NewID makes a random id.
func NewID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// RememberFolder keeps a group visible even after its last host moves out.
func (s *Store) RememberFolder(name string) {
	if name == "" {
		return
	}
	for _, g := range s.Settings.Folders {
		if name == g {
			return
		}
	}
	s.Settings.Folders = append(s.Settings.Folders, name)
}

// Groups returns sorted group names ("" last).
func (s *Store) Groups() []string {
	seen := map[string]bool{}
	var out []string
	for _, g := range s.Settings.Folders {
		if g != "" && !seen[g] {
			seen[g] = true
			out = append(out, g)
		}
	}
	for _, h := range s.Hosts {
		if !seen[h.Group] {
			seen[h.Group] = true
			out = append(out, h.Group)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i] == "" || out[j] == "" {
			return out[j] == ""
		}
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

// HostsIn returns hosts of a group sorted by name.
func (s *Store) HostsIn(group, filter string) []*Host {
	filter = strings.ToLower(filter)
	var out []*Host
	for _, h := range s.Hosts {
		if h.Group != group {
			continue
		}
		if filter != "" && !strings.Contains(strings.ToLower(h.Title()+" "+h.Address()+" "+h.Group), filter) {
			continue
		}
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Title()) < strings.ToLower(out[j].Title()) })
	return out
}

// Recent returns hosts by last use.
func (s *Store) Recent(n int) []*Host {
	out := append([]*Host(nil), s.Hosts...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastUsed.After(out[j].LastUsed) })
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// Remove deletes a host.
func (s *Store) Remove(id string) {
	for i, h := range s.Hosts {
		if h.ID == id {
			s.Hosts = append(s.Hosts[:i], s.Hosts[i+1:]...)
			return
		}
	}
}

// Merge adds imported hosts, skipping duplicates. Returns added count.
func (s *Store) Merge(hosts []*Host) int {
	key := func(h *Host) string {
		return strings.ToLower(h.Host + "|" + itoa(h.Port) + "|" + h.User + "|" + h.Name)
	}
	seen := map[string]*Host{}
	for _, h := range s.Hosts {
		seen[key(h)] = h
	}
	n := 0
	for _, h := range hosts {
		if old, ok := seen[key(h)]; ok {
			if old.Password == "" && h.Password != "" {
				old.Password = h.Password
			}
			continue
		}
		h.ID = NewID()
		s.Hosts = append(s.Hosts, h)
		seen[key(h)] = h
		n++
	}
	return n
}

// SaveSettings persists preferences without rewriting the host list.
func (s *Store) SaveSettings() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSON(filepath.Join(s.dir, "settings.json"), s.Settings)
}
