package sshcmd

import (
	"os/exec"
	"testing"
)

func TestExplainFailureHostKeyChanged(t *testing.T) {
	detail := `
@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@
@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @
@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@
Host key for 172.17.21.92 has changed and you have requested strict checking.
Host key verification failed.
`
	got := ExplainFailure(detail, nil)
	if !contains(got, "主机密钥已变更") || !contains(got, "ssh-keygen -R 172.17.21.92") {
		t.Fatalf("unexpected tip: %q", got)
	}
}

func TestExplainFailurePermissionDenied(t *testing.T) {
	got := ExplainFailure("Permission denied (publickey,password).", nil)
	if !contains(got, "认证失败") {
		t.Fatalf("unexpected tip: %q", got)
	}
}

func TestIsConnectionErrorIgnoresRemoteExitStatus(t *testing.T) {
	// `exit 1` in the remote shell must not look like a connection failure.
	if err := exec.Command("sh", "-c", "exit 1").Run(); IsConnectionError(err) {
		t.Fatalf("remote exit 1 should not be a connection error")
	} else if got := ExitCode(err); got != 1 {
		t.Fatalf("exit code: got %d want 1", got)
	}
	// 255 is ssh's own failure code.
	err := exec.Command("sh", "-c", "exit 255").Run()
	if !IsConnectionError(err) {
		t.Fatalf("exit 255 should be a connection error")
	}
	if IsConnectionError(nil) {
		t.Fatal("nil must not be a connection error")
	}
}
