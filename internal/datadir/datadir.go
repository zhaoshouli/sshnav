package datadir

import (
	"os"
	"path/filepath"
	"sync"
)

var (
	migrateOnce sync.Once
	migrateErr  error
)

// Dir returns ~/.sshnav (and migrates from ~/.config/sshnav once if needed).
func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".sshnav")
	migrateOnce.Do(func() {
		migrateErr = migrateLegacy(home, dir)
	})
	if migrateErr != nil {
		return "", migrateErr
	}
	return dir, nil
}

// Path joins elements under ~/.sshnav.
func Path(elem ...string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	parts := append([]string{dir}, elem...)
	return filepath.Join(parts...), nil
}

func migrateLegacy(home, dest string) error {
	if _, err := os.Stat(dest); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	legacy := filepath.Join(home, ".config", "sshnav")
	fi, err := os.Stat(legacy)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !fi.IsDir() {
		return nil
	}
	return os.Rename(legacy, dest)
}
