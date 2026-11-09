package config

import (
	"os"
	"path/filepath"
	"testing"
)

const teleAgentLike = `{
  "provider": {
    "zhipuai": {
      "api": "https://open.bigmodel.cn/api/coding/paas/v4",
      "options": { "apiKey": "test-key" },
      "models": {
        "glm-5.3":     { "name": "glm-5.3",     "reasoning": true, "tool_call": true, "limit": { "context": 1048576 } },
        "glm-5-turbo": { "name": "glm-5-turbo", "reasoning": true, "tool_call": true, "limit": { "context": 204800 } }
      }
    }
  },
  "compiler": {
    "provider": "zhipuai",
    "model": "glm-5.3",
    "optimizer_model": "glm-5-turbo"
  },
  "agent": {}
}`

func TestLoadAndResolveFromFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "TeleAgent.json")
	if err := os.WriteFile(path, []byte(teleAgentLike), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Provider) != 1 {
		t.Fatalf("providers = %+v", f.Provider)
	}
	prov := f.Provider["zhipuai"]
	if prov.API != "https://open.bigmodel.cn/api/coding/paas/v4" || prov.Options.APIKey != "test-key" {
		t.Fatalf("provider = %+v", prov)
	}
	if len(prov.Models) != 2 || !prov.Models["glm-5.3"].Reasoning || prov.Models["glm-5.3"].Limit.Context != 1048576 {
		t.Fatalf("models = %+v", prov.Models)
	}

	r := Resolve(f, path, "", "", "")
	if r.ProviderName != "zhipuai" || r.ModelName != "glm-5.3" {
		t.Fatalf("resolution = %+v", r)
	}
	if r.BaseURL != prov.API || r.APIKey != "test-key" {
		t.Fatalf("endpoint resolution = %+v", r)
	}
	if r.SemanticModel != "glm-5.3" || r.OptimizerModel != "glm-5-turbo" || r.ValidatorModel != "glm-5.3" {
		t.Fatalf("stage models = %+v", r)
	}
}

func TestResolveFlagOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "asc.json")
	if err := os.WriteFile(path, []byte(teleAgentLike), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	r := Resolve(f, path, "zhipuai", "glm-5-turbo", "")
	if r.ModelName != "glm-5-turbo" {
		t.Fatalf("model flag must win: %+v", r)
	}
}

func TestResolveEnvOverridesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "asc.json")
	if err := os.WriteFile(path, []byte(teleAgentLike), 0o644); err != nil {
		t.Fatal(err)
	}
	f, _ := Load(path)
	t.Setenv("ASC_LLM_BASE_URL", "https://env.example/v1")
	t.Setenv("ASC_LLM_API_KEY", "env-key")
	t.Setenv("ASC_LLM_MODEL", "env-model")
	r := Resolve(f, path, "", "", "")
	if r.BaseURL != "https://env.example/v1" || r.APIKey != "env-key" || r.ModelName != "env-model" {
		t.Fatalf("env must override file: %+v", r)
	}
}

func TestResolveDefaultsWithoutFile(t *testing.T) {
	r := Resolve(nil, "", "", "", "")
	if r.BaseURL != "https://api.openai.com/v1" || r.APIKey != "" || r.ModelName != "" {
		t.Fatalf("defaults = %+v", r)
	}
}

func TestDiscoverWalksUp(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "asc.json"), []byte(`{"provider":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// Normalize symlinks when resolvable (macOS /var -> /private/var);
	// on some Windows TEMP layouts EvalSymlinks is denied - tolerate.
	if r, lerr := filepath.EvalSymlinks(root); lerr == nil {
		root = r
	}
	oldWd, _ := os.Getwd()
	if err := os.Chdir(sub); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldWd)
	got := Discover()
	if g, lerr := filepath.EvalSymlinks(got); lerr == nil {
		got = g
	}
	want := filepath.Join(root, "asc.json")
	if got != want {
		t.Fatalf("Discover = %q, want %q", got, want)
	}
}
