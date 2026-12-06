package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHooksRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	orig := `{"model":"opus","hooks":{"Stop":[{"hooks":[{"type":"command","command":"other-tool notify"}]}]}}`
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installHooks(path, "/usr/local/bin/rex-reply hook", false); err != nil {
		t.Fatal(err)
	}
	if err := installHooks(path, "/usr/local/bin/rex-reply hook", false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if n := strings.Count(string(data), "rex-reply hook"); n != 2 {
		t.Fatalf("want one hook per event, got %d:\n%s", n, data)
	}
	if err := uninstallHooks(path, false); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	s := string(data)
	if strings.Contains(s, "rex-reply") || !strings.Contains(s, "other-tool notify") || !strings.Contains(s, `"opus"`) {
		t.Fatalf("uninstall changed the wrong things:\n%s", s)
	}
	if bak, _ := os.ReadFile(path + ".bak-rex-reply"); string(bak) != orig {
		t.Fatalf("backup is not the original file: %s", bak)
	}
}

func TestRexRoundTrip(t *testing.T) {
	dir := t.TempDir()
	initLua := filepath.Join(dir, "init.lua")
	orig := "rex.bind(\"ctrl+b>r\", \"client.config.reload\")\n"
	if err := os.WriteFile(initLua, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installRex(dir, "/usr/local/bin/rex-reply", "cmd+shift+r", false); err != nil {
		t.Fatal(err)
	}
	if err := uninstallRex(dir, false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(initLua)
	if strings.TrimSpace(string(data)) != strings.TrimSpace(orig) {
		t.Fatalf("init.lua = %q", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "rex-reply.lua")); !os.IsNotExist(err) {
		t.Fatal("rex-reply.lua is still there")
	}
}
