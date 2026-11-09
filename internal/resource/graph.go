package resource

import (
	"strings"

	"asc/internal/model"
)

// Graph is the resource graph built for one skill package.
type Graph struct {
	Refs   []model.ResourceRef
	Files  []model.FileRef
	Source string
}

// Build extracts the resource graph from an optimized IR and its package.
// R1 (dedup): identical paths collapse into one ResourceRef whose RefCount
// is the number of source occurrences. R4: UsedBy records which IR objects
// reference the resource.
func Build(ir *model.SkillIR, pkg *model.SkillPackage) *Graph {
	g := &Graph{Files: pkg.AllFiles, Source: pkg.SourceRaw}

	fileBase := map[string]model.FileRef{}
	topDirs := map[string]bool{}
	for _, f := range pkg.AllFiles {
		fileBase[f.Path] = f
		if i := strings.IndexByte(f.Path, '/'); i > 0 {
			topDirs[f.Path[:i]] = true
		}
		base := f.Path
		if i := strings.LastIndexByte(base, '/'); i >= 0 {
			base = base[i+1:]
		}
		if _, seen := fileBase[base]; !seen {
			fileBase[base] = f
		}
	}

	type acc struct {
		ref    model.ResourceRef
		usedBy map[string]bool
	}
	accs := map[string]*acc{}
	addFile := func(path, usedByID string) {
		f, ok := fileBase[path]
		if !ok {
			f = model.FileRef{Path: path}
		}
		key := "file:" + f.Path
		a, seen := accs[key]
		if !seen {
			a = &acc{usedBy: map[string]bool{}}
			accs[key] = a
		}
		a.ref = model.ResourceRef{
			ID: f.Path, URI: "skill://" + ir.Meta.Name + "/file/" + f.Path,
			Kind: "file", Path: f.Path,
		}
		a.ref.RefCount = strings.Count(g.Source, f.Path)
		if usedByID != "" {
			a.usedBy[usedByID] = true
		}
	}

	for _, t := range ir.Tools {
		if t.Path != "" {
			if isPlaceholderPath(t.Path) || !groundedInPackage(t.Path, fileBase, topDirs) {
				continue
			}
			addFile(t.Path, t.ID)
		}
	}
	for _, entry := range textFields(ir) {
		for _, w := range splitWords(entry.text) {
			if len(w) >= 5 && strings.Contains(w, ".") {
				if !groundedInPackage(w, fileBase, topDirs) {
					continue
				}
				if _, ok := fileBase[w]; ok {
					addFile(w, entry.ownerID)
				}
			}
		}
	}

	for _, k := range ir.Knowledge {
		usedBy := referencingObjects(ir, k.ID)
		if len(usedBy) == 0 {
			continue
		}
		key := "knowledge:" + k.ID
		a := &acc{usedBy: map[string]bool{}}
		a.ref = model.ResourceRef{
			ID: k.ID, URI: "skill://" + ir.Meta.Name + "/knowledge/" + k.ID,
			Kind: "knowledge", RefCount: strings.Count(g.Source, k.ID),
		}
		for _, u := range usedBy {
			a.usedBy[u] = true
		}
		accs[key] = a
	}

	for _, a := range accs {
		for u := range a.usedBy {
			a.ref.UsedBy = append(a.ref.UsedBy, u)
		}
		g.Refs = append(g.Refs, a.ref)
	}
	sortRefs(g.Refs)
	g.resolve()
	g.inferPolicies(ir)
	g.classifyStates()
	return g
}

func (g *Graph) resolve() {
	fileSet := map[string]bool{}
	for _, f := range g.Files {
		fileSet[f.Path] = true
	}
	for i := range g.Refs {
		r := &g.Refs[i]
		switch {
		case r.Kind != "file":
			r.ResolveStatus = "resolved"
		case fileSet[r.Path]:
			r.ResolveStatus = "resolved"
		case r.Path == "":
			r.ResolveStatus = "ambiguous"
		default:
			r.ResolveStatus = "missing"
		}
	}
}

func referencingObjects(ir *model.SkillIR, id string) []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range textFields(ir) {
		if e.ownerID != "" && strings.Contains(e.text, id) && !seen[e.ownerID] {
			out = append(out, e.ownerID)
			seen[e.ownerID] = true
		}
	}
	return out
}

type textField struct {
	ownerID string
	text    string
}

func textFields(ir *model.SkillIR) []textField {
	var out []textField
	add := func(owner, text string) { out = append(out, textField{owner, text}) }
	for _, p := range ir.Policies {
		add(p.ID, p.Action+" "+p.Condition+" "+p.Subject)
	}
	for _, r := range ir.Rules {
		add(r.ID, r.When+" "+r.Then+" "+r.Else)
	}
	for _, f := range ir.Flows {
		for _, s := range f.Steps {
			add(f.ID, s.Action+" "+s.Condition)
		}
	}
	for _, d := range ir.Decisions {
		add(d.ID, d.On)
		for _, o := range d.Options {
			add(d.ID, o.When+" "+o.Then)
		}
	}
	for _, k := range ir.Knowledge {
		add(k.ID, k.Topic)
	}
	for _, t := range ir.Tools {
		add(t.ID, t.Purpose+" "+t.Use)
	}
	return out
}

func splitWords(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '\n' || r == '\t' || r == ',' || r == ';' ||
			r == '(' || r == ')' || r == '"' || r == '\'' || r == '`' ||
			r == '|' || r == '[' || r == ']' || r == '{' || r == '}' || r == 0x3001 || r == 0x3002
	}) {
		w = strings.Trim(w, ".,;:!?)('\"\x60")
		if w != "" {
			out = append(out, w)
		}
	}
	return out
}

func looksLikePath(s string) bool {
	return strings.Contains(s, "/") && strings.Contains(s, ".")
}

func sortRefs(refs []model.ResourceRef) {
	for i := 1; i < len(refs); i++ {
		for j := i; j > 0 && refs[j].ID < refs[j-1].ID; j-- {
			refs[j], refs[j-1] = refs[j-1], refs[j]
		}
	}
}

// groundedInPackage reports whether a text-scanned path plausibly refers to
// a file inside THIS skill package: full/basename match or first path
// segment is a real top-level package directory. Kills external install
// paths (/hyperframes/x.md, ~/...), product-prefixed paths and prose like
// React/Next.js (topskill deploy feedback).
func groundedInPackage(w string, fileBase map[string]model.FileRef, topDirs map[string]bool) bool {
	if _, ok := fileBase[w]; ok {
		return true
	}
	if strings.HasPrefix(w, "~/") || strings.HasPrefix(w, "/") {
		return false
	}
	t := strings.TrimPrefix(w, "./")
	if i := strings.IndexByte(t, '/'); i > 0 {
		return topDirs[t[:i]]
	}
	return false
}
