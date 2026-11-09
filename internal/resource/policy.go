package resource

import (
	"regexp"
	"strings"

	"asc/internal/model"
)

var (
	// eagerRe: explicit English full-load directives. Chinese directives are
	// matched via eagerCN (kept out of the regexp to survive ASCII sources).
	eagerRe = regexp.MustCompile(`(?i)(read[\s\S]{0,80}?(entirely|completely|full file|start to finish))`)
	eagerCN = []string{"必读", "完整阅读", "从头到尾", "全文阅读"}
	// dynamicRe / dynamicCN: runtime-deferred entry signals - such resources
	// are never dead-eliminable.
	dynamicRe = regexp.MustCompile(`(?i)(when needed|if available|as appropriate|based on (the )?(user|task)|selected .*template)`)
	dynamicCN = []string{"按需", "必要时", "如果需要", "所选", "选中的"}
)

func (g *Graph) inferPolicies(ir *model.SkillIR) {
	for i := range g.Refs {
		r := &g.Refs[i]
		if g.hasEagerDirective(r) {
			r.LoadPolicy = "eager"
		} else {
			r.LoadPolicy = "conditional"
		}
	}
}

func (g *Graph) hasEagerDirective(r *model.ResourceRef) bool {
	if r.Kind != "file" || r.Path == "" {
		return false
	}
	base := r.Path
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[i+1:]
	}
	w := windowOf(g.Source, base, 200)
	if w == "" {
		return false
	}
	if eagerRe.MatchString(w) {
		return true
	}
	for _, kw := range eagerCN {
		if strings.Contains(w, kw) {
			return true
		}
	}
	return false
}

func (g *Graph) classifyStates() {
	for i := range g.Refs {
		r := &g.Refs[i]
		r.State = "no-anchor"
		w := windowOf(g.Source, r.ID, 120)
		if w != "" && (dynamicRe.MatchString(w) || containsAny(w, dynamicCN)) {
			r.State = "unknown"
			continue
		}
		if len(r.UsedBy) == 0 && r.RefCount <= 1 && r.LoadPolicy != "eager" {
			r.State = "dead"
		}
	}
}

func containsAny(s string, kws []string) bool {
	for _, k := range kws {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

func windowOf(s, needle string, radius int) string {
	idx := strings.Index(strings.ToLower(s), strings.ToLower(needle))
	if idx < 0 {
		return ""
	}
	lo, hi := idx-radius, idx+len(needle)+radius
	if lo < 0 {
		lo = 0
	}
	if hi > len(s) {
		hi = len(s)
	}
	return s[lo:hi]
}

// Validate returns R7-style issues: UsedBy edges must point at existing IR
// objects; missing package files referenced by the IR are HIGH.
func Validate(g *Graph, ir *model.SkillIR) []model.Issue {
	ids := map[string]bool{}
	for _, p := range ir.Policies {
		ids[p.ID] = true
	}
	for _, r := range ir.Rules {
		ids[r.ID] = true
	}
	for _, f := range ir.Flows {
		ids[f.ID] = true
	}
	for _, d := range ir.Decisions {
		ids[d.ID] = true
	}
	for _, k := range ir.Knowledge {
		ids[k.ID] = true
	}
	for _, t := range ir.Tools {
		ids[t.ID] = true
	}
	var issues []model.Issue
	for _, r := range g.Refs {
		for _, u := range r.UsedBy {
			if !ids[u] {
				issues = append(issues, model.Issue{Code: "RES-002", Severity: "MEDIUM",
					Category: "resource", Message: "resource " + r.ID + " UsedBy unknown object " + u, Ref: r.ID})
			}
		}
		if r.ResolveStatus == "missing" {
			issues = append(issues, model.Issue{Code: "RES-001", Severity: "HIGH",
				Category: "resource", Message: "file resource " + r.Path + " does not exist in the package (missing)", Ref: r.ID})
		}
	}
	return issues
}

// Metrics is the three-indicator measurement (final plan 2.6, estimate mode).
type Metrics struct {
	MainFileBytes    int            `json:"main_file_bytes"`
	MainFileTokens   int            `json:"main_file_tokens"`
	FullPackageBytes int64          `json:"full_package_bytes"`
	URIDupBefore     int            `json:"uri_dup_before"`
	DeadCandidates   int            `json:"dead_candidates"`
	PerCase          map[string]int `json:"per_case_injection,omitempty"`
	Mode             string         `json:"mode"`
}

// ComputeMetrics builds estimate-mode metrics. PerCase maps a flow ID to the
// estimated injected tokens when only that flow runs (main file + eager
// resources + flow-referenced conditional resources).
func ComputeMetrics(g *Graph, ir *model.SkillIR, pkg *model.SkillPackage, mainFile string) Metrics {
	m := Metrics{Mode: "simulated-estimate", MainFileBytes: len(mainFile), MainFileTokens: len(mainFile) / 4}
	var full int64
	for _, f := range pkg.AllFiles {
		full += f.Size
	}
	m.FullPackageBytes = full
	for _, r := range g.Refs {
		if r.RefCount > m.URIDupBefore {
			m.URIDupBefore = r.RefCount
		}
		if r.State == "dead" {
			m.DeadCandidates++
		}
	}
	m.PerCase = map[string]int{}
	for _, f := range ir.Flows {
		tokens := m.MainFileTokens
		for _, r := range g.Refs {
			if r.LoadPolicy != "eager" && containsString(r.UsedBy, f.ID) {
				tokens += resourceTokens(pkg, r.Path)
			}
		}
		m.PerCase[f.ID] = tokens
	}
	return m
}

func resourceTokens(pkg *model.SkillPackage, path string) int {
	if path == "" {
		return 0
	}
	for _, f := range pkg.AllFiles {
		if f.Path == path {
			return int(f.Size) / 4
		}
	}
	return 0
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
