package optimizer

import (
	"context"
	"testing"

	"asc/internal/llm"
	"asc/internal/model"
)

func TestLLMOptimizerRoundTrip(t *testing.T) {
	orig := &model.SkillIR{
		IRVersion: model.IRVersion,
		Meta:      model.Meta{Name: "s"},
		Goal:      model.Goal{Statement: "g"},
		Policies: []model.Policy{
			{ID: "P01", Modality: model.ModalityMust, Action: "verify identity"},
			{ID: "P02", Modality: model.ModalityMust, Action: "verify identity"},
		},
	}
	optJSON := `{
		"ir_version": "0.3",
		"meta": {"name": "s"},
		"goal": {"statement": "g"},
		"policies": [
			{"id": "P01", "modality": "MUST", "action": "verify identity"}
		]
	}`
	srv := httptestServer(t, optJSON)
	client := llm.New(llm.Config{BaseURL: srv.URL, APIKey: "k", Model: "fake"})
	opt := &LLMOptimizer{Client: client}
	out, err := opt.Optimize(context.Background(), orig, orig, "balanced", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Policies) != 1 {
		t.Fatalf("policies = %+v", out.Policies)
	}
	// The optimized IR must pass guard + deterministic validation.
	if issues := Guard(orig, out); len(issues) != 0 {
		t.Fatalf("guard issues: %+v", issues)
	}
}
