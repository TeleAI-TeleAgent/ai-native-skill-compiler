package optimizer

import (
	"testing"

	"asc/internal/model"
)

func baseIR() *model.SkillIR {
	return &model.SkillIR{
		IRVersion: model.IRVersion,
		Meta:      model.Meta{Name: "s"},
		Goal:      model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "verify(vehicle.identity)", Subject: "verify"},
			{ID: "P02", Modality: model.ModalityMustNot, Action: "definitive_diagnosis", Safety: true},
			{ID: "P03", Modality: model.ModalityShould, Action: "check repair manual"},
		},
		Tools: []model.Tool{{ID: "T01", Name: "scan", Path: "scripts/scan.py"}},
	}
}

func hasCode(issues []model.Issue, code string) bool {
	for _, is := range issues {
		if is.Code == code {
			return true
		}
	}
	return false
}

func TestGuardPassOnNoChange(t *testing.T) {
	orig := baseIR()
	opt := baseIR()
	if issues := Guard(orig, opt); len(issues) != 0 {
		t.Fatalf("unexpected issues: %+v", issues)
	}
}

func TestGuardAllowsRephraseAcrossRepresentations(t *testing.T) {
	orig := &model.SkillIR{
		IRVersion: model.IRVersion,
		Meta:      model.Meta{Name: "s"},
		Goal:      model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMustNot, Action: "make(definitive_diagnosis)", Condition: "evidence < SUFFICIENT", Safety: true},
			{ID: "P02", Modality: model.ModalityMust, Action: "identify(exact_vehicle) as the first step", Subject: "identify"},
		},
	}
	// Optimizer moved the safety rule into a constraint and reworded the
	// MUST policy: semantically equivalent, must pass the guard.
	opt := &model.SkillIR{
		IRVersion: model.IRVersion,
		Meta:      model.Meta{Name: "s"},
		Goal:      model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "identify(exact_vehicle) as first step"},
		},
		Constraints: []model.Constraint{
			{ID: "C01", Modality: model.ModalityMustNot, Expr: "definitive_diagnosis IF evidence_level < SUFFICIENT", Safety: true},
		},
	}
	if issues := Guard(orig, opt); hasHigh(issues) {
		t.Fatalf("equivalent rephrase must not fail the guard: %+v", issues)
	}
}

func TestGuardDetectsStrengthenedModality(t *testing.T) {
	orig := &model.SkillIR{
		IRVersion: model.IRVersion,
		Meta:      model.Meta{Name: "s"},
		Goal:      model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityShould, Action: "use(repair_manual) first"},
		},
	}
	opt := &model.SkillIR{
		IRVersion: model.IRVersion,
		Meta:      model.Meta{Name: "s"},
		Goal:      model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "use(repair_manual) first"},
		},
	}
	issues := Guard(orig, opt)
	if !hasCode(issues, "GUARD-009") {
		t.Fatalf("want GUARD-009 for SHOULD -> MUST, got %+v", issues)
	}
}

func TestGuardDetectsRemovedMust(t *testing.T) {
	orig := baseIR()
	opt := baseIR()
	opt.Policies = opt.Policies[1:] // drop MUST
	issues := Guard(orig, opt)
	if !hasCode(issues, "GUARD-001") {
		t.Fatalf("want GUARD-001, got %+v", issues)
	}
}

func TestGuardDetectsRemovedSafety(t *testing.T) {
	orig := baseIR()
	opt := baseIR()
	opt.Policies = append(opt.Policies[:1], opt.Policies[2:]...) // drop safety MUST_NOT
	issues := Guard(orig, opt)
	if !hasCode(issues, "GUARD-002") {
		t.Fatalf("want GUARD-002, got %+v", issues)
	}
}

func TestGuardDetectsNewHardConstraint(t *testing.T) {
	orig := baseIR()
	opt := baseIR()
	opt.Policies = append(opt.Policies, model.Policy{ID: "P09", Modality: model.ModalityMust, Action: "brand_new_rule"})
	issues := Guard(orig, opt)
	if !hasCode(issues, "GUARD-003") {
		t.Fatalf("want GUARD-003, got %+v", issues)
	}
}

func TestGuardDetectsToolPathChange(t *testing.T) {
	orig := baseIR()
	opt := baseIR()
	opt.Tools[0].Path = "scripts/moved.py"
	issues := Guard(orig, opt)
	if !hasCode(issues, "GUARD-006") {
		t.Fatalf("want GUARD-006, got %+v", issues)
	}
}

func TestGuardAllowsWeakPolicyMerge(t *testing.T) {
	orig := baseIR()
	opt := baseIR()
	opt.Policies = opt.Policies[:2] // drop SHOULD (may have been merged)
	issues := Guard(orig, opt)
	if hasHigh(issues) {
		t.Fatalf("dropping a weak policy must not be fatal: %+v", issues)
	}
	if !hasCode(issues, "GUARD-008") {
		t.Fatalf("want GUARD-008 warning, got %+v", issues)
	}
}

func hasHigh(issues []model.Issue) bool {
	for _, is := range issues {
		if is.Severity == model.SeverityHigh {
			return true
		}
	}
	return false
}
