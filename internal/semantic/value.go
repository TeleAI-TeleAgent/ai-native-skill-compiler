package semantic

import (
	"fmt"
	"regexp"
)

// ValueEstimate is the compile-value pre-check (final plan §3): compiling a
// skill only pays off when the source is prose-heavy; rule-dense compact
// skills gain nothing and pay the pseudocode skeleton overhead (bench:
// news-aggregator +103% tokens for zero compliance gain).
type ValueEstimate struct {
	EstimatedTokens int
	ModalStatements int
	Tables          int
	TableRows       int
	CodeBlocks      int
	FileLinks       int
	Recommendation  string // compile | review | skip
	Reason          string
}

var (
	modalRe   = regexp.MustCompile(`(?i)\b(must|never|always|required|forbidden|禁止|必须|不得|不能|不要|务必)\b`)
	mdLinkRe  = regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)
	fenceLine = regexp.MustCompile("(?m)^\\s*(```|~~~)")
	tableLine = regexp.MustCompile(`(?m)^\s*\|`)
)

// EstimateCompileValue computes the conservative compile recommendation for a
// source SKILL.md body. "skip" fires only for small, structure-free prose:
// no tables, no code blocks, no reference-document links (rule-dense small
// skills like scheduler pass because of their mapping tables and refs).
func EstimateCompileValue(sourceMD string) ValueEstimate {
	v := ValueEstimate{EstimatedTokens: len([]rune(sourceMD)) / 4}
	v.ModalStatements = len(modalRe.FindAllString(sourceMD, -1))
	v.FileLinks = len(mdLinkRe.FindAllStringSubmatch(sourceMD, -1))
	v.CodeBlocks = len(fenceLine.FindAllString(sourceMD, -1)) / 2
	v.Tables = len(tableLine.FindAllString(sourceMD, -1))
	v.TableRows = v.Tables

	structured := v.Tables > 0 || v.CodeBlocks > 0 || v.FileLinks > 0
	switch {
	case v.EstimatedTokens < 1500 && !structured:
		v.Recommendation = "skip"
		v.Reason = fmt.Sprintf(
			"small prose-only skill (~%d tokens, no tables/code-blocks/reference links): "+
				"the pseudocode skeleton (~1.5-2.5K tokens) would inflate injection cost "+
				"without measurable compliance gain; keep the original (override with --force)",
			v.EstimatedTokens)
	case v.EstimatedTokens < 2500 && !structured && v.ModalStatements < 8:
		v.Recommendation = "review"
		v.Reason = fmt.Sprintf(
			"small skill (~%d tokens, %d modal statements, little structure): "+
				"compile value is marginal; review the compile report before adopting",
			v.EstimatedTokens, v.ModalStatements)
	default:
		v.Recommendation = "compile"
		v.Reason = fmt.Sprintf(
			"prose-heavy or structured skill (~%d tokens, %d table rows, %d code blocks, %d file links, %d modal statements)",
			v.EstimatedTokens, v.TableRows, v.CodeBlocks, v.FileLinks, v.ModalStatements)
	}
	return v
}
