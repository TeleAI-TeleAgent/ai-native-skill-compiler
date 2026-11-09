package validator

import (
	"strings"
	"testing"

	"asc/internal/model"
)

func TestCompactIRStripsKnowledgeProse(t *testing.T) {
	ir := &model.SkillIR{
		Meta: model.Meta{Name: "s"},
		Goal: model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMustNot, Action: "guess", Safety: true},
		},
		Knowledge: []model.Knowledge{
			{ID: "K01", Topic: "background", Content: "very long prose " + strings.Repeat("x", 5000), Layer: "reference"},
		},
	}
	out := CompactIR(ir)
	if !strings.Contains(out, `"action":"guess"`) {
		t.Fatalf("compact IR lost policies: %s", out)
	}
	if strings.Contains(out, "xxxxx") {
		t.Fatalf("compact IR kept knowledge prose: %.80s...", out)
	}
	if !strings.Contains(out, `"topic":"background"`) {
		t.Fatalf("compact IR lost knowledge identity: %s", out)
	}
}
