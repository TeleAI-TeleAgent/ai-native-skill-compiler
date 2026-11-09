package semantic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"asc/internal/llm"
	"asc/internal/model"
)

// fakeLLM spins up an OpenAI-compatible server returning canned JSON per stage.
func fakeLLM(t *testing.T, answer string) *llm.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		resp := map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"role": "assistant", "content": answer}},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return llm.New(llm.Config{BaseURL: srv.URL, APIKey: "test-key", Model: "fake-model"})
}

func TestLLMParserParsesIR(t *testing.T) {
	irJSON := `{
		"ir_version": "0.3",
		"meta": {"name": "vehicle-repair", "description": "Vehicle fault diagnosis"},
		"goal": {"statement": "diagnose vehicle problems"},
		"policies": [
			{"id": "P01", "modality": "MUST_NOT", "action": "definitive_diagnosis", "condition": "evidence < SUFFICIENT", "safety": true}
		]
	}`
	client := fakeLLM(t, "```json\n"+irJSON+"\n```")
	parser := &LLMParser{Client: client}
	ir, err := parser.Parse(context.Background(), testPkg(vehicleSrc))
	if err != nil {
		t.Fatal(err)
	}
	if ir.Meta.Name != "vehicle-repair" || ir.Goal.Statement != "diagnose vehicle problems" {
		t.Fatalf("ir = %+v", ir)
	}
	if len(ir.Policies) != 1 || ir.Policies[0].Modality != model.ModalityMustNot || !ir.Policies[0].Safety {
		t.Fatalf("policies = %+v", ir.Policies)
	}
}
