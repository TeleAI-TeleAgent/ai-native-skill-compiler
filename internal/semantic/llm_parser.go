package semantic

import (
	"context"
	"encoding/json"
	"fmt"

	"asc/internal/llm"
	"asc/internal/model"
)

// LLMParser is the primary semantic parser stage, backed by an LLM.
type LLMParser struct {
	Client *llm.Client
}

// Parse runs the LLM semantic parsing stage.
func (p *LLMParser) Parse(ctx context.Context, pkg *model.SkillPackage) (*model.SkillIR, error) {
	var scripts, refs []string
	for _, f := range pkg.Scripts {
		scripts = append(scripts, f.Path)
	}
	for _, f := range pkg.References {
		refs = append(refs, f.Path)
	}
	prompt := llm.BuildParserPrompt(skillName(pkg), pkg.Body, pkg.FrontMatter, scripts, refs)
	raw, err := p.Client.Chat(ctx, llm.SemanticParserSystem+"\n\n"+llm.FirstPrinciples+"\n\n"+llm.URIContract, prompt)
	if err != nil {
		return nil, fmt.Errorf("semantic parser stage: %w", err)
	}
	jsonText := ExtractJSON(raw)
	if jsonText == "" {
		llm.MaybeDump("parser", raw)
		return nil, fmt.Errorf("semantic parser stage: model returned no JSON object (raw head: %s; set ASC_DUMP_LLM_RESPONSE=1 to dump full response)", llm.Head(raw, 200))
	}
	ir := model.NewIR()
	if err := json.Unmarshal([]byte(jsonText), ir); err != nil {
		llm.MaybeDump("parser", raw)
		return nil, fmt.Errorf("semantic parser stage: decode IR: %w (raw head: %s)", err, llm.Head(raw, 200))
	}
	NormalizeIDs(ir)
	return ir, nil
}

func skillName(pkg *model.SkillPackage) string {
	if v, ok := pkg.FrontMatter["name"].(string); ok && v != "" {
		return v
	}
	// Derive from entry file name.
	name := pkg.EntryFile
	for _, ext := range []string{".md", ".MD", ".markdown"} {
		if len(name) > len(ext) && name[len(name)-len(ext):] == ext {
			name = name[:len(name)-len(ext)]
			break
		}
	}
	return name
}
