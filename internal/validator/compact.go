package validator

import (
	"encoding/json"

	"asc/internal/model"
)

// CompactIR renders the semantic fingerprint view of an IR for validation:
// policies/rules/constraints/tools are kept in full, knowledge content and
// verbose flow detail are reduced to identity. This keeps the L2 prompt small
// and fast without losing the semantics under validation.
func CompactIR(ir *model.SkillIR) string {
	type compactPolicy struct {
		ID        string `json:"id"`
		Modality  string `json:"modality"`
		Action    string `json:"action"`
		Subject   string `json:"subject,omitempty"`
		Condition string `json:"condition,omitempty"`
		Safety    bool   `json:"safety,omitempty"`
	}
	type compactRule struct {
		ID   string `json:"id"`
		When string `json:"when,omitempty"`
		Then string `json:"then"`
	}
	type compactConstraint struct {
		ID       string `json:"id"`
		Modality string `json:"modality"`
		Expr     string `json:"expr"`
		Safety   bool   `json:"safety,omitempty"`
	}
	type compactTool struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Path string `json:"path,omitempty"`
		Use  string `json:"use,omitempty"`
	}
	type compactKnowledge struct {
		ID    string `json:"id"`
		Topic string `json:"topic,omitempty"`
		Layer string `json:"layer,omitempty"`
	}
	type compactFlow struct {
		ID    string   `json:"id"`
		Steps []string `json:"steps"`
	}
	type compact struct {
		Name        string              `json:"name"`
		Goal        string              `json:"goal"`
		Policies    []compactPolicy     `json:"policies,omitempty"`
		Rules       []compactRule       `json:"rules,omitempty"`
		Constraints []compactConstraint `json:"constraints,omitempty"`
		Tools       []compactTool       `json:"tools,omitempty"`
		Knowledge   []compactKnowledge  `json:"knowledge,omitempty"`
		Flows       []compactFlow       `json:"flows,omitempty"`
	}
	c := compact{Name: ir.Meta.Name, Goal: ir.Goal.Statement}
	for _, p := range ir.Policies {
		c.Policies = append(c.Policies, compactPolicy{p.ID, string(p.Modality), p.Action, p.Subject, p.Condition, p.Safety})
	}
	for _, r := range ir.Rules {
		c.Rules = append(c.Rules, compactRule{r.ID, r.When, r.Then})
	}
	for _, ct := range ir.Constraints {
		c.Constraints = append(c.Constraints, compactConstraint{ct.ID, string(ct.Modality), ct.Expr, ct.Safety})
	}
	for _, t := range ir.Tools {
		c.Tools = append(c.Tools, compactTool{t.ID, t.Name, t.Path, t.Use})
	}
	for _, k := range ir.Knowledge {
		c.Knowledge = append(c.Knowledge, compactKnowledge{k.ID, k.Topic, k.Layer})
	}
	for _, f := range ir.Flows {
		var steps []string
		for _, s := range f.Steps {
			steps = append(steps, s.Action)
		}
		c.Flows = append(c.Flows, compactFlow{f.ID, steps})
	}
	data, err := json.Marshal(c)
	if err != nil {
		return ""
	}
	return string(data)
}
