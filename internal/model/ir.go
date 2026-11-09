// Package model defines the Skill IR (Intermediate Representation) and the
// source SkillPackage model used by every compiler stage.
package model

// IRVersion is the version of the Skill IR schema produced by this compiler.
const IRVersion = "0.3"

// Modality is the deontic strength of a policy or constraint.
type Modality string

const (
	ModalityMust      Modality = "MUST"
	ModalityMustNot   Modality = "MUST_NOT"
	ModalityShould    Modality = "SHOULD"
	ModalityShouldNot Modality = "SHOULD_NOT"
	ModalityMay       Modality = "MAY"
)

// ValidModality reports whether m is a known modality.
func ValidModality(m Modality) bool {
	switch m {
	case ModalityMust, ModalityMustNot, ModalityShould, ModalityShouldNot, ModalityMay:
		return true
	}
	return false
}

// Hard reports whether the modality is a hard, non-negotiable constraint.
func (m Modality) Hard() bool {
	return m == ModalityMust || m == ModalityMustNot
}

// Meta is the identity metadata of a skill.
type Meta struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Version      string   `json:"version,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	Triggers     []string `json:"triggers,omitempty"`
	SourceFormat string   `json:"source_format,omitempty"`
}

// Goal is the single purpose of the skill.
type Goal struct {
	Statement string `json:"statement"`
}

// Input is an input the skill expects.
type Input struct {
	Name        string `json:"name"`
	Required    bool   `json:"required"`
	Description string `json:"description,omitempty"`
}

// StateVar is an internal state variable used in conditions.
type StateVar struct {
	Name    string `json:"name"`
	Initial string `json:"initial,omitempty"`
}

// ContextItem is a layered context block (core / procedure / reference).
type ContextItem struct {
	ID      string `json:"id"`
	Layer   string `json:"layer,omitempty"`
	Content string `json:"content"`
}

// Policy is a deontic statement: MUST/MUST_NOT/SHOULD/MAY <action> [WHEN cond].
type Policy struct {
	ID        string   `json:"id"`
	Modality  Modality `json:"modality"`
	Action    string   `json:"action"`
	Subject   string   `json:"subject,omitempty"` // canonical subject for conflict analysis
	Condition string   `json:"condition,omitempty"`
	Origin    []string `json:"origin,omitempty"` // source line references
	Safety    bool     `json:"safety,omitempty"`
}

// Rule is a WHEN/THEN/ELSE rule.
type Rule struct {
	ID       string   `json:"id"`
	When     string   `json:"when,omitempty"`
	Then     string   `json:"then"`
	Else     string   `json:"else,omitempty"`
	Modality Modality `json:"modality,omitempty"`
	Origin   []string `json:"origin,omitempty"`
}

// Constraint is a hard or soft invariant that must hold.
type Constraint struct {
	ID       string   `json:"id"`
	Modality Modality `json:"modality"`
	Expr     string   `json:"expr"`
	Reason   string   `json:"reason,omitempty"`
	Safety   bool     `json:"safety,omitempty"`
}

// Step is one step inside a flow.
type Step struct {
	ID        string `json:"id,omitempty"`
	Action    string `json:"action"`
	Condition string `json:"condition,omitempty"` // executed only when condition holds
	Terminal  bool   `json:"terminal,omitempty"`  // STOP / OUTPUT style step
}

// Flow is an ordered execution flow.
type Flow struct {
	ID    string `json:"id"`
	Name  string `json:"name,omitempty"`
	Steps []Step `json:"steps"`
}

// DecisionOption is one branch of a decision.
type DecisionOption struct {
	When string `json:"when"`
	Then string `json:"then"`
}

// Decision is a branching point.
type Decision struct {
	ID      string           `json:"id"`
	On      string           `json:"on"`
	Options []DecisionOption `json:"options"`
}

// Param is a tool parameter.
type Param struct {
	Name     string `json:"name"`
	Type     string `json:"type,omitempty"`
	Required bool   `json:"required,omitempty"`
	Desc     string `json:"desc,omitempty"`
}

// Tool is a tool (script, API or runtime tool) referenced by the skill.
type Tool struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Purpose string  `json:"purpose,omitempty"`
	Use     string  `json:"use,omitempty"`  // pseudocode condition for when to use
	Path    string  `json:"path,omitempty"` // file path inside the package (guarded)
	Params  []Param `json:"params,omitempty"`
}

// Knowledge is a background knowledge block.
type Knowledge struct {
	ID      string `json:"id"`
	Topic   string `json:"topic,omitempty"`
	Content string `json:"content"`
	Layer   string `json:"layer,omitempty"` // core | procedure | reference
	Source  string `json:"source,omitempty"`
}

// Memory describes memory / persisted state access.
type Memory struct {
	ID    string   `json:"id"`
	Read  []string `json:"read,omitempty"`
	Write []string `json:"write,omitempty"`
}

// Output is an output artifact of the skill.
type Output struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	Content string `json:"content"`
}

// Error is an exception and its handling strategy.
type Error struct {
	ID       string `json:"id"`
	When     string `json:"when,omitempty"`
	Handling string `json:"handling"`
}

// Dependency points at another skill this skill depends on.
type Dependency struct {
	Skill   string `json:"skill"`
	Version string `json:"version,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// ResourceRef is the first-class resource reference object (RRO pass, final
// plan P1): every addressable package file or heavily-referenced knowledge
// asset gets a graph node with load policy and usage edges.
type ResourceRef struct {
	ID            string   `json:"id"`                // existing object ID (K13, T02...) or file path
	URI           string   `json:"uri"`               // canonical full URI (R2: preserved verbatim)
	Kind          string   `json:"kind"`              // file | knowledge | tool
	Path          string   `json:"path,omitempty"`    // package-relative path for file resources
	LoadPolicy    string   `json:"load_policy"`       // eager | conditional | on_demand
	UsedBy        []string `json:"used_by,omitempty"` // IDs of referencing objects (R4)
	RefCount      int      `json:"ref_count"`         // occurrences in the source (R1 dedup basis)
	ResolveStatus string   `json:"resolve_status"`    // resolved | missing | ambiguous | dynamic
	State         string   `json:"state"`             // no-anchor | dead | unknown (render/eliminate decision)
}

// SkillIR is the internal intermediate representation of a skill.
// It never leaks to runtimes: input and output stay standard skills.
type SkillIR struct {
	IRVersion    string        `json:"ir_version"`
	Meta         Meta          `json:"meta"`
	Goal         Goal          `json:"goal"`
	Inputs       []Input       `json:"inputs,omitempty"`
	State        []StateVar    `json:"state,omitempty"`
	Context      []ContextItem `json:"context,omitempty"`
	Policies     []Policy      `json:"policies,omitempty"`
	Rules        []Rule        `json:"rules,omitempty"`
	Constraints  []Constraint  `json:"constraints,omitempty"`
	Flows        []Flow        `json:"flows,omitempty"`
	Decisions    []Decision    `json:"decisions,omitempty"`
	Tools        []Tool        `json:"tools,omitempty"`
	Knowledge    []Knowledge   `json:"knowledge,omitempty"`
	Memory       []Memory      `json:"memory,omitempty"`
	Outputs      []Output      `json:"outputs,omitempty"`
	Errors       []Error       `json:"errors,omitempty"`
	Dependencies []Dependency  `json:"dependencies,omitempty"`
	Resources    []ResourceRef `json:"resources,omitempty"`
}

// NewIR returns an empty IR with the current IR version and sensible IDs.
func NewIR() *SkillIR {
	return &SkillIR{IRVersion: IRVersion}
}
