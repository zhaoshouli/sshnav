package sshcmd

import (
	"strings"
	"testing"
)

func TestShellCommand(t *testing.T) {
	got := ShellCommand(Options{
		HostName:     "10.0.0.1",
		User:         "root",
		Port:         "2222",
		IdentityFile: "~/.ssh/id_rsa",
	})
	want := "ssh -i " // path expands; just check prefix/shape
	if got[:len(want)] != want {
		t.Fatalf("got %q", got)
	}
	if !containsAll(got, []string{"-p", "2222", "root@10.0.0.1"}) {
		t.Fatalf("unexpected: %q", got)
	}
}

func TestConnectGuardOpts(t *testing.T) {
	cmd := ConfigAlias("web")
	joined := strings.Join(cmd.Args, " ")
	if !strings.Contains(joined, "ConnectTimeout="+DefaultConnectTimeoutSec) {
		t.Fatalf("missing ConnectTimeout in %q", joined)
	}
	sess := Connect(Options{HostName: "1.2.3.4", User: "u", Password: "x"})
	joined = strings.Join(sess.Cmd.Args, " ")
	if !strings.Contains(joined, "ConnectTimeout=") {
		t.Fatalf("missing ConnectTimeout in %q", joined)
	}
	if !strings.Contains(joined, "StrictHostKeyChecking=accept-new") {
		t.Fatalf("password auth should accept-new host keys: %q", joined)
	}
}

func TestAliasShell(t *testing.T) {
	if got := AliasShell("web"); got != "ssh web" {
		t.Fatalf("got %q", got)
	}
	if got := AliasShell("my host"); got != "ssh 'my host'" {
		t.Fatalf("got %q", got)
	}
}

func containsAll(s string, parts []string) bool {
	for _, p := range parts {
		if !contains(s, p) {
			return false
		}
	}
	return true
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
