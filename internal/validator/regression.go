package validator

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"asc/internal/model"
)

// RegressionCase is one Level 3 execution regression test case.
type RegressionCase struct {
	Name     string `json:"name"`
	Input    string `json:"input"`
	Expected string `json:"expected"`
}

// RegressionRunner executes a compiled skill against test cases and compares
// behavior with the original skill. The default implementation performs a
// deterministic behavioral fingerprint comparison; wiring a real agent runtime
// (OpenCode / DSH / LangGraph) only requires implementing this interface.
type RegressionRunner interface {
	Run(ctx context.Context, original, optimized *model.SkillIR, cases []RegressionCase) (Verdict, error)
}

// LoadCases reads a JSON file of regression cases.
func LoadCases(path string) ([]RegressionCase, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("read regression cases: %w", err)
	}
	var cases []RegressionCase
	if err := jsonUnmarshal(data, &cases); err != nil {
		return nil, fmt.Errorf("decode regression cases: %w", err)
	}
	return cases, nil
}
