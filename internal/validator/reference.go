package validator

import (
	"fmt"
	"regexp"
	"strings"

	"asc/internal/model"
)

// refRe matches internal cross-references like F03, P12, C02, D01, K07, R02.
var refRe = regexp.MustCompile(`\b([FCPDKRTOE])(\d{2})\b`)

var uriRe = regexp.MustCompile(`skill://([\w.-]+)/([a-z]+)/([A-Za-z0-9_./-]+)`)

// ReferenceIntegrity deterministically verifies that every internal ID
// referenced in the optimized IR resolves to an object that exists in the IR.
// Dangling references (e.g. a rule pointing to "D03" when no decision D03
// exists) make the compiled skill unresolvable for the executing LLM and are
// blocked at compile time.
func ReferenceIntegrity(ir *model.SkillIR) []model.Issue {
	registry := idRegistry(ir)
	var issues []model.Issue
	seen := map[string]bool{}
	for _, text := range allTexts(ir) {
		for _, m := range refRe.FindAllStringSubmatch(text, -1) {
			id := m[1] + m[2]
			if !registry[id] && !seen[id] {
				seen[id] = true
				issues = append(issues, model.Issue{
					Code:     "REF-001",
					Severity: model.SeverityHigh,
					Category: "reference",
					Message:  fmt.Sprintf("dangling reference %q: no such %s object in the IR", id, objectKind(m[1])),
				})
			}
		}
	}
	return issues
}

// URIIntegrity verifies that skill:// resource URIs in the IR resolve:
// object URIs must point at existing IR objects, file URIs at existing
// package files.
func URIIntegrity(ir *model.SkillIR, files []string) []model.Issue {
	registry := idRegistry(ir)
	fileSet := map[string]bool{}
	for _, f := range files {
		fileSet[f] = true
	}
	var issues []model.Issue
	seen := map[string]bool{}
	for _, text := range allTexts(ir) {
		for _, m := range uriRe.FindAllStringSubmatch(text, -1) {
			kind, target := m[2], m[3]
			uriStr := m[0]
			if seen[uriStr] {
				continue
			}
			seen[uriStr] = true
			switch kind {
			case "file":
				if !fileSet[target] {
					issues = append(issues, model.Issue{Code: "REF-002", Severity: model.SeverityHigh,
						Category: "reference",
						Message:  fmt.Sprintf("dangling file URI %q: not a package file", uriStr)})
				}
			default:
				id := target
				if i := strings.IndexByte(id, '-'); i > 0 {
					id = id[:i]
				}
				if !registry[id] {
					msg := fmt.Sprintf("dangling object URI %q: no such %s in the IR", uriStr, kind)
					if strings.Contains(target, "..") {
						msg += " - never use range shorthands; expand into explicit skill:// URI lists"
					}
					issues = append(issues, model.Issue{Code: "REF-002", Severity: model.SeverityHigh,
						Category: "reference", Message: msg})
				}
			}
		}
	}
	return issues
}

func idRegistry(ir *model.SkillIR) map[string]bool {
	reg := map[string]bool{}
	for _, p := range ir.Policies {
		reg[p.ID] = true
	}
	for _, c := range ir.Constraints {
		reg[c.ID] = true
	}
	for _, r := range ir.Rules {
		reg[r.ID] = true
	}
	for _, f := range ir.Flows {
		reg[f.ID] = true
	}
	for _, d := range ir.Decisions {
		reg[d.ID] = true
	}
	for _, k := range ir.Knowledge {
		reg[k.ID] = true
	}
	for _, t := range ir.Tools {
		reg[t.ID] = true
	}
	for _, o := range ir.Outputs {
		reg[o.ID] = true
	}
	for _, e := range ir.Errors {
		reg[e.ID] = true
	}
	return reg
}

func allTexts(ir *model.SkillIR) []string {
	var out []string
	out = append(out, ir.Goal.Statement)
	for _, p := range ir.Policies {
		out = append(out, p.Action, p.Condition, p.Subject)
	}
	for _, c := range ir.Constraints {
		out = append(out, c.Expr, c.Reason)
	}
	for _, r := range ir.Rules {
		out = append(out, r.When, r.Then, r.Else)
	}
	for _, f := range ir.Flows {
		out = append(out, f.Name)
		for _, s := range f.Steps {
			out = append(out, s.Action, s.Condition)
		}
	}
	for _, d := range ir.Decisions {
		out = append(out, d.On)
		for _, o := range d.Options {
			out = append(out, o.When, o.Then)
		}
	}
	for _, k := range ir.Knowledge {
		out = append(out, k.Topic, k.Content)
	}
	for _, t := range ir.Tools {
		out = append(out, t.Purpose, t.Use)
	}
	for _, o := range ir.Outputs {
		out = append(out, o.Name, o.Content)
	}
	for _, e := range ir.Errors {
		out = append(out, e.When, e.Handling)
	}
	return out
}

func objectKind(prefix string) string {
	switch prefix {
	case "F":
		return "flow"
	case "P":
		return "policy"
	case "C":
		return "constraint"
	case "D":
		return "decision"
	case "K":
		return "knowledge"
	case "R":
		return "rule"
	case "T":
		return "tool"
	case "O":
		return "output"
	case "E":
		return "error"
	}
	return strings.ToLower(prefix) + "-object"
}
