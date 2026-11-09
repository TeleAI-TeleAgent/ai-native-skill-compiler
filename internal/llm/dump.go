package llm

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Head returns the first n runes of a raw model response for error context
// (deploy feedback P4a: decode failures were opaque).
func Head(raw string, n int) string {
	r := []rune(strings.ReplaceAll(raw, "\n", " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "..."
}

// MaybeDump writes the full raw response to a temp file when
// ASC_DUMP_LLM_RESPONSE is truthy, so failures can be analyzed offline.
func MaybeDump(stage, raw string) string {
	v := strings.ToLower(os.Getenv("ASC_DUMP_LLM_RESPONSE"))
	if v == "" || v == "0" || v == "false" || v == "no" {
		return ""
	}
	name := fmt.Sprintf("asc-llm-dump-%s-%d.txt", stage, time.Now().UnixNano())
	path := filepath.Join(os.TempDir(), name)
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		return ""
	}
	return path
}
