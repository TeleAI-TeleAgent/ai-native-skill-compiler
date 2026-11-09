// Package parser contains deterministic parsing of skill sources.
// This file implements a minimal YAML frontmatter subset parser
// (scalars, inline lists, block lists) which is enough for SKILL.md metadata
// without pulling in external dependencies.
package parser

import (
	"strings"
)

// SplitFrontMatter splits a markdown file into (frontmatter map, body) and
// also returns the raw frontmatter block for verbatim round-tripping.
func SplitFrontMatter(raw string) (map[string]any, string) {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return nil, s
	}
	end := strings.Index(s[4:], "\n---")
	if end < 0 {
		return nil, s
	}
	fmText := s[4 : 4+end]
	body := strings.TrimPrefix(s[4+end:], "\n---")
	body = strings.TrimPrefix(body, "\n")
	fm := parseYAMLSubset(fmText)
	fm["__raw__"] = fmText
	return fm, body
}

func parseYAMLSubset(text string) map[string]any {
	out := map[string]any{}
	var lastKey string
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "- ") || trimmed == "-" {
			if lastKey != "" {
				item := strings.TrimSpace(strings.TrimPrefix(trimmed, "-"))
				item = unquote(item)
				switch cur := out[lastKey].(type) {
				case []string:
					out[lastKey] = append(cur, item)
				default:
					out[lastKey] = []string{item}
				}
			}
			continue
		}
		idx := strings.Index(trimmed, ":")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(trimmed[:idx])
		val := strings.TrimSpace(trimmed[idx+1:])
		lastKey = key
		if val == "" {
			out[key] = nil
			continue
		}
		if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
			inner := strings.TrimSuffix(strings.TrimPrefix(val, "["), "]")
			var items []string
			for _, it := range strings.Split(inner, ",") {
				if t := unquote(strings.TrimSpace(it)); t != "" {
					items = append(items, t)
				}
			}
			out[key] = items
			continue
		}
		out[key] = unquote(val)
	}
	return out
}

func unquote(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

// FMString reads a string field from a frontmatter map.
func FMString(fm map[string]any, key string) string {
	if fm == nil {
		return ""
	}
	if s, ok := fm[key].(string); ok {
		return s
	}
	return ""
}

// FMStringList reads a string-list field from a frontmatter map.
func FMStringList(fm map[string]any, key string) []string {
	if fm == nil {
		return nil
	}
	switch v := fm[key].(type) {
	case []string:
		return v
	case string:
		if v == "" {
			return nil
		}
		return []string{v}
	}
	return nil
}
