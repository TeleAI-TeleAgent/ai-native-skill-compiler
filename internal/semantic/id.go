package semantic

import (
	"fmt"
	"regexp"
	"strings"

	"asc/internal/model"
)

var pathTokenRe = regexp.MustCompile(`[A-Za-z0-9_./\\-]+\.[A-Za-z0-9]+`)

// canonicalToolPath cleans LLM-generated path fields that embed prose
// ("scripts/unpack.py (also at skills/...; else find ...)") down to the
// leading file path so guard comparisons are stable.
func canonicalToolPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || !strings.ContainsAny(p, " \t(") {
		return p
	}
	if m := pathTokenRe.FindString(p); m != "" {
		return strings.ReplaceAll(m, `\`, "/")
	}
	return ""
}

// NormalizeIDs fills missing IDs with deterministic sequential identifiers.
func NormalizeIDs(ir *model.SkillIR) {
	if ir.IRVersion == "" {
		ir.IRVersion = model.IRVersion
	}
	for i := range ir.Policies {
		if ir.Policies[i].ID == "" {
			ir.Policies[i].ID = fmt.Sprintf("P%02d", i+1)
		}
	}
	for i := range ir.Rules {
		if ir.Rules[i].ID == "" {
			ir.Rules[i].ID = fmt.Sprintf("R%02d", i+1)
		}
	}
	for i := range ir.Constraints {
		if ir.Constraints[i].ID == "" {
			ir.Constraints[i].ID = fmt.Sprintf("C%02d", i+1)
		}
	}
	for i := range ir.Flows {
		if ir.Flows[i].ID == "" {
			ir.Flows[i].ID = fmt.Sprintf("F%02d", i+1)
		}
	}
	for i := range ir.Tools {
		if ir.Tools[i].ID == "" {
			ir.Tools[i].ID = fmt.Sprintf("T%02d", i+1)
		}
		ir.Tools[i].Path = canonicalToolPath(ir.Tools[i].Path)
	}
	for i := range ir.Knowledge {
		if ir.Knowledge[i].ID == "" {
			ir.Knowledge[i].ID = fmt.Sprintf("K%02d", i+1)
		}
	}
	for i := range ir.Outputs {
		if ir.Outputs[i].ID == "" {
			ir.Outputs[i].ID = fmt.Sprintf("O%02d", i+1)
		}
	}
	for i := range ir.Errors {
		if ir.Errors[i].ID == "" {
			ir.Errors[i].ID = fmt.Sprintf("E%02d", i+1)
		}
	}
}

// NormalizeKey produces a canonical comparison key for rule/policy text.
func NormalizeKey(s string) string {
	s = strings.ToLower(s)
	repl := strings.NewReplacer(
		"the ", "", "a ", "", "an ", "", "you ", "", "your ", "", "agent ", "",
		"should ", "", "must ", "", "may ", "", "can ", "", "will ", "",
		"。", ".", "，", ",", "；", ";", "（", "(", "）", ")",
	)
	s = repl.Replace(s)
	var kept []rune
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') ||
			r == ' ' || r == '.' || r == '_' || r == '-' || (r >= 0x4e00 && r <= 0x9fff) {
			kept = append(kept, r)
		}
	}
	return strings.Join(strings.Fields(string(kept)), " ")
}
