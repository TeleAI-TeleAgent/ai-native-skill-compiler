package optimizer

import (
	"context"
	"fmt"
	"strings"

	"asc/internal/model"
	"asc/internal/semantic"
)

// HeuristicOptimizer is the deterministic offline optimizer. It performs the
// V0.1 optimizations: semantic deduplication, instruction reorganization,
// priority extraction, context layering and redundancy elimination.
type HeuristicOptimizer struct{}

// Optimize applies deterministic optimizations to the IR.
func (HeuristicOptimizer) Optimize(_ context.Context, _, current *model.SkillIR, profile string, _ []model.Issue) (*model.SkillIR, error) {
	out := *current // shallow copy; slices rebuilt below
	out.Policies = dedupePolicies(current.Policies)
	out.Policies = sortPolicies(out.Policies)
	out.Rules = dedupeRules(current.Rules)
	out.Constraints = dedupeConstraints(current.Constraints)
	out.Flows = compactFlows(current.Flows)
	out.Knowledge = dedupeKnowledge(current.Knowledge, out.Policies, profile)
	out.Tools = attachToolUse(current.Tools, out.Policies, out.Rules)
	semantic.NormalizeIDs(&out)
	return &out, nil
}

func dedupePolicies(ps []model.Policy) []model.Policy {
	var out []model.Policy
	seen := map[string]int{}
	for _, p := range ps {
		k := string(p.Modality) + "|" + semantic.NormalizeKey(p.Action) + "|" + semantic.NormalizeKey(p.Condition)
		if idx, ok := seen[k]; ok {
			// Exact duplicate: merge safety flag and origins.
			out[idx].Safety = out[idx].Safety || p.Safety
			out[idx].Origin = append(out[idx].Origin, p.Origin...)
			continue
		}
		seen[k] = len(out)
		cp := p
		out = append(out, cp)
	}

	// Merge same polarity + subject + condition, keeping the strongest modality.
	merged := map[string]int{}
	var final []model.Policy
	for _, p := range out {
		polarity := "may"
		switch p.Modality {
		case model.ModalityMust, model.ModalityShould:
			polarity = "pos"
		case model.ModalityMustNot, model.ModalityShouldNot:
			polarity = "neg"
		}
		subject := strings.ToLower(p.Subject)
		k := polarity + "|" + subject + "|" + semantic.NormalizeKey(p.Condition)
		if subject == "" {
			k = polarity + "||" + semantic.NormalizeKey(p.Action)
		}
		if idx, ok := merged[k]; ok {
			if policyStrength(p.Modality) > policyStrength(final[idx].Modality) {
				p.Origin = append(final[idx].Origin, p.Origin...)
				final[idx] = p
			} else {
				final[idx].Safety = final[idx].Safety || p.Safety
				final[idx].Origin = append(final[idx].Origin, p.Origin...)
			}
			continue
		}
		merged[k] = len(final)
		final = append(final, p)
	}
	return final
}

func policyStrength(m model.Modality) int {
	switch m {
	case model.ModalityMust, model.ModalityMustNot:
		return 3
	case model.ModalityShould, model.ModalityShouldNot:
		return 2
	default:
		return 1
	}
}

// policyPriority implements SAFETY > HARD > SOFT > MAY ordering.
func policyPriority(p model.Policy) int {
	switch {
	case p.Safety && p.Modality.Hard():
		return 0
	case p.Modality.Hard():
		return 1
	case p.Modality == model.ModalityShould || p.Modality == model.ModalityShouldNot:
		return 2
	default:
		return 3
	}
}

func sortPolicies(ps []model.Policy) []model.Policy {
	out := append([]model.Policy{}, ps...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && policyPriority(out[j]) < policyPriority(out[j-1]); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	for i := range out {
		out[i].ID = fmt.Sprintf("P%02d", i+1)
	}
	return out
}

func dedupeRules(rs []model.Rule) []model.Rule {
	var out []model.Rule
	seen := map[string]bool{}
	for _, r := range rs {
		k := semantic.NormalizeKey(r.When) + "|" + semantic.NormalizeKey(r.Then)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, r)
	}
	for i := range out {
		out[i].ID = fmt.Sprintf("R%02d", i+1)
	}
	return out
}

func dedupeConstraints(cs []model.Constraint) []model.Constraint {
	var out []model.Constraint
	seen := map[string]bool{}
	for _, c := range cs {
		k := string(c.Modality) + "|" + semantic.NormalizeKey(c.Expr)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, c)
	}
	for i := range out {
		out[i].ID = fmt.Sprintf("C%02d", i+1)
	}
	return out
}

func compactFlows(fs []model.Flow) []model.Flow {
	var out []model.Flow
	for _, f := range fs {
		var steps []model.Step
		for _, s := range f.Steps {
			if len(steps) > 0 && semantic.NormalizeKey(steps[len(steps)-1].Action) == semantic.NormalizeKey(s.Action) {
				continue
			}
			steps = append(steps, s)
		}
		out = append(out, model.Flow{ID: f.ID, Name: f.Name, Steps: steps})
	}
	return out
}

func dedupeKnowledge(ks []model.Knowledge, ps []model.Policy, profile string) []model.Knowledge {
	policyText := map[string]bool{}
	for _, p := range ps {
		policyText[semantic.NormalizeKey(p.Action)] = true
	}
	var out []model.Knowledge
	seen := map[string]bool{}
	for _, k := range ks {
		key := semantic.NormalizeKey(k.Content)
		if key == "" || seen[key] {
			continue
		}
		// Redundancy elimination: knowledge that merely restates a policy has no
		// execution value. Aggressive drops it, balanced keeps core layers only.
		if policyText[key] {
			if profile == "aggressive" || (profile == "balanced" && k.Layer != "core") {
				continue
			}
		}
		seen[key] = true
		out = append(out, k)
	}
	for i := range out {
		out[i].ID = fmt.Sprintf("K%02d", i+1)
	}
	return out
}

func attachToolUse(tools []model.Tool, ps []model.Policy, rs []model.Rule) []model.Tool {
	out := append([]model.Tool{}, tools...)
	for i := range out {
		name := strings.ToLower(out[i].Name)
		if out[i].Use != "" || name == "" {
			continue
		}
		aliases := toolAliases(name)
		for _, p := range ps {
			action := strings.ToLower(p.Action)
			if strings.Contains(action, name) || strings.Contains(strings.ToLower(p.Subject), name) ||
				matchAny(action, aliases) {
				use := "USE " + name
				switch {
				case p.Condition != "":
					use += " WHEN " + p.Condition
				case p.Modality == model.ModalityMust || p.Modality == model.ModalityShould:
					use += " FIRST"
				}
				out[i].Use = use
				break
			}
		}
		if out[i].Use == "" {
			for _, r := range rs {
				if (strings.Contains(strings.ToLower(r.Then), name) || matchAny(strings.ToLower(r.Then), aliases)) && r.When != "" {
					out[i].Use = "USE " + name + " WHEN " + r.When
					break
				}
			}
		}
	}
	return out
}

// toolAliases maps canonical tool ids to natural phrases that refer to them.
func toolAliases(name string) []string {
	switch name {
	case "web_search":
		return []string{"search web", "search the web", "web search", "search online"}
	case "repair_manual":
		return []string{"repair manual", "manual"}
	case "knowledge_base":
		return []string{"knowledge base", "kb"}
	case "kb_search":
		return []string{"knowledge base", "kb"}
	}
	return nil
}

func matchAny(s string, subs []string) bool {
	for _, sub := range subs {
		if sub != "" && strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
