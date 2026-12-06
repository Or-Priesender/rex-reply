// Package transcript reads Claude Code session transcripts (~/.claude/projects/<proj>/<session>.jsonl).
package transcript

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Turn struct {
	Prompt string
	Reply  string
}

type record struct {
	Type        string `json:"type"`
	IsSidechain bool   `json:"isSidechain"`
	IsMeta      bool   `json:"isMeta"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type block struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// Entry is one conversational element: a user prompt, assistant text, or a tool call summary.
type Entry struct {
	Role string // "user", "assistant", "tool"
	Text string
}

func ProjectsDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "projects")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "projects")
}

var nonAlnum = regexp.MustCompile(`[^a-zA-Z0-9]`)

func ProjectDir(cwd string) string {
	return filepath.Join(ProjectsDir(), nonAlnum.ReplaceAllString(cwd, "-"))
}

// Newest returns the most recently modified transcript for a working directory.
func Newest(cwd string) (string, error) {
	files, err := filepath.Glob(filepath.Join(ProjectDir(cwd), "*.jsonl"))
	if err != nil {
		return "", err
	}
	var best string
	var bestMod int64
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		if m := st.ModTime().UnixNano(); m > bestMod {
			best, bestMod = f, m
		}
	}
	if best == "" {
		return "", fmt.Errorf("no Claude Code transcripts in %s", ProjectDir(cwd))
	}
	return best, nil
}

func Entries(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []Entry
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			out = append(out, parseLine(line)...)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func parseLine(line []byte) []Entry {
	var rec record
	if json.Unmarshal(line, &rec) != nil || rec.IsSidechain || rec.IsMeta {
		return nil
	}
	if rec.Type != "user" && rec.Type != "assistant" {
		return nil
	}
	var s string
	if json.Unmarshal(rec.Message.Content, &s) == nil {
		if rec.Type == "user" && isPrompt(s) {
			return []Entry{{Role: "user", Text: s}}
		}
		return nil
	}
	var blocks []block
	if json.Unmarshal(rec.Message.Content, &blocks) != nil {
		return nil
	}
	var out []Entry
	for _, b := range blocks {
		switch {
		case b.Type == "text" && rec.Type == "user" && isPrompt(b.Text):
			out = append(out, Entry{Role: "user", Text: b.Text})
		case b.Type == "text" && rec.Type == "assistant" && strings.TrimSpace(b.Text) != "":
			out = append(out, Entry{Role: "assistant", Text: b.Text})
		case b.Type == "tool_use":
			out = append(out, Entry{Role: "tool", Text: b.Name + " " + truncate(string(b.Input), 200)})
		}
	}
	return out
}

func isPrompt(s string) bool {
	t := strings.TrimSpace(s)
	return t != "" && !strings.HasPrefix(t, "<local-command") && !strings.HasPrefix(t, "<command-") &&
		!strings.HasPrefix(t, "[Request interrupted")
}

// LastTurn returns the last user prompt and all assistant text written after it.
func LastTurn(entries []Entry) (Turn, error) {
	var t Turn
	var parts []string
	for _, e := range entries {
		switch e.Role {
		case "user":
			t.Prompt, parts = e.Text, nil
		case "assistant":
			parts = append(parts, e.Text)
		}
	}
	t.Reply = strings.Join(parts, "\n\n")
	if t.Reply == "" {
		return t, errors.New("the agent has not replied yet")
	}
	return t, nil
}

// Condensed renders the conversation as plain text, keeping the newest maxChars.
func Condensed(entries []Entry, maxChars int) string {
	var b strings.Builder
	for _, e := range entries {
		switch e.Role {
		case "user":
			b.WriteString("\n## User\n" + e.Text + "\n")
		case "assistant":
			b.WriteString("\n## Agent\n" + e.Text + "\n")
		case "tool":
			b.WriteString("  [tool] " + e.Text + "\n")
		}
	}
	s := b.String()
	if len(s) > maxChars {
		s = "[...earlier conversation cut...]\n" + s[len(s)-maxChars:]
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
