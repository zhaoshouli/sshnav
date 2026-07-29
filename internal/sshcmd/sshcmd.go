package sshcmd

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// DefaultConnectTimeoutSec is how long ssh waits for TCP before failing back to the TUI.
const DefaultConnectTimeoutSec = "12"

// ConfigAlias connects using an SSH config Host alias.
func ConfigAlias(alias string) *exec.Cmd {
	args := append(connectGuardOpts(false), strings.TrimSpace(alias))
	return exec.Command("ssh", args...)
}

// Options for an ad-hoc SSH session.
type Options struct {
	HostName     string
	User         string
	Port         string
	IdentityFile string
	Password     string
	SudoRoot     bool // after login, run sudo -i with Password
}

// Session holds a command plus cleanup for password helpers.
type Session struct {
	Cmd     *exec.Cmd
	Cleanup func()
}

// Direct builds ssh args for an ad-hoc connection (no config Host required).
func Direct(hostName, user, port, identityFile string) *exec.Cmd {
	return Connect(Options{
		HostName:     hostName,
		User:         user,
		Port:         port,
		IdentityFile: identityFile,
	}).Cmd
}

// DirectWithPassword builds ssh with optional password auth.
func DirectWithPassword(hostName, user, port, identityFile, password string) *Session {
	return Connect(Options{
		HostName:     hostName,
		User:         user,
		Port:         port,
		IdentityFile: identityFile,
		Password:     password,
	})
}

// connectGuardOpts returns ssh options that fail fast on unreachable hosts
// instead of hanging until the system TCP timeout.
func connectGuardOpts(passwordAuth bool) []string {
	opts := []string{
		"-o", "ConnectTimeout=" + DefaultConnectTimeoutSec,
		"-o", "ConnectionAttempts=1",
		"-o", "GSSAPIAuthentication=no",
	}
	if passwordAuth {
		// SSH_ASKPASS_REQUIRE=force also intercepts host-key prompts; auto-accept
		// new keys so we don't hang feeding the password into that prompt.
		opts = append(opts, "-o", "StrictHostKeyChecking=accept-new")
	}
	return opts
}

// Connect builds an ssh session from Options.
func Connect(opt Options) *Session {
	pw := opt.Password // keep exact password for sudo; only trim for "is set" checks
	pwSet := strings.TrimSpace(pw) != ""

	args := connectGuardOpts(pwSet)

	if !pwSet {
		if id := strings.TrimSpace(opt.IdentityFile); id != "" {
			args = append(args, "-i", expandHome(id))
		}
	} else {
		args = append(args,
			"-o", "PreferredAuthentications=password,keyboard-interactive",
			"-o", "PubkeyAuthentication=no",
			"-o", "NumberOfPasswordPrompts=1",
		)
	}
	if p := strings.TrimSpace(opt.Port); p != "" {
		args = append(args, "-p", p)
	}

	if opt.SudoRoot {
		// Allocate a TTY so sudo -i can give an interactive root shell.
		args = append(args, "-t")
	}

	target := strings.TrimSpace(opt.HostName)
	if u := strings.TrimSpace(opt.User); u != "" {
		target = u + "@" + target
	}
	args = append(args, target)

	if opt.SudoRoot {
		if !pwSet {
			args = append(args, "sudo -i")
		} else {
			// IMPORTANT: do NOT pipe into `sudo -S -i` directly.
			// The pipe closes after the password is sent, so the login shell
			// gets EOF on stdin and exits immediately (looks like a flash quit).
			// Instead: cache credentials with `sudo -S -v`, then start interactive `sudo -i`.
			b64 := base64.StdEncoding.EncodeToString([]byte(pw))
			remote := fmt.Sprintf(
				`echo %s | base64 -d | sudo -S -p '' -v && exec sudo -i`,
				b64,
			)
			args = append(args, remote)
		}
	}

	cmd := exec.Command("ssh", args...)
	cleanup := func() {}

	if pwSet {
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

// AliasShell returns a pasteable `ssh <alias>` command for config hosts.
func AliasShell(alias string) string {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return "ssh"
	}
	return "ssh " + shellQuote(alias)
}

// ShellCommand returns a pasteable ssh command for ad-hoc connections.
// Password is never embedded; use the separate password clipboard action.
func ShellCommand(opt Options) string {
	parts := []string{"ssh"}
	if id := strings.TrimSpace(opt.IdentityFile); id != "" {
		parts = append(parts, "-i", shellQuote(expandHome(id)))
	}
	if p := strings.TrimSpace(opt.Port); p != "" {
		parts = append(parts, "-p", p)
	}
	target := strings.TrimSpace(opt.HostName)
	if u := strings.TrimSpace(opt.User); u != "" {
		target = u + "@" + target
	}
	if target != "" {
		parts = append(parts, shellQuote(target))
	}
	return strings.Join(parts, " ")
}

// shellQuote wraps s for safe pasting into a POSIX shell.
func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '-' || r == '_' || r == '.' || r == '/' || r == '~' || r == '@' || r == ':' {
			continue
		}
		safe = false
		break
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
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
