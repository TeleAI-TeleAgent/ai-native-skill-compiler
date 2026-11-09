// Package generator renders an optimized Skill IR back into a standard,
// executable SKILL.md written in AI-native pseudocode, plus compiler metadata.
package generator

import (
	"fmt"
	"strings"

	"asc/internal/model"
)

// PseudocodeOptions controls SKILL.md generation.
type PseudocodeOptions struct {
	CompilerVersion string
	Profile         string
	Engine          string
	RawFrontMatter  string
	Files           []model.FileRef
	// RefMode controls reference rendering:
	//   native (default) - in-doc IDs + native relative paths (final plan P0)
	//   full             - full skill:// URIs everywhere (v0.1.x behavior)
	//   registry         - Resource Map section + on-demand load directive (P2)
	RefMode string
	// QualityMode keeps fidelity rendering (full [reference] layer tags);
	// balanced mode compacts them to [ref].
	QualityMode bool
}

// RenderSKILL renders the optimized IR into an AI-native pseudocode SKILL.md.
// The output is still a standard markdown skill: runtimes that do not know
// about the compiler can consume it unchanged.
func RenderSKILL(ir *model.SkillIR, fm map[string]any, opts PseudocodeOptions) string {
	var b strings.Builder
	reg := BuildURIRegistry(ir, "", opts.Files)
	native := opts.RefMode != "full"
	reg.Native = native

	// Frontmatter: preserve the original block verbatim (incl. quoting).
	if strings.TrimSpace(opts.RawFrontMatter) != "" {
		fmt.Fprintf(&b, "---\n%s\n---\n\n", strings.TrimSpace(opts.RawFrontMatter))
	} else if len(fm) > 0 {
		b.WriteString("---\n")
		for k, v := range fm {
			switch val := v.(type) {
			case nil:
				fmt.Fprintf(&b, "%s:\n", k)
			case []string:
				fmt.Fprintf(&b, "%s:\n", k)
				for _, item := range val {
					fmt.Fprintf(&b, "  - %s\n", item)
				}
			default:
				fmt.Fprintf(&b, "%s: %v\n", k, val)
			}
		}
		b.WriteString("---\n\n")
	}

	title := displayTitle(ir)
	fmt.Fprintf(&b, "# %s\n\n", title)
	fmt.Fprintf(&b, "<!-- compiled by ai-skill-compiler %s | engine=%s | profile=%s | ir=%s -->\n\n",
		opts.CompilerVersion, opts.Engine, opts.Profile, ir.IRVersion)
	// Execution contract: imperative pseudocode flows can seduce the model
	// into executing instead of answering the task as asked (bench finding:
	// a compiled skill answered with live execution instead of the requested
	// plan). One line, no token cost, restores task-format compliance.
	b.WriteString("<!-- CONTRACT: this document is the skill's instruction SPECIFICATION. Execute its flows only when the user task requests execution; when the task asks for a plan/report/answer, produce that deliverable (citing rules by ID) without performing the actions. -->\n\n")

	if opts.RefMode == "registry" && len(ir.Resources) > 0 {
		writeResourceMap(&b, ir)
	}

	if ir.Goal.Statement != "" {
		writeSection(&b, "GOAL", block("GOAL "+ir.Goal.Statement))
	}

	if len(ir.Inputs) > 0 {
		var lines []string
		for _, in := range ir.Inputs {
			flag := "OPTIONAL"
			if in.Required {
				flag = "REQUIRED"
			}
			line := "INPUT " + in.Name + " " + flag
			if in.Description != "" {
				line += " // " + in.Description
			}
			lines = append(lines, line)
		}
		writeSection(&b, "REQUIRED INPUTS", block(lines...))
	}

	// SAFETY first (design doc §15.4 priority extraction).
	safetyPolicies, otherPolicies := splitSafety(ir.Policies)
	if len(safetyPolicies) > 0 {
		writeSection(&b, "SAFETY", block(policyLines(safetyPolicies, reg)...))
	}
	if len(otherPolicies) > 0 {
		writeSection(&b, "POLICY", block(policyLines(otherPolicies, reg)...))
	}
	if len(ir.Constraints) > 0 {
		var lines []string
		for _, c := range ir.Constraints {
			line := string(c.Modality) + " " + c.Expr
			if c.Reason != "" {
				line += " // " + c.Reason
			}
			if reg.Native {
				line += " // " + c.ID
			} else if u := reg.URI(c.ID); u != "" {
				line += " // " + u
			}
			lines = append(lines, line)
		}
		writeSection(&b, "CONSTRAINTS", block(lines...))
	}
	if len(ir.Rules) > 0 {
		var lines []string
		for _, r := range ir.Rules {
			if reg.Native && r.ID != "" {
				lines = append(lines, "RULE "+r.ID)
			} else if u := reg.URI(r.ID); u != "" {
				lines = append(lines, "RULE "+u)
			}
			if r.When != "" {
				lines = append(lines, "    WHEN "+r.When)
			}
			lines = append(lines, "    THEN "+r.Then)
			if r.Else != "" {
				lines = append(lines, "    ELSE "+r.Else)
			}
		}
		writeSection(&b, "RULES", block(lines...))
	}
	for _, f := range ir.Flows {
		name := f.Name
		if name == "" {
			name = f.ID
		}
		writeSection(&b, "FLOW", block(flowLines(f, name, reg)...))
	}
	if len(ir.Decisions) > 0 {
		var lines []string
		for _, d := range ir.Decisions {
			decideID := reg.URI(d.ID)
			if reg.Native {
				decideID = d.ID
			}
			lines = append(lines, "DECIDE "+decideID+" "+d.On)
			for _, o := range d.Options {
				lines = append(lines, "    CASE "+o.When+" -> "+o.Then)
			}
		}
		writeSection(&b, "DECISIONS", block(lines...))
	}
	if len(ir.Tools) > 0 {
		writeSection(&b, "TOOLS", block(toolLines(ir.Tools, reg)...))
	}
	if len(ir.Memory) > 0 {
		var lines []string
		for _, m := range ir.Memory {
			for _, r := range m.Read {
				lines = append(lines, "READ "+r)
			}
			for _, w := range m.Write {
				lines = append(lines, "WRITE "+w)
			}
		}
		writeSection(&b, "MEMORY", block(lines...))
	}
	if len(ir.Knowledge) > 0 {
		var lines []string
		for _, k := range ir.Knowledge {
			layer := k.Layer
			if layer == "" {
				layer = "reference"
			}
			layerTag := layer
			if reg.Native && !opts.QualityMode && layer == "reference" {
				layerTag = "ref"
			}
			kID := reg.URI(k.ID)
			if reg.Native {
				kID = k.ID
			}
			header := "KNOWLEDGE " + kID + " [" + layerTag + "]"
			if k.Topic != "" {
				header += " // " + k.Topic
			}
			lines = append(lines, header)
			for _, ln := range strings.Split(strings.TrimSpace(k.Content), "\n") {
				lines = append(lines, "    "+ln)
			}
		}
		writeSection(&b, "KNOWLEDGE", block(lines...))
	}
	if len(ir.Errors) > 0 {
		var lines []string
		for _, e := range ir.Errors {
			lines = append(lines, "ON ERROR")
			if e.When != "" {
				lines = append(lines, "    WHEN "+e.When)
			}
			lines = append(lines, "    "+e.Handling)
		}
		writeSection(&b, "ERROR HANDLING", block(lines...))
	}
	if len(ir.Outputs) > 0 {
		var lines []string
		for _, o := range ir.Outputs {
			name := o.Name
			if name == "" {
				name = o.ID
			}
			lines = append(lines, "OUTPUT "+name+" <- "+o.Content)
		}
		writeSection(&b, "OUTPUT", block(lines...))
	}
	md := b.String()
	// Never rewrite the frontmatter block: it is verbatim metadata.
	body := md
	fmEnd := 0
	if strings.HasPrefix(md, "---\n") {
		if i := strings.Index(md[4:], "\n---"); i >= 0 {
			fmEnd = i + 8
		}
	}
	if fmEnd <= len(md) {
		body = md[fmEnd:]
	}
	if native {
		body = NativeCompress(body, reg)
	} else {
		body = ExpandReferences(body, reg)
		body = ExpandFileRefs(body, reg)
	}
	return md[:fmEnd] + body
}

func displayTitle(ir *model.SkillIR) string {
	name := ir.Meta.Name
	if name == "" {
		name = "skill"
	}
	words := strings.Fields(strings.ReplaceAll(strings.ReplaceAll(name, "-", " "), "_", " "))
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func splitSafety(ps []model.Policy) (safety, other []model.Policy) {
	for _, p := range ps {
		if p.Safety && p.Modality.Hard() {
			safety = append(safety, p)
		} else {
			other = append(other, p)
		}
	}
	return
}

func policyLines(ps []model.Policy, reg *URIRegistry) []string {
	var lines []string
	for _, p := range ps {
		line := string(p.Modality) + " " + p.Action
		if p.Condition != "" {
			line += " WHEN " + trimConditionPrefix(p.Condition)
		}
		// Definition anchor: short ID in native mode, full URI in full mode.
		if reg.Native {
			line += " // " + p.ID
		} else if u := reg.URI(p.ID); u != "" {
			line += " // " + u
		}
		lines = append(lines, line)
	}
	return lines
}

// trimConditionPrefix removes leading WHEN/IF tokens that models sometimes
// include inside the condition field itself.
func trimConditionPrefix(cond string) string {
	c := strings.TrimSpace(cond)
	for {
		lower := strings.ToLower(c)
		if strings.HasPrefix(lower, "when ") {
			c = strings.TrimSpace(c[len("when "):])
			continue
		}
		if strings.HasPrefix(lower, "if ") {
			c = strings.TrimSpace(c[len("if "):])
			continue
		}
		return c
	}
}

func flowLines(f model.Flow, name string, reg *URIRegistry) []string {
	header := "FLOW " + name
	if reg.Native && f.ID != "" && name != f.ID {
		header = "FLOW " + f.ID + " " + name
	} else if reg.Native && f.ID != "" {
		header = "FLOW " + f.ID
	} else if u := reg.URI(f.ID); u != "" {
		header = "FLOW " + u
	}
	lines := []string{header}
	for _, s := range f.Steps {
		if s.Condition != "" {
			lines = append(lines, "    IF "+trimConditionPrefix(s.Condition))
			lines = append(lines, "        "+s.Action)
		} else {
			suffix := ""
			if s.Terminal {
				suffix = " // TERMINAL"
			}
			lines = append(lines, "    "+s.Action+suffix)
		}
	}
	return lines
}

func toolLines(tools []model.Tool, reg *URIRegistry) []string {
	var lines []string
	for i, t := range tools {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, "TOOL "+t.Name)
		if t.Purpose != "" {
			lines = append(lines, "    PURPOSE "+t.Purpose)
		}
		if t.Use != "" {
			lines = append(lines, "    "+t.Use)
		}
		if t.Path != "" {
			path := reg.FileURI(t.Path)
			if reg.Native {
				path = t.Path
			}
			lines = append(lines, "    PATH "+path)
		}
		for _, p := range t.Params {
			req := "optional"
			if p.Required {
				req = "required"
			}
			line := "    PARAM " + p.Name
			if p.Type != "" {
				line += ":" + p.Type
			}
			line += " (" + req + ")"
			lines = append(lines, line)
		}
	}
	return lines
}

func writeSection(b *strings.Builder, title string, body string) {
	fmt.Fprintf(b, "## %s\n\n%s\n\n", title, body)
}

func block(lines ...string) string {
	return "```asc\n" + strings.Join(lines, "\n") + "\n```"
}
