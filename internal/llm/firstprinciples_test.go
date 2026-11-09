package llm

import (
	"strings"
	"testing"
)

func TestFirstPrinciplesCoversTaxonomyAndPrinciples(t *testing.T) {
	for _, want := range []string{
		"FIRST PRINCIPLES", "GOAL", "POLICY", "CONSTRAINT", "RULE", "FLOW",
		"KNOWLEDGE", "UNIQUE REPRESENTATION", "NO CONFLICTS", "ORTHOGONALITY",
		"skill://",
	} {
		if !strings.Contains(FirstPrinciples, want) {
			t.Errorf("FirstPrinciples missing %q", want)
		}
	}
}

// TestURIContractBansRangeShorthands guards the deploy-feedback P1 fix: the
// prompt must explicitly forbid R02..R06-style references.
func TestURIContractBansRangeShorthands(t *testing.T) {
	for _, want := range []string{
		"NEVER use range shorthands", "R02..R06", "skill://<skill-name>/<kind>/<ID>",
		"flow, policy, constraint, rule, decision, knowledge, tool, output, error, file",
	} {
		if !strings.Contains(URIContract, want) {
			t.Errorf("URIContract missing %q", want)
		}
	}
}

func TestProfileDirectiveCarriesKeepList(t *testing.T) {
	aggr := ProfileDirective("aggressive")
	for _, want := range []string{"KEEP-LIST", "numeric values", "MUST/MUST_NOT"} {
		if !strings.Contains(aggr, want) {
			t.Errorf("aggressive directive missing %q", want)
		}
	}
	if !strings.Contains(ProfileDirective("safe"), "LOSSLESS") {
		t.Error("safe directive must demand lossless structuring")
	}
}
