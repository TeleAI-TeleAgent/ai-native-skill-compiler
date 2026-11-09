package semantic

import "strings"

// semanticUnit kinds. Knowledge segmentation must operate on semantic units
// (whole tables, whole code blocks, whole list items, whole paragraphs) —
// never on sentences: sentence splitting truncates paths ("calculator.py"),
// decimals ("0.85") and shreds example tables into meaningless rows.
const (
	UnitCode      = "code"
	UnitTable     = "table"
	UnitList      = "list"
	UnitParagraph = "paragraph"
)

// SemanticUnit is one atomic, meaning-preserving block of a skill body.
type SemanticUnit struct {
	Kind string
	Text string
}

// SplitSemanticUnits splits a markdown section body into atomic semantic
// units: fenced code blocks, tables, list items and paragraphs. Units are
// never split further by sentence.
func SplitSemanticUnits(body string) []SemanticUnit {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	var units []SemanticUnit

	var codeBuf, tableBuf, paraBuf []string
	inCode := false
	fence := ""

	flushTable := func() {
		if len(tableBuf) > 0 {
			units = append(units, SemanticUnit{UnitTable, strings.Join(tableBuf, "\n")})
			tableBuf = nil
		}
	}
	flushPara := func() {
		if len(paraBuf) > 0 {
			units = append(units, SemanticUnit{UnitParagraph, strings.Join(paraBuf, " ")})
			paraBuf = nil
		}
	}
	flushAll := func() { flushPara(); flushTable() }

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Fenced code blocks are atomic.
		if !inCode && (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) {
			flushAll()
			inCode = true
			fence = trimmed[:3]
			codeBuf = []string{line}
			continue
		}
		if inCode {
			codeBuf = append(codeBuf, line)
			if strings.HasPrefix(trimmed, fence) {
				units = append(units, SemanticUnit{UnitCode, strings.Join(codeBuf, "\n")})
				codeBuf = nil
				inCode = false
				fence = ""
			}
			continue
		}

		// Blank line ends the current paragraph/table.
		if trimmed == "" {
			flushAll()
			continue
		}

		// Table rows accumulate into one table unit.
		if strings.HasPrefix(trimmed, "|") {
			flushPara()
			tableBuf = append(tableBuf, trimmed)
			continue
		}
		flushTable()

		// Headings inside a body (defensive): they belong to outer splitting.
		if strings.HasPrefix(trimmed, "#") {
			flushPara()
			continue
		}

		// List items stay whole (including bold markers, code spans, tables
		// written inline are rare; a leading '-'/'*'/'N.' marks the item).
		if isListItemLine(trimmed) {
			flushPara()
			units = append(units, SemanticUnit{UnitList, trimmed})
			continue
		}

		paraBuf = append(paraBuf, trimmed)
	}
	flushAll()
	if inCode && len(codeBuf) > 0 {
		// Unterminated fence: keep it as one unit anyway.
		units = append(units, SemanticUnit{UnitCode, strings.Join(codeBuf, "\n")})
	}
	return units
}

func isListItemLine(t string) bool {
	if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
		return true
	}
	// Numbered item: "1. " / "12) "
	if len(t) >= 3 && t[0] >= '0' && t[0] <= '9' {
		i := 0
		for i < len(t) && t[i] >= '0' && t[i] <= '9' {
			i++
		}
		if i < len(t) && (t[i] == '.' || t[i] == ')') && i+1 < len(t) && t[i+1] == ' ' {
			return true
		}
	}
	return false
}

// IsExampleIntro reports whether a unit is a bare "example:" lead-in that
// should be merged with the table/code block that follows it.
func IsExampleIntro(text string) bool {
	t := strings.TrimRight(strings.TrimSpace(text), "：: ，,")
	lower := strings.ToLower(t)
	return lower == "示例" || lower == "例子" || lower == "example" ||
		lower == "examples" || lower == "for example" || lower == "e.g" ||
		strings.HasPrefix(lower, "示例如下") || strings.HasPrefix(lower, "例如") ||
		(strings.HasSuffix(lower, "示例") || strings.HasSuffix(lower, "example")) && len([]rune(t)) < 40
}
