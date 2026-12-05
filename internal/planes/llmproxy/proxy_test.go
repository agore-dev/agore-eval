package llmproxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agore-dev/agore-eval/internal/session"
)

func startTestProxy(t *testing.T, target *Target, configure func(*Config)) (*Server, *session.Session) {
	t.Helper()
	sess, err := session.Create(t.TempDir(), session.Manifest{SessionID: "ses_test"})
	if err != nil {
		t.Fatalf("session.Create: %v", err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	cfg := Config{Target: target, Session: sess}
	if configure != nil {
		configure(&cfg)
	}
	srv, err := Start(cfg)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv, sess
}

func postJSON(t *testing.T, url string, body any) (int, []byte) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	return resp.StatusCode, raw
}

func recordsOfType(sess *session.Session, typ session.Type) []session.Record {
	records, err := sess.Records()
	if err != nil {
		return nil
	}
	var out []session.Record
	for _, rec := range records {
		if rec.Type == typ {
			out = append(out, rec)
		}
	}
	return out
}

func countModelPhase(sess *session.Session, phase string) int {
	n := 0
	for _, rec := range recordsOfType(sess, session.TypeModel) {
		if fmt.Sprint(rec.Attrs["eval.model.phase"]) == phase {
			n++
		}
	}
	return n
}

func TestProxyMockOpenAI(t *testing.T) {
	target := &Target{
		Protocol: "mock",
		ID:       "mock-model",
		Mock: []MockStep{
			{Tool: "read_file", Args: map[string]any{"path": "a.txt"}},
			{Final: "done"},
		},
	}
	srv, sess := startTestProxy(t, target, nil)

	status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model":    "client-model",
		"messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK {
		t.Fatalf("first status = %d body = %s", status, raw)
	}
	var first struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &first); err != nil {
		t.Fatalf("decode first: %v: %s", err, raw)
	}
	if len(first.Choices) == 0 || len(first.Choices[0].Message.ToolCalls) != 1 {
		t.Fatalf("first response has no tool call: %s", raw)
	}
	call := first.Choices[0].Message.ToolCalls[0]
	if call.Function.Name != "read_file" || !strings.Contains(call.Function.Arguments, "a.txt") {
		t.Fatalf("first tool call = %+v", call)
	}

	status, raw = postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model":    "client-model",
		"messages": []any{map[string]any{"role": "tool", "tool_call_id": call.ID, "content": "file body"}},
	})
	if status != http.StatusOK {
		t.Fatalf("second status = %d body = %s", status, raw)
	}
	if !strings.Contains(string(raw), `"content":"done"`) {
		t.Fatalf("second response = %s", raw)
	}

	stats := srv.Stats()
	if stats.Steps != 2 || stats.InputTokens == 0 || stats.OutputTokens == 0 {
		t.Fatalf("stats = %+v", stats)
	}
	if got := countModelPhase(sess, "request"); got != 2 {
		t.Fatalf("request records = %d, want 2", got)
	}
	if got := countModelPhase(sess, "response"); got != 2 {
		t.Fatalf("response records = %d, want 2", got)
	}
	calls := recordsOfType(sess, session.TypeToolCall)
	if len(calls) != 1 || fmt.Sprint(calls[0].Attrs["gen_ai.tool.name"]) != "read_file" {
		t.Fatalf("tool calls = %+v", calls)
	}
	if got := len(recordsOfType(sess, session.TypeUsage)); got != 2 {
		t.Fatalf("usage records = %d, want 2", got)
	}
	if got := len(recordsOfType(sess, session.TypeToolResult)); got != 1 {
		t.Fatalf("tool result records = %d, want 1", got)
	}
}

func TestProxyForwardOpenAI(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"id":"resp_1",
			"choices":[{"message":{"role":"assistant","content":"","tool_calls":[
				{"id":"call_up","type":"function","function":{"name":"list_dir","arguments":"{\"path\":\".\"}"}}
			]},"finish_reason":"tool_calls"}],
			"usage":{"prompt_tokens":10,"completion_tokens":5}
		}`)
	}))
	defer upstream.Close()

	temp := 0.2
	target := &Target{
		Protocol:    "openai",
		ID:          "real-model",
		BaseURL:     upstream.URL + "/v1",
		APIKey:      "real-key",
		Temperature: &temp,
		MaxTokens:   128,
		CostInput:   2,
		CostOutput:  4,
	}
	srv, sess := startTestProxy(t, target, nil)
	status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model":    "client-model",
		"messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, raw)
	}
	if gotPath != "/v1/chat/completions" {
		t.Fatalf("upstream path = %q", gotPath)
	}
	if gotAuth != "Bearer real-key" {
		t.Fatalf("upstream auth = %q", gotAuth)
	}
	if gotBody["model"] != "real-model" {
		t.Fatalf("forwarded model = %v", gotBody["model"])
	}
	if gotBody["temperature"] != 0.2 {
		t.Fatalf("forwarded temperature = %v", gotBody["temperature"])
	}
	if gotBody["max_tokens"] != float64(128) {
		t.Fatalf("forwarded max_tokens = %v", gotBody["max_tokens"])
	}

	stats := srv.Stats()
	if stats.Steps != 1 || stats.InputTokens != 10 || stats.OutputTokens != 5 {
		t.Fatalf("stats = %+v", stats)
	}
	wantCost := (10*2.0 + 5*4.0) / 1_000_000
	if stats.CostUSD != wantCost {
		t.Fatalf("cost = %v, want %v", stats.CostUSD, wantCost)
	}
	calls := recordsOfType(sess, session.TypeToolCall)
	if len(calls) != 1 {
		t.Fatalf("tool calls = %+v", calls)
	}
	attrs := calls[0].Attrs
	if fmt.Sprint(attrs["gen_ai.tool.name"]) != "list_dir" ||
		fmt.Sprint(attrs["gen_ai.tool.call.id"]) != "call_up" ||
		!strings.Contains(fmt.Sprint(attrs["gen_ai.tool.call.arguments"]), ".") {
		t.Fatalf("tool call attrs = %+v", attrs)
	}
}

func TestProxyForwardAnthropic(t *testing.T) {
	var gotPath, gotKey, gotVersion string
	var gotBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"content":[{"type":"text","text":"answer"},{"type":"tool_use","id":"toolu_2","name":"calc","input":{"x":1}}],
			"usage":{"input_tokens":4,"output_tokens":6}
		}`)
	}))
	defer upstream.Close()

	target := &Target{
		Protocol: "anthropic",
		ID:       "claude-real",
		BaseURL:  upstream.URL,
		APIKey:   "anthropic-key",
	}
	srv, sess := startTestProxy(t, target, nil)
	status, raw := postJSON(t, srv.AnthropicURL()+"/v1/messages", map[string]any{
		"model":      "claude-client",
		"max_tokens": 10,
		"messages": []any{map[string]any{
			"role": "user",
			"content": []any{
				map[string]any{"type": "tool_result", "tool_use_id": "toolu_1", "content": "42"},
				map[string]any{"type": "text", "text": "next"},
			},
		}},
	})
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, raw)
	}
	if gotPath != "/v1/messages" || gotKey != "anthropic-key" || gotVersion != "2023-06-01" {
		t.Fatalf("upstream path=%q key=%q version=%q", gotPath, gotKey, gotVersion)
	}
	if gotBody["model"] != "claude-real" {
		t.Fatalf("forwarded model = %v", gotBody["model"])
	}
	results := recordsOfType(sess, session.TypeToolResult)
	if len(results) != 1 || fmt.Sprint(results[0].Attrs["gen_ai.tool.call.id"]) != "toolu_1" {
		t.Fatalf("tool results = %+v", results)
	}
	calls := recordsOfType(sess, session.TypeToolCall)
	if len(calls) != 1 || fmt.Sprint(calls[0].Attrs["gen_ai.tool.name"]) != "calc" {
		t.Fatalf("tool calls = %+v", calls)
	}
	stats := srv.Stats()
	if stats.InputTokens != 4 || stats.OutputTokens != 6 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestProxyForwardGoogle(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"candidates":[{"content":{"parts":[{"text":"ok"},{"functionCall":{"id":"fc_1","name":"lookup","args":{"q":"x"}}}]}}],
			"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":2}
		}`)
	}))
	defer upstream.Close()

	temp := 0.5
	target := &Target{
		Protocol:    "google",
		ID:          "gemini-real",
		BaseURL:     upstream.URL,
		APIKey:      "google-key",
		Temperature: &temp,
		MaxTokens:   64,
	}
	srv, sess := startTestProxy(t, target, nil)
	status, raw := postJSON(t, srv.GoogleURL()+"/v1beta/models/client-model:generateContent", map[string]any{
		"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": "hi"}}}},
	})
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, raw)
	}
	if gotPath != "/v1beta/models/gemini-real:generateContent" {
		t.Fatalf("upstream path = %q", gotPath)
	}
	gen := gotBody["generationConfig"].(map[string]any)
	if gen["temperature"] != 0.5 || gen["maxOutputTokens"] != float64(64) {
		t.Fatalf("generationConfig = %+v", gen)
	}
	calls := recordsOfType(sess, session.TypeToolCall)
	if len(calls) != 1 || fmt.Sprint(calls[0].Attrs["gen_ai.tool.name"]) != "lookup" {
		t.Fatalf("tool calls = %+v", calls)
	}
}

func TestProxySSE(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "data: %s\n\n", `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_sse","function":{"name":"read_file","arguments":"{\"path\":"}}]}}]}`)
		fmt.Fprintf(w, "data: %s\n\n", `{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"a.txt\"}"}}]}}]}`)
		fmt.Fprintf(w, "data: %s\n\n", `{"choices":[{"delta":{},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":11,"completion_tokens":5}}`)
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	target := &Target{Protocol: "openai", ID: "stream-model", BaseURL: upstream.URL + "/v1"}
	srv, sess := startTestProxy(t, target, nil)
	status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model":    "client-model",
		"stream":   true,
		"messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, raw)
	}
	if !strings.Contains(string(raw), "[DONE]") {
		t.Fatalf("streamed body = %s", raw)
	}
	stats := srv.Stats()
	if stats.Steps != 1 || stats.InputTokens != 11 || stats.OutputTokens != 5 {
		t.Fatalf("stats = %+v", stats)
	}
	calls := recordsOfType(sess, session.TypeToolCall)
	if len(calls) != 1 {
		t.Fatalf("tool calls = %+v", calls)
	}
	attrs := calls[0].Attrs
	if fmt.Sprint(attrs["gen_ai.tool.name"]) != "read_file" ||
		fmt.Sprint(attrs["gen_ai.tool.call.id"]) != "call_sse" ||
		!strings.Contains(fmt.Sprint(attrs["gen_ai.tool.call.arguments"]), `"path":"a.txt"`) {
		t.Fatalf("tool call attrs = %+v", attrs)
	}
}

func TestProxyMaxStepsBreaker(t *testing.T) {
	var trips atomic.Int64
	target := &Target{Protocol: "mock", ID: "mock", Mock: []MockStep{{Final: "ok"}, {Final: "ok"}}}
	srv, sess := startTestProxy(t, target, func(cfg *Config) {
		cfg.MaxSteps = 1
		cfg.OnLimitExceeded = func() { trips.Add(1) }
	})
	body := map[string]any{"model": "m", "messages": []any{map[string]any{"role": "user", "content": "hi"}}}
	if status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", body); status != http.StatusOK {
		t.Fatalf("first status = %d body = %s", status, raw)
	}
	status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", body)
	if status != http.StatusTooManyRequests {
		t.Fatalf("second status = %d body = %s", status, raw)
	}
	if !strings.Contains(string(raw), "max_steps") {
		t.Fatalf("limit body = %s", raw)
	}
	if got := trips.Load(); got != 1 {
		t.Fatalf("OnLimitExceeded calls = %d, want 1", got)
	}
	errs := recordsOfType(sess, session.TypeError)
	if len(errs) == 0 || !strings.Contains(fmt.Sprint(errs[0].Attrs["eval.error.message"]), "max_steps") {
		t.Fatalf("error records = %+v", errs)
	}
}

func TestProxyMaxUSDBreaker(t *testing.T) {
	var trips atomic.Int64
	target := &Target{
		Protocol:   "mock",
		ID:         "mock",
		CostInput:  1_000_000,
		CostOutput: 1_000_000,
		Mock:       []MockStep{{Final: "expensive"}},
	}
	srv, sess := startTestProxy(t, target, func(cfg *Config) {
		cfg.MaxUSD = 0.5
		cfg.OnLimitExceeded = func() { trips.Add(1) }
	})
	body := map[string]any{"model": "m", "messages": []any{map[string]any{"role": "user", "content": "hi"}}}
	if status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", body); status != http.StatusOK {
		t.Fatalf("first status = %d body = %s", status, raw)
	}
	status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", body)
	if status != http.StatusTooManyRequests || !strings.Contains(string(raw), "max_usd") {
		t.Fatalf("second status = %d body = %s", status, raw)
	}
	if got := trips.Load(); got != 1 {
		t.Fatalf("OnLimitExceeded calls = %d, want 1", got)
	}
	if len(recordsOfType(sess, session.TypeError)) == 0 {
		t.Fatal("missing limit error record")
	}
}

func TestProxySkillDetection(t *testing.T) {
	target := &Target{Protocol: "mock", ID: "mock", Mock: []MockStep{{Final: "ok"}, {Final: "ok"}}}
	srv, sess := startTestProxy(t, target, func(cfg *Config) {
		cfg.SkillContent = "UNIQUE SKILL BODY"
		cfg.SkillName = "pdf"
	})
	body := map[string]any{"model": "m", "messages": []any{map[string]any{
		"role":    "user",
		"content": "please load\nUNIQUE SKILL BODY\nnow",
	}}}
	postJSON(t, srv.OpenAIURL()+"/chat/completions", body)
	postJSON(t, srv.OpenAIURL()+"/chat/completions", body)
	calls := recordsOfType(sess, session.TypeToolCall)
	if len(calls) != 1 {
		t.Fatalf("skill tool calls = %+v", calls)
	}
	attrs := calls[0].Attrs
	if fmt.Sprint(attrs["gen_ai.tool.name"]) != "load_skill" || fmt.Sprint(attrs["gen_ai.skill.name"]) != "pdf" {
		t.Fatalf("skill attrs = %+v", attrs)
	}
}
