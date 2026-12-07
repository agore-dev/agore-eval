package agentruntime

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/models"
)

func openAIUpstream(t *testing.T, body *map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c","model":"deepseek-flash","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runBuiltinWithModel(t *testing.T, agent *config.Agent, model *models.Resolved) *core.Outcome {
	t.Helper()
	out, err := Run(context.Background(), Input{
		RunID:      "run_test",
		ResultID:   "res_test",
		Case:       core.CaseSpec{ID: "case", Input: "hi"},
		TurnInputs: []string{"hi"},
		Workspace:  t.TempDir(),
		Agent:      agent,
		Model:      model,
		Timeout:    10 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Error != "" {
		t.Fatalf("outcome error = %q", out.Error)
	}
	return out
}

func TestBuiltinModelParamsOverrideFallbacks(t *testing.T) {
	var body map[string]any
	srv := openAIUpstream(t, &body)

	temp := 0.1
	agent := &config.Agent{Metadata: core.Metadata{Name: "builtin"}}
	agent.Driver.KindField = "builtin"
	agent.Driver.Tools = []string{"none"}
	agent.Driver.Temperature = &temp

	paramsTemp := 0.7
	model := &models.Resolved{
		Provider: "deepseek", ID: "deepseek-flash", Protocol: "openai",
		BaseURL: srv.URL,
		Params:  models.Params{Temperature: &paramsTemp, MaxTokens: 77},
		Limits:  models.Limits{Output: 8888},
	}
	runBuiltinWithModel(t, agent, model)

	if got, ok := body["temperature"].(float64); !ok || math.Abs(got-0.7) > 1e-6 {
		t.Fatalf("temperature = %v, want 0.7 (Model.Params must win)", body["temperature"])
	}
	if got := body["max_tokens"]; got != float64(77) {
		t.Fatalf("max_tokens = %v, want 77 (Model.Params.max_tokens must win)", got)
	}
}

func TestBuiltinModelParamsFallBackToLegacyFields(t *testing.T) {
	var body map[string]any
	srv := openAIUpstream(t, &body)

	temp := 0.4
	agent := &config.Agent{Metadata: core.Metadata{Name: "builtin"}}
	agent.Driver.KindField = "builtin"
	agent.Driver.Tools = []string{"none"}
	agent.Driver.Temperature = &temp

	model := &models.Resolved{
		Provider: "deepseek", ID: "deepseek-flash", Protocol: "openai",
		BaseURL: srv.URL,
		Limits:  models.Limits{Output: 8888},
	}
	runBuiltinWithModel(t, agent, model)

	if got, ok := body["temperature"].(float64); !ok || math.Abs(got-0.4) > 1e-6 {
		t.Fatalf("temperature = %v, want 0.4 (Agent driver fallback)", body["temperature"])
	}
	if got := body["max_tokens"]; got != float64(8888) {
		t.Fatalf("max_tokens = %v, want 8888 (Limits.Output fallback)", got)
	}
}
