package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Or-Priesender/rex-reply/internal/bin"
)

var hookEvents = []string{"SessionStart", "Stop"}

func paths() (settings, rexDir string) {
	home, _ := os.UserHomeDir()
	claudeDir := os.Getenv("CLAUDE_CONFIG_DIR")
	if claudeDir == "" {
		claudeDir = filepath.Join(home, ".claude")
	}
	return filepath.Join(claudeDir, "settings.json"), filepath.Join(home, ".config", "rex")
}

func cmdInstall(args []string) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "print the changes and change nothing")
	key := fs.String("key", "cmd+shift+r", "Rex key that opens the answer pane")
	hooks := fs.Bool("hooks", false, "add the hooks to ~/.claude/settings.json (only when you do not use the Claude Code plugin)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	settings, rexDir := paths()

	check("claude", bin.Claude())
	check("rex", bin.Rex())
	if *hooks {
		if err := installHooks(settings, self+" hook", *dry); err != nil {
			return err
		}
	}
	if err := installRex(rexDir, self, *key, *dry); err != nil {
		return err
	}
	if !*dry {
		fmt.Println("\nNext: run `rex config reload`.")
		if !*hooks {
			fmt.Println("Then install the Claude Code plugin, which adds the hooks:\n  /plugin marketplace add Or-Priesender/rex-reply\n  /plugin install rex-reply@rex-reply")
		}
	}
	return nil
}

func check(name, path string) {
	if _, err := exec.LookPath(path); err != nil {
		fmt.Printf("warn %s not found. Set REX_REPLY_%s to its path.\n", name, strings.ToUpper(name))
		return
	}
	fmt.Printf("ok   %s: %s\n", name, path)
}

func readSettings(path string) (map[string]any, []byte, error) {
	settings := map[string]any{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &settings); err != nil {
			return nil, nil, fmt.Errorf("%s: %v", path, err)
		}
	} else if !os.IsNotExist(err) {
		return nil, nil, err
	}
	return settings, data, nil
}

func writeSettings(path string, settings map[string]any, old []byte) error {
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if _, err := os.Stat(path + ".bak-rex-reply"); len(old) > 0 && os.IsNotExist(err) {
		if err := os.WriteFile(path+".bak-rex-reply", old, 0o644); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

func installHooks(path, command string, dry bool) error {
	settings, data, err := readSettings(path)
	if err != nil {
		return err
	}
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
		settings["hooks"] = hooks
	}
	var added []string
	for _, event := range hookEvents {
		groups, _ := hooks[event].([]any)
		if hasCommand(groups, command) {
			fmt.Printf("ok   %s hook is already in %s\n", event, path)
			continue
		}
		hooks[event] = append(groups, map[string]any{
			"hooks": []any{map[string]any{"type": "command", "command": command, "timeout": 5}},
		})
		added = append(added, event)
	}
	if len(added) == 0 {
		return nil
	}
	if dry {
		fmt.Printf("add  %s hooks %q to %s\n", strings.Join(added, ", "), command, path)
		return nil
	}
	if err := writeSettings(path, settings, data); err != nil {
		return err
	}
	fmt.Printf("done %s hooks added to %s (backup: %s.bak-rex-reply)\n", strings.Join(added, ", "), path, path)
	return nil
}

func hasCommand(groups []any, command string) bool {
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		hs, _ := gm["hooks"].([]any)
		for _, h := range hs {
			if hm, _ := h.(map[string]any); hm["command"] == command {
				return true
			}
		}
	}
	return false
}

var hookCommand = regexp.MustCompile(`(^|/)rex-reply hook$`)

func uninstallHooks(path string, dry bool) error {
	settings, data, err := readSettings(path)
	if err != nil || len(data) == 0 {
		return err
	}
	hooks, _ := settings["hooks"].(map[string]any)
	removed := 0
	for _, event := range hookEvents {
		groups, _ := hooks[event].([]any)
		var keep []any
		for _, g := range groups {
			gm, _ := g.(map[string]any)
			hs, _ := gm["hooks"].([]any)
			var keepHooks []any
			for _, h := range hs {
				hm, _ := h.(map[string]any)
				if c, _ := hm["command"].(string); hookCommand.MatchString(c) {
					removed++
					continue
				}
				keepHooks = append(keepHooks, h)
			}
			if len(keepHooks) > 0 {
				gm["hooks"] = keepHooks
				keep = append(keep, gm)
			}
		}
		if len(keep) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = keep
		}
	}
	if removed == 0 {
		return nil
	}
	if dry {
		fmt.Printf("remove %d rex-reply hooks from %s\n", removed, path)
		return nil
	}
	if err := writeSettings(path, settings, data); err != nil {
		return err
	}
	fmt.Printf("done removed %d rex-reply hooks from %s\n", removed, path)
	return nil
}

func installRex(dir, binPath, key string, dry bool) error {
	module := filepath.Join(dir, "rex-reply.lua")
	initLua := filepath.Join(dir, "init.lua")
	line := fmt.Sprintf("require(\"rex-reply\").setup{ bin = %q, key = %q }", binPath, key)

	initData, _ := os.ReadFile(initLua)
	needLine := !strings.Contains(string(initData), `require("rex-reply")`)
	if dry {
		fmt.Println("write", module)
		if needLine {
			fmt.Printf("add  %s to %s\n", line, initLua)
		}
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(module, []byte(luaModule), 0o644); err != nil {
		return err
	}
	fmt.Println("done wrote", module)
	if !needLine {
		return nil
	}
	f, err := os.OpenFile(initLua, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := fmt.Fprintf(f, "\n%s\n%s\n", luaComment, line); err != nil {
		return err
	}
	fmt.Println("done added the key binding to", initLua)
	return nil
}

const luaComment = "-- rex-reply: answer the Claude Code reply in a side pane"

func uninstallRex(dir string, dry bool) error {
	module := filepath.Join(dir, "rex-reply.lua")
	initLua := filepath.Join(dir, "init.lua")
	data, err := os.ReadFile(initLua)
	if err == nil {
		var keep []string
		for _, l := range strings.Split(string(data), "\n") {
			if l == luaComment || strings.Contains(l, `require("rex-reply")`) {
				continue
			}
			keep = append(keep, l)
		}
		if out := strings.Join(keep, "\n"); out != string(data) {
			if dry {
				fmt.Println("remove the rex-reply lines from", initLua)
			} else if err := os.WriteFile(initLua, []byte(out), 0o644); err != nil {
				return err
			} else {
				fmt.Println("done removed the rex-reply lines from", initLua)
			}
		}
	}
	if _, err := os.Stat(module); err == nil {
		if dry {
			fmt.Println("delete", module)
		} else if err := os.Remove(module); err != nil {
			return err
		} else {
			fmt.Println("done deleted", module)
		}
	}
	return nil
}

func cmdUninstall(args []string) error {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "print the changes and change nothing")
	hooksOnly := fs.Bool("hooks-only", false, "remove only the hooks from ~/.claude/settings.json, for example after you install the plugin")
	if err := fs.Parse(args); err != nil {
		return err
	}
	settings, rexDir := paths()
	if err := uninstallHooks(settings, *dry); err != nil {
		return err
	}
	if *hooksOnly {
		return nil
	}
	return uninstallRex(rexDir, *dry)
}
