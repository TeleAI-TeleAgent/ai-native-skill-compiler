// Package report builds the compiler report (design doc §34).
package report

import (
	"fmt"
	"strings"
	"time"

	"asc/internal/model"
	"asc/internal/validator"
)

// Metrics summarizes before/after compilation numbers.
type Metrics struct {
	SourceTokens   int `json:"source_tokens"`
	CompiledTokens int `json:"compiled_tokens"`
	RulesBefore    int `json:"rules_before"`
	RulesAfter     int `json:"rules_after"`
	PoliciesBefore int `json:"policies_before"`
	PoliciesAfter  int `json:"policies_after"`
	ToolsBefore    int `json:"tools_before"`
	ToolsAfter     int `json:"tools_after"`
}

// Report is the full compile report.
type Report struct {
	CompilerVersion  string              `json:"compiler_version"`
	IRVersion        string              `json:"ir_version"`
	Skill            string              `json:"skill"`
	Engine           string              `json:"engine"`
	Model            string              `json:"model,omitempty"`
	Profile          string              `json:"profile"`
	RefMode          string              `json:"ref_mode,omitempty"`
	CompileMode      string              `json:"compile_mode,omitempty"`
	Value            ValueSummary        `json:"compile_value,omitempty"`
	ReferenceMetrics any                 `json:"reference_metrics,omitempty"`
	SourceHash       string              `json:"source_hash"`
	CacheKey         string              `json:"cache_key,omitempty"`
	CacheHit         bool                `json:"cache_hit"`
	CompiledAt       string              `json:"compiled_at"`
	Metrics          Metrics             `json:"metrics"`
	Compression      float64             `json:"compression"`
	Attempts         int                 `json:"attempts"`
	AnalysisIssues   []model.Issue       `json:"analysis_issues,omitempty"`
	GuardIssues      []model.Issue       `json:"guard_issues,omitempty"`
	Validation       []validator.Verdict `json:"validation"`
	SemanticRisk     string              `json:"semantic_risk"`
	Pass             bool                `json:"pass"`
}

// ValueSummary carries the compile-value pre-check result (final plan P0):
// compiling only pays off for prose-heavy sources; tiny rule-dense skills
// are better kept as-is.
type ValueSummary struct {
	Recommendation  string `json:"recommendation"` // compile | review | skip
	Reason          string `json:"reason,omitempty"`
	EstimatedTokens int    `json:"estimated_tokens,omitempty"`
	Tables          int    `json:"tables,omitempty"`
	CodeBlocks      int    `json:"code_blocks,omitempty"`
	FileLinks       int    `json:"file_links,omitempty"`
}

// EstimateTokens gives a rough token estimate (~4 chars/token heuristic).
func EstimateTokens(s string) int {
	n := len([]rune(s))
	t := n / 4
	if t == 0 && n > 0 {
		t = 1
	}
	return t
}

// Build assembles a report from compile data.
func Build(version, skill, engine, modelName, profile, sourceHash, cacheKey string, cacheHit bool,
	original, optimized *model.SkillIR, sourceMD, compiledMD string, attempts int,
	analysis, guard []model.Issue, verdicts []validator.Verdict) *Report {

	srcTokens := EstimateTokens(sourceMD)
	outTokens := EstimateTokens(compiledMD)
	comp := 0.0
	if srcTokens > 0 {
		comp = 1 - float64(outTokens)/float64(srcTokens)
	}
	risk := "LOW"
	for _, v := range verdicts {
		for _, is := range v.Issues {
			if is.Severity == model.SeverityHigh {
				risk = "HIGH"
			} else if is.Severity == model.SeverityMedium && risk == "LOW" {
				risk = "MEDIUM"
			}
		}
	}
	pass := true
	for _, v := range verdicts {
		if !v.Pass {
			pass = false
		}
	}
	return &Report{
		CompilerVersion: version,
		IRVersion:       model.IRVersion,
		Skill:           skill,
		Engine:          engine,
		Model:           modelName,
		Profile:         profile,
		SourceHash:      sourceHash,
		CacheKey:        cacheKey,
		CacheHit:        cacheHit,
		CompiledAt:      time.Now().UTC().Format(time.RFC3339),
		Metrics: Metrics{
			SourceTokens:   srcTokens,
			CompiledTokens: outTokens,
			RulesBefore:    len(original.Rules) + len(original.Policies),
			RulesAfter:     len(optimized.Rules) + len(optimized.Policies),
			PoliciesBefore: len(original.Policies),
			PoliciesAfter:  len(optimized.Policies),
			ToolsBefore:    len(original.Tools),
			ToolsAfter:     len(optimized.Tools),
		},
		Compression:    comp,
		Attempts:       attempts,
		AnalysisIssues: analysis,
		GuardIssues:    guard,
		Validation:     verdicts,
		SemanticRisk:   risk,
		Pass:           pass,
	}
}

// RenderText renders a human-readable summary.
func (r *Report) RenderText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "AI Skill Compiler Report\n\n")
	fmt.Fprintf(&b, "Skill:         %s\n", r.Skill)
	fmt.Fprintf(&b, "Engine:        %s", r.Engine)
	if r.Model != "" {
		fmt.Fprintf(&b, " (%s)", r.Model)
	}
	fmt.Fprintf(&b, "\nProfile:       %s\n", r.Profile)
	if r.RefMode != "" {
		fmt.Fprintf(&b, "Ref mode:      %s\n", r.RefMode)
	}
	if r.CompileMode != "" {
		fmt.Fprintf(&b, "Compile mode:  %s\n", r.CompileMode)
	}
	if r.Value.Recommendation != "" {
		fmt.Fprintf(&b, "Value check:   %s\n", r.Value.Recommendation)
	}
	if r.CacheHit {
		fmt.Fprintf(&b, "Cache:         HIT (%s)\n", r.CacheKey)
	}
	fmt.Fprintf(&b, "Source:        %d tokens\n", r.Metrics.SourceTokens)
	fmt.Fprintf(&b, "Compiled:      %d tokens\n", r.Metrics.CompiledTokens)
	fmt.Fprintf(&b, "Compression:   %.1f%%\n", r.Compression*100)
	fmt.Fprintf(&b, "Rules:         %d -> %d\n", r.Metrics.RulesBefore, r.Metrics.RulesAfter)
	fmt.Fprintf(&b, "Tools:         %d -> %d\n", r.Metrics.ToolsBefore, r.Metrics.ToolsAfter)
	fmt.Fprintf(&b, "Attempts:      %d\n", r.Attempts)
	fmt.Fprintf(&b, "Semantic Risk: %s\n", r.SemanticRisk)
	for _, v := range r.Validation {
		status := "PASS"
		if !v.Pass {
			status = "FAIL"
		}
		fmt.Fprintf(&b, "Validation %s [%s/%s]: %s\n", status, v.Level, v.Engine, v.Summary)
	}
	fmt.Fprintf(&b, "Validation:    ")
	if r.Pass {
		fmt.Fprintf(&b, "PASS\n")
	} else {
		fmt.Fprintf(&b, "FAIL\n")
	}
	return b.String()
}
