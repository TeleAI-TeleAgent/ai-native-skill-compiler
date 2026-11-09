package optimizer

import (
	"testing"

	"asc/internal/model"
)

func TestDedupePoliciesMergesDuplicates(t *testing.T) {
	ps := []model.Policy{
		{ID: "P01", Modality: model.ModalityMust, Action: "verify identity", Subject: "verify"},
		{ID: "P02", Modality: model.ModalityMust, Action: "verify identity", Subject: "verify"},
		{ID: "P03", Modality: model.ModalityShould, Action: "verify identity", Subject: "verify"},
	}
	out := dedupePolicies(ps)
	if len(out) != 1 {
		t.Fatalf("merged %d policies, want 1: %+v", len(out), out)
	}
	if out[0].Modality != model.ModalityMust {
		t.Fatalf("strongest modality not kept: %+v", out[0])
	}
}

func TestSortPoliciesSafetyFirst(t *testing.T) {
	ps := []model.Policy{
		{ID: "P01", Modality: model.ModalityShould, Action: "a"},
		{ID: "P02", Modality: model.ModalityMustNot, Action: "b", Safety: true},
		{ID: "P03", Modality: model.ModalityMust, Action: "c"},
		{ID: "P04", Modality: model.ModalityMay, Action: "d"},
	}
	out := sortPolicies(ps)
	if out[0].Action != "b" {
		t.Fatalf("safety policy must come first, got %+v", out[0])
	}
	if out[len(out)-1].Action != "d" {
		t.Fatalf("MAY policy must come last, got %+v", out[len(out)-1])
	}
}
