package config

import (
	"path/filepath"
	"strings"
)

// Host is a concrete SSH Host block from a config file.
type Host struct {
	// SourceFile is the absolute path of the file containing this block.
	SourceFile string
	// StartLine / EndLine are 0-based line indices; EndLine is exclusive.
	StartLine int
	EndLine   int

	Aliases      []string
	HostName     string
	User         string
	Port         string
	IdentityFile string
	// ExtraLines are preserved directive lines (and blanks/comments inside the block)
	// that are not one of the five managed fields.
	ExtraLines []string
}

// DisplayName returns the space-joined aliases.
func (h Host) DisplayName() string {
	return strings.Join(h.Aliases, " ")
}

// ConnectAlias returns the first alias used for `ssh <alias>`.
func (h Host) ConnectAlias() string {
	if len(h.Aliases) == 0 {
		return ""
	}
	return h.Aliases[0]
}

// IsPattern reports whether any alias contains glob metacharacters.
func IsPattern(aliases []string) bool {
	for _, a := range aliases {
		if strings.ContainsAny(a, "*?!") {
			return true
		}
	}
	return false
}

// aliasHasNonASCII reports whether s contains any non-ASCII rune.
// OpenSSH rejects such Host aliases (e.g. Chinese) with
// "hostname contains invalid characters".
func aliasHasNonASCII(s string) bool {
	for _, r := range s {
		if r > 127 {
			return true
		}
	}
	return false
}

// Validate returns a human-readable error, or empty string if ok.
func (h Host) Validate(others []Host, selfIndex int) string {
	if len(h.Aliases) == 0 || strings.TrimSpace(h.Aliases[0]) == "" {
		return "Host 别名不能为空"
	}
	for _, a := range h.Aliases {
		a = strings.TrimSpace(a)
		if a == "" {
			return "Host 别名不能为空"
		}
		if strings.ContainsAny(a, "*?") {
			return "不支持带 * 或 ? 的模式 Host"
		}
		if aliasHasNonASCII(a) {
			return "Host 别名不能包含中文或非 ASCII 字符"
		}
	}
	if strings.TrimSpace(h.HostName) == "" {
		return "HostName 不能为空"
	}
	if aliasHasNonASCII(h.HostName) {
		return "HostName 不能包含中文或非 ASCII 字符"
	}
	if p := strings.TrimSpace(h.Port); p != "" {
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
	nameKey := normalizeAliases(h.Aliases)
	for i, o := range others {
		if i == selfIndex {
			continue
		}
		if normalizeAliases(o.Aliases) == nameKey {
			return "Host 别名已存在: " + h.DisplayName()
		}
		// also reject overlapping single aliases
		for _, a := range h.Aliases {
			for _, b := range o.Aliases {
				if strings.EqualFold(a, b) {
					return "Host 别名冲突: " + a
				}
			}
		}
	}
	return ""
}

func normalizeAliases(aliases []string) string {
	parts := make([]string, len(aliases))
	for i, a := range aliases {
		parts[i] = strings.ToLower(strings.TrimSpace(a))
	}
	return strings.Join(parts, " ")
}

// RelSource returns a display-friendly source path.
func (h Host) RelSource(home string) string {
	if home != "" && strings.HasPrefix(h.SourceFile, home) {
		return "~" + strings.TrimPrefix(h.SourceFile, home)
	}
	return h.SourceFile
}

// SameFile reports whether two absolute paths refer to the same file.
func SameFile(a, b string) bool {
	a, _ = filepath.Abs(a)
	b, _ = filepath.Abs(b)
	return a == b
}
