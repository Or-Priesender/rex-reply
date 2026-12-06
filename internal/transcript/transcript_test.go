package transcript

import (
	"strings"
	"testing"
)

func TestLastTurn(t *testing.T) {
	entries, err := Entries("testdata/session.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	turn, err := LastTurn(entries)
	if err != nil {
		t.Fatal(err)
	}
	if turn.Prompt != "fix the flaky login test" {
		t.Errorf("prompt = %q", turn.Prompt)
	}
	if !strings.HasPrefix(turn.Reply, "Looking at the test.\n\nI found three ways") {
		t.Errorf("reply = %q", turn.Reply)
	}
	if strings.Contains(turn.Reply, "subagent") || strings.Contains(turn.Reply, "old reply") {
		t.Errorf("reply has text from outside the last turn: %q", turn.Reply)
	}
}

func TestCondensedKeepsNewest(t *testing.T) {
	entries, err := Entries("testdata/session.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	s := Condensed(entries, 200)
	if !strings.HasSuffix(strings.TrimSpace(s), "same pattern?") || !strings.HasPrefix(s, "[...earlier") {
		t.Errorf("condensed = %q", s)
	}
}

func TestProjectDir(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "/c")
	if got := ProjectDir("/Users/me/dev/my.app"); got != "/c/projects/-Users-me-dev-my-app" {
		t.Errorf("got %q", got)
	}
}
