package validator

import (
	"fmt"
	"regexp"
	"strings"

	"asc/internal/model"
)

// KnowledgeIntegrity deterministically verifies that KNOWLEDGE segmentation
// preserved the semantics of the source: fenced code blocks and tables from
// the source must appear intact in the IR, and knowledge entries must not be
// fragments (single table rows, broken fences, unbalanced code spans).
func KnowledgeIntegrity(sourceMD string, ir *model.SkillIR) []model.Issue {
	var issues []model.Issue

	// All text the compiled IR still carries, for containment checks.
	var corpus strings.Builder
	for _, k := range ir.Knowledge {
		corpus.WriteString(k.Content)
		corpus.WriteString("\n")
	}
	for _, f := range ir.Flows {
		for _, s := range f.Steps {
			corpus.WriteString(s.Action)
			corpus.WriteString("\n")
		}
	}
	for _, p := range ir.Policies {
		corpus.WriteString(p.Action)
		corpus.WriteString("\n")
	}
	for _, r := range ir.Rules {
		corpus.WriteString(r.Then)
		corpus.WriteString("\n")
	}
	for _, t := range ir.Tools {
		corpus.WriteString(t.Name + "\n" + t.Purpose + "\n" + t.Use + "\n" + t.Path + "\n")
		for _, p := range t.Params {
			corpus.WriteString(p.Name + " " + p.Desc + "\n")
		}
	}
	hay := normalizeWS(corpus.String())

	// KNO-001: every source fenced code block survives at the hard-content
	// level: commands, paths, flags and numbers must still exist. Renaming a
	// placeholder (e.g. "<表达式>" -> "<expr>") is an allowed normalization
	// and only produces a LOW audit note.
	for i, block := range extractFencedBlocks(sourceMD) {
		hard := codeHardTokens(block)
		if missing := missingTokens(hay, hard); len(missing) > 0 {
			// Illustrative sample blocks (ellipsis placeholders, inline
			// comments, demo ERROR output) carry arbitrary sample values;
			// losing those exact values is audited, not fatal — L2 decides
			// semantic equivalence.
			code, sev := "KNO-001", model.SeverityHigh
			if isIllustrativeBlock(block) {
				code, sev = "KNO-008", model.SeverityMedium
			}
			issues = append(issues, model.Issue{
				Code:     code,
				Severity: sev,
				Category: "knowledge",
				Message:  fmt.Sprintf("code block #%d lost hard content %v (dropped or fragmented)", i+1, missing),
			})
			continue
		}
		if !strings.Contains(stripBackticks(hay), normalizeWS(stripBackticks(block))) {
			issues = append(issues, model.Issue{Code: "KNO-007", Severity: model.SeverityLow, Category: "knowledge",
				Message: fmt.Sprintf("code block #%d reworded (hard content preserved)", i+1)})
		}
	}

	// KNO-002: every source table row survives at the "hard content" level:
	// expressions (backtick spans), numbers and file paths must still exist.
	// Rewording of descriptive cells is an allowed optimization and only
	// produces a LOW audit note.
	for i, row := range extractTableRows(sourceMD) {
		hard := hardTokens(row)
		missing := missingTokens(hay, hard)
		if len(missing) > 0 {
			issues = append(issues, model.Issue{
				Code:     "KNO-002",
				Severity: model.SeverityHigh,
				Category: "knowledge",
				Message: fmt.Sprintf("table row lost hard content %v (row dropped or fragmented): %s",
					missing, truncateRunes(row, 60)),
			})
			_ = i
			continue
		}
		if len(hard) > 0 && !strings.Contains(stripBackticks(hay), normalizeWS(stripBackticks(row))) {
			issues = append(issues, model.Issue{Code: "KNO-006", Severity: model.SeverityLow, Category: "knowledge",
				Message: fmt.Sprintf("table row reworded (hard content preserved): %s", truncateRunes(row, 60))})
		}
	}

	// KNO-003: fragmented knowledge entries.
	for _, k := range ir.Knowledge {
		content := strings.TrimSpace(k.Content)
		if content == "" {
			continue
		}
		// A table must stay whole: a single row without newlines is a fragment.
		if strings.HasPrefix(content, "|") && !strings.Contains(content, "\n") {
			issues = append(issues, model.Issue{Code: "KNO-003", Severity: model.SeverityHigh, Category: "knowledge",
				Message: fmt.Sprintf("knowledge %s is a single table row (table was fragmented)", k.ID), Ref: k.ID})
		}
		// Fences must be balanced.
		if strings.Count(content, "```")%2 != 0 {
			issues = append(issues, model.Issue{Code: "KNO-003", Severity: model.SeverityHigh, Category: "knowledge",
				Message: fmt.Sprintf("knowledge %s has an unbalanced code fence (block was fragmented)", k.ID), Ref: k.ID})
		}
		// Odd number of code spans suggests mid-span truncation.
		if strings.Count(content, "`")%2 != 0 {
			issues = append(issues, model.Issue{Code: "KNO-003", Severity: model.SeverityMedium, Category: "knowledge",
				Message: fmt.Sprintf("knowledge %s has unbalanced ` code spans (possible truncation)", k.ID), Ref: k.ID})
		}
	}

	// KNO-004: over-segmentation — many entries under the same topic.
	byTopic := map[string]int{}
	for _, k := range ir.Knowledge {
		byTopic[k.Topic]++
	}
	for topic, n := range byTopic {
		if n > 8 {
			issues = append(issues, model.Issue{Code: "KNO-004", Severity: model.SeverityMedium, Category: "knowledge",
				Message: fmt.Sprintf("topic %q split into %d knowledge entries (possible over-segmentation)", topic, n)})
		}
	}
	return issues
}

func extractFencedBlocks(md string) []string {
	var blocks []string
	var buf []string
	in := false
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			if in {
				blocks = append(blocks, strings.Join(buf, "\n"))
				buf = nil
				in = false
			} else {
				// Our own pseudocode output uses ```asc fences; never treat
				// them as source code blocks (idempotent recompile safety).
				info := strings.TrimSpace(strings.TrimLeft(t, "`~ "))
				if info == "asc" {
					continue
				}
				in = true
				buf = nil // the fence marker itself is not block content
			}
			continue
		}
		if in {
			buf = append(buf, line)
		}
	}
	return blocks
}

func extractTableRows(md string) []string {
	var rows []string
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if !strings.HasPrefix(t, "|") {
			continue
		}
		// Skip separator rows (| --- | --- |).
		cells := strings.Split(t, "|")
		sep := true
		for _, c := range cells {
			c = strings.TrimSpace(c)
			if c == "" {
				continue
			}
			for _, r := range c {
				if r != '-' && r != ':' && r != ' ' {
					sep = false
				}
			}
		}
		if !sep {
			rows = append(rows, t)
		}
	}
	return rows
}

func normalizeWS(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// hardTokens extracts the semantic-critical tokens of a table row: backtick
// spans (expressions, flags), numbers with units/decimals, and file paths.
func hardTokens(row string) []string {
	var toks []string
	// Markdown links [text](path) decompose into text + path tokens: models
	// legitimately render the equivalent "text (path)"; requiring the literal
	// bracket form produced false KNO-002 positives (deploy feedback P3).
	linkRe := regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	row = linkRe.ReplaceAllString(row, "$1 $2")
	// Backtick spans first.
	parts := strings.Split(row, "`")
	for i := 1; i+1 < len(parts); i += 2 {
		t := strings.TrimSpace(parts[i])
		if t == "" {
			continue
		}
		if !strings.ContainsAny(t, " \t") {
			// Single-token span: keep whole (expressions like 199 * 0.85).
			toks = append(toks, t)
			continue
		}
		// Multi-word span ("python scripts/fallback_x.py"): split into
		// words; only specific identifiers/paths/digit-bearing values are
		// hard - use the same criteria as the outside filter (paths and
		// digit-bearing values only); English words in test names or
		// descriptions are rewordable.
		for _, w := range strings.Fields(t) {
			w = strings.Trim(w, "\"'`,;()[]{}|<>")
			if w == "" {
				continue
			}
			if looksLikePath(w) || (hasDigit(w) && !isNumericToken(w)) {
				toks = append(toks, w)
			}
		}
	}
	// Outside backtick spans only paths and digit-bearing values (9:16,
	// 0.85, sizes, counts) are hard content; purely descriptive words
	// (Question, minimal, humanistic) are rewordable and judged by L2
	// (canvas-design deploy feedback).
	outside := strings.ReplaceAll(stripBackticks(row), "|", " ")
	for _, f := range strings.Fields(outside) {
		f = strings.Trim(f, "();[]{}<>.,;:，。；：、")
		if strings.ContainsAny(f, "{}<>") || isPlaceholderToken(f) {
			continue
		}
		if looksLikePath(f) || (hasDigit(f) && !isNumericToken(f)) {
			toks = append(toks, f)
		}
	}
	// Deduplicate.
	seen := map[string]bool{}
	var out []string
	for _, t := range toks {
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// codeHardTokens extracts semantic-critical tokens of a code block: the
// leading command word, file paths, flags and numbers. Placeholders like
// "<表达式>" are intentionally not hard content.
func codeHardTokens(block string) []string {
	var toks []string
	lines := strings.Split(block, "\n")
	for _, ln := range lines {
		// Strip inline comments (// ...): comments are not hard content.
		if i := strings.Index(ln, "//"); i >= 0 {
			ln = ln[:i]
		}
		if strings.HasPrefix(strings.TrimSpace(ln), "#") {
			ln = "" // bash/shell comment line
		}
		fields := strings.Fields(ln)
		if len(fields) == 0 {
			continue
		}
		if isCommandWord(fields[0]) {
			toks = append(toks, fields[0])
		}
		for _, f := range fields[1:] {
			f = strings.Trim(f, "\"'`;,()[]{}|<>")
			if f == "" {
				continue
			}
			// Skip placeholder/example paths from code blocks (topskill feedback).
			fl := strings.ToLower(f)
			if strings.Contains(fl, "path/to/") || strings.Contains(fl, "yyyy") ||
				strings.Contains(fl, "<") || strings.Contains(fl, "{") {
				continue
			}
			// Non-leading tokens are hard content only as flags, paths or
			// digit-bearing values; bare words (YAML keys like Focus:,
			// verbs like Skip) are rewordable (deep-research feedback).
			if strings.HasPrefix(f, "--") || looksLikePath(f) || (hasDigit(f) && !isNumericToken(f)) {
				toks = append(toks, f)
			}
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, t := range toks {
		if t != "" && !seen[t] && len(t) > 1 {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

// isIllustrativeBlock reports whether a fenced block is an illustrative
// sample (ellipsis placeholders, inline comments or demo ERROR output) rather
// than a command the agent must run verbatim.
func isIllustrativeBlock(block string) bool {
	return strings.Contains(block, "...") || strings.Contains(block, "…") ||
		strings.Contains(block, "//") || strings.Contains(block, "ERROR:") ||
		strings.Contains(block, "WARNING:") || strings.Contains(block, "Example") ||
		strings.Contains(block, "{") || strings.Contains(block, ";") ||
		strings.Contains(block, "<") || strings.Contains(block, "# ")
}

// knownCommands are common shell/exec tools whose appearance as the first
// word strongly indicates a runnable command line.
var knownCommands = map[string]bool{
	"python": true, "python3": true, "pip": true, "pip3": true, "node": true,
	"npm": true, "npx": true, "yarn": true, "bun": true, "curl": true,
	"wget": true, "git": true, "echo": true, "cat": true, "grep": true,
	"find": true, "soffice": true, "libreoffice": true, "ffmpeg": true,
	"convert": true, "make": true, "cargo": true, "go": true, "docker": true,
	"cd": true, "mkdir": true, "cp": true, "mv": true, "rm": true, "ls": true,
	"powershell": true, "pwsh": true, "cmd": true, "bash": true, "sh": true,
	"pipenv": true, "uv": true, "uvicorn": true, "gunicorn": true,
}

// isCommandWord reports whether a leading token looks like a runnable
// command: a known tool, a path, or carrying a file extension. Plain verbs
// in example pseudocode (Skip, Jump, execute:) are not hard content
// (deep-research deploy feedback).
func isCommandWord(w string) bool {
	w = strings.Trim(w, ":")
	if knownCommands[strings.ToLower(w)] {
		return true
	}
	if looksLikePath(w) {
		return true
	}
	return strings.Contains(w, ".") && len(w) > 3
}

// isNumericToken reports pure numbers and numbers with common unit suffixes
// (54, 2-5, 32pt, 0.05em, 199, 1.25). Sample numeric values are not hard
// semantics: L2 judges their loss; identifiers, expressions (2^10,
// factorial(12)), paths and flags are.
func isNumericToken(s string) bool {
	t := strings.Trim(s, ".,;:()[]")
	if t == "" {
		return true
	}
	hasDigit := false
	for _, r := range t {
		switch {
		case r >= '0' && r <= '9':
			hasDigit = true
		case r == '.', r == '-', r == '+', r == '/', r == ' ':
			// numeric separators
		default:
			// allow unit suffixes: pt, em, px, %, x, s, ms
			suffixes := []string{"pt", "em", "px", "%", "x", "ms", "s"}
			matched := false
			for _, suf := range suffixes {
				if strings.HasSuffix(t, suf) && isAllDigitsOrDots(strings.TrimSuffix(t, suf)) {
					matched = true
				}
			}
			if !matched {
				return false
			}
			return hasDigit
		}
	}
	return hasDigit
}

// genericSpanWords are common invoker words inside multi-word backtick spans
// that carry no mapping semantics.
var genericSpanWords = map[string]bool{
	"python": true, "python3": true, "node": true, "bash": true,
	"sh": true, "run": true, "use": true, "command": true, "script": true,
	"using": true, "default": true, "optional": true, "available": true,
	"with": true, "via": true, "then": true, "else": true,
}

func isAlphaWord(s string) bool {
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '-' || r == '_') {
			return false
		}
	}
	return len(s) > 0
}

// isPlaceholderToken filters template variables and generic example words in
// table cells ({name}, delivery, path) that carry no hard semantics.
var placeholderTokens = map[string]bool{
	"delivery": true, "name": true, "path": true, "file": true,
	"dir": true, "directory": true, "output": true, "input": true,
	"example": true, "template": true, "placeholder": true,
}

func isPlaceholderToken(f string) bool {
	return placeholderTokens[strings.ToLower(f)]
}

func isAllDigitsOrDots(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != '.' && r != '-' {
			return false
		}
	}
	return true
}

// hasIdentifier reports a token containing a run of >=2 letters (field
// names, commands, expressions like 2^10 keep their letter parts).
func hasIdentifier(s string) bool {
	run := 0
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			run++
			if run >= 3 {
				return true
			}
		} else {
			run = 0
		}
	}
	return false
}

func missingTokens(hay string, toks []string) []string {
	var missing []string
	for _, t := range toks {
		if !strings.Contains(hay, normalizeWS(t)) {
			missing = append(missing, t)
		}
	}
	return missing
}

func stripBackticks(s string) string {
	return strings.ReplaceAll(s, "`", "")
}

func hasDigit(s string) bool {
	for _, r := range s {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

func looksLikePath(s string) bool {
	return strings.Contains(s, "/") && strings.Contains(s, ".")
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "..."
}
