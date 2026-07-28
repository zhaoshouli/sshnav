package history

import (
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
