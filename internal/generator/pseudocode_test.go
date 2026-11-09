package generator

import (
	"strings"
	"testing"

	"asc/internal/model"
)

func TestRenderSKILLPseudocode(t *testing.T) {
	ir := &model.SkillIR{
		IRVersion: model.IRVersion,
		Meta:      model.Meta{Name: "vehicle-repair", Description: "Vehicle fault diagnosis"},
		Goal:      model.Goal{Statement: "diagnose vehicle problems"},
		Inputs:    []model.Input{{Name: "vehicle.identity", Required: true}},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMustNot, Action: "definitive_diagnosis", Condition: "evidence < SUFFICIENT", Safety: true},
			{ID: "P02", Modality: model.ModalityMust, Action: "verify(vehicle.identity)"},
			{ID: "P03", Modality: model.ModalityMay, Action: "web_search", Condition: "repair_manual == INSUFFICIENT"},
		},
		Rules: []model.Rule{{ID: "R01", When: "vehicle.identity != VERIFIED", Then: "ask(missing_information)"}},
		Flows: []model.Flow{{ID: "F01", Name: "main", Steps: []model.Step{
			{Action: "VERIFY vehicle.identity"},
			{Action: "ASK missing_information", Condition: "identity != VERIFIED"},
			{Action: "OUTPUT diagnosis", Terminal: true},
		}}},
		Tools: []model.Tool{
			{ID: "T01", Name: "repair_manual", Purpose: "technical_reference", Use: "USE repair_manual FIRST"},
			{ID: "T02", Name: "web_search", Use: "USE web_search WHEN repair_manual == INSUFFICIENT"},
		},
	}
	out := RenderSKILL(ir, nil, PseudocodeOptions{CompilerVersion: "test", Profile: "balanced", Engine: "heuristic"})
	for _, want := range []string{
		"# Vehicle Repair",
		"## GOAL",
		"## SAFETY",
		"MUST_NOT definitive_diagnosis WHEN evidence < SUFFICIENT",
		"## POLICY",
		"MUST verify(vehicle.identity)",
		"## RULES",
		"WHEN vehicle.identity != VERIFIED",
		"## FLOW",
		"FLOW F01 main",                        // native mode (default)
		"MUST verify(vehicle.identity) // P02", // short anchor
		"## TOOLS",
		"USE web_search WHEN repair_manual == INSUFFICIENT",
		"```asc",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n---\n%s", want, out)
		}
	}
	// SAFETY section must come before POLICY.
	if !strings.Contains(out, "## SAFETY") ||
		strings.Index(out, "## SAFETY") > strings.Index(out, "## POLICY") {
		t.Error("SAFETY section must precede POLICY")
	}
}

// TestRenderSKILLNativeVsFullRefMode verifies the P0 address model: native
// renders in-doc IDs and native paths; full renders skill:// URIs.
func TestRenderSKILLNativeVsFullRefMode(t *testing.T) {
	ir := &model.SkillIR{
		Meta: model.Meta{Name: "pptx"},
		Flows: []model.Flow{
			{ID: "F03", Name: "create_new", Steps: []model.Step{{Action: "read html2pptx.md then run workflow F03"}}},
		},
		Policies: []model.Policy{
			{ID: "P02", Modality: model.ModalityMust, Action: "read references/html2pptx.md before workflow skill://pptx/flow/F03-create_new"},
		},
		Knowledge: []model.Knowledge{{ID: "K13", Topic: "template", Content: "x", Layer: "reference"}},
	}
	files := []model.FileRef{{Path: "references/html2pptx.md"}}

	native := RenderSKILL(ir, nil, PseudocodeOptions{RefMode: "native", Files: files})
	for _, want := range []string{
		"FLOW F03 create_new",
		"// P02",
		"KNOWLEDGE K13 [ref] // template",
		"read references/html2pptx.md before workflow F03", // URI compressed to ID + native path
	} {
		if !strings.Contains(native, want) {
			t.Errorf("native output missing %q:\n%s", want, native)
		}
	}
	if strings.Contains(native, "skill://pptx/") {
		t.Errorf("native output must not contain own-skill URIs:\n%s", native)
	}

	full := RenderSKILL(ir, nil, PseudocodeOptions{RefMode: "full", Files: files})
	if !strings.Contains(full, "skill://pptx/flow/F03-create_new") {
		t.Errorf("full output missing flow URI:\n%s", full)
	}
	if !strings.Contains(full, "skill://pptx/file/references/html2pptx.md") {
		t.Errorf("full output missing file URI:\n%s", full)
	}
}
