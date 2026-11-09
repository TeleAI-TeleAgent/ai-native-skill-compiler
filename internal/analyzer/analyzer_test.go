package analyzer

import (
	"testing"

	"asc/internal/model"
)

func TestConflictCheck(t *testing.T) {
	ir := &model.SkillIR{
		Meta: model.Meta{Name: "s"},
		Goal: model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "execute_tool(scan)", Subject: "execute_tool"},
			{ID: "P02", Modality: model.ModalityMustNot, Action: "execute_tool(scan)", Subject: "execute_tool"},
		},
	}
	issues := Analyze(ir, nil)
	found := false
	for _, is := range issues {
		if is.Code == "CONF-001" && is.Severity == model.SeverityHigh {
			found = true
		}
	}
	if !found {
		t.Fatalf("conflict not detected: %+v", issues)
	}
}

func TestDuplicateCheck(t *testing.T) {
	ir := &model.SkillIR{
		Meta: model.Meta{Name: "s"},
		Goal: model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "verify identity"},
			{ID: "P02", Modality: model.ModalityMust, Action: "verify identity"},
		},
	}
	issues := Analyze(ir, nil)
	found := false
	for _, is := range issues {
		if is.Code == "DUP-001" {
			found = true
		}
	}
	if !found {
		t.Fatalf("duplicate not detected: %+v", issues)
	}
}

func TestDependencyCycle(t *testing.T) {
	deps := map[string]*model.SkillIR{
		"a": {Dependencies: []model.Dependency{{Skill: "b"}}},
		"b": {Dependencies: []model.Dependency{{Skill: "c"}}},
		"c": {Dependencies: []model.Dependency{{Skill: "a"}}},
	}
	issues := Analyze(deps["a"], deps)
	found := false
	for _, is := range issues {
		if is.Code == "DEP-002" {
			found = true
		}
	}
	if !found {
		t.Fatalf("cycle not detected: %+v", issues)
	}
}
