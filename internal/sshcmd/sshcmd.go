package sshcmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ConfigAlias connects using an SSH config Host alias.
func ConfigAlias(alias string) *exec.Cmd {
	return exec.Command("ssh", alias)
}

// Direct builds ssh args for an ad-hoc connection (no config Host required).
func Direct(hostName, user, port, identityFile string) *exec.Cmd {
	return DirectWithPassword(hostName, user, port, identityFile, "").Cmd
}

// Session holds a command plus cleanup for password helpers.
type Session struct {
	Cmd     *exec.Cmd
	Cleanup func()
}

// DirectWithPassword builds ssh. When password is set, uses SSH_ASKPASS
// (password never shown) and prefers password authentication.
func DirectWithPassword(hostName, user, port, identityFile, password string) *Session {
	args := make([]string, 0, 10)
	pw := strings.TrimSpace(password)

	if pw == "" {
		if id := strings.TrimSpace(identityFile); id != "" {
			args = append(args, "-i", expandHome(id))
		}
	} else {
		args = append(args,
			"-o", "PreferredAuthentications=password,keyboard-interactive",
			"-o", "PubkeyAuthentication=no",
			"-o", "NumberOfPasswordPrompts=1",
		)
	}
	if p := strings.TrimSpace(port); p != "" {
		args = append(args, "-p", p)
	}
	target := strings.TrimSpace(hostName)
	if u := strings.TrimSpace(user); u != "" {
		target = u + "@" + target
	}
	args = append(args, target)

	cmd := exec.Command("ssh", args...)
	cleanup := func() {}

	if pw != "" {
		passFile, askPass, err := writeAskPass(pw)
		if err == nil {
			env := append(os.Environ(),
				"SSH_ASKPASS="+askPass,
				"SSH_ASKPASS_REQUIRE=force",
				"DISPLAY=sshnav",
			)
			cmd.Env = env
			dir := filepath.Dir(passFile)
			cleanup = func() {
				_ = os.RemoveAll(dir)
			}
		}
	}

	return &Session{Cmd: cmd, Cleanup: cleanup}
}

func writeAskPass(password string) (passFile, askPass string, err error) {
	dir, err := os.MkdirTemp("", "sshnav-askpass-*")
	if err != nil {
		return "", "", err
	}
	passFile = filepath.Join(dir, "pass")
	askPass = filepath.Join(dir, "askpass.sh")
	if err := os.WriteFile(passFile, []byte(password), 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return "", "", err
	}
	script := fmt.Sprintf("#!/bin/sh\ncat %q\n", passFile)
	if err := os.WriteFile(askPass, []byte(script), 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return "", "", err
	}
	return passFile, askPass, nil
}

func expandHome(p string) string {
	if p == "~" {
		home, _ := os.UserHomeDir()
		return home
	}
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}
