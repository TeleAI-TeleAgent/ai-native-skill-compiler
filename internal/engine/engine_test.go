package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testSkill = `---
name: demo-skill
version: "1.0"
---

# Demo Skill

If the input is incomplete, ask the user for missing information before continuing.

You must always verify the account before processing.

Never promise a refund before approval.

You should check the knowledge base first; search the web only if the knowledge base is insufficient.
`

func writeSkill(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	skillDir := filepath.Join(dir, "demo-skill")
	if err := os.MkdirAll(filepath.Join(skillDir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(testSkill), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "scripts", "scan.py"), []byte("print('scan')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return skillDir
}

func TestCompileHeuristicEndToEnd(t *testing.T) {
	skillDir := writeSkill(t)
	opts := DefaultOptions()
	opts.Engine = "heuristic"
	opts.ForceCompile = true // tiny prose skill; estimator covered separately
	res, err := Compile(context.Background(), skillDir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Report.Pass {
		t.Fatalf("compile must pass: %+v", res.Report)
	}

	// Compiled SKILL.md must be written in AI-native pseudocode form.
	out, err := os.ReadFile(filepath.Join(skillDir, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	compiled := string(out)
	for _, want := range []string{"## GOAL", "## SAFETY", "## POLICY", "```asc", "MUST", "MUST_NOT", "scripts/scan.py"} {
		if !strings.Contains(compiled, want) {
			t.Fatalf("compiled skill missing %q:\n%s", want, compiled)
		}
	}

	// Metadata artifacts.
	for _, name := range []string{".skill-compiler/skill.ir.json", ".skill-compiler/manifest.json", ".skill-compiler/compile-report.json", ".skill-compiler/cache.json"} {
		if _, err := os.Stat(filepath.Join(skillDir, filepath.FromSlash(name))); err != nil {
			t.Fatalf("metadata %s missing: %v", name, err)
		}
	}
	var ir struct {
		IRVersion string `json:"ir_version"`
	}
	data, _ := os.ReadFile(filepath.Join(skillDir, ".skill-compiler", "skill.ir.json"))
	if err := json.Unmarshal(data, &ir); err != nil || ir.IRVersion == "" {
		t.Fatalf("skill.ir.json invalid: %v %s", err, data)
	}

	// Source backup must contain the original prose.
	srcDir := filepath.Join(skillDir, ".skill-compiler", "source")
	entries, err := os.ReadDir(srcDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("source backup missing: %v", err)
	}
	backup, _ := os.ReadFile(filepath.Join(srcDir, entries[0].Name()))
	if !strings.Contains(string(backup), "Never promise a refund") {
		t.Fatal("source backup does not contain original text")
	}

	// Second compile must hit the cache.
	res2, err := Compile(context.Background(), skillDir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !res2.Report.CacheHit {
		t.Fatal("second compile must be served from cache")
	}
	if res2.Compiled != res.Compiled {
		t.Fatal("cache returned different output")
	}
}

func TestCompileCheckOnlyWritesNothing(t *testing.T) {
	skillDir := writeSkill(t)
	opts := DefaultOptions()
	opts.Engine = "heuristic"
	opts.ForceCompile = true
	opts.CheckOnly = true
	opts.UseCache = false
	res, err := Compile(context.Background(), skillDir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Report.Pass != true {
		t.Fatal("check must pass")
	}
	if _, err := os.Stat(filepath.Join(skillDir, ".skill-compiler")); !os.IsNotExist(err) {
		t.Fatal("check-only must not write metadata")
	}
}
