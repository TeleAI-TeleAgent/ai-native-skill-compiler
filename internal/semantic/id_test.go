package semantic

import (
	"testing"

	"asc/internal/model"
)

func TestNormalizeIDsCanonicalizesToolPath(t *testing.T) {
	ir := &model.SkillIR{
		Tools: []model.Tool{
			{ID: "T01", Name: "unpack.py", Path: "ooxml/scripts/unpack.py (skills/pptx/ooxml/scripts/unpack.py; else find . -name \"unpack.py\")"},
			{ID: "T02", Name: "scan", Path: "scripts/scan.py"},
		},
	}
	NormalizeIDs(ir)
	if ir.Tools[0].Path != "ooxml/scripts/unpack.py" {
		t.Fatalf("path not canonicalized: %q", ir.Tools[0].Path)
	}
	if ir.Tools[1].Path != "scripts/scan.py" {
		t.Fatalf("clean path changed: %q", ir.Tools[1].Path)
	}
}
