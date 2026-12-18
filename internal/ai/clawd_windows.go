package ai

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"GoTerm/internal/store"
)

// ClawdExistingAuth finds a ready key: CLAWD_TOKEN, ClawdCli or ClawdApp auth.bin.
func ClawdExistingAuth() (*ClawdAuth, string) {
	if t := strings.TrimSpace(os.Getenv("CLAWD_TOKEN")); t != "" {
		return &ClawdAuth{Token: t}, "CLAWD_TOKEN"
	}
	ad := os.Getenv("APPDATA")
	for _, src := range []string{"ClawdCli", "ClawdBuddy"} {
		b, err := os.ReadFile(filepath.Join(ad, src, "auth.bin"))
		if err != nil {
			continue
		}
		dec, err := store.Unprotect(b)
		if err != nil {
			continue
		}
		var a ClawdAuth
		if json.Unmarshal(dec, &a) == nil && a.Token != "" {
			return &a, src
		}
	}
	return nil, ""
}
