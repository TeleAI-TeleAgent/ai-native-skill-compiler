package engine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// TestCompileProfileFromConfigFile is a regression test for the deploy bug
// where the CLI --profile default "balanced" shadowed compiler.profile from
// the config file: engine.Compile must honor the config chain whenever the
// caller leaves Profile empty.
func TestCompileProfileFromConfigFile(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "asc.json")
	if err := os.WriteFile(cfgPath, []byte(`{"compiler":{"profile":"safe"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	skillDir := filepath.Join(dir, "s")
	os.MkdirAll(skillDir, 0o755)
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# S\n\nYou must verify identity first.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultOptions()
	opts.Engine = "heuristic"
	opts.ForceCompile = true
	opts.UseCache = false
	opts.EmitMetadata = false
	opts.Stdout = true
	opts.ConfigPath = cfgPath
	// Profile intentionally empty: the config file must decide.
	res, err := Compile(context.Background(), skillDir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Report.Profile != "safe" {
		t.Fatalf("profile from config file not applied: got %q, want %q", res.Report.Profile, "safe")
	}
}
