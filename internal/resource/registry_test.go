package resource

import (
	"os"
	"path/filepath"
	"testing"

	"asc/internal/model"
)

func TestRegistryParseResolveLoad(t *testing.T) {
	md := "# S\n\n## Resource Map\n\n```asc\nK13 = references/templates/radiant.md\nT02 = scripts/scan.py\n```\n\n## GOAL\n"
	r, err := ParseRegistry(md)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := r.Resolve("K13"); p != "references/templates/radiant.md" {
		t.Fatalf("resolve K13 = %q", p)
	}
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "references", "templates"), 0o755)
	os.WriteFile(filepath.Join(root, "references", "templates", "radiant.md"), []byte("template body"), 0o644)
	data, err := r.Load(root, "K13")
	if err != nil || string(data) != "template body" {
		t.Fatalf("load: %v %q", err, data)
	}
	if _, err := r.Load(root, "K99"); err == nil {
		t.Fatal("unknown code must error")
	}
	// path escape
	r.entries["evil"] = "../outside.md"
	if _, err := r.Load(root, "evil"); err == nil {
		t.Fatal("path escape must be rejected")
	}
}

func TestGatePassAndFail(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "scripts"), 0o755)
	os.WriteFile(filepath.Join(root, "scripts", "scan.py"), []byte("x"), 0o644)
	pkg := &model.SkillPackage{Root: root,
		AllFiles:  []model.FileRef{{Path: "scripts/scan.py"}},
		SourceRaw: "run scripts/scan.py in flow"}
	ir := &model.SkillIR{Meta: model.Meta{Name: "s"}}
	ir.Flows = append(ir.Flows, model.Flow{ID: "F01", Steps: []model.Step{{Action: "run scripts/scan.py"}}})
	g := Build(ir, pkg)
	pass := Gate(g, ir, root, []string{"pass"}, "test-runtime")
	if !pass.Passed || pass.ResolutionFails != 0 {
		t.Fatalf("gate should pass: %+v", pass)
	}
	// missing file breaks gate 1+2
	g2 := &Graph{
		Refs: []model.ResourceRef{{ID: "references/ghost.md", Kind: "file", Path: "references/ghost.md",
			UsedBy: []string{"R01"}, ResolveStatus: "missing"}},
		Files: pkg.AllFiles, Source: "load references/ghost.md",
	}
	fail := Gate(g2, ir, root, nil, "test-runtime")
	if fail.Passed {
		t.Fatalf("gate must fail with missing resource: %+v", fail)
	}
}

func TestGateCaseRegressionBlocks(t *testing.T) {
	root := t.TempDir()
	pkg := &model.SkillPackage{Root: root}
	ir := &model.SkillIR{Meta: model.Meta{Name: "s"}}
	g := Build(ir, pkg)
	res := Gate(g, ir, root, []string{"pass", "fail"}, "rt")
	if res.Passed {
		t.Fatal("failing case regression must block registry mode")
	}
}
