package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Or-Priesender/rex-reply/internal/transcript"
)

type Kind string

const (
	KindQuestion Kind = "question"
	KindOptions  Kind = "options"
	KindDone     Kind = "done"
	KindClaim    Kind = "claim"
	KindPlan     Kind = "plan"
	KindNote     Kind = "note"
)

type Item struct {
	Kind        Kind     `json:"kind"`
	Quote       string   `json:"quote"`
	Label       string   `json:"label"`
	Choices     []string `json:"choices"`
	Recommended int      `json:"recommended"`
}

const extractSystem = `You read the last reply of a coding agent and list every point where the developer should respond.

Kinds:
- question: the agent asks something.
- options: the agent offers alternatives to pick from.
- done: the agent already did something the developer may want to keep or undo (often side changes).
- claim: the agent states a result the developer may want to check ("tests pass", "this is the root cause").
- plan: a proposed step that needs approval before the agent starts it.

Rules:
- Skip pleasantries, plain status and summaries that need no answer.
- quote: copy the exact words from the reply. Keep it as short as possible but clear when read alone.
- label: 3 to 8 words that name the point.
- choices: 2 to 5 short answers that fit this point. For options, use the options themselves (short names).
  For done, include keep and undo. For claim, include accept and show proof. For a question with suggested answers, use them.
- recommended: index in choices of the answer the agent itself recommends, or -1.
- Keep the order of the reply. At most 12 items. An empty list is a valid answer.`

var extractSchema = `{"type":"object","properties":{"items":{"type":"array","items":{"type":"object","properties":{` +
	`"kind":{"type":"string","enum":["question","options","done","claim","plan"]},` +
	`"quote":{"type":"string"},"label":{"type":"string"},` +
	`"choices":{"type":"array","items":{"type":"string"}},"recommended":{"type":"integer"}},` +
	`"required":["kind","quote","label","choices","recommended"]}}},"required":["items"]}`

func Extract(ctx context.Context, cfg Config, cwd string, turn transcript.Turn) ([]Item, error) {
	prompt := "<developer_prompt>\n" + truncate(turn.Prompt, 4000) + "\n</developer_prompt>\n\n<agent_reply>\n" + turn.Reply + "\n</agent_reply>"
	args := append([]string{
		"--model", cfg.ExtractModel, "--no-session-persistence", "--tools", "",
		"--system-prompt", extractSystem, "--json-schema", extractSchema,
	}, leanArgs...)
	r, err := run(ctx, cwd, args, prompt)
	if err != nil {
		return nil, err
	}
	raw := r.Structured
	if len(raw) == 0 {
		raw = json.RawMessage(r.Result)
	}
	var out struct {
		Items []Item `json:"items"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("cannot read extracted items: %v", err)
	}
	for i := range out.Items {
		it := &out.Items[i]
		it.Quote = strings.TrimSpace(it.Quote)
		if it.Recommended >= len(it.Choices) {
			it.Recommended = -1
		}
	}
	return out.Items, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
