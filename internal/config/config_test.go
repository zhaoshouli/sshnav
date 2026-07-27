package config

import (
	"testing"
)

func TestIsPattern(t *testing.T) {
	if !IsPattern([]string{"*"}) {
		t.Fatal("expected pattern")
	}
	if !IsPattern([]string{"*.prod"}) {
		t.Fatal("expected pattern")
	}
	if IsPattern([]string{"myserver"}) {
		t.Fatal("expected concrete")
	}
}

func TestParseAndRoundTripFields(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/config"
	content := `Host *
  AddKeysToAgent yes

Host "My server" web
  HostName server1.example.com
  User root
  Port 22
  IdentityFile ~/.ssh/id_rsa
  ProxyJump bastion

Include others/*
`
	if err := writeLines(path, splitLines(content)); err != nil {
		t.Fatal(err)
	}

	// create included file with a host
	incDir := dir + "/others"
	_ = writeLines(incDir+"/a.conf", splitLines(`Host included
  HostName 10.0.0.1
  User ubuntu
`))
	// Fix Include path - relative to ~/.ssh normally; for test use absolute Include
	content2 := `Host *
  AddKeysToAgent yes

Host "My server" web
  HostName server1.example.com
  User root
  Port 22
  IdentityFile ~/.ssh/id_rsa
  ProxyJump bastion

Include ` + incDir + `/*
`
	if err := writeLines(path, splitLines(content2)); err != nil {
		t.Fatal(err)
	}

	doc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Hosts) != 2 {
		t.Fatalf("want 2 hosts, got %d: %+v", len(doc.Hosts), doc.Hosts)
	}
	h0 := doc.Hosts[0]
	if h0.DisplayName() != "My server web" {
		t.Fatalf("aliases: %q", h0.DisplayName())
	}
	if h0.HostName != "server1.example.com" || h0.User != "root" {
		t.Fatalf("fields: %+v", h0)
	}
	if !containsProxy(h0.ExtraLines) {
		t.Fatalf("extras should preserve ProxyJump: %#v", h0.ExtraLines)
	}
	if doc.Hosts[1].ConnectAlias() != "included" {
		t.Fatalf("included host: %+v", doc.Hosts[1])
	}
}

func containsProxy(lines []string) bool {
	for _, l := range lines {
		if len(l) > 0 && (containsFold(l, "ProxyJump")) {
			return true
		}
	}
	return false
}

func containsFold(s, sub string) bool {
	return len(s) >= len(sub) && (stringIndexFold(s, sub) >= 0)
}

func stringIndexFold(s, sub string) int {
	ls, lsub := len(s), len(sub)
	for i := 0; i+lsub <= ls; i++ {
		ok := true
		for j := 0; j < lsub; j++ {
			a, b := s[i+j], sub[j]
			if a >= 'A' && a <= 'Z' {
				a += 'a' - 'A'
			}
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			if a != b {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

func TestUpdatePreservesExtras(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/config"
	raw := `Host demo
  HostName 1.2.3.4
  User root
  ProxyJump bastion
  ForwardAgent yes
`
	if err := writeLines(path, splitLines(raw)); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	h := doc.Hosts[0]
	h.HostName = "5.6.7.8"
	h.Port = "2222"
	if err := doc.UpdateHost(0, h); err != nil {
		t.Fatal(err)
	}
	doc2, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	h2 := doc2.Hosts[0]
	if h2.HostName != "5.6.7.8" || h2.Port != "2222" {
		t.Fatalf("updated fields: %+v", h2)
	}
	if len(h2.ExtraLines) < 2 {
		t.Fatalf("extras lost: %#v", h2.ExtraLines)
	}
}

func TestAddAndDelete(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/config"
	if err := writeLines(path, splitLines("Host keep\n  HostName a.example\n  User u\n")); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.AddHost(Host{Aliases: []string{"new"}, HostName: "b.example", User: "u"}); err != nil {
		t.Fatal(err)
	}
	doc, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Hosts) != 2 {
		t.Fatalf("want 2, got %d", len(doc.Hosts))
	}
	// delete "new"
	idx := 1
	if doc.Hosts[0].ConnectAlias() == "new" {
		idx = 0
	}
	if err := doc.DeleteHost(idx); err != nil {
		t.Fatal(err)
	}
	doc, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Hosts) != 1 || doc.Hosts[0].ConnectAlias() != "keep" {
		t.Fatalf("after delete: %+v", doc.Hosts)
	}
}
