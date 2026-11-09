package llm

import (
	"encoding/json"
	"fmt"
	"strings"
)

// FirstPrinciples defines the orthogonal responsibility of every IR object
// plus the three generation principles (unique representation, no conflicts,
// orthogonality). It is injected into both the semantic parser and the
// optimizer so rules are born correct instead of repaired afterwards.
const FirstPrinciples = "FIRST PRINCIPLES - every semantic lives in exactly ONE object:\n" +
	"- GOAL: the single purpose (what & why). No steps, no conditions.\n" +
	"- INPUTS: external contract. No behavior.\n" +
	"- POLICY: the primary home of obligations (MUST/MUST_NOT/SHOULD/MAY, optional WHEN).\n" +
	"  subject = the SPECIFIC predicate object (e.g. confirmation_wording, validation_rules), NEVER generic values\n" +
	"  (agent/user/skill/system/task). Two policies may share a subject ONLY when they govern the same predicate;\n" +
	"  otherwise give each its own specific subject.\n" +
	"- CONSTRAINT: state/output invariants only. Use ONLY when not expressible as a policy.\n" +
	"- RULE: condition -> action mapping (WHEN/THEN/ELSE) for specific situations.\n" +
	"- DECISION: mutually exclusive branches (CASE).\n" +
	"- FLOW: execution order. Steps REFERENCE rules/policies via skill:// URIs, never copy their text.\n" +
	"- TOOL: tool contract + when to use.\n" +
	"- KNOWLEDGE: background only. NEVER carries rules, constraints or procedure. Keep tables and links\n" +
	"  verbatim: markdown links must stay in [text](path) form, do not rewrite them as plain text.\n" +
	"- OUTPUT/ERROR: result and exception contracts.\n" +
	"PRINCIPLES:\n" +
	"1. UNIQUE REPRESENTATION: each semantic exists in exactly one object (prefer POLICY; CONSTRAINT only for invariants; FLOW references instead of duplicating; no rule text in KNOWLEDGE).\n" +
	"2. NO CONFLICTS: one predicate core must never be both MUST and MUST_NOT (unless conditions are explicitly disjoint); never flip the polarity of a source rule.\n" +
	"3. ORTHOGONALITY: GOAL must not restate the description; FLOW steps must not restate POLICY/RULE text; KNOWLEDGE must not restate any rule."

// URIContract is the strict format contract for skill:// references. Without
// it models invent range shorthands ("skill://s/rules/R02..R06") that the
// deterministic validator then rejects as dangling (deploy feedback P1).
const URIContract = "RESOURCE URI FORMAT (strict):\n" +
	"- Form: skill://<skill-name>/<kind>/<ID>  (flows may carry a slug: skill://pptx/flow/F03-create_new_ooxml)\n" +
	"- kind is one of: flow, policy, constraint, rule, decision, knowledge, tool, output, error, file\n" +
	"- skill://<skill>/file/<path> references a package file (load on demand)\n" +
	"- ONE reference per object. NEVER use range shorthands such as R02..R06 or R02-R06:\n" +
	"  expand ranges into an explicit list, e.g. skill://s/rule/R02 skill://s/rule/R03 skill://s/rule/R04\n" +
	"- Only reference IDs that exist in the IR; when unsure, spell the rule out instead of citing an ID."

// ProfileDirective returns the per-profile optimization directive injected
// into the optimizer stage. It moves the "what may be deleted" contract from
// post-hoc validation into generation time (final plan §3): aggressive may
// compress all narrative but the hard-token keep-list is non-negotiable.
func ProfileDirective(profile string) string {
	switch profile {
	case "safe":
		return "PROFILE safe: LOSSLESS structuring only. Do not remove any prose, rationale or examples from the source; only reorganize and formalize them into the IR taxonomy."
	case "aggressive":
		return "PROFILE aggressive: compress all narrative and redundant prose. MANDATORY KEEP-LIST - never delete in any case: numeric values, enums, ranges, file paths, commands, flags, table rows, code blocks, error formats, trigger keywords, and every MUST/MUST_NOT semantics. Anything outside the keep-list may be reduced to a reference or removed when the rule already exists in policies/rules/constraints."
	default: // balanced
		return "PROFILE balanced: you may remove narrative that provably restates a rule already captured in policies/rules/constraints; never remove rationale that gives context for a constraint, and never drop concrete values."
	}
}

// IRSchemaHint is a compact, structured description of the Skill IR JSON
// shared by all LLM stages. Structured prompts avoid mixing parsing,
// understanding and optimization in one request (see design doc §31).
var IRSchemaHint = `SkillIR (strict JSON):
{
  "ir_version": "0.3",
  "meta":        {"name": str, "description": str, "version": str?, "tags": [str]?, "triggers": [str]?},
  "goal":        {"statement": str},
  "inputs":      [{"name": str, "required": bool, "description": str?}],
  "state":       [{"name": str, "initial": str?}],
  "policies":    [{"id": str, "modality": "MUST|MUST_NOT|SHOULD|SHOULD_NOT|MAY",
                   "action": str, "subject": str?, "condition": str?, "safety": bool?}],
  "rules":       [{"id": str, "when": str?, "then": str, "else": str?, "modality": str?}],
  "constraints": [{"id": str, "modality": str, "expr": str, "safety": bool?}],
  "flows":       [{"id": str, "name": str?, "steps": [{"action": str, "condition": str?, "terminal": bool?}]}],
  "decisions":   [{"id": str, "on": str, "options": [{"when": str, "then": str}]}],
  "tools":       [{"id": str, "name": str, "purpose": str?, "use": str?, "path": str?, "params": [{"name": str}]?}],
  "knowledge":   [{"id": str, "topic": str?, "content": str, "layer": "core|procedure|reference"}],
  "outputs":     [{"id": str, "name": str?, "content": str}],
  "errors":      [{"id": str, "when": str?, "handling": str}],
  "dependencies":[{"skill": str, "reason": str?}]
}
Only include non-empty arrays. Actions/conditions use compact pseudocode such as
verify(vehicle.identity) or evidence < SUFFICIENT. Never invent rules, tools or
constraints that are not supported by the source.`

// SemanticParserSystem is the system prompt of the LLM Semantic Parser stage.
const SemanticParserSystem = `You are stage SEMANTIC_PARSER of the AI Skill Compiler.

TASK: Extract the complete semantic behavior of the provided skill source into Skill IR.

RULES:
1. DO NOT optimize, rewrite for style, compress, or drop anything semantic.
2. DO NOT invent rules, tools, constraints or steps that the source does not state.
3. PRESERVE exactly, with the same strength: MUST, MUST_NOT, SHOULD, MAY, exceptions,
   tool requirements, execution order, stop conditions and safety rules.
4. Convert implicit natural-language rules into explicit pseudocode rules
   (e.g. "if info is missing, ask first" -> WHEN vehicle.identity != VERIFIED THEN ask(missing_information)).
5. Mark safety-related MUST/MUST_NOT items with "safety": true.
6. Extract tool usage conditions (when a tool should/should not be used) into tools[].use.
7. Keep knowledge concise but do not drop semantic content; label layers:
   core (always needed), procedure (needed while executing), reference (load on demand).
   KNOWLEDGE SEGMENTATION RULES (critical):
   - segment by semantic unit (section / sub-section / example), NEVER by sentence
   - a fenced code block is ONE knowledge entry, verbatim, never split or truncated
   - a markdown table is ONE knowledge entry, verbatim (keep every row)
   - an example lead-in ("示例：" / "for example") stays merged with its table/code
   - a list item stays whole; keep concrete values (numbers, flags, paths) intact
8. IDs: P01.. for policies, R01.. for rules, C01.. for constraints, F01 flows,
   T01 tools, K01 knowledge, O01 outputs, E01 errors.

OUTPUT: one JSON object only (Skill IR). No markdown fences, no commentary.`

// OptimizerSystem is the system prompt of the LLM Semantic Optimizer stage.
const OptimizerSystem = `You are stage SEMANTIC_OPTIMIZER of the AI Skill Compiler.

TASK: Optimize the provided Skill IR so an LLM agent can understand and execute it
with fewer tokens and higher consistency, WITHOUT changing behavior.

ALLOWED:
- merge duplicate/overlapping policies and rules (keep the strongest wording)
- reorganize instructions into a single clear execution flow
- reorder by priority: SAFETY > IDENTITY/INPUTS > EVIDENCE > PROCEDURE > KNOWLEDGE
- convert prose-ish fields into compact pseudocode conditions
- remove repetition, filler and knowledge with no execution value
- assign tools[].use conditions (use tool X only when Y)
- layer knowledge: core / procedure / reference
- represent each rule exactly once: prefer policies; use constraints only for
  invariants not expressible as a policy; knowledge holds background only,
  never rules or policies
- never replace rule content with pointers: every reference used in flows or
  rules (e.g. D01, K03, P25) must exist in the IR, and referenced content must
  stay at full strength in policies/rules/constraints
- when validator feedback reports dropped semantics (SEM-*), restore those
  exact rules/constraints including concrete values (enums, numbers, formats)
- keep the output compact: target 30-70% of the source tokens when the source
  is verbose; do not add verbose KNOWLEDGE or OUTPUT prose

FORBIDDEN (these abort the compile):
- change MUST into SHOULD/MAY or vice versa
- change MUST_NOT into SHOULD_NOT or vice versa
- delete or weaken any safety constraint, exception or stop condition
- change tool parameters, script paths or file paths
- add new hard constraints (new MUST/MUST_NOT) not implied by the source
- change outputs or the skill API

OUTPUT: one JSON object only (optimized Skill IR). No markdown fences, no commentary.`

// ValidatorSystem is the system prompt of the LLM Semantic Validator stage.
const ValidatorSystem = `You are stage SEMANTIC_VALIDATOR of the AI Skill Compiler.

TASK: Decide whether optimized_ir preserves the behavior of original_ir.

CHECK: every MUST, MUST_NOT, REQUIRE, SHOULD, IF/ELSE, EXCEPTION, STOP and OUTPUT
of the original is still present with the same strength in the optimized IR;
no new hard constraints were introduced; safety rules are intact; execution
order is preserved; tool usage conditions are equivalent.
KNOWLEDGE INTEGRITY: source code blocks survive verbatim (not split or
truncated); tables keep every row with expressions/values intact (light
rewording of descriptive cells is allowed); example blocks stay merged with
their lead-in; segmentation is by semantic unit, not by sentence.

OUTPUT: strict JSON only:
{"verdict": "PASS" | "FAIL",
 "confidence": 0.0-1.0,
 "issues": [{"code": "SEM-xxx", "severity": "HIGH|MEDIUM|LOW", "message": str, "ref": str?}]}`

// BuildParserPrompt renders the user prompt for the semantic parser stage.
func BuildParserPrompt(skillName, source string, fm map[string]any, scripts, references []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "SKILL_NAME: %s\n\n", skillName)
	if len(fm) > 0 {
		fmJSON, _ := json.MarshalIndent(fm, "", "  ")
		fmt.Fprintf(&b, "FRONTMATTER:\n%s\n\n", fmJSON)
	}
	if len(scripts) > 0 {
		fmt.Fprintf(&b, "SCRIPTS: %s\n", strings.Join(scripts, ", "))
	}
	if len(references) > 0 {
		fmt.Fprintf(&b, "REFERENCES: %s\n", strings.Join(references, ", "))
	}
	fmt.Fprintf(&b, "\nSKILL_SOURCE:\n<<<SKILL\n%s\nSKILL>>>\n\nIR SCHEMA:\n%s\n", source, IRSchemaHint)
	return b.String()
}

// BuildOptimizerPrompt renders the user prompt for the optimizer stage.
func BuildOptimizerPrompt(profile string, issues []string, originalIR, currentIR string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "OPTIMIZATION_PROFILE: %s\n", profile)
	if len(issues) > 0 {
		fmt.Fprintf(&b, "\nSTATIC_ANALYSIS_ISSUES_TO_FIX:\n")
		for _, is := range issues {
			fmt.Fprintf(&b, "- %s\n", is)
		}
	}
	fmt.Fprintf(&b, "\nORIGINAL_IR (ground truth):\n%s\n", originalIR)
	fmt.Fprintf(&b, "\nCURRENT_IR (to optimize):\n%s\n", currentIR)
	fmt.Fprintf(&b, "\nIR SCHEMA:\n%s\n", IRSchemaHint)
	return b.String()
}

// BuildValidatorPrompt renders the user prompt for the validator stage.
func BuildValidatorPrompt(originalIR, optimizedIR, feedback string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "ORIGINAL_IR:\n%s\n\nOPTIMIZED_IR:\n%s\n", originalIR, optimizedIR)
	if feedback != "" {
		fmt.Fprintf(&b, "\nDETERMINISTIC_VALIDATOR_FEEDBACK:\n%s\n", feedback)
	}
	return b.String()
}
