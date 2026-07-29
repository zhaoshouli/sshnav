package history

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestTouchAndDelete(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Touch(Entry{HostName: "1.2.3.4", User: "root", Port: "22"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Touch(Entry{HostName: "1.2.3.4", User: "root", Port: "22", Label: "prod"}); err != nil {
		t.Fatal(err)
	}
	s2, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.Entries) != 1 {
		t.Fatalf("want 1 entry, got %d", len(s2.Entries))
	}
	if s2.Entries[0].Label != "prod" {
		t.Fatalf("label: %q", s2.Entries[0].Label)
	}
	if err := s2.Touch(Entry{HostName: "9.9.9.9", User: "u"}); err != nil {
		t.Fatal(err)
	}
	s2, _ = Load(path)
	if len(s2.Entries) != 2 || s2.Entries[0].HostName != "9.9.9.9" {
		t.Fatalf("order: %+v", s2.Entries)
	}
	if err := s2.Delete(0); err != nil {
		t.Fatal(err)
	}
	s2, _ = Load(path)
	if len(s2.Entries) != 1 || s2.Entries[0].HostName != "1.2.3.4" {
		t.Fatalf("after delete: %+v", s2.Entries)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = fi // mode may vary by umask/OS; existence is enough
}

func TestReplaceAtKeepsSingleEntryWhenKeyChanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Touch(Entry{HostName: "1.2.3.4", User: "root", Label: "旧名", PasswordEnc: "enc"}); err != nil {
		t.Fatal(err)
	}
	// Simulate edit: change hostname (Key changes) — must not leave a duplicate.
	if err := s.ReplaceAt(0, Entry{HostName: "5.6.7.8", User: "root", Label: "新名"}); err != nil {
		t.Fatal(err)
	}
	s2, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.Entries) != 1 {
		t.Fatalf("want 1 entry after edit, got %d: %+v", len(s2.Entries), s2.Entries)
	}
	e := s2.Entries[0]
	if e.HostName != "5.6.7.8" || e.Label != "新名" {
		t.Fatalf("unexpected entry: %+v", e)
	}
	if e.PasswordEnc != "enc" {
		t.Fatalf("password should be preserved, got %q", e.PasswordEnc)
	}
}

func TestConcurrentTouchNoLostUpdates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.json")
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Touch(Entry{HostName: "seed", User: "u"}); err != nil {
		t.Fatal(err)
	}

	const n = 20
	errCh := make(chan error, n)
	for i := 0; i < n; i++ {
		i := i
		go func() {
			st, err := Load(path)
			if err != nil {
				errCh <- err
				return
			}
			errCh <- st.Touch(Entry{
				HostName: fmt.Sprintf("host-%d", i),
				User:     "u",
			})
		}()
	}
	for i := 0; i < n; i++ {
		if err := <-errCh; err != nil {
			t.Fatal(err)
		}
	}
	final, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	// seed + n unique hosts
	if len(final.Entries) != n+1 {
		t.Fatalf("want %d entries after concurrent touch, got %d", n+1, len(final.Entries))
	}
}
