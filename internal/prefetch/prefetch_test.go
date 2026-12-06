package prefetch

import (
	"context"
	"testing"
	"time"

	"github.com/Or-Priesender/rex-reply/internal/agent"
	"github.com/Or-Priesender/rex-reply/internal/transcript"
)

func TestLookup(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	turn := transcript.Turn{Prompt: "p", Reply: "r"}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	if _, ok := Lookup(ctx, "s", turn); ok {
		t.Fatal("found points before any were saved")
	}
	if err := Save("s", turn, []agent.Item{{Kind: agent.KindQuestion, Label: "q"}}); err != nil {
		t.Fatal(err)
	}
	if items, ok := Lookup(ctx, "s", turn); !ok || len(items) != 1 {
		t.Fatalf("got %v, %v", items, ok)
	}
	if _, ok := Lookup(ctx, "s", transcript.Turn{Prompt: "p", Reply: "r, then more"}); ok {
		t.Fatal("used saved points for a different reply")
	}
}

func TestLookupWaitsForPending(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	turn := transcript.Turn{Prompt: "p", Reply: "r"}
	if err := write(path("s", ".pending"), pending{Key: Key(turn), Started: time.Now()}); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(300 * time.Millisecond)
		_ = Save("s", turn, []agent.Item{{Label: "late"}})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if items, ok := Lookup(ctx, "s", turn); !ok || items[0].Label != "late" {
		t.Fatalf("got %v, %v", items, ok)
	}
}
