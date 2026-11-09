package resource

import "strings"

// isPlaceholderPath filters generic example paths that appear in skill prose
// (path/to/x.test.ts, <file>, rules/<rule-name>.md, YYYY-MM-DD-*.md) - they
// are not real package resources and must not trigger RES-001.
func isPlaceholderPath(p string) bool {
	l := strings.ToLower(p)
	// Strip line-number suffixes (file.py:123-145) before judging.
	if i := strings.LastIndexByte(l, ':'); i > 0 {
		suffix := l[i+1:]
		if isDigitsOrDash(suffix) {
			l = l[:i]
		}
	}
	return strings.Contains(l, "path/to/") || strings.Contains(l, "yyyy") ||
		strings.Contains(l, "<") || strings.Contains(l, ">") ||
		strings.Contains(l, "{") || strings.Contains(l, "}") ||
		strings.HasPrefix(l, "your-") || strings.HasPrefix(l, "example") ||
		strings.HasPrefix(l, "foo.") || strings.HasPrefix(l, "file.") ||
		strings.HasPrefix(l, "test.test.") ||
		(strings.HasPrefix(l, "output.") && !strings.Contains(l, "/"))
}

func isDigitsOrDash(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}
