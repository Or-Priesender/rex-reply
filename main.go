// rex-reply answers the last reply of a Claude Code session from a Rex side pane.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Or-Priesender/rex-reply/internal/agent"
	"github.com/Or-Priesender/rex-reply/internal/prefetch"
	"github.com/Or-Priesender/rex-reply/internal/rexcli"
	"github.com/Or-Priesender/rex-reply/internal/state"
	"github.com/Or-Priesender/rex-reply/internal/transcript"
	"github.com/Or-Priesender/rex-reply/internal/tui"
)

//go:embed rex/rex-reply.lua
var luaModule string

// version is set by the release build.
var version = "dev"

const usage = `rex-reply answers the last reply of a Claude Code session from a Rex side pane.

Usage:
  rex-reply open [--target BLOCK]   open the answer pane beside a Claude Code pane (default: $REX_BLOCK)
  rex-reply tui --target BLOCK      run the answer session in this terminal
  rex-reply items [--target BLOCK]  print the points found in the last reply, as JSON
  rex-reply hook                    Claude Code hook (SessionStart, Stop): map panes to sessions, prefetch points
  rex-reply install [--dry-run]     add the Rex key binding (--hooks also adds the Claude Code hooks to settings.json)
  rex-reply uninstall [--dry-run]   remove the key binding and any hooks in settings.json (--hooks-only: only the hooks)
  rex-reply version                 print the version

Options for open, tui and items:
  --extract-model  model that finds the points (default haiku, env REX_REPLY_EXTRACT_MODEL)
  --discuss-model  model for side discussions (default sonnet, env REX_REPLY_DISCUSS_MODEL)
  --fork           discuss in a fork of the real session, with its full context (env REX_REPLY_FORK=1)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "open":
		err = cmdOpen(args)
	case "tui":
		err = cmdTUI(ctx, args)
	case "items":
		err = cmdItems(ctx, args)
	case "hook":
		cmdHook()
	case "prefetch":
		err = cmdPrefetch(ctx, args)
	case "install":
		err = cmdInstall(args)
	case "uninstall":
		err = cmdUninstall(args)
	case "version", "--version":
		fmt.Println(version)
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "rex-reply:", err)
		os.Exit(1)
	}
}

type opts struct {
	target     string
	transcript string
	cfg        agent.Config
}

func parse(name string, args []string) (opts, *flag.FlagSet, error) {
	var o opts
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.StringVar(&o.target, "target", os.Getenv("REX_BLOCK"), "Rex block that runs Claude Code")
	fs.StringVar(&o.cfg.ExtractModel, "extract-model", env("REX_REPLY_EXTRACT_MODEL", "haiku"), "")
	fs.StringVar(&o.cfg.DiscussModel, "discuss-model", env("REX_REPLY_DISCUSS_MODEL", "sonnet"), "")
	fs.BoolVar(&o.cfg.Fork, "fork", os.Getenv("REX_REPLY_FORK") == "1", "")
	fs.StringVar(&o.transcript, "transcript", "", "read this transcript file instead of finding the pane's session")
	err := fs.Parse(args)
	if err == nil && o.target == "" && o.transcript == "" {
		err = errors.New("no target pane: pass --target BLOCK or run inside Rex")
	}
	return o, fs, err
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func resolve(o opts) (tui.Source, error) {
	target := o.target
	src := tui.Source{Target: target}
	if o.transcript != "" {
		src.TranscriptPath, src.Cwd = o.transcript, filepath.Dir(o.transcript)
		src.SessionID = strings.TrimSuffix(filepath.Base(o.transcript), ".jsonl")
		return src, nil
	}
	if b, ok := state.Load(target); ok {
		src.SessionID, src.TranscriptPath, src.Cwd = b.SessionID, b.TranscriptPath, b.Cwd
		return src, nil
	}
	cwd, err := rexcli.Pwd(target)
	if err != nil {
		return src, err
	}
	path, err := transcript.Newest(cwd)
	if err != nil {
		return src, fmt.Errorf("%v (install the hook with `rex-reply install` so panes map to sessions)", err)
	}
	src.Cwd, src.TranscriptPath = cwd, path
	src.SessionID = strings.TrimSuffix(filepath.Base(path), ".jsonl")
	return src, nil
}

func cmdOpen(args []string) error {
	o, fs, err := parse("open", args)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := []string{self, "tui", "--target", o.target}
	if o.cfg.Fork {
		cmd = append(cmd, "--fork")
	}
	return rexcli.Split(o.target, 45, append(cmd, fs.Args()...)...)
}

func cmdTUI(ctx context.Context, args []string) error {
	o, _, err := parse("tui", args)
	if err != nil {
		return err
	}
	src, err := resolve(o)
	if err != nil {
		return waitOnError(err)
	}
	if err := tui.Run(ctx, src, o.cfg); err != nil {
		return waitOnError(err)
	}
	return nil
}

// waitOnError keeps the side pane open long enough to read the error.
func waitOnError(err error) error {
	fmt.Fprintln(os.Stderr, "rex-reply:", err)
	fmt.Fprint(os.Stderr, "\nPress enter to close.")
	fmt.Scanln()
	os.Exit(1)
	return nil
}

func cmdItems(ctx context.Context, args []string) error {
	o, _, err := parse("items", args)
	if err != nil {
		return err
	}
	src, err := resolve(o)
	if err != nil {
		return err
	}
	entries, err := transcript.Entries(src.TranscriptPath)
	if err != nil {
		return err
	}
	turn, err := transcript.LastTurn(entries)
	if err != nil {
		return err
	}
	items, err := agent.Extract(ctx, o.cfg, src.Cwd, turn)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"session": src.SessionID, "items": items})
}

// cmdHook never fails or blocks, so it can never slow down Claude Code.
// SessionStart and Stop record the pane's session. Stop also starts a background prefetch.
func cmdHook() {
	block := os.Getenv("REX_BLOCK")
	if block == "" || os.Getenv(agent.EnvChild) != "" {
		return
	}
	var in struct {
		Event          string `json:"hook_event_name"`
		SessionID      string `json:"session_id"`
		TranscriptPath string `json:"transcript_path"`
		Cwd            string `json:"cwd"`
	}
	if json.NewDecoder(os.Stdin).Decode(&in) != nil || in.SessionID == "" {
		return
	}
	_ = state.Save(block, state.Binding{SessionID: in.SessionID, TranscriptPath: in.TranscriptPath, Cwd: in.Cwd})
	if in.Event != "Stop" {
		return
	}
	self, err := os.Executable()
	if err != nil {
		return
	}
	cmd := exec.Command(self, "prefetch", "--session", in.SessionID, "--transcript", in.TranscriptPath, "--cwd", in.Cwd)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

func cmdPrefetch(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("prefetch", flag.ContinueOnError)
	session := fs.String("session", "", "")
	path := fs.String("transcript", "", "")
	cwd := fs.String("cwd", "", "")
	model := fs.String("extract-model", env("REX_REPLY_EXTRACT_MODEL", "haiku"), "")
	if err := fs.Parse(args); err != nil {
		return err
	}
	// The Stop hook can run before the last transcript line is on disk.
	time.Sleep(300 * time.Millisecond)
	ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	return prefetch.Run(ctx, agent.Config{ExtractModel: *model}, *session, *path, *cwd)
}
