package parser

import "strings"

// Section is a markdown section split by headings.
type Section struct {
	Level   int
	Heading string
	Body    string
	Lines   []string
}

// SplitMarkdown splits a markdown body into sections by ATX headings (#).
// The text before the first heading (if any) is returned as a section with an
// empty heading.
func SplitMarkdown(body string) []Section {
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	var sections []Section
	var cur *Section
	var preamble []string

	flush := func() {
		if cur != nil {
			cur.Body = strings.TrimSpace(strings.Join(cur.Lines, "\n"))
			sections = append(sections, *cur)
			cur = nil
		}
	}

	inFence := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
		}
		if !inFence && strings.HasPrefix(trimmed, "#") {
			level := 0
			for level < len(trimmed) && trimmed[level] == '#' {
				level++
			}
			if level <= len(trimmed) && (level == len(trimmed) || trimmed[level] == ' ') {
				flush()
				cur = &Section{
					Level:   level,
					Heading: strings.TrimSpace(strings.TrimLeft(trimmed, "# ")),
				}
				continue
			}
		}
		if cur != nil {
			cur.Lines = append(cur.Lines, line)
		} else {
			preamble = append(preamble, line)
		}
	}
	flush()
	if len(strings.TrimSpace(strings.Join(preamble, "\n"))) > 0 {
		sections = append([]Section{{Level: 0, Heading: "", Body: strings.TrimSpace(strings.Join(preamble, "\n"))}}, sections...)
	}
	return sections
}

// HeadingAliases classifies a heading into a canonical section kind.
func HeadingAliases(h string) string {
	s := strings.ToLower(strings.TrimSpace(h))
	switch {
	case s == "":
		return "preamble"
	case containsAny(s, "goal", "objective", "purpose", "目标", "目的"):
		return "goal"
	case containsAny(s, "required", "inputs", "input", "前置", "输入", "必需"):
		return "inputs"
	case containsAny(s, "instruction", "step", "procedure", "workflow", "flow", "说明", "步骤", "流程"):
		return "instructions"
	case containsAny(s, "rule", "policy", "constraint", "规则", "约束", "策略"):
		return "rules"
	case containsAny(s, "tool", "script", "工具", "脚本"):
		return "tools"
	case containsAny(s, "knowledge", "background", "reference", "知识", "背景", "参考"):
		return "knowledge"
	case containsAny(s, "output", "result", "输出", "结果"):
		return "output"
	case containsAny(s, "error", "exception", "异常", "错误"):
		return "errors"
	case containsAny(s, "example", "示例", "例子"):
		return "examples"
	case containsAny(s, "note", "attention", "caution", "注意"):
		return "notes"
	}
	return "other"
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// ListItems returns the top-level list items of a markdown block.
func ListItems(body string) []string {
	var items []string
	var cur strings.Builder
	flush := func() {
		if t := strings.TrimSpace(cur.String()); t != "" {
			items = append(items, t)
		}
		cur.Reset()
	}
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || (len(trimmed) > 2 && trimmed[0] >= '0' && trimmed[0] <= '9' && strings.HasPrefix(trimmed[1:], ". ")) {
			flush()
			cur.WriteString(strings.TrimSpace(strings.TrimLeft(trimmed, "-*0123456789. ")))
			continue
		}
		if trimmed != "" && cur.Len() > 0 {
			cur.WriteString(" ")
			cur.WriteString(trimmed)
		}
	}
	flush()
	return items
}
