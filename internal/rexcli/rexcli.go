// Package rexcli wraps the rex command-line tool.
package rexcli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os/exec"
	"strings"

	"github.com/Or-Priesender/rex-reply/internal/bin"
)

func run(args ...string) ([]byte, error) {
	out, err := exec.Command(bin.Rex(), args...).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("rex %s: %s", args[0], strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	return out, nil
}

// Pwd returns the working directory of the foreground program in a pane.
func Pwd(block string) (string, error) {
	if out, err := run("block", "call", "-b", block, "process"); err == nil {
		var p struct {
			Foreground struct {
				Cwd string `json:"cwd"`
			} `json:"foreground"`
		}
		if json.Unmarshal(out, &p) == nil && p.Foreground.Cwd != "" {
			return p.Foreground.Cwd, nil
		}
	}
	out, err := run("block", "call", "-b", block, "pwd")
	if err != nil {
		return "", err
	}
	var r struct {
		Pwd string `json:"pwd"`
	}
	if err := json.Unmarshal(out, &r); err != nil {
		return "", err
	}
	if u, err := url.Parse(r.Pwd); err == nil && u.Scheme == "file" {
		return u.Path, nil
	}
	return r.Pwd, nil
}

// Paste puts text into a pane as a bracketed paste, so newlines do not submit it.
func Paste(block, text string, submit bool) error {
	if _, err := run("send", "-b", block, "\x1b[200~"+text+"\x1b[201~"); err != nil {
		return err
	}
	if submit {
		_, err := run("send-key", "-b", block, "enter")
		return err
	}
	return nil
}

func Focus(block string) error {
	_, err := run("focus", block)
	return err
}

func Split(target string, ratio int, command ...string) error {
	args := append([]string{"split", "-b", target, "--split=right", fmt.Sprintf("--ratio=%d", ratio), "--label=rex-reply", "--"}, command...)
	_, err := run(args...)
	return err
}
