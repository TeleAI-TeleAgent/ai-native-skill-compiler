package model

import "crypto/sha256"

// FileRef references one file inside a skill package.
type FileRef struct {
	Path string `json:"path"` // package-relative path, forward slashes
	Size int64  `json:"size"`
	Hash string `json:"hash"`
}

// SkillPackage is the loaded source model of a skill directory (or single file).
type SkillPackage struct {
	Root           string         `json:"root"` // absolute path of the package root
	Format         string         `json:"format"`
	EntryFile      string         `json:"entry_file"`              // package-relative entry (usually SKILL.md)
	EntryRaw       string         `json:"entry_raw,omitempty"`     // current on-disk entry content
	SourceRaw      string         `json:"source_raw,omitempty"`    // human source (== EntryRaw unless already compiled)
	Compiled       bool           `json:"compiled,omitempty"`      // entry was produced by this compiler
	SourceBackup   string         `json:"source_backup,omitempty"` // newest source backup path
	RawFrontMatter string         `json:"raw_frontmatter,omitempty"`
	FrontMatter    map[string]any `json:"frontmatter,omitempty"`
	Body           string         `json:"body"` // markdown body without frontmatter
	Scripts        []FileRef      `json:"scripts,omitempty"`
	References     []FileRef      `json:"references,omitempty"`
	Assets         []FileRef      `json:"assets,omitempty"`
	AllFiles       []FileRef      `json:"all_files,omitempty"`
}

// SourceHash returns a stable hash over every source file of the package.
func (p *SkillPackage) SourceHash() string {
	h := sha256.New()
	for _, f := range p.AllFiles {
		h.Write([]byte(f.Path))
		h.Write([]byte{0})
		h.Write([]byte(f.Hash))
		h.Write([]byte{0})
	}
	return hexEncode(h.Sum(nil))
}

func hexEncode(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = digits[v>>4]
		out[i*2+1] = digits[v&0x0f]
	}
	return string(out)
}

// Issue is a finding produced by analyzers, guards or validators.
type Issue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // HIGH | MEDIUM | LOW | INFO
	Category string `json:"category"` // schema | dependency | conflict | reachability | duplicate | guard | semantic
	Message  string `json:"message"`
	Ref      string `json:"ref,omitempty"`
}

// Severity ranking helpers.
const (
	SeverityHigh   = "HIGH"
	SeverityMedium = "MEDIUM"
	SeverityLow    = "LOW"
	SeverityInfo   = "INFO"
)
