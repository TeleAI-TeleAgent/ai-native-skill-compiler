package semantic

import (
	"context"
	"strings"
	"testing"

	"asc/internal/model"
)

func TestNumberedProhibitionsBecomePoliciesNotFlowSteps(t *testing.T) {
	src := "# Customer Support\n\n## Instructions\n\n" +
		"1. Verify the account status before processing any refund.\n" +
		"2. If the refund amount exceeds 500, escalate to a human operator.\n" +
		"3. Never promise a refund before the refund is approved.\n" +
		"4. Refunds over 500 must never be processed automatically.\n" +
		"5. Always log the outcome of the interaction.\n"
	pkg := &model.SkillPackage{Root: `C:\skills\customer-support`, EntryFile: "SKILL.md", Body: src, Format: "standard"}
	ir, err := HeuristicParser{}.Parse(context.Background(), pkg)
	if err != nil {
		t.Fatal(err)
	}

	var mustNot int
	for _, p := range ir.Policies {
		if p.Modality == model.ModalityMustNot {
			mustNot++
		}
	}
	if mustNot < 2 {
		t.Fatalf("numbered prohibitions must become MUST_NOT policies, got %+v", ir.Policies)
	}
	for _, f := range ir.Flows {
		for _, s := range f.Steps {
			l := strings.ToLower(s.Action)
			if strings.Contains(l, "never") {
				t.Fatalf("prohibition leaked into flow step: %q", s.Action)
			}
		}
	}
	if len(ir.Flows) == 0 || len(ir.Flows[0].Steps) == 0 {
		t.Fatal("flow steps lost entirely")
	}
}
