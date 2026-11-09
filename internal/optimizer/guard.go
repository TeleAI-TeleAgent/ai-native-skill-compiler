package optimizer

import (
	"fmt"
	"strings"

	"asc/internal/model"
	"asc/internal/semantic"
)

// Guard deterministically verifies that optimization did not perform any of
// the transformations forbidden by design doc §16. It runs after every
// optimizer attempt, before validation.
//
// Matching is fingerprint-based rather than textual: LLM stages legitimately
// rephrase rules and move them between equivalent representations
// (policy <-> constraint), so the guard compares predicate cores — the set of
// identifier words a rule talks about — with containment matching, while
// still enforcing modality equality.
func Guard(original, optimized *model.SkillIR) []model.Issue {
	var issues []model.Issue

	origHard := collectHard(original)
	origAll := append(append([]hardItem{}, origHard...), collectWeak(original)...)
	optHard := collectHard(optimized)
	origWeak := collectWeak(original)

	// 1. Every hard rule (MUST / MUST_NOT, policy or constraint) must survive.
	for _, o := range origHard {
		exact, soft := matchSurvival(o, optHard)
		if exact {
			continue
		}
		if soft || (!o.safety && looseSurvival(o, optHard)) {
			issues = append(issues, model.Issue{Code: "GUARD-011", Severity: model.SeverityMedium, Category: "guard",
				Message: fmt.Sprintf("hard %s %q was rephrased (condition or wording changed); L2 must confirm equivalence", o.modality, o.text),
				Ref:     o.id})
			continue
		}
		if flippedPolarity(o, optHard) {
			issues = append(issues, model.Issue{Code: "GUARD-010", Severity: model.SeverityHigh, Category: "guard",
				Message: fmt.Sprintf("hard %s %q appears flipped to the opposite modality", o.modality, o.text), Ref: o.id})
			continue
		}
		code, msg := "GUARD-001", fmt.Sprintf("hard %s %q was removed or weakened by the optimizer", o.modality, o.text)
		if o.kind == "constraint" {
			code, msg = "GUARD-004", fmt.Sprintf("constraint %q was removed", o.text)
		}
		if o.safety {
			if o.kind == "constraint" {
				code = "GUARD-005"
			} else {
				code = "GUARD-002"
			}
			msg = fmt.Sprintf("safety constraint %q (%s) was removed", o.text, o.id)
		}
		issues = append(issues, model.Issue{Code: code, Severity: model.SeverityHigh, Category: "guard",
			Message: msg, Ref: o.id})
	}

	// 2. No new hard rule and no modality strengthening.
	for _, o := range optHard {
		exact, _ := matchSurvival(o, origHard)
		if exact {
			continue
		}
		if matchStrengthened(o, origWeak) {
			issues = append(issues, model.Issue{Code: "GUARD-009", Severity: model.SeverityHigh, Category: "guard",
				Message: fmt.Sprintf("optimizer strengthened %q into hard %s", o.text, o.modality), Ref: o.id})
			continue
		}
		if flippedPolarity(o, origHard) {
			issues = append(issues, model.Issue{Code: "GUARD-010", Severity: model.SeverityHigh, Category: "guard",
				Message: fmt.Sprintf("new hard %s %q flips the polarity of a source rule", o.modality, o.text), Ref: o.id})
			continue
		}
		if overlapAny(o, origAll) {
			issues = append(issues, model.Issue{Code: "GUARD-012", Severity: model.SeverityMedium, Category: "guard",
				Message: fmt.Sprintf("new hard %s %q may be an explicitation of a source rule; L2 must confirm it is implied", o.modality, o.text),
				Ref:     o.id})
			continue
		}
		if looseOverlapAny(o, origAll) {
			issues = append(issues, model.Issue{Code: "GUARD-012", Severity: model.SeverityMedium, Category: "guard",
				Message: fmt.Sprintf("new hard %s %q may be an explicitation of a source rule; L2 must confirm it is implied", o.modality, o.text),
				Ref:     o.id})
			continue
		}
		issues = append(issues, model.Issue{Code: "GUARD-003", Severity: model.SeverityHigh, Category: "guard",
			Message: fmt.Sprintf("optimizer introduced new hard %s %q not present in source", o.modality, o.text), Ref: o.id})
	}

	// 3. Tool paths and parameters are immutable.
	origTools := toolMap(original)
	for _, t := range optimized.Tools {
		if ot, ok := origTools[strings.ToLower(t.Name)]; ok {
			if t.Path != ot.Path {
				issues = append(issues, model.Issue{Code: "GUARD-006", Severity: model.SeverityHigh, Category: "guard",
					Message: fmt.Sprintf("tool %q path changed from %q to %q", t.Name, ot.Path, t.Path), Ref: t.ID})
			}
			if len(t.Params) != len(ot.Params) {
				issues = append(issues, model.Issue{Code: "GUARD-007", Severity: model.SeverityHigh, Category: "guard",
					Message: fmt.Sprintf("tool %q parameters changed", t.Name), Ref: t.ID})
			}
		}
	}

	// 4. Weak policies that vanish entirely produce a warning (not fatal):
	// they may have been legitimately merged into an equivalent policy.
	optWeak := collectWeak(optimized)
	for _, w := range origWeak {
		if w.kind != "policy" {
			continue
		}
		if !matchAnyCore(w, optWeak) && !matchAnyCore(w, optHard) {
			issues = append(issues, model.Issue{Code: "GUARD-008", Severity: model.SeverityLow, Category: "guard",
				Message: fmt.Sprintf("%s %q no longer present (verify it was merged, not dropped)", w.modality, w.text),
				Ref:     w.id})
		}
	}
	return issues
}

// looseSurvival bridges hard rules that moved representation entirely
// (e.g. constraint -> flow/error handling) but share a specific subject word
// with a same-modality rule. Safety rules never use the loose bridge.
func looseSurvival(item hardItem, candidates []hardItem) bool {
	for _, c := range candidates {
		if c.modality == item.modality && coresOverlapLoose(c.core, item.core) {
			return true
		}
	}
	return false
}

type hardItem struct {
	kind     string // policy | constraint
	modality model.Modality
	text     string // action or expr
	cond     string
	subject  string
	id       string
	safety   bool
	core     string
	norm     string
}

func collectHard(ir *model.SkillIR) []hardItem {
	var out []hardItem
	for _, p := range ir.Policies {
		if !p.Modality.Hard() {
			continue
		}
		out = append(out, hardItem{
			kind: "policy", modality: p.Modality, text: p.Action, cond: p.Condition,
			subject: p.Subject, id: p.ID, safety: p.Safety,
			core: coreFingerprint(p.Action, p.Condition, p.Subject),
			norm: semantic.NormalizeKey(p.Action) + "|" + semantic.NormalizeKey(p.Condition),
		})
	}
	for _, c := range ir.Constraints {
		if !c.Modality.Hard() {
			continue
		}
		out = append(out, hardItem{
			kind: "constraint", modality: c.Modality, text: c.Expr,
			id: c.ID, safety: c.Safety,
			core: coreFingerprint(c.Expr, "", ""),
			norm: semantic.NormalizeKey(c.Expr),
		})
	}
	return out
}

func collectWeak(ir *model.SkillIR) []hardItem {
	var out []hardItem
	for _, p := range ir.Policies {
		if p.Modality.Hard() {
			continue
		}
		out = append(out, hardItem{
			kind: "policy", modality: p.Modality, text: p.Action, cond: p.Condition,
			subject: p.Subject, id: p.ID, safety: p.Safety,
			core: coreFingerprint(p.Action, p.Condition, p.Subject),
			norm: semantic.NormalizeKey(p.Action) + "|" + semantic.NormalizeKey(p.Condition),
		})
	}
	for _, c := range ir.Constraints {
		if c.Modality.Hard() {
			continue
		}
		out = append(out, hardItem{
			kind: "constraint", modality: c.Modality, text: c.Expr,
			id: c.ID, safety: c.Safety,
			core: coreFingerprint(c.Expr, "", ""),
			norm: semantic.NormalizeKey(c.Expr),
		})
	}
	return out
}

func matchHard(item hardItem, candidates []hardItem) bool {
	for _, c := range candidates {
		if c.modality != item.modality {
			continue
		}
		if c.norm == item.norm || coresMatch(c.core, item.core) {
			return true
		}
		subject := strings.ToLower(item.subject)
		if subject != "" && subject == strings.ToLower(c.subject) &&
			semantic.NormalizeKey(item.cond) == semantic.NormalizeKey(c.cond) {
			return true
		}
	}
	return false
}

// matchSurvival reports whether a hard source rule survives optimization.
// exact: same modality with an equivalent fingerprint (or identical text).
// soft: same modality with strong core overlap — a probable rephrase whose
// equivalence is delegated to the L2 semantic validator.
func matchSurvival(item hardItem, candidates []hardItem) (exact, soft bool) {
	for _, c := range candidates {
		if c.modality != item.modality {
			continue
		}
		if c.norm == item.norm || coresMatch(c.core, item.core) {
			return true, false
		}
		subject := strings.ToLower(item.subject)
		if subject != "" && subject == strings.ToLower(c.subject) &&
			semantic.NormalizeKey(item.cond) == semantic.NormalizeKey(c.cond) {
			return true, false
		}
		if coresOverlap(c.core, item.core) {
			soft = true
		}
	}
	return false, soft
}

// flippedPolarity reports a containment match against the opposite hard
// modality (MUST <-> MUST_NOT): the rule was inverted.
func flippedPolarity(item hardItem, candidates []hardItem) bool {
	for _, c := range candidates {
		if c.modality == item.modality {
			continue
		}
		if !c.modality.Hard() || !item.modality.Hard() {
			continue
		}
		if coresMatch(c.core, item.core) {
			return true
		}
	}
	return false
}

// overlapAny reports core overlap with any candidate item regardless of
// modality: the new rule probably derives from the source.
func overlapAny(item hardItem, candidates []hardItem) bool {
	for _, c := range candidates {
		if coresOverlap(c.core, item.core) {
			return true
		}
	}
	return false
}

// looseOverlapAny bridges new hard rules that merely share one specific
// subject word with a source rule (any modality): probably an explicitation.
func looseOverlapAny(item hardItem, candidates []hardItem) bool {
	for _, c := range candidates {
		if semantic.CoresShareSpecificWord(c.core, item.core) {
			return true
		}
	}
	return false
}

func matchAnyCore(item hardItem, candidates []hardItem) bool {
	for _, c := range candidates {
		if c.modality == item.modality && coresMatch(c.core, item.core) {
			return true
		}
	}
	return false
}

// matchStrengthened reports whether a hard item has the same predicate core
// as a weak item of matching polarity: SHOULD -> MUST, MAY -> MUST or
// SHOULD_NOT -> MUST_NOT are forbidden strength changes (design doc §16).
func matchStrengthened(item hardItem, candidates []hardItem) bool {
	for _, c := range candidates {
		if !coresMatch(c.core, item.core) {
			continue
		}
		if item.modality == model.ModalityMust &&
			(c.modality == model.ModalityShould || c.modality == model.ModalityMay) {
			return true
		}
		if item.modality == model.ModalityMustNot && c.modality == model.ModalityShouldNot {
			return true
		}
	}
	return false
}

// Fingerprint helpers delegate to the shared semantic package so analyzer,
// guard and validator compare rules identically.
func coreFingerprint(parts ...string) string { return semantic.CoreFingerprint(parts...) }

func coresMatch(a, b string) bool { return semantic.CoresMatch(a, b) }

func coresOverlap(a, b string) bool { return semantic.CoresOverlap(a, b) }

func coresOverlapLoose(a, b string) bool { return semantic.CoresShareSpecificWord(a, b) }

func toolMap(ir *model.SkillIR) map[string]model.Tool {
	out := map[string]model.Tool{}
	for _, t := range ir.Tools {
		out[strings.ToLower(t.Name)] = t
	}
	return out
}
