package optimizer

import (
	"context"
	"encoding/json"
	"fmt"

	"asc/internal/llm"
	"asc/internal/model"
	"asc/internal/semantic"
)

// LLMOptimizer is the primary optimizer stage, backed by an LLM.
type LLMOptimizer struct {
	Client *llm.Client
}

// Optimize runs the LLM optimization stage.
func (o *LLMOptimizer) Optimize(ctx context.Context, original, current *model.SkillIR, profile string, issues []model.Issue) (*model.SkillIR, error) {
	origJSON, err := json.Marshal(original)
	if err != nil {
		return nil, err
	}
	curJSON, err := json.Marshal(current)
	if err != nil {
		return nil, err
	}
	var issueTexts []string
	for _, is := range issues {
		issueTexts = append(issueTexts, fmt.Sprintf("%s [%s/%s]: %s", is.Code, is.Severity, is.Category, is.Message))
	}
	prompt := llm.BuildOptimizerPrompt(profile, issueTexts, string(origJSON), string(curJSON))
	raw, err := o.Client.Chat(ctx, llm.OptimizerSystem+"\n\n"+llm.FirstPrinciples+"\n\n"+llm.URIContract+"\n\n"+llm.ProfileDirective(profile), prompt)
	if err != nil {
		return nil, fmt.Errorf("optimizer stage: %w", err)
	}
	jsonText := semantic.ExtractJSON(raw)
	if jsonText == "" {
		llm.MaybeDump("optimizer", raw)
		return nil, fmt.Errorf("optimizer stage: model returned no JSON object (raw head: %s; set ASC_DUMP_LLM_RESPONSE=1 to dump full response)", llm.Head(raw, 200))
	}
	out := model.NewIR()
	if err := json.Unmarshal([]byte(jsonText), out); err != nil {
		llm.MaybeDump("optimizer", raw)
		return nil, fmt.Errorf("optimizer stage: decode IR: %w (raw head: %s)", err, llm.Head(raw, 200))
	}
	semantic.NormalizeIDs(out)
	return out, nil
}
