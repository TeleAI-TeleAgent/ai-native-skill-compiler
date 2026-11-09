package generator

import (
	"fmt"
	"regexp"
	"strings"

	"asc/internal/model"
)

// Resource URIs give every addressable object of a compiled skill a stable,
// self-describing locator:
//
//	skill://<skill>/flow/F03-create_new_without_template_html2pptx   rule object
//	skill://<skill>/file/html2pptx.md                                package file
//
// An executing LLM can see from the scheme alone that this is a resource
// reference: rule objects resolve inside the loaded skill document, file
// references must be loaded from the skill package on demand (progressive
// loading, design doc §21).
const URIScheme = "skill"

var bareIDRe = regexp.MustCompile(`\b([FCPDKRTOE])(\d{2})\b`)
var idListRe = regexp.MustCompile(`\b([FCPDKRTOE]\d{2})(?:/[FCPDKRTOE]\d{2})+\b`)

// URIRegistry maps IR object IDs to their rendered URIs.
type URIRegistry struct {
	Skill string
	byID  map[string]string
	Files []model.FileRef
	// Native switches rendering to the compact address model: in-doc object
	// references collapse to bare IDs and package files to native relative
	// paths. The full URIs still live in the manifest resource registry.
	Native bool
}

func kindOf(id string) string {
	if id == "" {
		return ""
	}
	switch id[0] {
	case 'F':
		return "flow"
	case 'P':
		return "policy"
	case 'C':
		return "constraint"
	case 'R':
		return "rule"
	case 'D':
		return "decision"
	case 'K':
		return "knowledge"
	case 'T':
		return "tool"
	case 'O':
		return "output"
	case 'E':
		return "error"
	}
	return ""
}

func uri(skill, kind, id, slug string) string {
	u := fmt.Sprintf("%s://%s/%s/%s", URIScheme, skill, kind, id)
	if slug != "" {
		u += "-" + slug
	}
	return u
}

// BuildURIRegistry builds the id->URI map for the IR. Flows carry their
// semantic name as slug; other objects are referenced by ID only.
func BuildURIRegistry(ir *model.SkillIR, skill string, files []model.FileRef) *URIRegistry {
	if skill == "" {
		skill = ir.Meta.Name
	}
	reg := &URIRegistry{Skill: skill, byID: map[string]string{}, Files: files}
	for _, f := range ir.Flows {
		reg.byID[f.ID] = uri(skill, "flow", f.ID, slugify(f.Name))
	}
	for _, p := range ir.Policies {
		reg.byID[p.ID] = uri(skill, "policy", p.ID, "")
	}
	for _, c := range ir.Constraints {
		reg.byID[c.ID] = uri(skill, "constraint", c.ID, "")
	}
	for _, r := range ir.Rules {
		reg.byID[r.ID] = uri(skill, "rule", r.ID, "")
	}
	for _, d := range ir.Decisions {
		reg.byID[d.ID] = uri(skill, "decision", d.ID, "")
	}
	for _, k := range ir.Knowledge {
		reg.byID[k.ID] = uri(skill, "knowledge", k.ID, "")
	}
	for _, t := range ir.Tools {
		reg.byID[t.ID] = uri(skill, "tool", t.ID, "")
	}
	for _, o := range ir.Outputs {
		reg.byID[o.ID] = uri(skill, "output", o.ID, "")
	}
	for _, e := range ir.Errors {
		reg.byID[e.ID] = uri(skill, "error", e.ID, "")
	}
	return reg
}

// URI returns the rendered URI for an object ID ("" when unknown).
func (r *URIRegistry) URI(id string) string { return r.byID[id] }

// FileURI returns the URI for a package file path.
func (r *URIRegistry) FileURI(path string) string {
	return fmt.Sprintf("%s://%s/file/%s", URIScheme, r.Skill, path)
}

func slugify(name string) string {
	var b strings.Builder
	for _, c := range name {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
			b.WriteRune(c)
		case c >= 'A' && c <= 'Z':
			b.WriteRune(c + ('a' - 'A'))
		case c == '_', c == '-', c == '.':
			b.WriteRune(c)
		case c == ' ':
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// ExpandReferences rewrites bare ID references (F03, P06, K12 ...) in the
// rendered document into their skill:// URIs. IDs that are already part of a
// URI (preceded by '/', ':' or '-', i.e. definition anchors) are skipped.
func ExpandReferences(md string, reg *URIRegistry) string {
	if reg == nil {
		return md
	}
	// ID lists like "P02/P04" expand to a space-separated URI list.
	md = idListRe.ReplaceAllStringFunc(md, func(m string) string {
		parts := strings.Split(m, "/")
		uris := make([]string, 0, len(parts))
		for _, id := range parts {
			if u, ok := reg.byID[id]; ok {
				uris = append(uris, u)
			}
		}
		if len(uris) == len(parts) {
			return strings.Join(uris, " ")
		}
		return m
	})
	var out strings.Builder
	last := 0
	for _, m := range bareIDRe.FindAllStringSubmatchIndex(md, -1) {
		s, e := m[0], m[1]
		if s > 0 {
			switch md[s-1] {
			case '/', ':', '-':
				continue
			}
		}
		if e < len(md) && md[e] == '-' {
			continue // ID-slug inside a URI
		}
		id := md[s:e]
		u, ok := reg.byID[id]
		if !ok {
			continue
		}
		out.WriteString(md[last:s])
		out.WriteString(u)
		last = e
	}
	out.WriteString(md[last:])
	return out.String()
}

// ExpandFileRefs rewrites references to package files into skill:// file
// URIs so the executing LLM can see the reference points into the package
// (load-on-demand) instead of mere prose.
func ExpandFileRefs(md string, reg *URIRegistry) string {
	if reg == nil {
		return md
	}
	out := md
	seenBase := map[string]int{}
	for _, f := range reg.Files {
		base := f.Path
		if i := strings.LastIndexByte(base, '/'); i >= 0 {
			base = base[i+1:]
		}
		seenBase[base]++
	}
	for _, f := range reg.Files {
		if !strings.Contains(f.Path, ".") || len(f.Path) < 5 {
			continue
		}
		out = replaceWord(out, f.Path, reg.FileURI(f.Path))
		base := f.Path
		if i := strings.LastIndexByte(base, '/'); i >= 0 {
			base = base[i+1:]
		}
		if seenBase[base] == 1 && len(base) >= 5 && strings.Contains(base, ".") {
			out = replaceWord(out, base, reg.FileURI(f.Path))
		}
	}
	return out
}

var (
	nativeObjRe  = regexp.MustCompile(`skill://([\w.-]+)/(?:flow|policy|constraint|rule|decision|knowledge|tool|output|error)/([A-Za-z]\d{2})(?:-[A-Za-z0-9_.-]+)?`)
	nativeFileRe = regexp.MustCompile(`skill://([\w.-]+)/file/([^\s)）]+)`)
)

// NativeCompress rewrites full skill:// URIs of the compiled skill's own
// objects back to their compact native forms:
//
//	skill://pptx/flow/F03-create_new_ooxml -> F03
//	skill://pptx/file/references/x.md      -> references/x.md
//
// Cross-skill URIs are preserved verbatim. The full URIs remain available in
// the manifest resource registry (Skill Manager routing).
func NativeCompress(md string, reg *URIRegistry) string {
	if reg == nil {
		return md
	}
	md = nativeObjRe.ReplaceAllStringFunc(md, func(m string) string {
		sub := nativeObjRe.FindStringSubmatch(m)
		if sub[1] == reg.Skill {
			return sub[2]
		}
		return m
	})
	md = nativeFileRe.ReplaceAllStringFunc(md, func(m string) string {
		sub := nativeFileRe.FindStringSubmatch(m)
		if sub[1] == reg.Skill {
			return sub[2]
		}
		return m
	})
	return md
}

// replaceWord replaces whole-token occurrences of old (non-word neighbors).
func replaceWord(s, old, new string) string {
	if old == "" {
		return s
	}
	var out strings.Builder
	last := 0
	for {
		i := strings.Index(s[last:], old)
		if i < 0 {
			break
		}
		abs := last + i
		beforeOK := abs == 0 || !isWordByte(s[abs-1])
		after := abs + len(old)
		afterOK := after >= len(s) || !isWordByte(s[after])
		if beforeOK && afterOK {
			out.WriteString(s[last:abs])
			out.WriteString(new)
			last = after
		} else {
			out.WriteString(s[last : abs+len(old)])
			last = abs + len(old)
		}
	}
	out.WriteString(s[last:])
	return out.String()
}

func isWordByte(b byte) bool {
	return b == '_' || b == '-' || b == '.' || b == '/' ||
		(b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}
