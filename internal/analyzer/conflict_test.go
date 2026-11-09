package analyzer

import (
	"testing"

	"asc/internal/model"
)

func TestConflictCheckIgnoresVerbSubjectWithDifferentPredicates(t *testing.T) {
	ir := &model.SkillIR{
		Meta: model.Meta{Name: "s"},
		Goal: model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P05", Modality: model.ModalityMust, Action: "put ALL slide text content in <p>, <h1>-<h6>, <ul>, <ol> tags", Subject: "put"},
			{ID: "P16", Modality: model.ModalityMustNot, Action: "put bullet symbols (•, -, *) in text when bullet:true — bullets render automatically", Subject: "put"},
		},
	}
	for _, is := range Analyze(ir, nil) {
		if is.Code == "CONF-001" {
			t.Fatalf("different predicates sharing verb subject must not conflict: %+v", is)
		}
	}
}

func TestConflictCheckStillDetectsRealConflicts(t *testing.T) {
	ir := &model.SkillIR{
		Meta: model.Meta{Name: "s"},
		Goal: model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "execute_tool(scan)", Subject: "scan"},
			{ID: "P02", Modality: model.ModalityMustNot, Action: "run scan tool", Subject: "scan"},
		},
	}
	found := false
	for _, is := range Analyze(ir, nil) {
		if is.Code == "CONF-001" {
			found = true
		}
	}
	if !found {
		t.Fatal("real conflict must still be detected")
	}
}
