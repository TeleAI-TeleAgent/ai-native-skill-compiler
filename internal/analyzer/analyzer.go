// Package analyzer contains the deterministic static analyses over Skill IR:
// schema validation, dependency checks, rule conflicts, duplicates and
// reachability. This layer never calls an LLM (design doc §14).
package analyzer

import (
	"fmt"
	"regexp"
	"strings"

	"asc/internal/model"
	"asc/internal/semantic"
)

// Analyze runs every static analysis over ir and returns issues.
func Analyze(ir *model.SkillIR, deps map[string]*model.SkillIR) []model.Issue {
	var issues []model.Issue
	issues = append(issues, schemaCheck(ir)...)
	issues = append(issues, dependencyCheck(ir, deps)...)
	issues = append(issues, conflictCheck(ir)...)
	issues = append(issues, duplicateCheck(ir)...)
	issues = append(issues, reachabilityCheck(ir)...)
	issues = append(issues, orthogonalityCheck(ir)...)
	return issues
}

func schemaCheck(ir *model.SkillIR) []model.Issue {
	var issues []model.Issue
	if ir.Meta.Name == "" {
		issues = append(issues, issue("SCHEMA-001", model.SeverityHigh, "schema", "meta.name is missing", "meta"))
	}
	if ir.Goal.Statement == "" {
		issues = append(issues, issue("SCHEMA-002", model.SeverityMedium, "schema", "goal.statement is empty", "goal"))
	}
	for i, p := range ir.Policies {
		ref := fmt.Sprintf("policies[%d].%s", i, p.ID)
		if !model.ValidModality(p.Modality) {
			issues = append(issues, issue("SCHEMA-003", model.SeverityHigh, "schema",
				fmt.Sprintf("policy %s has invalid modality %q", p.ID, p.Modality), ref))
		}
		if strings.TrimSpace(p.Action) == "" {
			issues = append(issues, issue("SCHEMA-004", model.SeverityMedium, "schema",
				fmt.Sprintf("policy %s has empty action", p.ID), ref))
		}
	}
	for i, t := range ir.Tools {
		ref := fmt.Sprintf("tools[%d].%s", i, t.ID)
		if strings.TrimSpace(t.Name) == "" {
			issues = append(issues, issue("SCHEMA-005", model.SeverityMedium, "schema",
				fmt.Sprintf("tool %s has empty name", t.ID), ref))
		}
	}
	for i, f := range ir.Flows {
		ref := fmt.Sprintf("flows[%d].%s", i, f.ID)
		if len(f.Steps) == 0 {
			issues = append(issues, issue("SCHEMA-006", model.SeverityMedium, "schema",
				fmt.Sprintf("flow %s has no steps", f.ID), ref))
		}
	}
	return issues
}

// dependencyCheck detects missing and cyclic skill dependencies.
func dependencyCheck(ir *model.SkillIR, deps map[string]*model.SkillIR) []model.Issue {
	var issues []model.Issue
	for _, d := range ir.Dependencies {
		if deps != nil {
			if _, ok := deps[d.Skill]; !ok {
				issues = append(issues, issue("DEP-001", model.SeverityMedium, "dependency",
					fmt.Sprintf("dependency %q not resolvable in compile set", d.Skill), d.Skill))
			}
		}
	}
	if deps == nil {
		return issues
	}
	// Cycle detection over the compile set.
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[string]int{}
	var stack []string
	var visit func(name string) []model.Issue
	visit = func(name string) []model.Issue {
		color[name] = gray
		stack = append(stack, name)
		var out []model.Issue
		depIR, ok := deps[name]
		if ok {
			for _, d := range depIR.Dependencies {
				if _, exists := deps[d.Skill]; !exists {
					continue
				}
				switch color[d.Skill] {
				case white:
					out = append(out, visit(d.Skill)...)
				case gray:
					cycle := append(append([]string{}, stack...), d.Skill)
					out = append(out, issue("DEP-002", model.SeverityHigh, "dependency",
						"circular skill dependency: "+strings.Join(cycle, " -> "), strings.Join(cycle, ",")))
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[name] = black
		return out
	}
	for name := range deps {
		if color[name] == white {
			issues = append(issues, visit(name)...)
		}
	}
	return issues
}

// conflictCheck finds contradictory policies over the same subject+condition.
func conflictCheck(ir *model.SkillIR) []model.Issue {
	var issues []model.Issue
	type key struct{ subject, cond string }
	type entry struct {
		modality model.Modality
		id       string
	}
	m := map[key][]entry{}
	for _, p := range ir.Policies {
		subj := p.Subject
		if subj == "" {
			subj = firstIdentifier(p.Action)
		}
		k := key{subj, semantic.NormalizeKey(p.Condition)}
		m[k] = append(m[k], entry{p.Modality, p.ID})
		_ = semantic.CoreFingerprint(p.Action)
	}
	for k, es := range m {
		hasMust, hasMustNot := false, false
		var mustID, mustNotID string
		for _, e := range es {
			if e.modality == model.ModalityMust {
				hasMust, mustID = true, e.id
			}
			if e.modality == model.ModalityMustNot {
				hasMustNot, mustNotID = true, e.id
			}
		}
		if hasMust && hasMustNot {
			// A shared subject alone is not a conflict when the predicates
			// target different things ("put X in tags" vs "put Y in text"):
			// require the action cores to overlap as well.
			if !actionsOverlap(ir, k.subject) {
				continue
			}
			issues = append(issues, issue("CONF-001", model.SeverityHigh, "conflict",
				fmt.Sprintf("MUST %s conflicts with MUST_NOT %s on %q: if the predicates differ, assign distinct specific subjects (never generic agent/user/skill) or disjoint conditions", mustID, mustNotID, k.subject),
				mustID+","+mustNotID))
		}
	}
	// Same flow step both required and forbidden.
	return issues
}

// actionsOverlap reports whether the MUST and MUST_NOT policies sharing a
// subject have overlapping action cores.
func actionsOverlap(ir *model.SkillIR, subject string) bool {
	var mustCore, mustNotCore []string
	for _, p := range ir.Policies {
		subj := p.Subject
		if subj == "" {
			subj = firstIdentifier(p.Action)
		}
		if subj != subject {
			continue
		}
		core := semantic.CoreFingerprint(p.Action)
		if core == "" {
			continue
		}
		if p.Modality == model.ModalityMust {
			mustCore = append(mustCore, core)
		}
		if p.Modality == model.ModalityMustNot {
			mustNotCore = append(mustNotCore, core)
		}
	}
	for _, a := range mustCore {
		for _, b := range mustNotCore {
			if semantic.CoresOverlap(a, b) {
				return true
			}
		}
	}
	return false
}

// duplicateCheck finds semantically duplicated policies and rules.
func duplicateCheck(ir *model.SkillIR) []model.Issue {
	var issues []model.Issue
	seenP := map[string]string{}
	for _, p := range ir.Policies {
		k := string(p.Modality) + "|" + semantic.NormalizeKey(p.Action) + "|" + semantic.NormalizeKey(p.Condition)
		if prev, ok := seenP[k]; ok {
			issues = append(issues, issue("DUP-001", model.SeverityLow, "duplicate",
				fmt.Sprintf("policy %s duplicates %s", p.ID, prev), p.ID))
		} else {
			seenP[k] = p.ID
		}
	}
	seenR := map[string]string{}
	for _, r := range ir.Rules {
		k := semantic.NormalizeKey(r.When) + "|" + semantic.NormalizeKey(r.Then)
		if prev, ok := seenR[k]; ok {
			issues = append(issues, issue("DUP-002", model.SeverityLow, "duplicate",
				fmt.Sprintf("rule %s duplicates %s", r.ID, prev), r.ID))
		} else {
			seenR[k] = r.ID
		}
	}
	return issues
}

// orthogonalityCheck enforces the first-principles taxonomy at analysis
// time: each semantic must live in exactly one object kind (unique
// representation), flows reference rules instead of copying them, and no
// object restates another's content.
func orthogonalityCheck(ir *model.SkillIR) []model.Issue {
	var issues []model.Issue

	// REP-001: the same core under both a policy and a constraint
	// (duplicate representation; exactly one must remain, prefer policy).
	for _, c := range ir.Constraints {
		core := semantic.CoreFingerprint(c.Expr)
		if core == "" {
			continue
		}
		for _, p := range ir.Policies {
			if p.Modality == c.Modality &&
				semantic.CoresMatch(semantic.CoreFingerprint(p.Action, p.Condition), core) {
				issues = append(issues, issue("REP-001", model.SeverityMedium, "orthogonality",
					fmt.Sprintf("constraint %s duplicates policy %s (same modality %s): keep exactly one, prefer the policy", c.ID, p.ID, c.Modality), c.ID))
			}
		}
	}

	// REP-002: a flow step restating a policy/rule verbatim — reference it
	// by skill:// URI instead of copying (efficient prompt representation).
	if len(ir.Policies) > 0 {
		policyCores := map[string]string{}
		for _, p := range ir.Policies {
			core := semantic.CoreFingerprint(p.Action, p.Condition)
			if core != "" {
				policyCores[core] = p.ID
			}
		}
		for _, f := range ir.Flows {
			for _, s := range f.Steps {
				core := semantic.CoreFingerprint(s.Action, s.Condition)
				if id, ok := policyCores[core]; ok {
					issues = append(issues, issue("REP-002", model.SeverityLow, "orthogonality",
						fmt.Sprintf("flow %s step restates policy %s: reference skill://.../%s instead of copying", f.ID, id, id), f.ID))
				}
			}
		}
	}

	// REP-003: KNOWLEDGE restating a rule (rule text must not appear in
	// knowledge — it would be paid for twice in the prompt).
	for _, k := range ir.Knowledge {
		kcore := semantic.CoreFingerprint(k.Content)
		if kcore == "" {
			continue
		}
		for _, p := range ir.Policies {
			if semantic.CoresMatch(semantic.CoreFingerprint(p.Action), kcore) {
				issues = append(issues, issue("REP-003", model.SeverityMedium, "orthogonality",
					fmt.Sprintf("knowledge %s restates policy %s: remove the rule text from knowledge", k.ID, p.ID), k.ID))
				break
			}
		}
	}
	return issues
}

var identRe = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_.]*`)

// reachabilityCheck flags rules whose WHEN references an unknown state/input
// identifier (a conservative unreachable-rule heuristic).
func reachabilityCheck(ir *model.SkillIR) []model.Issue {
	var issues []model.Issue
	known := map[string]bool{}
	for _, in := range ir.Inputs {
		known[firstSegment(in.Name)] = true
	}
	for _, s := range ir.State {
		known[s.Name] = true
	}
	for _, t := range ir.Tools {
		known[t.Name] = true
	}
	for _, s := range []string{"evidence", "identity", "info", "information", "user", "result", "output", "error"} {
		known[s] = true
	}
	for _, r := range ir.Rules {
		for _, id := range identRe.FindAllString(r.When, -1) {
			if !known[firstSegment(id)] && !isLiteral(id) {
				issues = append(issues, issue("REACH-001", model.SeverityLow, "reachability",
					fmt.Sprintf("rule %s WHEN references unknown identifier %q (possibly unreachable)", r.ID, id), r.ID))
				break
			}
		}
	}
	return issues
}

func isLiteral(s string) bool {
	up := strings.ToUpper(s)
	return s == up && len(s) > 1 // e.g. SUFFICIENT, VERIFIED
}

func firstSegment(s string) string {
	if i := strings.IndexByte(s, '.'); i > 0 {
		return s[:i]
	}
	return s
}

func firstIdentifier(s string) string {
	for _, id := range identRe.FindAllString(s, -1) {
		if len(id) > 2 && !isLiteral(id) {
			return id
		}
	}
	return strings.TrimSpace(s)
}

func issue(code, severity, category, msg, ref string) model.Issue {
	return model.Issue{Code: code, Severity: severity, Category: category, Message: msg, Ref: ref}
}
