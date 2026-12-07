package drivers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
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
		Case: core.CaseSpec{Input: "hi", Expected: map[string]any{"system": "be brief"}},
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
		Case: core.CaseSpec{Input: "hi", Expected: map[string]any{"system": "be brief"}},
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
		Case: core.CaseSpec{Input: "hi"},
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

func TestMockModelAxis(t *testing.T) {
	dir := t.TempDir()
	sess, err := session.Create(dir, session.Manifest{SessionID: "ses_mock"})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()

	out, err := (Model{}).Run(context.Background(), &Context{
		Case:  core.CaseSpec{ID: "mock-case", Input: "hi"},
		Model: &ModelTarget{Provider: "mock", ID: "mock", Protocol: "mock"},
		Mock: []config.MockStep{
			{Tool: "list_dir", Args: map[string]any{"path": "."}},
			{Final: "model answer"},
		},
		Session: sess,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Final != "model answer" || out.Error != "" {
		t.Fatalf("outcome = %+v", out)
	}
	if out.Usage.Steps != 2 || out.Usage.InputTokens != 2 {
		t.Fatalf("usage = %+v", out.Usage)
	}
	records, err := sess.Records()
	if err != nil {
		t.Fatal(err)
	}
	var calls []session.Record
	for _, rec := range records {
		if rec.Type == session.TypeToolCall {
			calls = append(calls, rec)
		}
	}
	if len(calls) != 1 {
		t.Fatalf("tool calls = %+v", calls)
	}
	if calls[0].Attrs["gen_ai.tool.name"] != "list_dir" || calls[0].Turn != 1 {
		t.Fatalf("tool call = %+v", calls[0])
	}
}

func TestModelHTTPErrorIsOutcome(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer srv.Close()
	out, err := (Model{}).Run(context.Background(), &Context{
		Case:  core.CaseSpec{Input: "hi"},
		Model: &ModelTarget{Provider: "p", ID: "m", Protocol: "openai", BaseURL: srv.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Error, "401") {
		t.Fatalf("error = %q", out.Error)
	}
}
