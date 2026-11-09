package semantic

import (
	"context"
	"fmt"
	"strings"

	"asc/internal/model"
	"asc/internal/parser"
)

// HeuristicParser is a deterministic, offline semantic parser.
// It is deliberately conservative: it extracts what the text clearly states
// (modal statements, conditions, ordered steps, tools) and never invents.
// It is used when no LLM is configured and in tests.
type HeuristicParser struct{}

// Parse extracts an IR from the skill package using pattern rules.
func (HeuristicParser) Parse(_ context.Context, pkg *model.SkillPackage) (*model.SkillIR, error) {
	ir := model.NewIR()
	ir.Meta.SourceFormat = pkg.Format
	ir.Meta.Name = heuristicName(pkg)
	ir.Meta.Description = parser.FMString(pkg.FrontMatter, "description")
	ir.Meta.Version = parser.FMString(pkg.FrontMatter, "version")
	ir.Meta.Tags = parser.FMStringList(pkg.FrontMatter, "tags")

	sections := parser.SplitMarkdown(pkg.Body)
	var flowSteps []model.Step
	pID, rID, kID, tID := 0, 0, 0, 0
	seenTools := map[string]bool{}
	goalFound := false

	for _, sec := range sections {
		kind := parser.HeadingAliases(sec.Heading)
		switch kind {
		case "goal":
			if !goalFound {
				ir.Goal.Statement = firstSentence(sec.Body)
				goalFound = true
			}
			continue
		case "inputs":
			for _, item := range parser.ListItems(sec.Body) {
				name, desc := splitNameDesc(item)
				ir.Inputs = append(ir.Inputs, model.Input{Name: name, Required: true, Description: desc})
			}
			continue
		case "tools":
			for _, item := range parser.ListItems(sec.Body) {
				name, desc := splitNameDesc(item)
				name = cleanToolName(name)
				if name == "" || seenTools[name] {
					continue
				}
				seenTools[name] = true
				tID++
				ir.Tools = append(ir.Tools, model.Tool{
					ID: fmt.Sprintf("T%02d", tID), Name: name, Purpose: desc,
				})
			}
			// Tables/code blocks inside tool sections are mapping knowledge
			// (e.g. CLI -> fallback-script tables); never drop them.
			for _, unit := range SplitSemanticUnits(sec.Body) {
				if unit.Kind == UnitTable || unit.Kind == UnitCode {
					kID = appendKnowledge(ir, kID, kind, sec.Heading, unit.Text, false)
				}
			}
			continue
		}

		// Generic extraction from any section body, one SEMANTIC UNIT at a
		// time (whole tables / code blocks / list items / paragraphs).
		// Knowledge is never segmented by sentence: sentence splitting
		// truncates paths and decimals and shreds examples.
		for _, unit := range SplitSemanticUnits(sec.Body) {
			text := strings.TrimSpace(unit.Text)
			if text == "" {
				continue
			}
			switch unit.Kind {
			case UnitCode, UnitTable:
				// Examples and their tables/code are atomic knowledge.
				kID = appendKnowledge(ir, kID, kind, sec.Heading, text, mergeExampleIntro(ir))
				continue
			case UnitList:
				// Numbered steps in instruction sections become flow steps;
				// everything else stays a whole list-item knowledge unit or a
				// policy when it carries an explicit modality. Modality wins
				// over flow routing: a numbered "Never X" MUST become a
				// MUST_NOT policy, never an executable flow step.
				clean := strings.TrimPrefix(strings.TrimPrefix(text, "- "), "* ")
				if mod := classifyModality(text); mod != "" {
					pID++
					ir.Policies = append(ir.Policies, model.Policy{
						ID:       fmt.Sprintf("P%02d", pID),
						Modality: mod,
						Action:   normalizeAction(text, mod),
						Subject:  subjectOf(text),
						Safety:   isSafety(text, mod),
					})
					continue
				}
				if isNumberedItem(text) && (kind == "instructions" || kind == "rules") {
					flowSteps = appendFlowStep(flowSteps, "", text, "")
					continue
				}
				kID = appendKnowledge(ir, kID, kind, sec.Heading, clean, mergeExampleIntro(ir))
				continue
			}

			// Paragraph: classify by modality / condition, otherwise keep the
			// WHOLE paragraph as one knowledge unit (no sentence splitting).
			cond, rest := extractCondition(text)
			if mod := classifyModality(text); mod != "" {
				pID++
				ir.Policies = append(ir.Policies, model.Policy{
					ID:        fmt.Sprintf("P%02d", pID),
					Modality:  mod,
					Action:    normalizeAction(rest, mod),
					Condition: cond,
					Subject:   subjectOf(rest),
					Safety:    isSafety(text, mod),
				})
				flowSteps = appendFlowStep(flowSteps, cond, rest, mod)
				continue
			}
			if cond != "" {
				rID++
				ir.Rules = append(ir.Rules, model.Rule{
					ID:   fmt.Sprintf("R%02d", rID),
					When: cond,
					Then: normalizeAction(rest, ""),
				})
				flowSteps = appendFlowStep(flowSteps, cond, rest, "")
				continue
			}
			kID = appendKnowledge(ir, kID, kind, sec.Heading, text, mergeExampleIntro(ir))
		}
		// Tools mentioned inline in backticks or as known tools.
		for _, name := range extractToolMentions(sec.Body) {
			if name == "" || seenTools[name] {
				continue
			}
			seenTools[name] = true
			tID++
			ir.Tools = append(ir.Tools, model.Tool{ID: fmt.Sprintf("T%02d", tID), Name: name})
		}
	}

	if ir.Goal.Statement == "" {
		ir.Goal.Statement = inferGoal(ir, flowSteps)
	}
	if len(flowSteps) > 0 {
		ir.Flows = append(ir.Flows, model.Flow{ID: "F01", Name: "main", Steps: flowSteps})
	}
	for _, f := range pkg.Scripts {
		name := strings.TrimSuffix(baseName(f.Path), extOf(f.Path))
		if !seenTools[name] {
			seenTools[name] = true
			tID++
			ir.Tools = append(ir.Tools, model.Tool{
				ID: fmt.Sprintf("T%02d", tID), Name: name, Path: f.Path, Purpose: "script",
			})
		}
	}
	NormalizeIDs(ir)
	return ir, nil
}

func heuristicName(pkg *model.SkillPackage) string {
	if v := parser.FMString(pkg.FrontMatter, "name"); v != "" {
		return v
	}
	// The directory name is a better identity than the entry file stem.
	if base := baseDir(pkg.Root); base != "" && !strings.EqualFold(pkg.EntryFile, "readme.md") {
		return strings.ToLower(base)
	}
	n := pkg.EntryFile
	if i := strings.IndexByte(n, '.'); i > 0 {
		n = n[:i]
	}
	return strings.ToLower(n)
}

// appendKnowledge appends a knowledge entry, or merges into the previous
// entry when it is a bare "example:" lead-in (merge=true).
func appendKnowledge(ir *model.SkillIR, kID int, kind, topic, text string, merge bool) int {
	if merge && len(ir.Knowledge) > 0 {
		last := &ir.Knowledge[len(ir.Knowledge)-1]
		if IsExampleIntro(last.Content) {
			last.Content = last.Content + "\n" + text
			return kID
		}
	}
	kID++
	ir.Knowledge = append(ir.Knowledge, model.Knowledge{
		ID: fmt.Sprintf("K%02d", kID), Topic: topic, Content: text,
		Layer: layerFor(kind),
	})
	return kID
}

// mergeExampleIntro reports whether the newest knowledge entry is a bare
// example lead-in that the current unit should be merged into.
func mergeExampleIntro(ir *model.SkillIR) bool {
	return len(ir.Knowledge) > 0 && IsExampleIntro(ir.Knowledge[len(ir.Knowledge)-1].Content)
}

func isNumberedItem(t string) bool {
	if len(t) < 3 || t[0] < '0' || t[0] > '9' {
		return false
	}
	i := 0
	for i < len(t) && t[i] >= '0' && t[i] <= '9' {
		i++
	}
	return i < len(t) && (t[i] == '.' || t[i] == ')') && i+1 < len(t) && t[i+1] == ' '
}

func baseDir(root string) string {
	root = strings.TrimRight(root, "\\/")
	if i := strings.LastIndexByte(root, '\\'); i >= 0 {
		return root[i+1:]
	}
	if i := strings.LastIndexByte(root, '/'); i >= 0 {
		return root[i+1:]
	}
	return ""
}

func splitUnits(body string) []string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	var units []string
	for _, para := range strings.Split(body, "\n\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		// List items are units by themselves.
		if strings.HasPrefix(para, "- ") || strings.HasPrefix(para, "* ") {
			units = append(units, parser.ListItems(para)...)
			continue
		}
		if isNumberedBlock(para) {
			units = append(units, parser.ListItems(para)...)
			continue
		}
		for _, s := range splitSentences(para) {
			units = append(units, splitCompound(s)...)
		}
	}
	return units
}

// splitCompound splits "X, but Y" / "X; Y" style sentences so each clause is
// classified with its own modality ("may provide..., but do not assume...").
func splitCompound(s string) []string {
	for _, sep := range []string{", but ", "; ", "，但", "；"} {
		if i := strings.Index(strings.ToLower(s), sep); i > 0 {
			left := strings.TrimSpace(s[:i])
			right := strings.TrimSpace(s[i+len(sep):])
			if left != "" && right != "" {
				return append(splitCompound(left), splitCompound(right)...)
			}
		}
	}
	return []string{s}
}

func isNumberedBlock(s string) bool {
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		if len(t) > 2 && t[0] >= '0' && t[0] <= '9' && t[1] == '.' {
			return true
		}
	}
	return false
}

func splitSentences(para string) []string {
	var out []string
	var cur strings.Builder
	for _, r := range para {
		switch r {
		case '.', '!', '?', '。', '！', '？', ';', '；':
			cur.WriteRune(r)
			if t := strings.TrimSpace(cur.String()); t != "" {
				out = append(out, t)
			}
			cur.Reset()
		case '\n':
			if t := strings.TrimSpace(cur.String()); t != "" {
				out = append(out, t)
			}
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if t := strings.TrimSpace(cur.String()); t != "" {
		out = append(out, t)
	}
	return out
}

func firstSentence(body string) string {
	ss := splitSentences(body)
	if len(ss) == 0 {
		return strings.TrimSpace(body)
	}
	return ss[0]
}

func classifyModality(s string) model.Modality {
	l := strings.ToLower(s)
	switch {
	case containsAny(l, "must not", "never ", "do not ", "don't ", "dont ", "cannot ", "can not ",
		"禁止", "不得", "不能", "不要", "严禁", "切勿"):
		return model.ModalityMustNot
	case containsAny(l, "must ", "always ", "have to ", "has to ", "need to ", "needs to ",
		"required to", "be sure to", "make sure", "必须", "务必", "一定要", "务必"):
		return model.ModalityMust
	case containsAny(l, "should not", "shouldn't", "不该", "不应"):
		return model.ModalityShouldNot
	case containsAny(l, "should ", "ought to", "recommended", "prefer", "建议", "应当", "应该", "优先"):
		return model.ModalityShould
	case containsAny(l, "may ", "can ", "could ", "optional", "可以", "可选"):
		return model.ModalityMay
	}
	return ""
}

func extractCondition(s string) (cond, rest string) {
	l := strings.ToLower(s)
	// Pattern: "if <cond>, <rest>" / "when <cond>, <rest>"
	for _, kw := range []string{"if ", "when ", "where ", "如果", "若", "一旦"} {
		if idx := indexOfWord(l, kw); idx >= 0 {
			tail := s[idx+len(kw):]
			if comma := findClauseSplit(tail); comma >= 0 {
				return strings.TrimSpace(tail[:comma]), strings.TrimSpace(tail[comma+1:])
			}
		}
	}
	// Pattern: "<rest> when/if <cond>" (trailing condition).
	for _, kw := range []string{" when ", " if ", " whenever ", " unless ", "时，", "时:"} {
		if idx := strings.Index(l, kw); idx >= 0 {
			return strings.TrimSpace(s[idx+len(kw):]), strings.TrimSpace(s[:idx])
		}
	}
	return "", s
}

func indexOfWord(l, kw string) int {
	idx := strings.Index(l, kw)
	if idx < 0 {
		return -1
	}
	// Keyword must start a clause.
	if idx == 0 || strings.ContainsRune(",.;:!?\n", rune(l[idx-1])) || l[idx-1] == ' ' {
		// " when " handled separately; require clause start for if/when
		if idx == 0 || strings.ContainsRune(",.;:!?\n", rune(l[idx-1])) {
			return idx
		}
	}
	return -1
}

func findClauseSplit(s string) int {
	for i, r := range s {
		switch r {
		case ',', ';', '，', '；', ':', '：':
			return i
		}
	}
	return -1
}

func normalizeAction(s string, mod model.Modality) string {
	s = strings.TrimSpace(strings.TrimRight(s, ".,;。；"))
	repl := strings.NewReplacer(
		"you should not ", "", "you must not ", "", "you should ", "", "you must ", "",
		"you may ", "", "you can ", "", "you ", "",
		"the agent should ", "", "the agent must ", "", "the agent ", "",
		"don't ", "", "dont ", "", "do not ", "", "never ", "", "must not ", "",
		"cannot ", "", "can not ", "", "must ", "", "should not ", "", "should ", "",
		"may ", "", "can ", "", "always ", "", "first ", "", "then ", "", "also ", "", "the ", "",
	)
	s = repl.Replace(strings.ToLower(s))
	s = strings.TrimSpace(s)
	return s
}

func subjectOf(s string) string {
	// Prefer canonical call targets: verify(vehicle.identity) -> verify.
	for _, tok := range strings.Fields(normalizeAction(s, "")) {
		if i := strings.IndexByte(tok, '('); i > 0 && strings.HasSuffix(tok, ")") {
			return tok[:i]
		}
	}
	// Or dotted identifiers: vehicle.identity.
	for _, tok := range strings.Fields(normalizeAction(s, "")) {
		if strings.Contains(tok, ".") && isIdentifier(tok) {
			return tok
		}
	}
	return ""
}

// appendFlowStep adds an execution step derived from a modal/rule sentence.
func appendFlowStep(steps []model.Step, cond, rest string, mod model.Modality) []model.Step {
	// Prohibitions are constraints, not execution steps.
	if mod == model.ModalityMustNot || mod == model.ModalityShouldNot {
		return steps
	}
	action := normalizeAction(rest, mod)
	if action == "" {
		return steps
	}
	step := model.Step{Action: action, Condition: normalizeCondition(cond)}
	step.Terminal = isTerminalAction(action)
	return append(steps, step)
}

func isTerminalAction(a string) bool {
	l := strings.ToLower(a)
	return strings.Contains(l, "stop") || strings.Contains(l, "output ") || l == "output" ||
		strings.Contains(l, "停止") || strings.Contains(l, "输出结果")
}

func normalizeCondition(c string) string {
	c = strings.TrimSpace(strings.TrimRight(c, ".,;。；,"))
	return strings.ToLower(c)
}

func isIdentifier(tok string) bool {
	if tok == "" {
		return false
	}
	for i, r := range tok {
		ok := r == '_' || r == '.' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || (r >= '0' && r <= '9' && i > 0)
		if !ok {
			return false
		}
	}
	return true
}

func isSafety(s string, mod model.Modality) bool {
	if mod == model.ModalityMustNot {
		return containsAny(strings.ToLower(s), "safe", "danger", "risk", "harm", "security",
			"diagnos", "assum", "promise", "refund", "payment", "charge", "delete", "drop",
			"erase", "credential", "secret", "token", "password",
			"安全", "风险", "危险", "假设", "猜测", "承诺", "退款", "支付", "删除", "密码")
	}
	return false
}

func isInstructional(s string) bool {
	l := strings.ToLower(s)
	return containsAny(l, "first", "then", "next", "after", "before", "verify", "check", "collect",
		"analyze", "retrieve", "search", "ask", "output", "produce", "run", "use ", "步骤", "先", "再",
		"然后", "最后", "验证", "检查", "输出")
}

func layerFor(kind string) string {
	switch kind {
	case "knowledge", "examples", "notes", "other":
		return "reference"
	case "rules", "instructions":
		return "procedure"
	}
	return "core"
}

func splitNameDesc(item string) (string, string) {
	if i := strings.IndexAny(item, ":：-—"); i > 0 {
		return strings.TrimSpace(item[:i]), strings.TrimSpace(item[i+1:])
	}
	return strings.TrimSpace(item), ""
}

func cleanToolName(s string) string {
	s = strings.Trim(s, "`*\"' ")
	if i := strings.IndexByte(s, ' '); i > 0 {
		s = s[:i]
	}
	return strings.Trim(s, "`*\"'(),.:")
}

var knownToolNames = []string{
	"web_search", "search", "browser", "read_file", "write_file", "edit_file", "bash",
	"python", "node", "grep", "glob", "repair_manual", "database", "api",
}

// toolPhrases maps natural phrases to canonical tool identifiers.
var toolPhrases = []struct{ phrase, tool string }{
	{"search the web", "web_search"},
	{"web search", "web_search"},
	{"search online", "web_search"},
	{"repair manual", "repair_manual"},
	{"knowledge base", "knowledge_base"},
	{"kb search", "kb_search"},
}

func extractToolMentions(body string) []string {
	var out []string
	seen := map[string]bool{}
	lower := strings.ToLower(body)
	for _, tp := range toolPhrases {
		if strings.Contains(lower, tp.phrase) && !seen[tp.tool] {
			seen[tp.tool] = true
			out = append(out, tp.tool)
		}
	}
	// Backticked mentions.
	for _, seg := range strings.Split(body, "`") {
		seg = strings.TrimSpace(seg)
		if seg != "" && isIdentifier(seg) && !seen[seg] && looksLikeTool(seg) {
			seen[seg] = true
			out = append(out, seg)
		}
	}
	l := lower
	for _, t := range knownToolNames {
		if strings.Contains(l, t) && !seen[t] {
			// Avoid a bare "search" duplicate when web_search was detected.
			if t == "search" && seen["web_search"] {
				continue
			}
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}

func looksLikeTool(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "search") || strings.Contains(l, "tool") || strings.Contains(l, "script") ||
		strings.Contains(l, "manual") || strings.Contains(l, "api") || strings.Contains(l, "file")
}

func inferGoal(ir *model.SkillIR, steps []model.Step) string {
	if ir.Meta.Description != "" {
		return firstSentence(ir.Meta.Description)
	}
	// The leading WHEN clause of the first rule often states the objective:
	// "When diagnosing a vehicle problem, ..." -> "diagnose a vehicle problem".
	if len(ir.Rules) > 0 && looksLikeObjective(ir.Rules[0].When) {
		return strings.TrimSpace(strings.TrimSuffix(ir.Rules[0].When, ","))
	}
	if len(steps) > 0 {
		return steps[0].Action
	}
	return strings.ReplaceAll(ir.Meta.Name, "-", " ")
}

// looksLikeObjective rejects plain conditions ("the input is incomplete") and
// accepts gerund/verb phrases ("diagnosing a vehicle problem").
func looksLikeObjective(when string) bool {
	w := strings.ToLower(strings.TrimSpace(when))
	if w == "" {
		return false
	}
	first := strings.Fields(w)[0]
	if strings.HasSuffix(first, "ing") {
		return true
	}
	return containsAny(first, "diagnos", "repair", "resolv", "handl", "process", "analyz",
		"check", "creat", "writ", "build", "generat", "review", "investigat")
}

func baseName(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

func extOf(p string) string {
	if i := strings.LastIndexByte(p, '.'); i >= 0 {
		return p[i:]
	}
	return ""
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
