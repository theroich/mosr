package skills

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/theroich/mosr/internal/errs"
)

var validIDPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

// ParsedFrontmatter holds extracted metadata and body from SKILL.md.
type ParsedFrontmatter struct {
	HasFrontmatter bool
	Name           string
	Description    string
	License        string
	Compatibility  string
	Author         string
	Version        string
	Tags           []string
	ExtraMeta      map[string]string
	Body           string
	Warning        string
}

// ParseFrontmatter parses optional YAML frontmatter from SKILL.md without failing on quirks.
func ParseFrontmatter(data []byte) ParsedFrontmatter {
	text := string(data)
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return ParsedFrontmatter{
			HasFrontmatter: false,
			Body:           strings.TrimSpace(normalized),
			Warning:        "SKILL.md does not contain YAML frontmatter",
		}
	}

	rest := normalized[len("---\n"):]
	idx := strings.Index(rest, "\n---\n")
	endFenceLen := len("\n---\n")
	if idx < 0 {
		switch {
		case strings.HasSuffix(rest, "\n---"):
			idx = len(rest) - len("\n---")
			endFenceLen = len("\n---")
		case strings.HasPrefix(rest, "---\n"):
			return ParsedFrontmatter{
				HasFrontmatter: true,
				Body:           strings.TrimSpace(rest[len("---\n"):]),
				Warning:        "empty YAML frontmatter",
			}
		default:
			return ParsedFrontmatter{
				HasFrontmatter: false,
				Body:           strings.TrimSpace(normalized),
				Warning:        "unclosed YAML frontmatter '---'",
			}
		}
	}

	yamlPart := rest[:idx]
	body := strings.TrimSpace(rest[idx+endFenceLen:])

	var fields map[string]any
	if err := yaml.Unmarshal([]byte(yamlPart), &fields); err != nil {
		return ParsedFrontmatter{
			HasFrontmatter: true,
			Body:           body,
			Warning:        fmt.Sprintf("malformed YAML frontmatter: %v", err),
		}
	}

	out := ParsedFrontmatter{
		HasFrontmatter: true,
		Body:           body,
		ExtraMeta:      make(map[string]string),
	}

	out.Name = stringField(fields["name"])
	out.Description = stringField(fields["description"])
	out.License = stringField(fields["license"])
	out.Compatibility = stringField(fields["compatibility"])
	out.Author = stringField(fields["author"])
	out.Version = stringField(fields["version"])
	out.Tags = parseTags(fields["tags"])

	if meta, ok := fields["metadata"].(map[string]any); ok {
		keys := make([]string, 0, len(meta))
		for k := range meta {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := strings.TrimSpace(fmt.Sprint(meta[k]))
			if v == "" || v == "<nil>" {
				continue
			}
			switch strings.ToLower(k) {
			case "author":
				if out.Author == "" {
					out.Author = v
				}
			case "version":
				if out.Version == "" {
					out.Version = v
				}
			default:
				out.ExtraMeta[k] = v
			}
		}
	}

	return out
}

func stringField(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func parseTags(v any) []string {
	if v == nil {
		return nil
	}
	var raw []string
	switch t := v.(type) {
	case []any:
		for _, item := range t {
			if s := strings.TrimSpace(fmt.Sprint(item)); s != "" {
				raw = append(raw, s)
			}
		}
	case string:
		for _, part := range strings.Split(t, ",") {
			if s := strings.TrimSpace(part); s != "" {
				raw = append(raw, s)
			}
		}
	}
	return raw
}

// ValidateID verifies that id consists of lowercase ASCII letters, digits, and internal hyphens.
func ValidateID(id string) error {
	if !validIDPattern.MatchString(id) {
		return errs.Usagef("invalid identifier %q: use lowercase ASCII letters, digits, and internal hyphens", id)
	}
	return nil
}

// NormalizeID converts a directory name into a safe canonical skill ID.
func NormalizeID(dirName string) string {
	low := strings.ToLower(strings.TrimSpace(dirName))
	var b strings.Builder
	prevHyphen := false
	for _, r := range low {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevHyphen = false
		case r == '-' || r == '_' || r == ' ' || r == '.':
			if !prevHyphen && b.Len() > 0 {
				b.WriteByte('-')
				prevHyphen = true
			}
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "skill"
	}
	return res
}

// IsForbiddenFile reports whether relPath is a local secret/credential file that must never be pushed.
func IsForbiddenFile(relPath string) bool {
	base := strings.ToLower(path.Base(relPath))
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	switch base {
	case "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa":
		return true
	}
	for _, ext := range []string{".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".ppk"} {
		if strings.HasSuffix(base, ext) {
			return true
		}
	}
	return false
}
