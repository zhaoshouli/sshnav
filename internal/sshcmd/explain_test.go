package sshcmd

import "testing"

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
