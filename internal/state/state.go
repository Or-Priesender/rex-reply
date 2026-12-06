// Package state maps Rex panes to the Claude Code session running in them.
package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Binding struct {
	SessionID      string    `json:"session_id"`
	TranscriptPath string    `json:"transcript_path"`
	Cwd            string    `json:"cwd"`
	Updated        time.Time `json:"updated"`
}

func Dir() string {
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "rex-reply")
}

func blockFile(block string) string {
	return filepath.Join(Dir(), "blocks", strings.NewReplacer(":", "_", "/", "_").Replace(block)+".json")
}

func Save(block string, b Binding) error {
	b.Updated = time.Now()
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	path := blockFile(block)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func Load(block string) (Binding, bool) {
	var b Binding
	data, err := os.ReadFile(blockFile(block))
	if err != nil || json.Unmarshal(data, &b) != nil {
		return b, false
	}
	if _, err := os.Stat(b.TranscriptPath); err != nil {
		return b, false
	}
	return b, true
}
