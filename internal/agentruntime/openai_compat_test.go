package agentruntime

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"

	"github.com/agore-dev/agore-eval/internal/models"
)

func TestDeepSeekUsesMaxTokens(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c","model":"deepseek-flash","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}]}`))
	}))
	defer srv.Close()

	m := &models.Resolved{Provider: "deepseek", ID: "deepseek-flash", Protocol: "openai", BaseURL: srv.URL, Limits: models.Limits{Output: 12345}}
	llm, err := newLLM(context.Background(), Input{Model: m})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range llm.GenerateContent(context.Background(), &model.LLMRequest{
		Contents: []*genai.Content{{Role: "user", Parts: []*genai.Part{{Text: "hi"}}}},
		Config:   &genai.GenerateContentConfig{MaxOutputTokens: 12345},
	}, false) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if body["max_tokens"] != float64(12345) {
		t.Fatalf("max_tokens = %v", body["max_tokens"])
	}
	if _, ok := body["max_completion_tokens"]; ok {
		t.Fatalf("max_completion_tokens should be removed: %v", body["max_completion_tokens"])
	}
}
