package config

import "testing"

func TestValidateRejectsChineseAlias(t *testing.T) {
	h := Host{Aliases: []string{"测试机"}, HostName: "1.2.3.4"}
	msg := h.Validate(nil, -1)
	if msg == "" {
		t.Fatal("expected error for Chinese Host alias")
	}
	if msg != "Host 别名不能包含中文或非 ASCII 字符" {
		t.Fatalf("unexpected msg: %q", msg)
	}

	h2 := Host{Aliases: []string{"web"}, HostName: "测试.com"}
	msg = h2.Validate(nil, -1)
	if msg != "HostName 不能包含中文或非 ASCII 字符" {
		t.Fatalf("unexpected hostname msg: %q", msg)
	}

	ok := Host{Aliases: []string{"web-prod"}, HostName: "1.2.3.4"}
	if msg := ok.Validate(nil, -1); msg != "" {
		t.Fatalf("ascii alias should pass: %q", msg)
	}
}
