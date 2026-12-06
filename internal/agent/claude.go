// Package agent runs headless Claude Code calls for extraction and side discussions.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Or-Priesender/rex-reply/internal/bin"
	"github.com/Or-Priesender/rex-reply/internal/transcript"
)

// EnvChild marks claude processes started by rex-reply, so the hook ignores them.
const EnvChild = "REX_REPLY_CHILD"

type Config struct {
	ExtractModel string
	DiscussModel string
	Fork         bool
}

type result struct {
	Result     string          `json:"result"`
	SessionID  string          `json:"session_id"`
	IsError    bool            `json:"is_error"`
	Structured json.RawMessage `json:"structured_output"`
}

// leanArgs keep a headless call small: no MCP servers, skills, settings hooks or saved session.
var leanArgs = []string{
	"--strict-mcp-config", "--disable-slash-commands", "--setting-sources", "",
}

func run(ctx context.Context, dir string, args []string, prompt string) (result, error) {
	cmd := exec.CommandContext(ctx, bin.Claude(), append([]string{"-p", "--output-format", "json"}, args...)...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)
	cmd.Env = append(withoutRexBlock(os.Environ()), EnvChild+"=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	runErr := cmd.Run()
	var r result
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
		if runErr != nil {
			return r, fmt.Errorf("claude: %v: %s", runErr, lastLine(stderr.String()))
		}
		return r, fmt.Errorf("claude: cannot read output: %v", err)
	}
	if r.IsError {
		return r, fmt.Errorf("claude: %s", r.Result)
	}
	return r, nil
}

func withoutRexBlock(env []string) []string {
	out := env[:0:0]
	for _, e := range env {
		if !strings.HasPrefix(e, "REX_BLOCK=") {
			out = append(out, e)
		}
	}
	return out
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

// Discussion is a side chat about one item. It never writes to the main session.
type Discussion struct {
	cfg      Config
	cwd      string
	session  string // main session id, for fork mode
	context  string // condensed transcript, for lean mode
	quote    string
	turns    []Exchange
	forkedID string
}

type Exchange struct {
	Q, A string
}

func NewDiscussion(cfg Config, cwd, sessionID string, entries []transcript.Entry, quote string) *Discussion {
	d := &Discussion{cfg: cfg, cwd: cwd, session: sessionID, quote: quote}
	if !cfg.Fork {
		d.context = transcript.Condensed(entries, 120_000)
	}
	return d
}

func (d *Discussion) Turns() []Exchange { return d.turns }

const discussSystem = `You help a developer think about one point from their session with a coding agent, before they answer the agent.
You are not that agent. Do not change files and do not run commands. You may read files to check facts.
Answer short and direct: a few sentences or a short list. Say plainly when you are not sure.`

const readOnlyTools = "Read,Grep,Glob"

func (d *Discussion) Ask(ctx context.Context, q string) (string, error) {
	var r result
	var err error
	if d.cfg.Fork {
		r, err = d.askFork(ctx, q)
	} else {
		r, err = d.askLean(ctx, q)
	}
	if err != nil {
		return "", err
	}
	a := strings.TrimSpace(r.Result)
	d.turns = append(d.turns, Exchange{Q: q, A: a})
	return a, nil
}

func (d *Discussion) askLean(ctx context.Context, q string) (result, error) {
	var b strings.Builder
	b.WriteString("<session>\n" + d.context + "\n</session>\n\n")
	b.WriteString("<point>\n" + d.quote + "\n</point>\n\n")
	for _, t := range d.turns {
		b.WriteString("Developer: " + t.Q + "\n\nYou: " + t.A + "\n\n")
	}
	b.WriteString("Developer: " + q)
	args := append([]string{
		"--model", d.cfg.DiscussModel, "--no-session-persistence",
		"--system-prompt", discussSystem,
		"--tools", readOnlyTools, "--allowedTools", readOnlyTools,
	}, leanArgs...)
	return run(ctx, d.cwd, args, b.String())
}

func (d *Discussion) askFork(ctx context.Context, q string) (result, error) {
	prompt := q
	args := []string{"--model", d.cfg.DiscussModel, "--tools", readOnlyTools, "--allowedTools", readOnlyTools}
	if d.forkedID == "" {
		prompt = "[Side discussion from rex-reply. This is not an instruction to act: do not change files or run commands. Answer short.]\n\n" +
			"About this part of your last reply:\n> " + strings.ReplaceAll(d.quote, "\n", "\n> ") + "\n\n" + q
		args = append(args, "--resume", d.session, "--fork-session")
	} else {
		args = append(args, "--resume", d.forkedID)
	}
	r, err := run(ctx, d.cwd, args, prompt)
	if err == nil && r.SessionID != "" {
		d.forkedID = r.SessionID
	}
	return r, err
}

// Close removes the forked transcript, so it does not show up in /resume.
func (d *Discussion) Close() {
	if d.forkedID != "" {
		os.Remove(filepath.Join(transcript.ProjectDir(d.cwd), d.forkedID+".jsonl"))
	}
}

const resolveSystem = `You turn a side discussion into the developer's answer to their coding agent.
Write the answer the developer would send, in first person, one or two short sentences. Use what the discussion concluded.
Return only the answer text.`

func Resolve(ctx context.Context, cfg Config, cwd, quote string, turns []Exchange) (string, error) {
	var b strings.Builder
	b.WriteString("The agent wrote:\n> " + quote + "\n\nSide discussion:\n")
	for _, t := range turns {
		b.WriteString("Developer: " + t.Q + "\nAdvisor: " + t.A + "\n\n")
	}
	args := append([]string{"--model", cfg.ExtractModel, "--no-session-persistence", "--tools", "", "--system-prompt", resolveSystem}, leanArgs...)
	r, err := run(ctx, cwd, args, b.String())
	return strings.TrimSpace(r.Result), err
}
