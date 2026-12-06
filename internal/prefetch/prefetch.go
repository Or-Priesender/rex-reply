// Package prefetch finds the points of a reply in the background, when the agent stops,
// so the answer pane opens without waiting for the model.
package prefetch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Or-Priesender/rex-reply/internal/agent"
	"github.com/Or-Priesender/rex-reply/internal/state"
	"github.com/Or-Priesender/rex-reply/internal/transcript"
)

// staleAfter is how long a pending marker is trusted. A prefetch that takes longer has failed.
const staleAfter = 60 * time.Second

type entry struct {
	Key     string       `json:"key"`
	Items   []agent.Item `json:"items"`
	Created time.Time    `json:"created"`
}

type pending struct {
	Key     string    `json:"key"`
	Started time.Time `json:"started"`
}

func Key(t transcript.Turn) string {
	h := sha256.Sum256([]byte(t.Prompt + "\x00" + t.Reply))
	return hex.EncodeToString(h[:])
}

func path(session, ext string) string {
	return filepath.Join(state.Dir(), "cache", session+ext)
}

func Run(ctx context.Context, cfg agent.Config, session, transcriptPath, cwd string) error {
	entries, err := transcript.Entries(transcriptPath)
	if err != nil {
		return err
	}
	turn, err := transcript.LastTurn(entries)
	if err != nil {
		return err
	}
	cleanup()
	key := Key(turn)
	if c, ok := load(session); ok && c.Key == key {
		return nil
	}
	if err := write(path(session, ".pending"), pending{Key: key, Started: time.Now()}); err != nil {
		return err
	}
	defer os.Remove(path(session, ".pending"))

	items, err := agent.Extract(ctx, cfg, cwd, turn)
	if err != nil {
		return err
	}
	return Save(session, turn, items)
}

func Save(session string, turn transcript.Turn, items []agent.Item) error {
	return write(path(session, ".json"), entry{Key: Key(turn), Items: items, Created: time.Now()})
}

// Lookup returns the saved points for this turn. When a prefetch for the same turn is
// still running, it waits for it, up to the context deadline.
func Lookup(ctx context.Context, session string, turn transcript.Turn) ([]agent.Item, bool) {
	key := Key(turn)
	for {
		if c, ok := load(session); ok && c.Key == key {
			return c.Items, true
		}
		var p pending
		if read(path(session, ".pending"), &p) != nil || p.Key != key || time.Since(p.Started) > staleAfter {
			return nil, false
		}
		select {
		case <-ctx.Done():
			return nil, false
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func cleanup() {
	files, _ := filepath.Glob(filepath.Join(state.Dir(), "cache", "*"))
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && time.Since(st.ModTime()) > 7*24*time.Hour {
			os.Remove(f)
		}
	}
}

func load(session string) (entry, bool) {
	var c entry
	return c, read(path(session, ".json"), &c) == nil
}

func read(p string, v any) error {
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func write(p string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}
