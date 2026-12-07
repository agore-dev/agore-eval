package drivers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/models"
)

func TestJudgeProtocols(t *testing.T) {
	t.Setenv("AGORE_EVAL_JUDGE_BASE_URL", "")
	t.Setenv("AGORE_EVAL_JUDGE_API_KEY", "")
	t.Setenv("TEST_OPENAI_KEY", "sk-openai")
	t.Setenv("TEST_ANTHROPIC_KEY", "sk-anthropic")
	t.Setenv("TEST_GOOGLE_KEY", "sk-google")

	var openaiPath, openaiAuth string
	var openaiBody map[string]any
	openaiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		openaiPath = r.URL.Path
		openaiAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&openaiBody)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"hello-openai"}}],"usage":{"prompt_tokens":10,"completion_tokens":4}}`)
	}))
	defer openaiSrv.Close()

	var anthropicPath, anthropicKey, anthropicVersion string
	var anthropicBody map[string]any
	anthropicSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		anthropicPath = r.URL.Path
		anthropicKey = r.Header.Get("x-api-key")
		anthropicVersion = r.Header.Get("anthropic-version")
		_ = json.NewDecoder(r.Body).Decode(&anthropicBody)
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"hello-"},{"type":"text","text":"anthropic"}],"usage":{"input_tokens":7,"output_tokens":5}}`)
	}))
	defer anthropicSrv.Close()

	var googlePath, googleKey string
	googleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		googlePath = r.URL.Path
		googleKey = r.Header.Get("x-goog-api-key")
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"hello-google"}]}}],"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":2}}`)
	}))
	defer googleSrv.Close()

	catalog := &models.Catalog{
		Providers: map[string]models.Provider{
			"openai":    {ID: "openai", API: openaiSrv.URL + "/v1", Protocol: "openai", Env: []string{"TEST_OPENAI_KEY"}},
			"anthropic": {ID: "anthropic", API: anthropicSrv.URL, Protocol: "anthropic", Env: []string{"TEST_ANTHROPIC_KEY"}},
			"google":    {ID: "google", API: googleSrv.URL + "/v1beta", Protocol: "google", Env: []string{"TEST_GOOGLE_KEY"}},
		},
		Models: map[string]models.Model{
			"openai/gpt-4o-mini":                {Provider: "openai", ID: "gpt-4o-mini"},
			"anthropic/claude-3-5-haiku-latest": {Provider: "anthropic", ID: "claude-3-5-haiku-latest"},
			"google/gemini-2.0-flash":           {Provider: "google", ID: "gemini-2.0-flash"},
		},
	}
	judge := NewJudge(catalog)

	res, err := judge.Judge(context.Background(), core.JudgeRequest{
		Model: "openai/gpt-4o-mini", System: "sys", User: "user", JSON: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "hello-openai" || res.Usage.InputTokens != 10 || res.Usage.OutputTokens != 4 {
		t.Fatalf("openai response = %+v", res)
	}
	if openaiPath != "/v1/chat/completions" || openaiAuth != "Bearer sk-openai" {
		t.Fatalf("openai path = %q auth = %q", openaiPath, openaiAuth)
	}
	if openaiBody["response_format"] == nil {
		t.Fatalf("openai body missing response_format: %+v", openaiBody)
	}
	if msgs := openaiBody["messages"].([]any); len(msgs) != 2 {
		t.Fatalf("openai messages = %+v", msgs)
	}

	res, err = judge.Judge(context.Background(), core.JudgeRequest{
		Model: "anthropic/claude-3-5-haiku-latest", System: "sys", User: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "hello-anthropic" || res.Usage.InputTokens != 7 || res.Usage.OutputTokens != 5 {
		t.Fatalf("anthropic response = %+v", res)
	}
	if anthropicPath != "/v1/messages" || anthropicKey != "sk-anthropic" || anthropicVersion != "2023-06-01" {
		t.Fatalf("anthropic path = %q key = %q version = %q", anthropicPath, anthropicKey, anthropicVersion)
	}
	if anthropicBody["system"] != "sys" {
		t.Fatalf("anthropic body = %+v", anthropicBody)
	}

	res, err = judge.Judge(context.Background(), core.JudgeRequest{
		Model: "google/gemini-2.0-flash", System: "sys", User: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "hello-google" || res.Usage.InputTokens != 3 || res.Usage.OutputTokens != 2 {
		t.Fatalf("google response = %+v", res)
	}
	if googlePath != "/v1beta/models/gemini-2.0-flash:generateContent" || googleKey != "sk-google" {
		t.Fatalf("google path = %q key = %q", googlePath, googleKey)
	}
}

func TestJudgeUnconfigured(t *testing.T) {
	for _, env := range []string{
		"AGORE_EVAL_JUDGE_API_KEY", "AGORE_EVAL_JUDGE_BASE_URL",
		"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GEMINI_API_KEY", "GOOGLE_API_KEY",
		"TEST_MISSING_KEY",
	} {
		t.Setenv(env, "")
	}
	catalog := &models.Catalog{
		Providers: map[string]models.Provider{
			"openai": {ID: "openai", API: "https://api.example/v1", Protocol: "openai", Env: []string{"TEST_MISSING_KEY"}},
		},
		Models: map[string]models.Model{
			"openai/gpt-4o-mini": {Provider: "openai", ID: "gpt-4o-mini"},
		},
	}
	_, err := NewJudge(catalog).Judge(context.Background(), core.JudgeRequest{Model: "openai/gpt-4o-mini"})
	if !errors.Is(err, core.ErrJudgeUnconfigured) {
		t.Fatalf("err = %v", err)
	}
}
