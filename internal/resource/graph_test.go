package resource

import (
	"testing"

	"asc/internal/model"
)

func testPkg() *model.SkillPackage {
	return &model.SkillPackage{
		Root: "x", EntryFile: "SKILL.md", SourceRaw: "You must read references/html2pptx.md entirely before any CREATE work. Use K13 when needed.",
		AllFiles: []model.FileRef{
			{Path: "design/design.md", Size: 8000},
			{Path: "references/html2pptx.md", Size: 20000},
			{Path: "scripts/scan.py", Size: 1000},
		},
	}
}

func TestBuildExtractsFilesAndKnowledge(t *testing.T) {
	ir := &model.SkillIR{Meta: model.Meta{Name: "pptx"}}
	ir.Tools = append(ir.Tools, model.Tool{ID: "T01", Name: "scan", Path: "scripts/scan.py"})
	ir.Policies = append(ir.Policies, model.Policy{
		ID: "P01", Modality: model.ModalityMust,
		Action: "read references/html2pptx.md entirely before CREATE workflow",
	})
	ir.Knowledge = append(ir.Knowledge, model.Knowledge{ID: "K13", Topic: "template radiant"})
	ir.Decisions = append(ir.Decisions, model.Decision{
		ID: "D01", On: "template selection",
		Options: []model.DecisionOption{{When: "radiant", Then: "use K13"}},
	})
	g := Build(ir, testPkg())
	found := map[string]bool{}
	for _, r := range g.Refs {
		found[r.ID] = true
		switch r.ID {
		case "scripts/scan.py":
			if r.ResolveStatus != "resolved" {
				t.Errorf("scan.py resolve = %s", r.ResolveStatus)
			}
			if !containsID(r.UsedBy, "T01") {
				t.Errorf("scan.py UsedBy missing T01: %v", r.UsedBy)
			}
		case "references/html2pptx.md":
			if r.LoadPolicy != "eager" {
				t.Errorf("html2pptx.md policy = %s, want eager (explicit read-entirely)", r.LoadPolicy)
			}
		case "K13":
			if !containsID(r.UsedBy, "D01") {
				t.Errorf("K13 UsedBy missing D01: %v", r.UsedBy)
			}
		}
	}
	for _, want := range []string{"scripts/scan.py", "references/html2pptx.md", "K13"} {
		if !found[want] {
			t.Errorf("resource %s not extracted", want)
		}
	}
}

func TestValidateFlagsMissingFile(t *testing.T) {
	ir := &model.SkillIR{Meta: model.Meta{Name: "s"}}
	ir.Tools = append(ir.Tools, model.Tool{ID: "T01", Name: "ghost", Path: "references/ghost.md"})
	g := Build(ir, testPkg())
	issues := Validate(g, ir)
	found := false
	for _, is := range issues {
		if is.Code == "RES-001" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing file not flagged: %+v", issues)
	}
}

func TestComputeMetricsPerCase(t *testing.T) {
	ir := &model.SkillIR{Meta: model.Meta{Name: "pptx"}}
	ir.Flows = append(ir.Flows, model.Flow{ID: "F01", Name: "create", Steps: []model.Step{{Action: "run scripts/scan.py"}}})
	g := Build(ir, testPkg())
	ir.Resources = g.Refs
	m := ComputeMetrics(g, ir, testPkg(), "main body 100")
	if m.Mode != "simulated-estimate" {
		t.Fatalf("mode = %s", m.Mode)
	}
	if m.PerCase["F01"] < m.MainFileTokens {
		t.Fatalf("per-case should include conditional resources: %+v", m.PerCase)
	}
}

func containsID(list []string, id string) bool {
	for _, v := range list {
		if v == id {
			return true
		}
	}
	return false
}
