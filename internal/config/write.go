package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Backup writes a timestamped copy next to path before mutation.
func Backup(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	ts := time.Now().Format("20060102-150405.000000000")
	bak := fmt.Sprintf("%s.bak.%s", path, ts)
	if err := os.WriteFile(bak, data, 0o600); err != nil {
		return "", err
	}
	return bak, nil
}

func formatHostLine(aliases []string) string {
	parts := make([]string, len(aliases))
	for i, a := range aliases {
		if strings.ContainsAny(a, " \t") {
			parts[i] = `"` + a + `"`
		} else {
			parts[i] = a
		}
	}
	return "Host " + strings.Join(parts, " ")
}

func formatBlock(h Host) []string {
	var lines []string
	lines = append(lines, formatHostLine(h.Aliases))
	if strings.TrimSpace(h.HostName) != "" {
		lines = append(lines, "  HostName "+strings.TrimSpace(h.HostName))
	}
	if strings.TrimSpace(h.User) != "" {
		lines = append(lines, "  User "+strings.TrimSpace(h.User))
	}
	if strings.TrimSpace(h.Port) != "" {
		lines = append(lines, "  Port "+strings.TrimSpace(h.Port))
	}
	if strings.TrimSpace(h.IdentityFile) != "" {
		lines = append(lines, "  IdentityFile "+strings.TrimSpace(h.IdentityFile))
	}
	lines = append(lines, h.ExtraLines...)
	return lines
}

func writeLines(path string, lines []string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// Drop trailing blank lines for a tidy file.
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	var b strings.Builder
	for _, line := range lines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if b.Len() == 0 {
		// Keep an empty config as empty file (no forced newline content).
		return os.WriteFile(path, nil, 0o600)
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

func (d *Document) linesOf(path string) []string {
	if ls, ok := d.files[path]; ok {
		return append([]string(nil), ls...)
	}
	return nil
}

// UpdateHost surgically replaces a host block in its source file.
func (d *Document) UpdateHost(index int, updated Host) error {
	if index < 0 || index >= len(d.Hosts) {
		return fmt.Errorf("invalid host index")
	}
	orig := d.Hosts[index]
	updated.SourceFile = orig.SourceFile
	updated.ExtraLines = orig.ExtraLines
	updated.StartLine = orig.StartLine
	updated.EndLine = orig.EndLine

	if msg := updated.Validate(d.Hosts, index); msg != "" {
		return fmt.Errorf("%s", msg)
	}

	path := orig.SourceFile
	lines := d.linesOf(path)
	if lines == nil && path != d.PrimaryPath {
		return fmt.Errorf("source file not loaded: %s", path)
	}

	newBlock := formatBlock(updated)
	out := splice(lines, orig.StartLine, orig.EndLine, newBlock)

	if _, err := Backup(path); err != nil {
		return err
	}
	if err := writeLines(path, out); err != nil {
		return err
	}
	return nil
}

// DeleteHost removes a host block from its source file.
func (d *Document) DeleteHost(index int) error {
	if index < 0 || index >= len(d.Hosts) {
		return fmt.Errorf("invalid host index")
	}
	orig := d.Hosts[index]
	path := orig.SourceFile
	lines := d.linesOf(path)
	out := splice(lines, orig.StartLine, orig.EndLine, nil)

	// Trim extra blank line left behind if neighbours are blank-ish — keep simple.
	if _, err := Backup(path); err != nil {
		return err
	}
	if err := writeLines(path, out); err != nil {
		return err
	}
	return nil
}

// AddHost appends a new host block to the primary config file.
func (d *Document) AddHost(h Host) error {
	h.ExtraLines = nil
	if msg := h.Validate(d.Hosts, -1); msg != "" {
		return fmt.Errorf("%s", msg)
	}
	path := d.PrimaryPath
	lines := d.linesOf(path)
	block := formatBlock(h)
	if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
		lines = append(lines, "")
	}
	lines = append(lines, block...)

	if _, err := Backup(path); err != nil {
		return err
	}
	if err := writeLines(path, lines); err != nil {
		return err
	}
	return nil
}

func splice(lines []string, start, end int, insert []string) []string {
	if start < 0 {
		start = 0
	}
	if end > len(lines) {
		end = len(lines)
	}
	if start > end {
		start = end
	}
	out := make([]string, 0, len(lines)- (end-start) + len(insert))
	out = append(out, lines[:start]...)
	out = append(out, insert...)
	out = append(out, lines[end:]...)
	return out
}

// ParseAliases splits a user-entered Host field into aliases.
func ParseAliases(s string) []string {
	return tokenizeHostAliases(strings.TrimSpace(s))
}
