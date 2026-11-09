package validator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"asc/internal/llm"
	"asc/internal/model"
	"asc/internal/semantic"
)

// SemanticValidator is the Level 2 validator: it decides whether the optimized
// IR preserves the behavior of the original IR.
type SemanticValidator struct {
	Client *llm.Client // may be nil -> heuristic fallback
}

// Validate runs Level 2 semantic validation.
func (v *SemanticValidator) Validate(ctx context.Context, original, optimized *model.SkillIR, feedback string) (Verdict, error) {
	if v.Client == nil || !v.Client.Configured() {
		return heuristicValidate(original, optimized), nil
	}

	// Use the compact semantic fingerprint view: sending two full IRs
	// (including knowledge prose) makes the validator slow and expensive
	// while the semantics under validation live in policies/rules/constraints.
	origCompact := CompactIR(original)
	optCompact := CompactIR(optimized)
	prompt := llm.BuildValidatorPrompt(origCompact, optCompact, feedback)

	// One retry on transport errors; if the LLM stays unavailable, degrade to
	// the heuristic L2 with an explicit note instead of failing the compile.
	var raw string
	var err error
	for attempt := 1; attempt <= 2; attempt++ {
		raw, err = v.Client.Chat(ctx, llm.ValidatorSystem, prompt)
		if err == nil {
			break
		}
	}
	if err != nil {
		v := heuristicValidate(original, optimized)
		v.Engine = "heuristic-fallback"
		v.Summary = fmt.Sprintf("llm validator unavailable (%s); degraded to heuristic: %s",
			"transport error", v.Summary)
		return v, nil
	}
	jsonText := semantic.ExtractJSON(raw)
	if jsonText == "" {
		llm.MaybeDump("validator", raw)
		return Verdict{}, fmt.Errorf("semantic validator stage: model returned no JSON (raw head: %s; set ASC_DUMP_LLM_RESPONSE=1 to dump full response)", llm.Head(raw, 200))
	}
	var out struct {
		Verdict    string        `json:"verdict"`
		Confidence float64       `json:"confidence"`
		Issues     []model.Issue `json:"issues"`
	}
	if err := json.Unmarshal([]byte(jsonText), &out); err != nil {
		llm.MaybeDump("validator", raw)
		return Verdict{}, fmt.Errorf("semantic validator stage: decode verdict: %w (raw head: %s)", err, llm.Head(raw, 200))
	}
	pass := strings.EqualFold(out.Verdict, "PASS")
	return Verdict{
		Level:      "L2",
		Pass:       pass,
		Engine:     "llm",
		Confidence: out.Confidence,
		Issues:     out.Issues,
		Summary:    "llm semantic validation " + strings.ToUpper(strings.TrimSpace(out.Verdict)),
	}, nil
}

// heuristicValidate is the offline L2 fallback: it checks coverage of the
// semantic fingerprints of the original IR inside the optimized IR.
func heuristicValidate(original, optimized *model.SkillIR) Verdict {
	var issues []model.Issue
	missing := 0
	total := 0
	for _, p := range original.Policies {
		if !p.Modality.Hard() {
			continue
		}
		total++
		if !hasEquivalentPolicy(optimized, p) {
			missing++
			issues = append(issues, model.Issue{Code: "SEM-001", Severity: model.SeverityHigh, Category: "semantic",
				Message: fmt.Sprintf("no equivalent found for %s %s", p.Modality, p.Action), Ref: p.ID})
		}
	}
	for _, c := range original.Constraints {
		total++
		if !hasEquivalentConstraint(optimized, c) {
			missing++
			issues = append(issues, model.Issue{Code: "SEM-002", Severity: model.SeverityHigh, Category: "semantic",
				Message: fmt.Sprintf("no equivalent found for constraint %s", c.Expr), Ref: c.ID})
		}
	}
	pass := total == 0 || missing == 0
	conf := 1.0
	if total > 0 {
		conf = float64(total-missing) / float64(total)
	}
	return Verdict{
		Level:      "L2",
		Pass:       pass,
		Engine:     "heuristic",
		Confidence: conf,
		Issues:     issues,
		Summary:    fmt.Sprintf("heuristic semantic validation: %d/%d hard semantics preserved", total-missing, total),
	}
}

func hasEquivalentPolicy(ir *model.SkillIR, p model.Policy) bool {
	for _, q := range ir.Policies {
		if q.Modality != p.Modality {
			continue
		}
		if subjectKey(q) != "" && subjectKey(q) == subjectKey(p) &&
			semantic.NormalizeKey(q.Condition) == semantic.NormalizeKey(p.Condition) {
			return true
		}
		if semantic.NormalizeKey(q.Action) == semantic.NormalizeKey(p.Action) &&
			semantic.NormalizeKey(q.Condition) == semantic.NormalizeKey(p.Condition) {
			return true
		}
	}
	return false
}

func hasEquivalentConstraint(ir *model.SkillIR, c model.Constraint) bool {
	for _, d := range ir.Constraints {
		if d.Modality == c.Modality && semantic.NormalizeKey(d.Expr) == semantic.NormalizeKey(c.Expr) {
			return true
		}
	}
	// A MUST_NOT policy can carry the same semantics as a constraint.
	if c.Modality == model.ModalityMustNot {
		for _, q := range ir.Policies {
			if q.Modality == model.ModalityMustNot &&
				semantic.NormalizeKey(q.Action) == semantic.NormalizeKey(c.Expr) {
				return true
			}
		}
	}
	return false
}

func subjectKey(p model.Policy) string {
	return strings.ToLower(strings.TrimSpace(p.Subject))
}
