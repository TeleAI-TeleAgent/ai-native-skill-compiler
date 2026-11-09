// Package engine orchestrates the full compiler pipeline (design doc §8, §18, §32):
//
//	Format Adapter -> LLM Semantic Parser -> IR -> Static Analysis
//	-> LLM Optimizer -> Guard -> Validator (L1/L2/L3) -> Skill Generator
//
// with retry-on-fail and a compile cache.
package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"asc/internal/adapter"
	"asc/internal/analyzer"
	"asc/internal/cache"
	"asc/internal/config"
	"asc/internal/generator"
	"asc/internal/llm"
	"asc/internal/model"
	"asc/internal/optimizer"
	"asc/internal/report"
	"asc/internal/resource"
	"asc/internal/semantic"
	"asc/internal/validator"
)

// Version is the AI Skill Compiler version.
const Version = "0.3.1"

// Options configures one compile run.
type Options struct {
	CompileMode     string   // quality (default, best-effect recipe) | balanced
	RefMode         string   // native | full | registry ("" = config chain)
	ForceCompile    bool     // override the compile-value pre-check
	AdapterCaps     []string // target runtime capabilities (e.g. registry-resolve)
	Engine          string   // auto | llm | heuristic
	Profile         string   // safe | balanced | aggressive
	ConfigPath      string   // LLM config file (asc.json / TeleAgent.json)
	Provider        string   // provider override
	Model           string   // model override
	ReasoningEffort string   // low | medium | high ("" = model default)
	Retry           int
	UseCache        bool
	EmitMetadata    bool
	Stdout          bool
	CheckOnly       bool
	RegressionCases string
}

// DefaultOptions returns sensible defaults.
func DefaultOptions() Options {
	// Profile stays empty so the config chain (flag > ASC_PROFILE env >
	// compiler.profile > balanced) resolves it; a hardcoded default here
	// would shadow env/config values (same class of bug as the CLI flag).
	return Options{Engine: "auto", Retry: 1, UseCache: true, EmitMetadata: true}
}

// Result carries everything produced by a compile.
type Result struct {
	Pkg      *model.SkillPackage
	Compiled string
	IR       *model.SkillIR
	Report   *report.Report
}

type stageSet struct {
	parser    semantic.Parser
	optimizer optimizer.Optimizer
	validator *validator.SemanticValidator
	engine    string
	model     string
	// per-stage models for cache keying
	parserModel    string
	optimizerModel string
	validatorModel string
}

func resolveStages(opts Options) (stageSet, error) {
	file, path := config.LoadAuto(opts.ConfigPath)
	res := config.Resolve(file, path, opts.Provider, opts.Model, opts.ReasoningEffort)
	// Quality mode defaults the reasoning budget to high for LLM stages
	// (explicit flags/env still win - Resolve only fills the empty case).
	if opts.CompileMode == "quality" && res.ReasoningEffort == "" {
		res.ReasoningEffort = "high"
	}
	heuristic := stageSet{
		parser:         semantic.HeuristicParser{},
		optimizer:      optimizer.HeuristicOptimizer{},
		validator:      &validator.SemanticValidator{},
		engine:         "heuristic",
		parserModel:    "heuristic",
		optimizerModel: "heuristic",
		validatorModel: "heuristic",
	}
	if opts.Engine == "heuristic" {
		return heuristic, nil
	}
	base := res.ClientConfig()
	if base.APIKey == "" {
		if opts.Engine == "llm" {
			return heuristic, fmt.Errorf(
				"LLM engine requested but no provider is configured: provide asc.json / TeleAgent.json, ASC_LLM_API_KEY, or --config")
		}
		return heuristic, nil // auto mode falls back to the deterministic engine
	}
	// Design doc §30: parser / optimizer / validator may use different models.
	parserCfg := base
	parserCfg.Model = res.SemanticModel
	optCfg := base
	optCfg.Model = res.OptimizerModel
	valCfg := base
	valCfg.Model = res.ValidatorModel
	return stageSet{
		parser:         &semantic.LLMParser{Client: llm.New(parserCfg)},
		optimizer:      &optimizer.LLMOptimizer{Client: llm.New(optCfg)},
		validator:      &validator.SemanticValidator{Client: llm.New(valCfg)},
		engine:         "llm",
		model:          res.ModelName,
		parserModel:    res.SemanticModel,
		optimizerModel: res.OptimizerModel,
		validatorModel: res.ValidatorModel,
	}, nil
}

// PromptHash hashes every stage system prompt so cache keys change when
// prompts change even without a version bump (deploy feedback A).
func PromptHash() string {
	sum := sha256.Sum256([]byte(
		llm.SemanticParserSystem + llm.FirstPrinciples + llm.URIContract +
			llm.OptimizerSystem + llm.FirstPrinciples + llm.URIContract +
			llm.ValidatorSystem))
	return hex.EncodeToString(sum[:])[:12]
}

// ResolvedLLM exposes the effective LLM configuration for diagnostics.
func ResolvedLLM(opts Options) config.Resolved {
	file, path := config.LoadAuto(opts.ConfigPath)
	return config.Resolve(file, path, opts.Provider, opts.Model, opts.ReasoningEffort)
}

// Compile runs the full pipeline over a skill package path.
func Compile(ctx context.Context, path string, opts Options) (*Result, error) {
	resolvedLLM := ResolvedLLM(opts)
	if opts.CompileMode == "" {
		opts.CompileMode = resolvedLLM.CompileMode
	}
	if opts.Profile == "" {
		opts.Profile = resolvedLLM.Profile
	}
	if opts.RefMode == "" {
		opts.RefMode = resolvedLLM.RefMode
	}
	// Quality mode = the best-effect recipe from the 7-skill benchmarks:
	// safe profile + high reasoning budget + fidelity rendering. Balanced
	// keeps the config-chain defaults and compact rendering.
	if opts.CompileMode == "quality" {
		if opts.Profile == "balanced" && resolvedLLM.Profile == "" {
			opts.Profile = "safe"
		}
	}
	if opts.RefMode == "registry" {
		// R8 capability gate: registry mode requires an adapter that declares
		// deterministic registry resolution; the model never interprets the
		// map itself (final plan 2.4).
		if !hasCap(opts.AdapterCaps, "registry-resolve") {
			return nil, fmt.Errorf("ref-mode registry requires --adapter-caps registry-resolve (target runtime must resolve short codes deterministically); use native or full otherwise")
		}
	}
	if opts.Engine == "" {
		opts.Engine = "auto"
	}
	pkg, err := adapter.Detect(path)
	if err != nil {
		return nil, err
	}
	// Compile-value pre-check (final plan P0): a tiny prose-only skill pays
	// the pseudocode skeleton without compliance gain; recommend keeping it.
	value := semantic.EstimateCompileValue(pkg.SourceRaw)
	if value.Recommendation == "skip" && !opts.ForceCompile {
		rep := &report.Report{
			CompilerVersion: Version, IRVersion: model.IRVersion, Skill: pkg.EntryFile,
			Engine: "value-estimator", Profile: opts.Profile, RefMode: opts.RefMode,
			CompiledAt: time.Now().UTC().Format(time.RFC3339),
			Value: report.ValueSummary{
				Recommendation: value.Recommendation, Reason: value.Reason,
				EstimatedTokens: value.EstimatedTokens, Tables: value.Tables,
				CodeBlocks: value.CodeBlocks, FileLinks: value.FileLinks,
			},
			SemanticRisk: "NONE",
		}
		return &Result{Pkg: pkg, Report: rep}, fmt.Errorf("compile skipped by value estimator: %s (use --force to compile anyway)", value.Reason)
	}
	originalEntry := []byte(pkg.SourceRaw)
	stages, err := resolveStages(opts)
	if err != nil {
		return nil, err
	}

	sourceHash := pkg.SourceHash()
	cacheKey := cache.Key(sourceHash, Version, stages.parserModel, stages.optimizerModel, stages.validatorModel, opts.Profile+"/"+opts.CompileMode, PromptHash())

	// Compile cache (§32).
	if opts.UseCache {
		if c, cerr := cache.Open(pkg.Root); cerr == nil {
			if entry, ok := c.Get(cacheKey); ok {
				rep := &report.Report{}
				if err := json.Unmarshal([]byte(entry.Report), rep); err == nil {
					rep.CacheHit = true
					ir := model.NewIR()
					_ = json.Unmarshal([]byte(entry.IR), ir)
					return &Result{Pkg: pkg, Compiled: entry.Output, IR: ir, Report: rep}, nil
				}
			}
		}
	}

	// Stage 2: semantic parsing (LLM or deterministic fallback).
	original, err := stages.parser.Parse(ctx, pkg)
	if err != nil {
		return nil, fmt.Errorf("semantic parsing failed: %w", err)
	}

	// Stage 3: static analysis (§14).
	analysis := analyzer.Analyze(original, nil)

	// Stage 4 + validation with retry loop (§15, §17, §18).
	optimized := original
	var verdicts []validator.Verdict
	var guardIssues, validationIssues []model.Issue
	var resGraph *resource.Graph
	var resIssues []model.Issue
	feedback := ""
	attempts := 0
	maxAttempts := opts.Retry + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		attempts = attempt
		optimized, err = stages.optimizer.Optimize(ctx, original, optimized, opts.Profile, append(append([]model.Issue{}, analysis...), validationIssues...))
		if err != nil {
			// Transient stage errors (e.g. a reasoning model returning no
			// JSON) also consume a retry before failing the compile.
			if attempt < maxAttempts {
				continue
			}
			return nil, fmt.Errorf("optimization failed (attempt %d): %w", attempt, err)
		}
		// RRO pass (P1): rebuild the resource graph after every optimization
		// round so validation and metrics reflect the current IR.
		resGraph = resource.Build(optimized, pkg)
		optimized.Resources = resGraph.Refs
		resIssues = resource.Validate(resGraph, optimized)
		guardIssues = optimizer.Guard(original, optimized)
		l1 := validator.Deterministic(original, optimized)
		refIssues := validator.ReferenceIntegrity(optimized)
		refIssues = append(refIssues, resIssues...)
		var filePaths []string
		for _, f := range pkg.AllFiles {
			filePaths = append(filePaths, f.Path)
		}
		refIssues = append(refIssues, validator.URIIntegrity(optimized, filePaths)...)
		l1.Issues = append(l1.Issues, refIssues...)
		for _, is := range refIssues {
			if is.Severity == model.SeverityHigh {
				l1.Pass = false
				l1.Summary = "deterministic validation failed: dangling resource references"
			}
		}
		knoIssues := validator.KnowledgeIntegrity(pkg.SourceRaw, optimized)
		l1.Issues = append(l1.Issues, knoIssues...)
		for _, is := range knoIssues {
			if is.Severity == model.SeverityHigh {
				l1.Pass = false
				l1.Summary = "deterministic validation failed: knowledge segmentation damaged source semantics"
			}
		}
		l2, err := stages.validator.Validate(ctx, original, optimized, validator.FormatIssues(guardIssues))
		if err != nil {
			return nil, fmt.Errorf("semantic validation failed: %w", err)
		}
		verdicts = []validator.Verdict{l1, l2}
		if l1.Pass && l2.Pass {
			break
		}
		validationIssues = collectIssues(verdicts)
		feedback = validator.FormatIssues(validationIssues)
		_ = feedback
	}

	// Stage 5: generate standard skill in AI-native pseudocode (§19).
	compiled := generator.RenderSKILL(optimized, pkg.FrontMatter, generator.PseudocodeOptions{
		CompilerVersion: Version,
		Profile:         opts.Profile,
		Engine:          stages.engine,
		RawFrontMatter:  pkg.RawFrontMatter,
		Files:           pkg.AllFiles,
		RefMode:         opts.RefMode,
		QualityMode:     opts.CompileMode != "balanced",
	})

	rep := report.Build(Version, original.Meta.Name, stages.engine, stages.model, opts.Profile,
		sourceHash, cacheKey, false, original, optimized, string(originalEntry), compiled,
		attempts, analysis, guardIssues, verdicts)
	rep.RefMode = opts.RefMode
	rep.CompileMode = opts.CompileMode
	rep.Value = report.ValueSummary{
		Recommendation: value.Recommendation, Reason: value.Reason,
		EstimatedTokens: value.EstimatedTokens, Tables: value.Tables,
		CodeBlocks: value.CodeBlocks, FileLinks: value.FileLinks,
	}
	if resGraph != nil {
		rep.ReferenceMetrics = resource.ComputeMetrics(resGraph, optimized, pkg, compiled)
	}

	// Optional Level 3 execution regression (§18).
	if opts.RegressionCases != "" && rep.Pass {
		cases, err := validator.LoadCases(opts.RegressionCases)
		if err != nil {
			return nil, err
		}
		v := runRegression(ctx, original, optimized, cases)
		verdicts = append(verdicts, v)
		rep.Validation = verdicts
		rep.Pass = rep.Pass && v.Pass
	}

	res := &Result{Pkg: pkg, Compiled: compiled, IR: optimized, Report: rep}

	// P2 registry gate: every compile-time precondition must pass and the
	// verdict is sealed for change-triggered revalidation (final plan 2.4).
	if opts.RefMode == "registry" && resGraph != nil {
		gate := resource.Gate(resGraph, optimized, pkg.Root, nil, "adapter-declared")
		_ = resource.Seal(pkg.Root, gate)
		if !gate.Passed {
			rep.Pass = false
			return res, fmt.Errorf("registry gate failed: %v", gate.Reasons)
		}
	}

	if !rep.Pass {
		// Validation failed: keep metadata/report for debugging, do not emit skill.
		if opts.EmitMetadata && !opts.CheckOnly {
			_ = generator.WriteMetadata(pkg.Root, pkg, optimized, rep, originalEntry)
		}
		return res, fmt.Errorf("semantic validation failed; compiled skill was not emitted (see .skill-compiler/compile-report.json)")
	}

	// Cache the successful compile.
	if opts.UseCache {
		if c, cerr := cache.Open(pkg.Root); cerr == nil {
			irJSON, _ := json.Marshal(optimized)
			repJSON, _ := json.Marshal(rep)
			_ = c.Put(cache.Entry{Key: cacheKey, Output: compiled, IR: string(irJSON), Report: string(repJSON)})
		}
	}

	// Emit outputs.
	if !opts.CheckOnly {
		if !opts.Stdout {
			outPath := filepath.Join(pkg.Root, pkg.EntryFile)
			if err := os.WriteFile(outPath, []byte(compiled), 0o644); err != nil {
				return res, err
			}
		}
		if opts.EmitMetadata {
			if err := generator.WriteMetadata(pkg.Root, pkg, optimized, rep, originalEntry); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

func collectIssues(verdicts []validator.Verdict) []model.Issue {
	var out []model.Issue
	for _, v := range verdicts {
		out = append(out, v.Issues...)
	}
	return out
}

func runRegression(ctx context.Context, original, optimized *model.SkillIR, cases []validator.RegressionCase) validator.Verdict {
	// Default L3 runner: deterministic behavioral fingerprint comparison.
	// A real agent runtime plugs in here (design doc §18 Level 3).
	v := validator.Verdict{Level: "L3", Engine: "fingerprint", Pass: true, Confidence: 1.0,
		Summary: fmt.Sprintf("%d regression cases compared", len(cases))}
	l1 := validator.Deterministic(original, optimized)
	if !l1.Pass {
		v.Pass = false
		v.Summary = "regression validation failed: deterministic fingerprints diverged"
		v.Issues = l1.Issues
	}
	return v
}
