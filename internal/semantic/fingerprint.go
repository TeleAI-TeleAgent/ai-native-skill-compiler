package semantic

import (
	"regexp"
	"sort"
	"strings"
)

// Fingerprint helpers shared by the analyzer, guard and validator: they turn
// a rule's text into a canonical identifier-word set so equivalent-but-
// rephrased rules can be matched deterministically.

var wordRe = regexp.MustCompile(`[a-zA-Z0-9]+`)

// fingerprintStopwords carry no predicate identity of their own.
var fingerprintStopwords = map[string]bool{
	"must": true, "should": true, "may": true, "when": true, "then": true,
	"else": true, "and": true, "or": true, "not": true, "the": true,
	"for": true, "with": true, "from": true, "that": true, "this": true,
	"only": true, "first": true, "step": true, "before": true, "after": true,
	"always": true, "never": true, "all": true, "any": true, "into": true,
	"are": true, "was": true, "were": true, "than": true, "more": true,
	"less": true, "equal": true, "equals": true, "status": true, "level": true,
}

// CoreFingerprint extracts the sorted identifier-word set of a rule.
// "verify(vehicle.identity)" and "verify vehicle identity" fingerprint alike.
func CoreFingerprint(parts ...string) string {
	set := map[string]bool{}
	for _, part := range parts {
		for _, w := range wordRe.FindAllString(strings.ToLower(part), -1) {
			if len(w) >= 3 && !fingerprintStopwords[w] {
				set[w] = true
			}
		}
	}
	words := make([]string, 0, len(set))
	for w := range set {
		words = append(words, w)
	}
	sort.Strings(words)
	return strings.Join(words, "+")
}

// CoresMatch reports containment: either fingerprint's word set is a subset
// of the other's (both non-empty).
func CoresMatch(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aset := wordSet(a)
	bset := wordSet(b)
	aSub, bSub := true, true
	for w := range aset {
		if !bset[w] {
			aSub = false
		}
	}
	for w := range bset {
		if !aset[w] {
			bSub = false
		}
	}
	return aSub || bSub
}

// CoresOverlap reports meaningful overlap: at least half of the smaller
// fingerprint's words (minimum one).
func CoresOverlap(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aset := wordSet(a)
	inter, min := 0, 0
	for _, w := range strings.Split(b, "+") {
		if aset[w] {
			inter++
		}
		min++
	}
	if len(aset) < min {
		min = len(aset)
	}
	if min <= 1 {
		return inter >= 1
	}
	return inter >= (min+1)/2
}

// GenericBridgeWords are too common to bridge two different rules alone.
var GenericBridgeWords = map[string]bool{
	"user": true, "data": true, "value": true, "result": true, "output": true,
	"system": true, "agent": true, "skill": true, "item": true, "field": true,
	"content": true, "text": true, "case": true, "action": true, "using": true,
}

// CoresShareSpecificWord reports at least one shared specific (>=4 chars,
// non-generic) word — a loose bridge for explicitation detection.
func CoresShareSpecificWord(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	bset := wordSet(b)
	for _, w := range strings.Split(a, "+") {
		if bset[w] && len(w) >= 4 && !GenericBridgeWords[w] {
			return true
		}
	}
	return false
}

func wordSet(s string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Split(s, "+") {
		set[w] = true
	}
	return set
}
