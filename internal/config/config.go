// Package config loads the compiler LLM configuration file.
//
// The format follows the TeleAgent provider registry so an existing
// TeleAgent.json can be reused verbatim:
//
//	{
//	  "provider": {
//	    "zhipuai": {
//	      "api": "https://open.bigmodel.cn/api/coding/paas/v4",
//	      "options": { "apiKey": "..." },
//	      "models": {
//	        "glm-5.3":     { "name": "glm-5.3",     "reasoning": true, "tool_call": true, "limit": { "context": 1048576 } },
//	        "glm-5-turbo": { "name": "glm-5-turbo", "reasoning": true, "tool_call": true, "limit": { "context": 204800 } }
//	      }
//	    }
//	  },
//	  "compiler": {
//	    "provider": "zhipuai",
//	    "model": "glm-5.3",
//	    "semantic_model": "glm-5.3",
//	    "optimizer_model": "glm-5-turbo",
//	    "validator_model": "glm-5.3"
//	  },
//	  "agent": {}
//	}
//
// Precedence: CLI flags > environment variables > config file > defaults.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"asc/internal/llm"
)

// FileNames are the config file names auto-discovered from the working
// directory upwards (first hit wins).
var FileNames = []string{"asc.json", ".asc.json", "asc.config.json", "TeleAgent.json"}

// File is the root of the ASC configuration file.
type File struct {
	Provider map[string]Provider `json:"provider"`
	Compiler *Selection          `json:"compiler,omitempty"`
	Agent    map[string]any      `json:"agent,omitempty"` // preserved for ecosystem compat
}

// Provider is one LLM provider entry.
type Provider struct {
	API     string           `json:"api"`
	Options ProviderOptions  `json:"options"`
	Models  map[string]Model `json:"models"`
}

// ProviderOptions carries provider credentials.
type ProviderOptions struct {
	APIKey string `json:"apiKey"`
}

// Model describes one model of a provider.
type Model struct {
	Name      string     `json:"name"`
	Reasoning bool       `json:"reasoning"`
	ToolCall  bool       `json:"tool_call"`
	Limit     ModelLimit `json:"limit"`
}

// ModelLimit carries model capacity limits.
type ModelLimit struct {
	Context int `json:"context"`
}

// Selection picks the provider/models used by the compiler stages
// (design doc §30: parser / optimizer / validator may use different models).
type Selection struct {
	// CompileMode selects the compile recipe: quality (default; the
	// best-effect recipe from benchmarks - safe profile + reasoning high +
	// fidelity rendering) or balanced.
	CompileMode string `json:"mode,omitempty"`
	RefMode     string `json:"ref_mode,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
	Profile     string `json:"profile,omitempty"`
	// ReasoningEffort controls the thinking budget of reasoning models
	// (low | medium | high). Empty means "use the model default" and the
	// parameter is not sent at all.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	SemanticModel   string `json:"semantic_model,omitempty"`
	OptimizerModel  string `json:"optimizer_model,omitempty"`
	ValidatorModel  string `json:"validator_model,omitempty"`
}

// Resolved is the fully resolved LLM configuration.
type Resolved struct {
	CompileMode     string
	RefMode         string
	ConfigPath      string
	ProviderName    string
	ModelName       string
	BaseURL         string
	APIKey          string
	Timeout         time.Duration
	SemanticModel   string
	OptimizerModel  string
	ValidatorModel  string
	Profile         string
	ReasoningEffort string
}

// ClientConfig converts the resolution into an llm.Config.
func (r Resolved) ClientConfig() llm.Config {
	return llm.Config{BaseURL: r.BaseURL, APIKey: r.APIKey, Model: r.ModelName,
		Timeout: r.Timeout, ReasoningEffort: r.ReasoningEffort}
}

// Load reads a config file from path.
func Load(path string) (*File, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("decode config %s: %w", path, err)
	}
	return &f, nil
}

// Discover searches the working directory upwards for a known config file
// name. It returns an empty string when none exists.
func Discover() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		for _, name := range FileNames {
			candidate := filepath.Join(dir, name)
			if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
				return candidate
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// LoadAuto resolves the effective config file:
// explicit path > ASC_CONFIG env > auto-discovery. It returns (nil, "") when
// no file is configured; callers then fall back to env/defaults.
func LoadAuto(explicit string) (*File, string) {
	path := explicit
	if path == "" {
		path = os.Getenv("ASC_CONFIG")
	}
	if path == "" {
		path = Discover()
	}
	if path == "" {
		return nil, ""
	}
	f, err := Load(path)
	if err != nil {
		return nil, "" // a broken config file falls back to env/defaults
	}
	return f, path
}

// Resolve merges config file, environment variables and flags into the
// effective LLM settings. Precedence: flags > env > file > defaults.
func Resolve(file *File, configPath, providerFlag, modelFlag, reasoningFlag string) Resolved {
	r := Resolved{ConfigPath: configPath}

	// 1. Provider selection: flag > compiler section > first provider.
	var prov *Provider
	switch {
	case providerFlag != "":
		r.ProviderName = providerFlag
	case file != nil && file.Compiler != nil && file.Compiler.Provider != "":
		r.ProviderName = file.Compiler.Provider
	case file != nil:
		r.ProviderName = firstProvider(file)
	}
	if file != nil {
		if p, ok := file.Provider[r.ProviderName]; ok {
			prov = &p
		}
	}

	// 2. Model selection: flag > env > compiler section > first model.
	switch {
	case modelFlag != "":
		r.ModelName = modelFlag
	case os.Getenv("ASC_LLM_MODEL") != "":
		r.ModelName = os.Getenv("ASC_LLM_MODEL")
	case file != nil && file.Compiler != nil && file.Compiler.Model != "":
		r.ModelName = file.Compiler.Model
	default:
		r.ModelName = firstModel(file, prov)
	}

	// 3. Endpoint and key: env > provider entry > defaults.
	if v := os.Getenv("ASC_LLM_BASE_URL"); v != "" {
		r.BaseURL = v
	} else if prov != nil && prov.API != "" {
		r.BaseURL = prov.API
	} else {
		r.BaseURL = "https://api.openai.com/v1"
	}
	if v := os.Getenv("ASC_LLM_API_KEY"); v != "" {
		r.APIKey = v
	} else if prov != nil {
		r.APIKey = prov.Options.APIKey
	}
	if t := os.Getenv("ASC_LLM_TIMEOUT"); t != "" {
		if d, err := time.ParseDuration(t); err == nil {
			r.Timeout = d
		}
	}

	// 4. Per-stage models (file only), falling back to the main model.
	if file != nil && file.Compiler != nil {
		r.SemanticModel = file.Compiler.SemanticModel
		r.OptimizerModel = file.Compiler.OptimizerModel
		r.ValidatorModel = file.Compiler.ValidatorModel
	}
	if r.SemanticModel == "" {
		r.SemanticModel = r.ModelName
	}
	if r.OptimizerModel == "" {
		r.OptimizerModel = r.ModelName
	}
	if r.ValidatorModel == "" {
		r.ValidatorModel = r.ModelName
	}
	// Optimization profile: env > compiler section > default balanced.
	if v := os.Getenv("ASC_PROFILE"); v != "" {
		r.Profile = v
	} else if file != nil && file.Compiler != nil && file.Compiler.Profile != "" {
		r.Profile = file.Compiler.Profile
	}
	if r.Profile == "" {
		r.Profile = "balanced"
	}
	// Reasoning effort: flag > env > compiler section > not sent.
	switch {
	case reasoningFlag != "":
		r.ReasoningEffort = reasoningFlag
	case os.Getenv("ASC_LLM_REASONING_EFFORT") != "":
		r.ReasoningEffort = os.Getenv("ASC_LLM_REASONING_EFFORT")
	case file != nil && file.Compiler != nil:
		r.ReasoningEffort = file.Compiler.ReasoningEffort
	}
	if !validReasoningEffort(r.ReasoningEffort) {
		r.ReasoningEffort = ""
	}
	switch {
	case os.Getenv("ASC_REF_MODE") != "":
		r.RefMode = os.Getenv("ASC_REF_MODE")
	case file != nil && file.Compiler != nil:
		r.RefMode = file.Compiler.RefMode
	}
	if r.RefMode != "native" && r.RefMode != "full" && r.RefMode != "registry" {
		r.RefMode = "native"
	}
	// Compile mode: env > compiler section > default quality.
	switch {
	case os.Getenv("ASC_COMPILE_MODE") != "":
		r.CompileMode = os.Getenv("ASC_COMPILE_MODE")
	case file != nil && file.Compiler != nil:
		r.CompileMode = file.Compiler.CompileMode
	}
	if r.CompileMode != "quality" && r.CompileMode != "balanced" {
		r.CompileMode = "quality"
	}
	return r
}

func validReasoningEffort(v string) bool {
	switch v {
	case "", "low", "medium", "high":
		return true
	}
	return false
}

func firstProvider(f *File) string {
	if len(f.Provider) == 0 {
		return ""
	}
	names := make([]string, 0, len(f.Provider))
	for name := range f.Provider {
		names = append(names, name)
	}
	sort.Strings(names)
	return names[0]
}

func firstModel(f *File, prov *Provider) string {
	if prov == nil || len(prov.Models) == 0 {
		return ""
	}
	names := make([]string, 0, len(prov.Models))
	for name := range prov.Models {
		names = append(names, name)
	}
	// Default to the flagship: the model with the largest context window,
	// tie-broken alphabetically for determinism.
	sort.Slice(names, func(i, j int) bool {
		ci, cj := prov.Models[names[i]].Limit.Context, prov.Models[names[j]].Limit.Context
		if ci != cj {
			return ci > cj
		}
		return names[i] < names[j]
	})
	return names[0]
}
