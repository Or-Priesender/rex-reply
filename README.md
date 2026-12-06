# rex-reply

Answer your Claude Code agent point by point, from a side pane in [Rex](https://www.superlogical.com/rex).

Agents ask several things at once and bury decisions in long replies. Press one key and rex-reply opens beside the agent. It:

1. **Finds the points that need an answer** in the agent's last reply: questions, options, changes it already made, claims, plan steps.
2. **Suggests answers that fit each point.** For options it uses the options and marks the one the agent recommends. For a change it already made it offers keep / undo. For a claim it offers accept / show proof.
3. **Lets you discuss a point before you answer.** Press `d` to ask a side agent "why option 2 and not 3?" The main session does not see this chat, so its context stays clean. Press `ctrl+r` and the discussion becomes your answer, which you can edit.
4. **Pastes all answers into the agent's prompt** in one block. You can edit before you send.

Say the agent replies:

```
I found three ways to fix the flaky login test:
  1. Retry the request up to 3 times.
  2. Mock the auth server in the test.
  3. Increase the timeout from 5s to 30s.
I'd go with option 2. I also bumped axios to 1.8.0 while I was in there.
Should I update the other 12 tests that use the same pattern?
```

rex-reply shows:

```
rex-reply  0/3 answered

▸ ○ options  Choose fix for flaky login test
    I found three ways to fix the flaky login test:

    1 Retry request up to 3 times
    2 Mock the auth server in test ★ recommended
    3 Increase timeout from 5s to 30s

  ○ done     Axios bumped to 1.8.0
  ○ question Update 12 other tests too?
```

## Install

Needs Rex and Claude Code (signed in). Three steps:

**1. The binary**

```sh
brew install --cask Or-Priesender/tap/rex-reply
# or, with Go 1.25+:
go install github.com/Or-Priesender/rex-reply@latest
```

**2. The Claude Code plugin** (adds the hooks)

```
/plugin marketplace add Or-Priesender/rex-reply
/plugin install rex-reply@rex-reply
```

**3. The Rex key binding**

```sh
rex-reply install --dry-run   # shows what it will change
rex-reply install
rex config reload
```

`rex-reply install` writes `~/.config/rex/rex-reply.lua`, adds one `require` line to `~/.config/rex/init.lua`, and checks that it can find `claude` and `rex`.

The plugin's `SessionStart` and `Stop` hooks record which Claude Code session runs in which Rex pane. When the agent stops, the hook also finds the points of the reply in the background (prefetch), so the pane opens at once. The hook returns immediately, and does nothing outside Rex or when the binary is not installed.

Without the plugin, run `rex-reply install --hooks` to put the same hooks in `~/.claude/settings.json` (a backup is saved next to it). Without any hook, rex-reply uses the newest transcript in the pane's working directory, which is wrong when two sessions run in the same directory.

### Uninstall

```
/plugin uninstall rex-reply@rex-reply
```

```sh
rex-reply uninstall     # removes the key binding and any hooks in settings.json
brew uninstall --cask rex-reply
```

If you move from `install --hooks` to the plugin, run `rex-reply uninstall --hooks-only`, so the hooks do not run twice.

## Use

Press `cmd+shift+r` in a Claude Code pane. Press it again to close the side pane.

| Key | Action |
| --- | --- |
| `j` / `k` | Move between points |
| `1`-`9` | Pick a suggested answer |
| `e` | Write your own answer |
| `d` | Discuss the point with a side agent |
| `s` | Skip the point |
| `a` | Add a point from the clipboard (select text in the agent pane first) |
| `v` | Read the full reply |
| `r` | Read the reply again, after the agent wrote more |
| `enter` | Paste the answers into the agent's prompt, not sent |
| `ctrl+s` | Paste and send |
| `y` | Copy the answers to the clipboard |
| `?` | Help |

In a discussion: `enter` asks, `alt+enter` adds a line, `ctrl+r` turns the discussion into your answer, `esc` goes back.

You can also run it from a shell: `rex-reply open --target <block>`.

## Configure

| Flag | Env | Default | |
| --- | --- | --- | --- |
| `--extract-model` | `REX_REPLY_EXTRACT_MODEL` | `haiku` | Finds the points and writes answers from discussions |
| `--discuss-model` | `REX_REPLY_DISCUSS_MODEL` | `sonnet` | Side discussions |
| `--fork` | `REX_REPLY_FORK=1` | off | Discuss in a fork of the real session |
|  | `REX_REPLY_CLAUDE`, `REX_REPLY_REX` | found on `PATH` or in common install paths | Paths to `claude` and `rex`, when the pane cannot find them |

Pass flags from Rex with `args`:

```lua
require("rex-reply").setup{ bin = "/path/to/rex-reply", key = "cmd+shift+r", args = { "--fork" }, ratio = 0.55 }
```

### Discussion modes

- **Default:** the side agent gets a text summary of the session (prompts, replies and tool calls, newest 120k characters) and can read files in the project. It is fast and cheap.
- **`--fork`:** the side agent resumes a fork of the real session (`claude --resume <id> --fork-session`), with the full context, tool results included. It is slower and costs more. rex-reply deletes the fork when you close the pane.

In both modes the side agent can only read files. It cannot edit or run commands.

## How it works

```
cmd+shift+r (rex-reply.lua)
  └─ rex split ─> rex-reply tui --target <agent pane>
                    ├─ pane -> session: SessionStart hook state (~/.local/state/rex-reply)
                    ├─ last turn: ~/.claude/projects/<project>/<session>.jsonl
                    ├─ points: prefetched by the Stop hook (~/.local/state/rex-reply/cache),
                    │          or claude -p --model haiku --json-schema ... when not ready
                    ├─ discuss: claude -p (side agent, read-only tools)
                    └─ answers: rex send (bracketed paste) -> agent pane
```

Prefetch runs one Haiku call per agent reply in a Rex pane, also for replies you do not answer. If you open the pane while a prefetch runs, it waits for that call instead of making a second one.

Each `claude -p` call runs with no MCP servers, skills or settings hooks, so a call to find the points costs a fraction of a cent.

## Limits

- Claude Code only.
- Clipboard (`a`, `y`) uses `pbpaste` / `pbcopy`, so macOS only.

## Release

Push a `v*` tag. The release workflow runs GoReleaser, which builds macOS and Linux binaries, publishes a GitHub release, and updates the cask in `Or-Priesender/homebrew-tap`. It needs a `HOMEBREW_TAP_GITHUB_TOKEN` secret that can push to the tap repo. Bump `version` in `.claude-plugin/plugin.json` with each release.

## License

MIT
