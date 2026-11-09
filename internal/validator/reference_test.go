package validator

import (
	"strings"
	"testing"

	"asc/internal/model"
)

func TestReferenceIntegrityDetectsDanglingRef(t *testing.T) {
	ir := &model.SkillIR{
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "read docs before workflow F03"},
		},
		Flows: []model.Flow{
			{ID: "F01", Name: "main"},
		},
	}
	issues := ReferenceIntegrity(ir)
	found := false
	for _, is := range issues {
		if is.Code == "REF-001" && is.Severity == model.SeverityHigh {
			found = true
		}
	}
	if !found {
		t.Fatalf("dangling F03 not detected: %+v", issues)
	}
}

func TestReferenceIntegrityPassesResolvedRefs(t *testing.T) {
	ir := &model.SkillIR{
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "read docs before workflow F03 (P02 confirms)"},
			{ID: "P02", Modality: model.ModalityMust, Action: "ok"},
		},
		Flows: []model.Flow{
			{ID: "F03", Name: "create_new", Steps: []model.Step{{Action: "per K01"}}},
		},
		Knowledge: []model.Knowledge{{ID: "K01", Content: "syntax"}},
	}
	if issues := ReferenceIntegrity(ir); len(issues) != 0 {
		t.Fatalf("resolved references must pass: %+v", issues)
	}
}

func TestReferenceIntegrityIgnoresObdCodes(t *testing.T) {
	ir := &model.SkillIR{
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "check engine light P0A80 means hybrid battery"},
		},
	}
	if issues := ReferenceIntegrity(ir); len(issues) != 0 {
		t.Fatalf("OBD code P0A80 must not be treated as a reference: %+v", issues)
	}
}

func TestURIIntegrityDetectsDanglingFileAndObject(t *testing.T) {
	ir := &model.SkillIR{
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "load skill://pptx/file/missing.md then run skill://pptx/flow/F99"},
		},
		Flows: []model.Flow{{ID: "F01", Name: "main"}},
	}
	issues := URIIntegrity(ir, []string{"html2pptx.md"})
	fileDangling, objDangling := false, false
	for _, is := range issues {
		if is.Code == "REF-002" && strings.Contains(is.Message, "missing.md") {
			fileDangling = true
		}
		if is.Code == "REF-002" && strings.Contains(is.Message, "F99") {
			objDangling = true
		}
	}
	if !fileDangling || !objDangling {
		t.Fatalf("dangling URIs not detected: %+v", issues)
	}
}
