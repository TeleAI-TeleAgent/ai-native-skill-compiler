// Command asc is the AI Skill Compiler CLI.
//
// Usage:
//
//	asc compile <skill-path> [flags]
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"asc/internal/engine"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "compile":
		if err := runCompile(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "asc:", err)
			os.Exit(1)
		}
	case "registry-check":
		runRegistryCheck(os.Args[2:])
	case "config":
		runConfig(os.Args[2:])
	case "version":
		fmt.Printf("ai-skill-compiler %s (ir 0.3)\n", engine.Version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "asc: unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Print(`asc - AI Skill Compiler

Compile a human-readable skill (SKILL.md) into an AI-native, pseudocode-first
skill that standard runtimes can still execute unchanged.

Usage:
  asc compile <skill-path> [flags]
  asc config [flags]
  asc version

Flags:
  --engine auto|llm|heuristic   semantic engine (default auto: LLM if configured)
  --config path                 LLM config file (asc.json / TeleAgent.json format)
  --provider name               LLM provider from config file
  --model name                  LLM model override
  --reasoning-effort low|medium|high
                                thinking budget for reasoning models
                                (also ASC_LLM_REASONING_EFFORT env or
                                compiler.reasoning_effort in asc.json)
  --mode quality|balanced      compile recipe: quality (default) = safe profile +
                                reasoning high + fidelity rendering; balanced =
                                config-chain defaults + compact rendering
  --ref-mode native|full|registry
                                reference address model (default native:
                                in-doc IDs + native relative paths; full:
                                skill:// URIs everywhere; registry: P2)
  --adapter-caps a,b            target runtime capabilities (registry mode
                                requires registry-resolve)
  --force                       compile even when the value estimator
                                recommends keeping the original skill
  --profile safe|balanced|aggressive
                                optimization aggressiveness
                                (default balanced; also configurable via
                                ASC_PROFILE env or compiler.profile in asc.json)
  --retry N                     optimizer retries on validation failure (default 1)
  --stdout                      print compiled skill instead of writing files
  --check                       validate only, write nothing
  --no-metadata                 do not emit .skill-compiler/ artifacts
  --no-cache                    bypass the compile cache
  --regression cases.json       run Level 3 regression validation

LLM configuration (precedence: flags > env > config file > defaults):
  asc.json / .asc.json / asc.config.json / TeleAgent.json
      auto-discovered from the working directory upwards
  ASC_CONFIG         explicit config file path
  ASC_LLM_BASE_URL / ASC_LLM_API_KEY / ASC_LLM_MODEL / ASC_LLM_TIMEOUT
      environment overrides
`)
}

func runCompile(args []string) error {
	fs := flag.NewFlagSet("compile", flag.ContinueOnError)
	engineFlag := fs.String("engine", "auto", "auto|llm|heuristic")
	// Default empty so the config chain (flag > ASC_PROFILE env >
	// compiler.profile in asc.json > balanced) can take effect; a hardcoded
	// "balanced" here would shadow env/config values (deploy bug).
	profile := fs.String("profile", "", "safe|balanced|aggressive (default: ASC_PROFILE env, else compiler.profile in config, else balanced)")
	refMode := fs.String("ref-mode", "", "native|full|registry (default: ASC_REF_MODE env, else compiler.ref_mode in config, else native)")
	mode := fs.String("mode", "", "quality|balanced (default: ASC_COMPILE_MODE env, else compiler.mode in config, else quality)")
	force := fs.Bool("force", false, "compile even when the value estimator recommends skipping")
	caps := fs.String("adapter-caps", "", "comma-separated target runtime capabilities, e.g. registry-resolve")
	configPath := fs.String("config", "", "LLM config file")
	provider := fs.String("provider", "", "LLM provider from config file")
	model := fs.String("model", "", "LLM model override")
	reasoning := fs.String("reasoning-effort", "", "low|medium|high thinking budget for reasoning models")
	retry := fs.Int("retry", 1, "optimizer retries")
	stdout := fs.Bool("stdout", false, "print to stdout")
	check := fs.Bool("check", false, "validate only")
	noMeta := fs.Bool("no-metadata", false, "do not write .skill-compiler/")
	noCache := fs.Bool("no-cache", false, "bypass compile cache")
	regression := fs.String("regression", "", "regression cases JSON")
	if err := fs.Parse(reorderFlagsFirst(args)); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("exactly one skill path is required")
	}
	opts := engine.Options{
		Engine:          *engineFlag,
		Profile:         *profile,
		RefMode:         *refMode,
		CompileMode:     *mode,
		ForceCompile:    *force,
		AdapterCaps:     strings.Split(*caps, ","),
		ConfigPath:      *configPath,
		Provider:        *provider,
		Model:           *model,
		ReasoningEffort: *reasoning,
		Retry:           *retry,
		UseCache:        !*noCache,
		EmitMetadata:    !*noMeta,
		Stdout:          *stdout,
		CheckOnly:       *check,
		RegressionCases: *regression,
	}
	res, err := engine.Compile(context.Background(), fs.Arg(0), opts)
	if res != nil && res.Report != nil {
		if *stdout {
			// The compiled skill goes to stdout so redirection produces a
			// clean file; the report is diagnostics and goes to stderr.
			fmt.Print(res.Compiled)
			fmt.Fprintln(os.Stderr, res.Report.RenderText())
			return err
		}
		fmt.Println(res.Report.RenderText())
	}
	return err
}

func runConfig(args []string) {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	configPath := fs.String("config", "", "LLM config file")
	provider := fs.String("provider", "", "LLM provider from config file")
	model := fs.String("model", "", "LLM model override")
	reasoning := fs.String("reasoning-effort", "", "low|medium|high thinking budget")
	_ = fs.Parse(reorderFlagsFirst(args))
	opts := engine.Options{ConfigPath: *configPath, Provider: *provider, Model: *model, ReasoningEffort: *reasoning}
	res := engine.ResolvedLLM(opts)
	fmt.Println("AI Skill Compiler - LLM configuration")
	fmt.Println()
	fmt.Printf("Config file:   %s\n", orNone(res.ConfigPath))
	fmt.Printf("Provider:      %s\n", orNone(res.ProviderName))
	fmt.Printf("Model:         %s\n", orNone(res.ModelName))
	fmt.Printf("Base URL:      %s\n", orNone(res.BaseURL))
	fmt.Printf("API key:       %s\n", maskKey(res.APIKey))
	fmt.Printf("Semantic:      %s\n", orNone(res.SemanticModel))
	fmt.Printf("Optimizer:     %s\n", orNone(res.OptimizerModel))
	fmt.Printf("Validator:     %s\n", orNone(res.ValidatorModel))
	fmt.Printf("Reasoning:     %s\n", orNone(res.ReasoningEffort))
	fmt.Printf("Ref mode:      %s\n", orNone(res.RefMode))
	if res.APIKey == "" {
		fmt.Println()
		fmt.Println("No API key configured: compiles fall back to the heuristic engine.")
	}
}

func orNone(s string) string {
	if s == "" {
		return "(none)"
	}
	return s
}

func maskKey(key string) string {
	if key == "" {
		return "(none)"
	}
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + "..." + key[len(key)-4:]
}

// reorderFlagsFirst moves flag arguments before positional arguments so that
// both "asc compile path --engine llm" and "asc compile --engine llm path" work.
func reorderFlagsFirst(args []string) []string {
	var flags, positional []string
	expectValue := false
	for _, a := range args {
		if expectValue {
			flags = append(flags, a)
			expectValue = false
			continue
		}
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			expectValue = needsValue(a)
			continue
		}
		positional = append(positional, a)
	}
	return append(flags, positional...)
}

func needsValue(flagArg string) bool {
	switch strings.TrimLeft(flagArg, "-") {
	case "engine", "profile", "retry", "regression", "config", "provider", "model", "reasoning-effort", "ref-mode", "adapter-caps", "mode":
		return !strings.Contains(flagArg, "=")
	}
	return false
}
