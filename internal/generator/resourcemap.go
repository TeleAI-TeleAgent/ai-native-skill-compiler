package generator

import (
	"fmt"
	"strings"

	"asc/internal/model"
)

// writeResourceMap renders the P2 registry section: short codes for CASE-
// selected resources plus the on-demand load directive. The map is machine-
// parsed by resource.ParseRegistry; the model only sees short codes and the
// directive.
func writeResourceMap(b *strings.Builder, ir *model.SkillIR) {
	decisionIDs := map[string]bool{}
	for _, d := range ir.Decisions {
		decisionIDs[d.ID] = true
	}
	flowIDs := map[string]bool{}
	for _, f := range ir.Flows {
		flowIDs[f.ID] = true
	}
	type entry struct{ code, path string }
	var entries []entry
	for _, r := range ir.Resources {
		switch {
		case r.Kind == "knowledge" && usedByAnyID(r.UsedBy, decisionIDs):
			entries = append(entries, entry{r.ID, knowledgeSource(ir, r.ID)})
		case r.Kind == "file" && r.Path != "" && usedByAnyID(r.UsedBy, flowIDs):
			entries = append(entries, entry{r.ID, r.Path})
		}
	}
	if len(entries) == 0 {
		return
	}
	b.WriteString("## Resource Map\n\n")
	b.WriteString("<!-- registry-resolve: resolve short codes through this map (deterministically); load ONLY the resource selected by the active CASE; follow it as the authority. -->\n\n")
	b.WriteString("```asc\n")
	for _, e := range entries {
		if e.path == "" {
			continue
		}
		fmt.Fprintf(b, "%s = %s\n", e.code, e.path)
	}
	b.WriteString("```\n\n")
}

func usedByAnyID(usedBy []string, set map[string]bool) bool {
	for _, u := range usedBy {
		if set[u] {
			return true
		}
	}
	return false
}

func knowledgeSource(ir *model.SkillIR, id string) string {
	for _, k := range ir.Knowledge {
		if k.ID == id && k.Source != "" {
			return k.Source
		}
	}
	return ""
}
