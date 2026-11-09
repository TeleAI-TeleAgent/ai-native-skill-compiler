package llm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReasoningEffortSentWhenConfigured(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer srv.Close()

	client := New(Config{BaseURL: srv.URL, APIKey: "k", Model: "m", ReasoningEffort: "high"})
	if _, err := client.ChatFull(context.Background(), "sys", "user"); err != nil {
		t.Fatal(err)
	}
	if gotBody["reasoning_effort"] != "high" {
		t.Fatalf("reasoning_effort not sent: %v", gotBody["reasoning_effort"])
	}

	gotBody = nil
	client2 := New(Config{BaseURL: srv.URL, APIKey: "k", Model: "m"})
	if _, err := client2.ChatFull(context.Background(), "sys", "user"); err != nil {
		t.Fatal(err)
	}
	if _, present := gotBody["reasoning_effort"]; present {
		t.Fatalf("reasoning_effort must be omitted when not configured: %v", gotBody)
	}
}
