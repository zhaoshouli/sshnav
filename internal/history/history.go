package history

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zhaoshouli/sshnav/internal/datadir"
	"github.com/zhaoshouli/sshnav/internal/filelock"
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

// DefaultPath returns ~/.sshnav/history.json.
func DefaultPath() (string, error) {
	return datadir.Path("history.json")
}

// Load reads history from path (empty if missing).
func Load(path string) (*Store, error) {
	s := &Store{Path: path}
	entries, err := readEntries(path)
	if err != nil {
		return nil, err
	}
	s.Entries = entries
	return s, nil
}

func readEntries(path string) ([]Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return nil, nil
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// Save writes history to disk under an exclusive lock (atomic replace).
func (s *Store) Save() error {
	return s.withLockedMutation(func(disk *Store) error {
		disk.Entries = append([]Entry(nil), s.Entries...)
		return nil
	})
}

// withLockedMutation reloads from disk under flock, applies fn, then atomically saves.
// This prevents same-user multi-instance lost updates / corrupt writes.
func (s *Store) withLockedMutation(fn func(disk *Store) error) error {
	if s.Path == "" {
		return fmt.Errorf("history path is empty")
	}
	unlock, err := filelock.Lock(s.Path)
	if err != nil {
		return err
	}
	defer unlock()

	entries, err := readEntries(s.Path)
	if err != nil {
		return err
	}
	disk := &Store{Path: s.Path, Entries: entries}
	if err := fn(disk); err != nil {
		return err
	}
	if err := disk.writeAtomic(); err != nil {
		return err
	}
	s.Entries = disk.Entries
	return nil
}

func (s *Store) writeAtomic() error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.Entries, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := fmt.Sprintf("%s.tmp.%d", s.Path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.Path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// Touch inserts or updates an entry (matched by Key) and moves it to the front.
func (s *Store) Touch(e Entry) error {
	return s.withLockedMutation(func(disk *Store) error {
		disk.applyTouch(e)
		return nil
	})
}

func (s *Store) applyTouch(e Entry) {
	e = normalizeEntry(e)
	e.LastUsed = time.Now()
	if e.HostName == "" {
		return
	}
	key := e.Key()
	out := make([]Entry, 0, len(s.Entries)+1)
	out = append(out, e)
	for _, old := range s.Entries {
		if old.Key() == key {
			if out[0].Label == "" && old.Label != "" {
				out[0].Label = old.Label
			}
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
}

// ReplaceAt updates the entry at index in place (edit flow).
// Unlike Touch, changing HostName/User/Port/IdentityFile will not leave a duplicate.
func (s *Store) ReplaceAt(index int, e Entry) error {
	var oldKey string
	if index >= 0 && index < len(s.Entries) {
		oldKey = s.Entries[index].Key()
	}
	return s.withLockedMutation(func(disk *Store) error {
		ix := -1
		if oldKey != "" {
			for i, item := range disk.Entries {
				if item.Key() == oldKey {
					ix = i
					break
				}
			}
		}
		if ix < 0 {
			if index >= 0 && index < len(disk.Entries) {
				ix = index
			} else {
				disk.applyTouch(e)
				return nil
			}
		}
		disk.applyReplaceAt(ix, e)
		return nil
	})
}

func (s *Store) applyReplaceAt(index int, e Entry) {
	if index < 0 || index >= len(s.Entries) {
		s.applyTouch(e)
		return
	}
	e = normalizeEntry(e)
	e.LastUsed = time.Now()
	if e.HostName == "" {
		return
	}
	old := s.Entries[index]
	if e.Label == "" && old.Label != "" {
		e.Label = old.Label
	}
	if e.PasswordEnc == "" && old.PasswordEnc != "" {
		e.PasswordEnc = old.PasswordEnc
	}

	rest := make([]Entry, 0, len(s.Entries))
	rest = append(rest, s.Entries[:index]...)
	rest = append(rest, s.Entries[index+1:]...)

	key := e.Key()
	out := make([]Entry, 0, len(s.Entries))
	out = append(out, e)
	for _, item := range rest {
		if item.Key() == key {
			continue
		}
		out = append(out, item)
	}
	if len(out) > maxEntries {
		out = out[:maxEntries]
	}
	s.Entries = out
}

func normalizeEntry(e Entry) Entry {
	e.HostName = strings.TrimSpace(e.HostName)
	e.User = strings.TrimSpace(e.User)
	e.Port = strings.TrimSpace(e.Port)
	e.IdentityFile = strings.TrimSpace(e.IdentityFile)
	e.Label = strings.TrimSpace(e.Label)
	return e
}

// Delete removes entry at index.
func (s *Store) Delete(index int) error {
	if index < 0 || index >= len(s.Entries) {
		return nil
	}
	key := s.Entries[index].Key()
	return s.withLockedMutation(func(disk *Store) error {
		for i, item := range disk.Entries {
			if item.Key() == key {
				disk.Entries = append(disk.Entries[:i], disk.Entries[i+1:]...)
				return nil
			}
		}
		return nil
	})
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
