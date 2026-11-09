package resource

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Registry is the deterministic short-code -> package-file resolver. The
// Resource Map rendered into registry-mode skills is machine-parsed by this
// type; the executing model never interprets the mapping itself (final plan
// 2.4: resolution is code, not model behavior).
type Registry struct {
	Skill   string
	entries map[string]string // short code -> package-relative path
}

var mapLineRe = regexp.MustCompile(`(?m)^\s*([A-Za-z][A-Za-z0-9_./-]*)\s*=\s*([^\s]+)\s*$`)

// ParseRegistry extracts the Resource Map from a registry-mode SKILL.md.
func ParseRegistry(skillMD string) (*Registry, error) {
	sec := extractMapSection(skillMD)
	if sec == "" {
		return nil, fmt.Errorf("no Resource Map section found")
	}
	r := &Registry{entries: map[string]string{}}
	for _, m := range mapLineRe.FindAllStringSubmatch(sec, -1) {
		code, path := strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
		if code == "" || path == "" || strings.HasPrefix(code, "=") {
			continue
		}
		r.entries[code] = path
	}
	if len(r.entries) == 0 {
		return nil, fmt.Errorf("Resource Map section has no entries")
	}
	return r, nil
}

func extractMapSection(md string) string {
	start := strings.Index(md, "## Resource Map")
	if start < 0 {
		return ""
	}
	rest := md[start:]
	if end := strings.Index(rest[len("## Resource Map"):], "\n## "); end >= 0 {
		return rest[:len("## Resource Map")+end]
	}
	return rest
}

// Resolve maps a short code to its package-relative path.
func (r *Registry) Resolve(code string) (string, error) {
	if p, ok := r.entries[code]; ok {
		return p, nil
	}
	return "", fmt.Errorf("registry: unknown short code %q", code)
}

// ResolveAll returns the full code->path mapping (batch pre-resolution for
// Skill Managers).
func (r *Registry) ResolveAll() map[string]string {
	out := map[string]string{}
	for k, v := range r.entries {
		out[k] = v
	}
	return out
}

// Load resolves a code and reads the file content from the package root -
// the deterministic equivalent of a runtime resource fetch.
func (r *Registry) Load(pkgRoot, code string) ([]byte, error) {
	p, err := r.Resolve(code)
	if err != nil {
		return nil, err
	}
	clean := filepath.Clean(p)
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		return nil, fmt.Errorf("registry: path %q escapes the package", p)
	}
	return os.ReadFile(filepath.Join(pkgRoot, clean))
}
