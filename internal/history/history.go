package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxEntries = 50

// Entry is a temporary / recent connection (not from ~/.ssh/config).
type Entry struct {
	Label        string    `json:"label,omitempty"`
	HostName     string    `json:"hostname"`
	User         string    `json:"user,omitempty"`
	Port         string    `json:"port,omitempty"`
	IdentityFile string    `json:"identity_file,omitempty"`
	// PasswordEnc is AES-GCM ciphertext (base64); never store plaintext.
	PasswordEnc string `json:"password_enc,omitempty"`
	// SudoRoot remembers whether the user prefers sudo -i after login.
	SudoRoot bool      `json:"sudo_root,omitempty"`
	LastUsed time.Time `json:"last_used"`
}

// DisplayName prefers Label, else user@host.
func (e Entry) DisplayName() string {
	if strings.TrimSpace(e.Label) != "" {
		return strings.TrimSpace(e.Label)
	}
	host := strings.TrimSpace(e.HostName)
	user := strings.TrimSpace(e.User)
	if user != "" {
		return user + "@" + host
	}
	return host
}

// Key uniquely identifies a connection target.
func (e Entry) Key() string {
	return strings.ToLower(strings.Join([]string{
		strings.TrimSpace(e.HostName),
		strings.TrimSpace(e.User),
		strings.TrimSpace(e.Port),
		strings.TrimSpace(e.IdentityFile),
	}, "|"))
}

// Store holds connection history on disk.
type Store struct {
	Path    string
	Entries []Entry
}

// DefaultPath returns ~/.config/sshnav/history.json.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "sshnav", "history.json"), nil
}

// Load reads history from path (empty if missing).
func Load(path string) (*Store, error) {
	s := &Store{Path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(data, &s.Entries); err != nil {
		return nil, err
	}
	return s, nil
}

// Save writes history to disk.
func (s *Store) Save() error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.Entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.Path, append(data, '\n'), 0o600)
}

// Touch inserts or updates an entry and moves it to the front.
func (s *Store) Touch(e Entry) error {
	e.HostName = strings.TrimSpace(e.HostName)
	e.User = strings.TrimSpace(e.User)
	e.Port = strings.TrimSpace(e.Port)
	e.IdentityFile = strings.TrimSpace(e.IdentityFile)
	e.Label = strings.TrimSpace(e.Label)
	e.LastUsed = time.Now()
	if e.HostName == "" {
		return nil
	}
	key := e.Key()
	out := make([]Entry, 0, len(s.Entries)+1)
	out = append(out, e)
	for _, old := range s.Entries {
		if old.Key() == key {
			if out[0].Label == "" && old.Label != "" {
				out[0].Label = old.Label
			}
			// Keep previous encrypted password when caller left it empty.
			if out[0].PasswordEnc == "" && old.PasswordEnc != "" {
				out[0].PasswordEnc = old.PasswordEnc
			}
			continue
		}
		out = append(out, old)
	}
	if len(out) > maxEntries {
		out = out[:maxEntries]
	}
	s.Entries = out
	return s.Save()
}

// Delete removes entry at index.
func (s *Store) Delete(index int) error {
	if index < 0 || index >= len(s.Entries) {
		return nil
	}
	s.Entries = append(s.Entries[:index], s.Entries[index+1:]...)
	return s.Save()
}

// Validate returns an error message, or empty if ok.
func (e Entry) Validate() string {
	if strings.TrimSpace(e.HostName) == "" {
		return "HostName 不能为空"
	}
	if p := strings.TrimSpace(e.Port); p != "" {
		n := 0
		for _, c := range p {
			if c < '0' || c > '9' {
				return "Port 必须是数字"
			}
			n = n*10 + int(c-'0')
		}
		if n < 1 || n > 65535 {
			return "Port 必须在 1–65535"
		}
	}
	return ""
}
