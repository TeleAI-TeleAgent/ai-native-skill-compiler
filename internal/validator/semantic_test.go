package validator

import (
	"testing"

	"asc/internal/model"
)

func TestHeuristicValidate(t *testing.T) {
	orig := &model.SkillIR{
		Meta: model.Meta{Name: "s"},
		Goal: model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "verify identity"},
			{ID: "P02", Modality: model.ModalityMustNot, Action: "guess diagnosis", Safety: true},
		},
	}
	same := &model.SkillIR{
		Meta:     model.Meta{Name: "s"},
		Goal:     model.Goal{Statement: "g"},
		Policies: append([]model.Policy{}, orig.Policies...),
	}
	if v := heuristicValidate(orig, same); !v.Pass {
		t.Fatalf("identical IR must pass: %+v", v)
	}
	broken := &model.SkillIR{
		Meta:     model.Meta{Name: "s"},
		Goal:     model.Goal{Statement: "g"},
		Policies: []model.Policy{orig.Policies[0]},
	}
	if v := heuristicValidate(orig, broken); v.Pass {
		t.Fatal("missing MUST_NOT must fail")
	}
}
