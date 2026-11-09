package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveCompileModePrecedence(t *testing.T) {
	if r := Resolve(nil, "", "", "", ""); r.CompileMode != "quality" {
		t.Fatalf("default = %q, want quality", r.CompileMode)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "asc.json")
	os.WriteFile(path, []byte(`{"compiler":{"mode":"balanced"}}`), 0o644)
	f, _ := Load(path)
	if r := Resolve(f, path, "", "", ""); r.CompileMode != "balanced" {
		t.Fatalf("file mode = %q", r.CompileMode)
	}
	t.Setenv("ASC_COMPILE_MODE", "quality")
	if r := Resolve(f, path, "", "", ""); r.CompileMode != "quality" {
		t.Fatalf("env must win: %q", r.CompileMode)
	}
}
