// Package semantic implements the LLM-driven stages of the compiler:
// semantic parsing (source -> IR) and its deterministic offline fallback.
package semantic

import (
	"context"

	"asc/internal/model"
)

// Parser turns a source skill package into Skill IR.
type Parser interface {
	Parse(ctx context.Context, pkg *model.SkillPackage) (*model.SkillIR, error)
}

// ExtractJSON pulls the first balanced JSON object out of an LLM answer.
func ExtractJSON(s string) string {
	start := -1
	depth := 0
	inStr := false
	esc := false
	for i, r := range s {
		if inStr {
			if esc {
				esc = false
			} else if r == '\\' {
				esc = true
			} else if r == '"' {
				inStr = false
			}
			continue
		}
		switch r {
		case '"':
			inStr = true
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			depth--
			if depth == 0 && start >= 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}
