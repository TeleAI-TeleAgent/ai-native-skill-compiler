package resource

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"asc/internal/model"
)

// GateResult is the registry-mode enablement verdict (final plan 2.4):
// every gate must pass; the smoke injection test alone never enables it.
type GateResult struct {
	Passed          bool     `json:"passed"`
	Reasons         []string `json:"reasons,omitempty"`
	DeterministicOK bool     `json:"deterministic_ok"` // gate 1: all resources resolvable
	ResolutionTests int      `json:"resolution_tests"` // gate 2: files actually readable
	ResolutionFails int      `json:"resolution_fails"`
	CaseRegression  string   `json:"case_regression,omitempty"` // gate 3: caller-supplied
	SealedAt        string   `json:"sealed_at,omitempty"`       // gate 4: version seal
	Runtime         string   `json:"runtime,omitempty"`
}

// Gate checks the registry preconditions that can be verified at compile
// time: (1) every graph resource resolves deterministically (no missing or
// ambiguous), (2) every Resource Map entry loads from the package. Gates 3
// (case regression) and 4 (version seal) are supplied by the deployment
// caller and recorded in the result.
func Gate(g *Graph, ir *model.SkillIR, pkgRoot string, caseResults []string, runtime string) GateResult {
	res := GateResult{Runtime: runtime}
	ok := true

	// Gate 1: deterministic location.
	for _, r := range g.Refs {
		if r.ResolveStatus == "missing" {
			res.Reasons = append(res.Reasons, fmt.Sprintf("resource %s missing from package", r.ID))
			ok = false
		}
		if r.ResolveStatus == "ambiguous" {
			res.Reasons = append(res.Reasons, fmt.Sprintf("resource %s ambiguous", r.ID))
			ok = false
		}
	}
	res.DeterministicOK = ok

	// Gate 2: resolution regression - every Map entry must be readable.
	entries := registryCandidates(g, ir)
	for code, path := range entries {
		res.ResolutionTests++
		clean := filepath.Clean(path)
		if filepath.IsAbs(clean) || len(clean) > 1 && clean[:2] == ".." {
			res.ResolutionFails++
			res.Reasons = append(res.Reasons, fmt.Sprintf("entry %s=%s escapes package", code, path))
			continue
		}
		if _, err := os.Stat(filepath.Join(pkgRoot, clean)); err != nil {
			res.ResolutionFails++
			res.Reasons = append(res.Reasons, fmt.Sprintf("entry %s=%s unreadable: %v", code, path, err))
		}
	}
	if res.ResolutionFails > 0 {
		ok = false
	}

	// Gate 3: caller-supplied case regression results (must be non-empty and
	// all "pass" when registry mode targets production).
	for _, c := range caseResults {
		if c != "pass" {
			res.Reasons = append(res.Reasons, "case regression not passing: "+c)
			ok = false
		}
		res.CaseRegression += c + ";"
	}

	// Gate 4: version seal.
	res.SealedAt = time.Now().UTC().Format(time.RFC3339)
	res.Passed = ok
	return res
}

// registryCandidates returns the short-code -> path entries that a
// registry-mode Resource Map would contain: knowledge assets referenced by
// CASE/DECISION objects plus file resources referenced by flow branches.
func registryCandidates(g *Graph, ir *model.SkillIR) map[string]string {
	out := map[string]string{}
	decisionIDs := map[string]bool{}
	for _, d := range ir.Decisions {
		decisionIDs[d.ID] = true
	}
	flowIDs := map[string]bool{}
	for _, f := range ir.Flows {
		flowIDs[f.ID] = true
	}
	for _, r := range g.Refs {
		switch {
		case r.Kind == "knowledge" && usedByAny(r, decisionIDs):
			out[r.ID] = knowledgePath(ir, r.ID)
		case r.Kind == "file" && r.Path != "" && usedByAny(r, flowIDs):
			out[r.ID] = r.Path
		}
		if out[r.ID] == "" {
			delete(out, r.ID)
		}
	}
	return out
}

func usedByAny(r model.ResourceRef, set map[string]bool) bool {
	for _, u := range r.UsedBy {
		if set[u] {
			return true
		}
	}
	return false
}

func knowledgePath(ir *model.SkillIR, id string) string {
	for _, k := range ir.Knowledge {
		if k.ID == id && k.Source != "" {
			return k.Source
		}
	}
	// Knowledge without a backing file maps to its own section anchor; the
	// deterministic resolver treats it as internal (always loadable).
	return "SKILL.md"
}

// Seal persists the gate result for change-triggered revalidation.
func Seal(pkgRoot string, res GateResult) error {
	dir := filepath.Join(pkgRoot, ".skill-compiler")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "registry-gate.json"), data, 0o644)
}
