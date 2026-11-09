package analyzer

import (
	"testing"

	"asc/internal/model"
)

func hasCodeIn(issues []model.Issue, code string) bool {
	for _, is := range issues {
		if is.Code == code {
			return true
		}
	}
	return false
}

func TestOrthogonalityDetectsPolicyConstraintDuplication(t *testing.T) {
	ir := &model.SkillIR{
		Meta: model.Meta{Name: "s"},
		Goal: model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMustNot, Action: "make definitive diagnosis when evidence insufficient"},
		},
		Constraints: []model.Constraint{
			{ID: "C01", Modality: model.ModalityMustNot, Expr: "definitive diagnosis when evidence is insufficient"},
		},
	}
	if !hasCodeIn(Analyze(ir, nil), "REP-001") {
		t.Fatal("policy/constraint duplication not detected")
	}
}

func TestOrthogonalityDetectsKnowledgeRestatingPolicy(t *testing.T) {
	ir := &model.SkillIR{
		Meta: model.Meta{Name: "s"},
		Goal: model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "verify vehicle identity first"},
		},
		Knowledge: []model.Knowledge{
			{ID: "K01", Content: "you must always verify the vehicle identity first"},
		},
	}
	if !hasCodeIn(Analyze(ir, nil), "REP-003") {
		t.Fatal("knowledge restating policy not detected")
	}
}

func TestOrthogonalityCleanIRPasses(t *testing.T) {
	ir := &model.SkillIR{
		Meta: model.Meta{Name: "s"},
		Goal: model.Goal{Statement: "diagnose vehicle"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "verify(vehicle.identity)"},
		},
		Flows: []model.Flow{
			{ID: "F01", Steps: []model.Step{{Action: "run diagnostic"}}},
		},
		Knowledge: []model.Knowledge{
			{ID: "K01", Content: "engine thermal characteristics reference"},
		},
	}
	for _, is := range Analyze(ir, nil) {
		if is.Category == "orthogonality" {
			t.Fatalf("clean IR must pass orthogonality: %+v", is)
		}
	}
}
