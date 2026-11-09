package resource

import (
	"os"
	"path/filepath"
	"testing"

	"asc/internal/model"
)

func TestGateRunsResolutionTestsOnMapEntries(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "references"), 0o755)
	os.WriteFile(filepath.Join(root, "references", "t.md"), []byte("x"), 0o644)
	pkg := &model.SkillPackage{Root: root, AllFiles: []model.FileRef{{Path: "references/t.md"}}}
	ir := &model.SkillIR{Meta: model.Meta{Name: "s"}}
	ir.Knowledge = append(ir.Knowledge, model.Knowledge{ID: "K13", Source: "references/t.md"})
	ir.Decisions = append(ir.Decisions, model.Decision{
		ID: "D01", On: "sel", Options: []model.DecisionOption{{When: "w", Then: "use K13"}},
	})
	ir.Knowledge = append(ir.Knowledge, model.Knowledge{ID: "K13", Source: "references/t.md"})
	g := Build(ir, pkg)
	g.Refs = append(g.Refs, model.ResourceRef{
		ID: "K13", Kind: "knowledge", URI: "skill://s/knowledge/K13",
		UsedBy: []string{"D01"}, LoadPolicy: "conditional",
	})
	res := Gate(g, ir, root, nil, "rt")
	if res.ResolutionTests == 0 {
		t.Fatalf("gate must exercise map entries: %+v", res)
	}
	if !res.Passed {
		t.Fatalf("valid entry must pass: %+v", res)
	}
}
