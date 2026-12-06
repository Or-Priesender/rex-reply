// Package bin finds external programs. Rex can start the pane without the user's
// shell PATH, so common install paths are checked too.
package bin

import (
	"os"
	"os/exec"
	"path/filepath"
)

func find(env, name string, fallbacks ...string) string {
	if p := os.Getenv(env); p != "" {
		return p
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	for _, f := range fallbacks {
		if !filepath.IsAbs(f) {
			f = filepath.Join(home, f)
		}
		if st, err := os.Stat(f); err == nil && !st.IsDir() {
			return f
		}
	}
	return name
}

func Claude() string {
	return find("REX_REPLY_CLAUDE", "claude",
		".local/bin/claude", ".claude/local/claude", "/opt/homebrew/bin/claude", "/usr/local/bin/claude")
}

func Rex() string {
	return find("REX_REPLY_REX", "rex",
		"Library/Application Support/com.superlogical.rex/RexServer/Versions/Current/Rex Server.app/Contents/MacOS/rex",
		"/opt/homebrew/bin/rex", "/usr/local/bin/rex", ".local/bin/rex")
}
