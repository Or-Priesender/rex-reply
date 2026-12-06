package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func cmdInstall(args []string) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "print the changes and change nothing")
	key := fs.String("key", "cmd+shift+r", "Rex key that opens the answer pane")
	if err := fs.Parse(args); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	self, _ = filepath.EvalSymlinks(self)
	home, _ := os.UserHomeDir()

	if err := installHook(filepath.Join(home, ".claude", "settings.json"), self+" hook", *dry); err != nil {
		return err
	}
	return installRex(filepath.Join(home, ".config", "rex"), self, *key, *dry)
}

func installHook(path, command string, dry bool) error {
	settings := map[string]any{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &settings); err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
		settings["hooks"] = hooks
	}
	var added []string
	for _, event := range []string{"SessionStart", "Stop"} {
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
	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if _, err := os.Stat(path + ".bak-rex-reply"); len(data) > 0 && os.IsNotExist(err) {
		if err := os.WriteFile(path+".bak-rex-reply", data, 0o644); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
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

func installRex(dir, bin, key string, dry bool) error {
	module := filepath.Join(dir, "rex-reply.lua")
	initLua := filepath.Join(dir, "init.lua")
	line := fmt.Sprintf("require(\"rex-reply\").setup{ bin = %q, key = %q }", bin, key)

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
	if needLine {
		f, err := os.OpenFile(initLua, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err := fmt.Fprintf(f, "\n-- rex-reply: answer the Claude Code reply in a side pane\n%s\n", line); err != nil {
			return err
		}
		fmt.Println("done added the key binding to", initLua)
	}
	fmt.Println("\nNext: run `rex config reload`, and restart running Claude Code sessions (or run /clear) so the hook maps them.")
	return nil
}
