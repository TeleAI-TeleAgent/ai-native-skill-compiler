package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveProfilePrecedence(t *testing.T) {
	// Default: balanced.
	if r := Resolve(nil, "", "", "", ""); r.Profile != "balanced" {
		t.Fatalf("default profile = %q", r.Profile)
	}
	// From config file.
	dir := t.TempDir()
	path := filepath.Join(dir, "asc.json")
	os.WriteFile(path, []byte(`{"compiler":{"profile":"aggressive"}}`), 0o644)
	f, _ := Load(path)
	if r := Resolve(f, path, "", "", ""); r.Profile != "aggressive" {
		t.Fatalf("file profile = %q", r.Profile)
	}
	// Env overrides file.
	t.Setenv("ASC_PROFILE", "safe")
	if r := Resolve(f, path, "", "", ""); r.Profile != "safe" {
		t.Fatalf("env profile = %q", r.Profile)
	}
}
