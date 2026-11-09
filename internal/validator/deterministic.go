// Package validator implements the three validation levels of the compiler:
// L1 deterministic, L2 LLM semantic, L3 execution regression.
package validator

import (
	"fmt"
	"strings"

	"asc/internal/analyzer"
	"asc/internal/model"
	"asc/internal/optimizer"
)

// Verdict is the result of a validation stage.
type Verdict struct {
	Level      string        `json:"level"` // L1 | L2 | L3
	Pass       bool          `json:"pass"`
	Engine     string        `json:"engine"` // deterministic | llm | regression
	Confidence float64       `json:"confidence,omitempty"`
	Issues     []model.Issue `json:"issues,omitempty"`
	Summary    string        `json:"summary,omitempty"`
}

// Deterministic runs Level 1 validation: schema, static analysis and the
// forbidden-transformation guard. It never calls an LLM.
func Deterministic(original, optimized *model.SkillIR) Verdict {
	var issues []model.Issue
	issues = append(issues, analyzer.Analyze(optimized, nil)...)
	issues = append(issues, optimizer.Guard(original, optimized)...)
	failed := false
	var high []string
	for _, is := range issues {
		if is.Severity == model.SeverityHigh {
			failed = true
			high = append(high, fmt.Sprintf("%s: %s", is.Code, is.Message))
		}
	}
	v := Verdict{Level: "L1", Engine: "deterministic", Pass: !failed, Issues: issues, Confidence: 1.0}
	if failed {
		v.Summary = "deterministic validation failed: " + strings.Join(high, "; ")
	} else {
		v.Summary = "deterministic validation passed"
	}
	return v
}

// FormatIssues renders issues as feedback lines for the retry loop.
func FormatIssues(issues []model.Issue) string {
	var b strings.Builder
	for _, is := range issues {
		fmt.Fprintf(&b, "- %s [%s/%s] %s (ref: %s)\n", is.Code, is.Severity, is.Category, is.Message, is.Ref)
	}
	return b.String()
}
