package drivers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/core"
)

func TestOpenAIModel(t *testing.T) {
	var gotAuth, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"hello"}}],"usage":{"prompt_tokens":10,"completion_tokens":20}}`)
	}))
	defer srv.Close()
	out, err := (Model{}).Run(context.Background(), &Context{
		Case: core.CaseSpec{Turns: []core.TurnSpec{{Input: "hi"}}, Expected: map[string]any{"system": "be brief"}},
		Model: &ModelTarget{
			Provider: "openai", ID: "m", Protocol: "openai", BaseURL: srv.URL + "/v1",
			APIKey: "secret", CostInput: 1, CostOut: 2,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Final != "hello" || out.Usage.InputTokens != 10 || out.Usage.OutputTokens != 20 {
		t.Fatalf("outcome = %+v", out)
	}
	if out.Usage.CostUSD != (10*1+20*2)/1_000_000.0 {
		t.Fatalf("cost = %v", out.Usage.CostUSD)
	}
	if gotPath != "/v1/chat/completions" || gotAuth != "Bearer secret" {
		t.Fatalf("path = %q auth = %q", gotPath, gotAuth)
	}
	msgs := gotBody["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages = %+v", msgs)
	}
}

func TestAnthropicModel(t *testing.T) {
	var gotPath, gotKey, gotVersion string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"hello "},{"type":"text","text":"there"}],"usage":{"input_tokens":3,"output_tokens":4}}`)
	}))
	defer srv.Close()
	out, err := (Model{}).Run(context.Background(), &Context{
		Case: core.CaseSpec{Turns: []core.TurnSpec{{Input: "hi"}}, Expected: map[string]any{"system": "be brief"}},
		Model: &ModelTarget{
			Provider: "anthropic", ID: "claude", Protocol: "anthropic", BaseURL: srv.URL,
			APIKey: "secret",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Final != "hello there" || out.Usage.InputTokens != 3 || out.Usage.OutputTokens != 4 {
		t.Fatalf("outcome = %+v", out)
	}
	if gotPath != "/v1/messages" || gotKey != "secret" || gotVersion != "2023-06-01" {
		t.Fatalf("path = %q key = %q version = %q", gotPath, gotKey, gotVersion)
	}
	if gotBody["system"] != "be brief" || gotBody["max_tokens"] == nil {
		t.Fatalf("body = %+v", gotBody)
	}
}

func TestGoogleModel(t *testing.T) {
	var gotPath, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"hello"}]}}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":6}}`)
	}))
	defer srv.Close()
	out, err := (Model{}).Run(context.Background(), &Context{
		Case: core.CaseSpec{Turns: []core.TurnSpec{{Input: "hi"}}},
		Model: &ModelTarget{
			Provider: "google", ID: "gemini-2.0-flash", Protocol: "google", BaseURL: srv.URL,
			APIKey: "secret",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Final != "hello" || out.Usage.InputTokens != 5 || out.Usage.OutputTokens != 6 {
		t.Fatalf("outcome = %+v", out)
	}
	if gotPath != "/v1beta/models/gemini-2.0-flash:generateContent" || gotKey != "secret" {
		t.Fatalf("path = %q key = %q", gotPath, gotKey)
	}
}

func TestModelHTTPErrorIsOutcome(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer srv.Close()
	out, err := (Model{}).Run(context.Background(), &Context{
		Case:  core.CaseSpec{Turns: []core.TurnSpec{{Input: "hi"}}},
		Model: &ModelTarget{Provider: "p", ID: "m", Protocol: "openai", BaseURL: srv.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Error, "401") {
		t.Fatalf("error = %q", out.Error)
	}
}
