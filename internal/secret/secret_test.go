package secret

import (
	"path/filepath"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	dir := t.TempDir()
	// Override via writing key in expected location is hard; test Encrypt directly.
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	enc, err := Encrypt(key, "p@ss w0rd")
	if err != nil {
		t.Fatal(err)
	}
	if enc == "" || enc == "p@ss w0rd" {
		t.Fatalf("expected ciphertext, got %q", enc)
	}
	plain, err := Decrypt(key, enc)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "p@ss w0rd" {
		t.Fatalf("got %q", plain)
	}
	if _, err := Decrypt(key, "not-valid"); err == nil {
		t.Fatal("expected error")
	}
	_ = filepath.Base(dir)
}

func TestLoadOrCreateKey(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	k1, err := LoadOrCreateKey()
	if err != nil {
		t.Fatal(err)
	}
	k2, err := LoadOrCreateKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(k1) != 32 || string(k1) != string(k2) {
		t.Fatalf("key mismatch")
	}
}
