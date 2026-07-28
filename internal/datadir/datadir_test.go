package datadir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathUnderDotSshnav(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	got, err := Path("history.json")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".sshnav", "history.json")
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
