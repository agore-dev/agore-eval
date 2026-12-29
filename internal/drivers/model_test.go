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
		gotPath, gotAuth = r.URL.Path, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"hello"}}],"usage":{"prompt_tokens":10,"completion_tokens":20}}`)
	}))
	defer srv.Close()
	out, err := (Model{}).Run(context.Background(), &Context{
		Case:  core.CaseSpec{Input: "hi", System: "be brief"},
		Model: &ModelTarget{Provider: "openai", ID: "m", Protocol: "openai", BaseURL: srv.URL + "/v1", APIKey: "secret", CostInput: 1, CostOut: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Final != "hello" || out.Usage.InputTokens != 10 || out.Usage.OutputTokens != 20 || out.Usage.CostUSD != (10*1+20*2)/1_000_000.0 {
		t.Fatalf("outcome = %+v", out)
	}
	if gotPath != "/v1/chat/completions" || gotAuth != "Bearer secret" {
		t.Fatalf("path = %q auth = %q", gotPath, gotAuth)
	}
	if len(gotBody["messages"].([]any)) != 2 {
		t.Fatalf("messages = %+v", gotBody["messages"])
	}
}

func TestAnthropicModelAndB5MaxTokens(t *testing.T) {
	var gotPath, gotKey, gotVersion string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotKey, gotVersion = r.URL.Path, r.Header.Get("x-api-key"), r.Header.Get("anthropic-version")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"hello "},{"type":"text","text":"there"}],"usage":{"input_tokens":3,"output_tokens":4}}`)
	}))
	defer srv.Close()
	out, err := (Model{}).Run(context.Background(), &Context{
		Case:  core.CaseSpec{Input: "hi", System: "be brief"},
		Model: &ModelTarget{Provider: "anthropic", ID: "claude", Protocol: "anthropic", BaseURL: srv.URL, APIKey: "secret", Output: 8192},
	})
	if err != nil || out.Final != "hello there" || out.Usage.InputTokens != 3 {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	if gotPath != "/v1/messages" || gotKey != "secret" || gotVersion != "2023-06-01" {
		t.Fatalf("path=%q key=%q version=%q", gotPath, gotKey, gotVersion)
	}
	if gotBody["system"] != "be brief" || gotBody["max_tokens"] != float64(8192) {
		t.Fatalf("body = %+v (B5: >4096 max_tokens must not be truncated)", gotBody)
	}
}

func TestGoogleModel(t *testing.T) {
	var gotPath, gotKey string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotKey = r.URL.Path, r.Header.Get("x-goog-api-key")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"hello"}]}}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":6}}`)
	}))
	defer srv.Close()
	out, err := (Model{}).Run(context.Background(), &Context{
		Case:  core.CaseSpec{Input: "hi"},
		Model: &ModelTarget{Provider: "google", ID: "gemini-2.0-flash", Protocol: "google", BaseURL: srv.URL, APIKey: "secret"},
	})
	if err != nil || out.Final != "hello" || out.Usage.InputTokens != 5 || out.Usage.OutputTokens != 6 {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	if gotPath != "/v1beta/models/gemini-2.0-flash:generateContent" || gotKey != "secret" {
		t.Fatalf("path = %q key = %q", gotPath, gotKey)
	}
	if _, ok := gotBody["model"]; ok {
		t.Fatalf("google body must not contain model: %+v", gotBody)
	}
}

func TestMockModelAxis(t *testing.T) {
	sess, err := session.Create(t.TempDir(), session.Manifest{SessionID: "ses_mock"})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	out, err := (Model{}).Run(context.Background(), &Context{
		Case:  core.CaseSpec{ID: "mock-case", Input: "hi"},
		Model: &ModelTarget{Provider: "mock", ID: "mock", Protocol: "mock"},
		Mock: []config.MockStep{
			{Tool: "list_dir", Args: map[string]any{"path": "."}},
			{Text: "model answer"},
		},
		Session: sess,
	})
	if err != nil || out.Final != "model answer" || out.Error != "" {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	if out.Usage.Steps != 2 || out.Usage.InputTokens != 2 {
		t.Fatalf("usage = %+v", out.Usage)
	}
	records, _ := sess.Records()
	var calls []session.Record
	for _, rec := range records {
		if rec.Type == session.TypeToolCall {
			calls = append(calls, rec)
		}
	}
	if len(calls) != 1 || calls[0].Attrs["gen_ai.tool.name"] != "list_dir" || calls[0].Turn != 1 {
		t.Fatalf("tool calls = %+v", calls)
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
	if err != nil || !strings.Contains(out.Error, "401") {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
}

func TestOpenAIModelExtraReasoningRecordAndTimeout(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"answer","reasoning_content":"thought chain"}}],"usage":{"prompt_tokens":3,"completion_tokens":4}}`)
	}))
	defer srv.Close()
	sess, err := session.Create(t.TempDir(), session.Manifest{SessionID: "ses_reasoning"})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	out, err := (Model{}).Run(context.Background(), &Context{
		Case:    core.CaseSpec{Input: "hi"},
		Session: sess,
		Model: &ModelTarget{Provider: "zhipuai", ID: "glm-4-flash", Protocol: "openai", BaseURL: srv.URL + "/v1",
			Extra: map[string]any{"thinking": map[string]any{"type": "disabled"}}},
	})
	if err != nil || out.Final != "answer" {
		t.Fatalf("outcome = %+v err=%v", out, err)
	}
	thinking, _ := gotBody["thinking"].(map[string]any)
	if thinking["type"] != "disabled" {
		t.Fatalf("extra thinking missing: %#v", gotBody)
	}
	records, _ := sess.Records()
	found := false
	for _, rec := range records {
		if rec.Type == session.TypeModel && rec.Attrs["eval.model.phase"] == "reasoning" {
			found = true
			payload, err := sess.Payloads.Get(rec.Payload)
			if err != nil || string(payload) != "thought chain" {
				t.Fatalf("reasoning payload = %q err=%v", payload, err)
			}
		}
	}
	if !found {
		t.Fatalf("reasoning record missing: %+v", records)
	}
}
