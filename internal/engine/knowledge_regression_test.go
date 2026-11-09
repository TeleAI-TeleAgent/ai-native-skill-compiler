package engine

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"asc/internal/validator"
)

// TestCompileCalculatorKnowledgeIntegrity is a regression test for the
// KNOWLEDGE segmentation bug: sentence-level splitting used to shred example
// tables and code blocks (truncating "0.85" and "calculator.py" at periods)
// and drop whole sections.
func TestCompileCalculatorKnowledgeIntegrity(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "calculator")
	if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
		t.Skip("testdata/calculator not present")
	}
	opts := DefaultOptions()
	opts.Engine = "heuristic"
	opts.UseCache = false
	opts.EmitMetadata = false
	opts.Stdout = true // read-only: never rewrite the testdata source
	res, err := Compile(context.Background(), dir, opts)
	if err != nil {
		t.Fatal(err)
	}

	// Deterministic knowledge integrity must be clean.
	for _, is := range validator.KnowledgeIntegrity(res.Pkg.SourceRaw, res.IR) {
		if is.Severity == "HIGH" {
			t.Errorf("knowledge integrity: %s %s", is.Code, is.Message)
		}
	}

	// The example table and the code block must each be ONE knowledge entry.
	for _, k := range res.IR.Knowledge {
		if strings.Contains(k.Content, "| 用户需求 |") {
			if !strings.Contains(k.Content, "`199 * 0.85`") || !strings.Contains(k.Content, "`log(1000, 10)`") {
				t.Errorf("example table fragmented: %q", k.Content)
			}
			if !strings.Contains(k.Content, "示例") {
				t.Errorf("example lead-in not merged with table: %q", k.Content)
			}
		}
		if strings.Contains(k.Content, "```bash") {
			if !strings.Contains(k.Content, `python3 scripts/calculator.py "<表达式>"`) {
				t.Errorf("code block fragmented: %q", k.Content)
			}
		}
	}

	// Previously-dropped sections must survive somewhere in the output.
	probes := []string{
		"isclose",               // function list row (was dropped)
		"返回结果",                  // section (was dropped)
		"--steps",               // option (was dropped)
		"ast",                   // safety rationale (was dropped)
		"`199 * 0.85`",          // decimal (was truncated at the period)
		"scripts/calculator.py", // path (was truncated at the period)
	}
	out := res.Compiled
	for _, p := range probes {
		if !strings.Contains(out, p) {
			t.Errorf("compiled output lost %q", p)
		}
	}

	// Knowledge entries must be semantic units, not sentence fragments.
	if n := len(res.IR.Knowledge); n > 24 {
		t.Errorf("knowledge over-segmented: %d entries", n)
	}
	// No entry may be a bare table row.
	tableRow := regexp.MustCompile(`(?m)^\s*\|.*\|\s*$`)
	for _, k := range res.IR.Knowledge {
		if strings.HasPrefix(strings.TrimSpace(k.Content), "|") &&
			len(tableRow.FindAllString(k.Content, -1)) < 2 {
			t.Errorf("knowledge %s is a single table row: %q", k.ID, k.Content)
		}
	}
}
