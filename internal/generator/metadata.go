package generator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"asc/internal/model"
)

// SkillIndex is the routing/progressive-loading index emitted next to the
// compiled skill (design doc §21, §22). It is metadata for skill managers,
// not a new skill format.
type SkillIndex struct {
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Tags        []string   `json:"tags,omitempty"`
	Triggers    []string   `json:"triggers,omitempty"`
	Layers      []Layer    `json:"layers"`
	Resources   []Resource `json:"resources,omitempty"`
}

// Layer describes one progressive-loading layer of the compiled skill.
type Layer struct {
	Level  string `json:"level"` // L0 | L1 | L2 | L3
	Name   string `json:"name"`
	Anchor string `json:"anchor"` // markdown section anchor
}

// Resource is one URI-addressable object of the compiled skill, routed for
// progressive loading (design doc §21/§22).
type Resource struct {
	URI   string `json:"uri"`
	Kind  string `json:"kind"`
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Path  string `json:"path,omitempty"` // package file for skill://.../file/...
	Layer string `json:"layer,omitempty"`
}

// BuildIndex derives the skill index from the optimized IR.
func BuildIndex(ir *model.SkillIR) SkillIndex {
	idx := SkillIndex{
		Name:        ir.Meta.Name,
		Description: ir.Meta.Description,
		Tags:        ir.Meta.Tags,
		Triggers:    ir.Meta.Triggers,
	}
	if len(idx.Tags) == 0 {
		idx.Tags = defaultTags(ir)
	}
	if len(idx.Triggers) == 0 {
		idx.Triggers = defaultTags(ir)
	}
	idx.Layers = []Layer{
		{Level: "L0", Name: "metadata", Anchor: "frontmatter"},
		{Level: "L1", Name: "goal+safety+policy", Anchor: "#goal"},
		{Level: "L2", Name: "rules+flow+tools", Anchor: "#rules"},
		{Level: "L3", Name: "knowledge+references", Anchor: "#knowledge"},
	}
	idx.Resources = buildResources(ir, idx.Name)
	return idx
}

func buildResources(ir *model.SkillIR, skillName string) []Resource {
	reg := BuildURIRegistry(ir, skillName, nil)
	var out []Resource
	for _, f := range ir.Flows {
		out = append(out, Resource{URI: reg.URI(f.ID), Kind: "flow", ID: f.ID, Name: f.Name, Layer: "L2"})
	}
	for _, p := range ir.Policies {
		out = append(out, Resource{URI: reg.URI(p.ID), Kind: "policy", ID: p.ID, Layer: "L1"})
	}
	for _, c := range ir.Constraints {
		out = append(out, Resource{URI: reg.URI(c.ID), Kind: "constraint", ID: c.ID, Layer: "L1"})
	}
	for _, r := range ir.Rules {
		out = append(out, Resource{URI: reg.URI(r.ID), Kind: "rule", ID: r.ID, Layer: "L2"})
	}
	for _, d := range ir.Decisions {
		out = append(out, Resource{URI: reg.URI(d.ID), Kind: "decision", ID: d.ID, Layer: "L2"})
	}
	for _, t := range ir.Tools {
		out = append(out, Resource{URI: reg.URI(t.ID), Kind: "tool", ID: t.ID, Name: t.Name, Path: t.Path, Layer: "L2"})
	}
	for _, k := range ir.Knowledge {
		layer := "L3"
		if k.Layer == "core" {
			layer = "L1"
		} else if k.Layer == "procedure" {
			layer = "L2"
		}
		out = append(out, Resource{URI: reg.URI(k.ID), Kind: "knowledge", ID: k.ID, Name: k.Topic, Layer: layer})
	}
	return out
}

func defaultTags(ir *model.SkillIR) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range splitWords(ir.Meta.Name + " " + ir.Goal.Statement) {
		if len(w) > 2 && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
		if len(out) >= 5 {
			break
		}
	}
	return out
}

func splitWords(s string) []string {
	var out []string
	var cur []rune
	for _, r := range s {
		if r == ' ' || r == '-' || r == '_' || r == '/' || r == ',' {
			if len(cur) > 0 {
				out = append(out, string(cur))
				cur = nil
			}
			continue
		}
		cur = append(cur, r)
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}

// WriteMetadata emits the .skill-compiler metadata directory.
func WriteMetadata(root string, pkg *model.SkillPackage, ir *model.SkillIR, report any, originalEntry []byte) error {
	dir := filepath.Join(root, ".skill-compiler")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	idx := BuildIndex(ir)
	if data, err := json.MarshalIndent(idx, "", "  "); err == nil {
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0o644); err != nil {
			return err
		}
	}
	if data, err := json.MarshalIndent(ir, "", "  "); err == nil {
		if err := os.WriteFile(filepath.Join(dir, "skill.ir.json"), data, 0o644); err != nil {
			return err
		}
	}
	if data, err := json.MarshalIndent(report, "", "  "); err == nil {
		if err := os.WriteFile(filepath.Join(dir, "compile-report.json"), data, 0o644); err != nil {
			return err
		}
	}
	srcDir := filepath.Join(dir, "source")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		return err
	}
	srcName := fmt.Sprintf("%s.%d.md", pkg.EntryFile, time.Now().Unix())
	return os.WriteFile(filepath.Join(srcDir, srcName), originalEntry, 0o644)
}
