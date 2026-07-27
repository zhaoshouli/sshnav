package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Document holds parsed concrete hosts and the primary config path.
type Document struct {
	PrimaryPath string
	Hosts       []Host
	// files maps absolute path -> original lines (without trailing newlines stripped? we store without \n)
	files map[string][]string
}

// Load reads primaryPath, follows Include, and returns concrete hosts only.
func Load(primaryPath string) (*Document, error) {
	abs, err := filepath.Abs(expandHome(primaryPath))
	if err != nil {
		return nil, err
	}
	doc := &Document{
		PrimaryPath: abs,
		files:       make(map[string][]string),
	}
	seen := make(map[string]bool)
	if err := doc.loadFile(abs, seen); err != nil {
		return nil, err
	}
	return doc, nil
}

func (d *Document) loadFile(path string, seen map[string]bool) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if seen[path] {
		return nil
	}
	seen[path] = true

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// Empty primary is ok; create on first write.
			d.files[path] = nil
			return nil
		}
		return err
	}
	text := string(data)
	// Normalize to \n and drop final empty from trailing newline handling via Scan
	lines := splitLines(text)
	d.files[path] = lines

	includes, hosts := parseFile(path, lines)
	for _, h := range hosts {
		if IsPattern(h.Aliases) {
			continue
		}
		d.Hosts = append(d.Hosts, h)
	}
	for _, inc := range includes {
		matches, err := expandInclude(inc)
		if err != nil {
			return fmt.Errorf("Include %q: %w", inc, err)
		}
		for _, m := range matches {
			if err := d.loadFile(m, seen); err != nil {
				return err
			}
		}
	}
	return nil
}

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	// Keep empty lines; strip \r
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	parts := strings.Split(text, "\n")
	// If file ended with newline, Split yields trailing ""; keep it as empty line only if
	// we want exact round-trip. For writing we join with \n and ensure trailing newline.
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

func parseFile(path string, lines []string) ([]string, []Host) {
	var includes []string
	var hosts []Host
	i := 0
	for i < len(lines) {
		raw := lines[i]
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			i++
			continue
		}
		key, val := splitKV(line)
		if strings.EqualFold(key, "Include") {
			for _, p := range strings.Fields(val) {
				includes = append(includes, p)
			}
			i++
			continue
		}
		if strings.EqualFold(key, "Host") {
			h, next := parseHostBlock(path, lines, i)
			if len(h.Aliases) > 0 {
				hosts = append(hosts, h)
			}
			i = next
			continue
		}
		// Match / other top-level — skip
		i++
	}
	return includes, hosts
}

func parseHostBlock(path string, lines []string, start int) (Host, int) {
	_, val := splitKV(strings.TrimSpace(lines[start]))
	aliases := tokenizeHostAliases(val)
	h := Host{
		SourceFile: path,
		StartLine:  start,
		Aliases:    aliases,
	}
	i := start + 1
	for i < len(lines) {
		raw := lines[i]
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			// Separators before the next Host/Match/Include belong between blocks, not inside.
			if nextBlockBoundary(lines, i) {
				break
			}
			h.ExtraLines = append(h.ExtraLines, raw)
			i++
			continue
		}
		key, v := splitKV(trimmed)
		// Include / Host / Match end the current block (Include is handled by the outer loop).
		if strings.EqualFold(key, "Host") || strings.EqualFold(key, "Match") || strings.EqualFold(key, "Include") {
			break
		}
		switch {
		case strings.EqualFold(key, "HostName"):
			h.HostName = v
		case strings.EqualFold(key, "User"):
			h.User = v
		case strings.EqualFold(key, "Port"):
			h.Port = v
		case strings.EqualFold(key, "IdentityFile"):
			h.IdentityFile = v
		default:
			h.ExtraLines = append(h.ExtraLines, raw)
		}
		i++
	}
	h.EndLine = i
	return h, i
}

func nextBlockBoundary(lines []string, from int) bool {
	for j := from; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		key, _ := splitKV(t)
		return strings.EqualFold(key, "Host") || strings.EqualFold(key, "Match") || strings.EqualFold(key, "Include")
	}
	return true // EOF
}

func splitKV(line string) (key, val string) {
	// Allow space or = between key and value
	line = strings.TrimSpace(line)
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c == ' ' || c == '\t' || c == '=' {
			key = line[:i]
			val = strings.TrimSpace(line[i+1:])
			val = strings.TrimLeft(val, "= \t")
			return key, val
		}
	}
	return line, ""
}

func tokenizeHostAliases(val string) []string {
	var out []string
	r := bufio.NewReader(strings.NewReader(val))
	for {
		tok, err := readToken(r)
		if tok != "" {
			out = append(out, tok)
		}
		if err != nil {
			break
		}
	}
	return out
}

func readToken(r *bufio.Reader) (string, error) {
	// skip spaces
	for {
		b, err := r.ReadByte()
		if err != nil {
			return "", err
		}
		if b != ' ' && b != '\t' {
			_ = r.UnreadByte()
			break
		}
	}
	b, err := r.ReadByte()
	if err != nil {
		return "", err
	}
	if b == '"' {
		var sb strings.Builder
		for {
			c, err := r.ReadByte()
			if err != nil {
				return sb.String(), err
			}
			if c == '"' {
				return sb.String(), nil
			}
			if c == '\\' {
				n, err := r.ReadByte()
				if err != nil {
					return sb.String(), err
				}
				sb.WriteByte(n)
				continue
			}
			sb.WriteByte(c)
		}
	}
	var sb strings.Builder
	sb.WriteByte(b)
	for {
		c, err := r.ReadByte()
		if err != nil {
			return sb.String(), err
		}
		if c == ' ' || c == '\t' {
			return sb.String(), nil
		}
		sb.WriteByte(c)
	}
}

func expandInclude(pattern string) ([]string, error) {
	pattern = expandHome(pattern)
	if !filepath.IsAbs(pattern) {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		pattern = filepath.Join(home, ".ssh", pattern)
	}
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	if matches == nil {
		return nil, nil
	}
	return matches, nil
}

func expandHome(p string) string {
	if p == "~" {
		home, _ := os.UserHomeDir()
		return home
	}
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}

// DefaultConfigPath returns ~/.ssh/config.
func DefaultConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ssh", "config"), nil
}
