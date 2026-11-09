package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Registry mode now works (P2) but requires the adapter capability
// declaration; without caps it must still be rejected.
func TestRegistryRefModeRequiresCaps(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# S\n\nYou must verify identity first.\n"), 0o644)
	_, err := Compile(context.Background(), dir, Options{Engine: "heuristic", RefMode: "registry", UseCache: false, ForceCompile: true})
	if err == nil || !strings.Contains(err.Error(), "registry-resolve") {
		t.Fatalf("registry without caps must demand registry-resolve: %v", err)
	}
}

func TestRegistryRefModeWithCapsCompiles(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# S\n\nYou must verify identity first.\n"), 0o644)
	opts := DefaultOptions()
	opts.Engine = "heuristic"
	opts.RefMode = "registry"
	opts.AdapterCaps = []string{"registry-resolve"}
	opts.UseCache = false
	opts.Stdout = true
	opts.ForceCompile = true
	res, err := Compile(context.Background(), dir, opts)
	if err != nil {
		t.Fatalf("registry with caps should compile: %v", err)
	}
	if res.Report.RefMode != "registry" {
		t.Fatalf("report ref mode = %q", res.Report.RefMode)
	}
}
