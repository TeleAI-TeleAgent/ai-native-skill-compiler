package semantic

import (
	"context"
	"testing"

	"asc/internal/model"
)

const vehicleSrc = `# Vehicle Repair

When diagnosing a vehicle problem, first identify the exact vehicle.

If the vehicle information is incomplete, ask the user for more information before continuing.

You should check the repair manual first.

If the repair manual doesn't contain enough information, you can search the web.

Don't make a definitive diagnosis when there isn't enough evidence.

The user may provide their own suspected cause, but do not assume that it is correct.
`

func testPkg(body string) *model.SkillPackage {
	return &model.SkillPackage{Root: `C:\skills\vehicle-repair`, EntryFile: "SKILL.md", Body: body, Format: "standard"}
}

func TestHeuristicParserVehicle(t *testing.T) {
	ir, err := HeuristicParser{}.Parse(context.Background(), testPkg(vehicleSrc))
	if err != nil {
		t.Fatal(err)
	}
	if ir.Meta.Name != "vehicle-repair" {
		t.Fatalf("name = %q", ir.Meta.Name)
	}
	var mustNot, should, may int
	for _, p := range ir.Policies {
		switch p.Modality {
		case model.ModalityMustNot:
			mustNot++
		case model.ModalityShould:
			should++
		case model.ModalityMay:
			may++
		}
	}
	if mustNot < 2 || should < 1 || may < 1 {
		t.Fatalf("modalities: mustNot=%d should=%d may=%d; policies=%+v", mustNot, should, may, ir.Policies)
	}
	if len(ir.Rules) < 2 {
		t.Fatalf("rules = %d, want >= 2", len(ir.Rules))
	}
	if len(ir.Flows) != 1 || len(ir.Flows[0].Steps) < 3 {
		t.Fatalf("flow missing or too short: %+v", ir.Flows)
	}
	hasWebSearch, hasManual := false, false
	for _, tool := range ir.Tools {
		if tool.Name == "web_search" {
			hasWebSearch = true
		}
		if tool.Name == "repair_manual" {
			hasManual = true
		}
	}
	if !hasWebSearch || !hasManual {
		t.Fatalf("tools = %+v", ir.Tools)
	}
}

func TestExtractJSON(t *testing.T) {
	in := "Sure, here is the IR:\n```json\n{\"goal\":{\"statement\":\"x\"},\"nested\":{\"a\":[1,2]}}\n```\ndone"
	want := `{"goal":{"statement":"x"},"nested":{"a":[1,2]}}`
	if got := ExtractJSON(in); got != want {
		t.Fatalf("ExtractJSON = %q, want %q", got, want)
	}
	if got := ExtractJSON("no json here"); got != "" {
		t.Fatalf("ExtractJSON = %q, want empty", got)
	}
}
