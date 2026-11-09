package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveReasoningEffortPrecedence(t *testing.T) {
	if r := Resolve(nil, "", "", "", ""); r.ReasoningEffort != "" {
		t.Fatalf("default must be empty (not sent), got %q", r.ReasoningEffort)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "asc.json")
	os.WriteFile(path, []byte(`{"compiler":{"reasoning_effort":"medium"}}`), 0o644)
	f, _ := Load(path)
	if r := Resolve(f, path, "", "", ""); r.ReasoningEffort != "medium" {
		t.Fatalf("file value = %q", r.ReasoningEffort)
	}
	t.Setenv("ASC_LLM_REASONING_EFFORT", "high")
	if r := Resolve(f, path, "", "", ""); r.ReasoningEffort != "high" {
		t.Fatalf("env must win: %q", r.ReasoningEffort)
	}
	if r := Resolve(f, path, "", "", "low"); r.ReasoningEffort != "low" {
		t.Fatalf("flag must win: %q", r.ReasoningEffort)
	}
	if r := Resolve(f, path, "", "", "extreme"); r.ReasoningEffort != "" {
		t.Fatalf("invalid value must be dropped: %q", r.ReasoningEffort)
	}
}
