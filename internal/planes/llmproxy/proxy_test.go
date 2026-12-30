package llmproxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/llm"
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
	testTokens.Store(srv.ln.Addr().String(), srv.Token())
	t.Cleanup(func() { _ = srv.Close() })
	return srv, sess
}

var testTokens sync.Map

func postJSON(t *testing.T, rawURL string, body any) (int, []byte) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, rawURL, bytes.NewReader(b))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if u, perr := url.Parse(rawURL); perr == nil {
		if tok, ok := testTokens.Load(u.Host); ok {
			req.Header.Set("Authorization", "Bearer "+tok.(string))
			req.Header.Set("x-api-key", tok.(string))
			req.Header.Set("x-goog-api-key", tok.(string))
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", rawURL, err)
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
		Mock: []llm.MockStep{
			{Tool: "read_file", Args: map[string]any{"path": "a.txt"}},
			{Text: "done"},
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

func TestProxyMockOpenAIStream(t *testing.T) {
	target := &Target{
		Protocol: "mock",
		ID:       "mock-model",
		Mock: []llm.MockStep{
			{Tool: "read_file", Args: map[string]any{"path": "a.txt"}},
			{Text: "done"},
		},
	}
	srv, sess := startTestProxy(t, target, nil)
	status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model":    "client-model",
		"stream":   true,
		"messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK {
		t.Fatalf("first status = %d body = %s", status, raw)
	}
	body := string(raw)
	for _, want := range []string{"chat.completion.chunk", `"tool_calls"`, "data: [DONE]"} {
		if !strings.Contains(body, want) {
			t.Fatalf("OpenAI SSE missing %q:\n%s", want, body)
		}
	}
	parsed := llm.ParseSSE("openai", raw)
	if len(parsed.ToolCalls) != 1 || parsed.ToolCalls[0].Name != "read_file" || !strings.Contains(toolArgs(parsed.ToolCalls[0]), "a.txt") {
		t.Fatalf("parsed SSE tool calls = %+v\n%s", parsed.ToolCalls, body)
	}

	var recorded []byte
	for _, rec := range recordsOfType(sess, session.TypeModel) {
		if fmt.Sprint(rec.Attrs["eval.model.phase"]) != "response" {
			continue
		}
		b, err := sess.Payloads.Get(rec.Payload)
		if err != nil {
			t.Fatalf("read recorded payload: %v", err)
		}
		recorded = b
	}
	if !bytes.Equal(recorded, raw) {
		t.Fatalf("recorded stream payload differs from client body\nrecorded:\n%s\nclient:\n%s", recorded, raw)
	}

	status, raw = postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model":    "client-model",
		"stream":   true,
		"messages": []any{map[string]any{"role": "tool", "tool_call_id": parsed.ToolCalls[0].ID, "content": "file body"}},
	})
	if status != http.StatusOK {
		t.Fatalf("second status = %d body = %s", status, raw)
	}
	if !strings.Contains(string(raw), `"content":"done"`) || !strings.Contains(string(raw), "data: [DONE]") {
		t.Fatalf("second response = %s", raw)
	}
}

func TestProxySkipsMCPToolRecords(t *testing.T) {
	target := &Target{
		Protocol: "mock",
		ID:       "mock-model",
		Mock: []llm.MockStep{
			{Tool: "set_value", Args: map[string]any{"value": "kept"}},
			{Text: "done"},
		},
	}
	srv, sess := startTestProxy(t, target, func(cfg *Config) {
		cfg.MCPTools = []string{"set_value"}
	})

	status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model":    "client-model",
		"messages": []any{map[string]any{"role": "user", "content": "store"}},
	})
	if status != http.StatusOK {
		t.Fatalf("first status = %d body = %s", status, raw)
	}
	var first struct {
		Choices []struct {
			Message struct {
				ToolCalls []struct {
					ID string `json:"id"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &first); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(first.Choices) == 0 || len(first.Choices[0].Message.ToolCalls) != 1 {
		t.Fatalf("response = %s", raw)
	}
	id := first.Choices[0].Message.ToolCalls[0].ID

	status, raw = postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model":    "client-model",
		"messages": []any{map[string]any{"role": "tool", "tool_call_id": id, "content": "stored"}},
	})
	if status != http.StatusOK {
		t.Fatalf("second status = %d body = %s", status, raw)
	}

	if got := len(recordsOfType(sess, session.TypeToolCall)); got != 0 {
		t.Fatalf("raw MCP tool calls = %d, want 0 (gateway owns them)", got)
	}
	if got := len(recordsOfType(sess, session.TypeToolResult)); got != 0 {
		t.Fatalf("raw MCP tool results = %d, want 0 (gateway owns them)", got)
	}
	if stats := srv.Stats(); stats.Steps != 2 {
		t.Fatalf("steps = %d, want 2", stats.Steps)
	}
}

func TestProxySkipsNamespacedMCPToolRecords(t *testing.T) {
	for _, toolName := range []string{
		"mcp__memory__set_value",
		"memory__set_value",
		"mcp.memory.set_value",
	} {
		t.Run(toolName, func(t *testing.T) {
			target := &Target{
				Protocol: "mock",
				ID:       "mock-model",
				Mock:     []llm.MockStep{{Tool: toolName, Args: map[string]any{"value": "kept"}}, {Text: "done"}},
			}
			srv, sess := startTestProxy(t, target, func(cfg *Config) {
				cfg.MCPTools = []string{"set_value"}
			})

			status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
				"model":    "client-model",
				"messages": []any{map[string]any{"role": "user", "content": "store"}},
			})
			if status != http.StatusOK {
				t.Fatalf("first status = %d body = %s", status, raw)
			}
			var first struct {
				Choices []struct {
					Message struct {
						ToolCalls []struct {
							ID string `json:"id"`
						} `json:"tool_calls"`
					} `json:"message"`
				} `json:"choices"`
			}
			if err := json.Unmarshal(raw, &first); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if len(first.Choices) == 0 || len(first.Choices[0].Message.ToolCalls) != 1 {
				t.Fatalf("response = %s", raw)
			}
			id := first.Choices[0].Message.ToolCalls[0].ID

			status, raw = postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
				"model":    "client-model",
				"messages": []any{map[string]any{"role": "tool", "tool_call_id": id, "content": "stored"}},
			})
			if status != http.StatusOK {
				t.Fatalf("second status = %d body = %s", status, raw)
			}
			if got := len(recordsOfType(sess, session.TypeToolCall)); got != 0 {
				t.Fatalf("raw MCP tool calls = %d, want 0 (gateway owns them)", got)
			}
			if got := len(recordsOfType(sess, session.TypeToolResult)); got != 0 {
				t.Fatalf("raw MCP tool results = %d, want 0 (gateway owns them)", got)
			}
		})
	}
}

func TestProxyMockAnthropic(t *testing.T) {
	target := &Target{
		Protocol: "mock",
		ID:       "claude-mock",
		Mock: []llm.MockStep{
			{Tool: "lookup", Args: map[string]any{"q": "x"}},
			{Text: "done"},
		},
	}
	srv, sess := startTestProxy(t, target, nil)

	status, raw := postJSON(t, srv.AnthropicURL()+"/v1/messages", map[string]any{
		"model":      "client-model",
		"max_tokens": 64,
		"messages":   []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK {
		t.Fatalf("first status = %d body = %s", status, raw)
	}
	var first struct {
		Type    string `json:"type"`
		Role    string `json:"role"`
		Content []struct {
			Type  string         `json:"type"`
			ID    string         `json:"id"`
			Name  string         `json:"name"`
			Input map[string]any `json:"input"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
		Usage      struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &first); err != nil {
		t.Fatalf("decode: %v: %s", err, raw)
	}
	if first.Type != "message" || first.Role != "assistant" {
		t.Fatalf("anthropic payload = %s", raw)
	}
	if len(first.Content) != 1 || first.Content[0].Type != "tool_use" || first.Content[0].Name != "lookup" {
		t.Fatalf("content = %+v", first.Content)
	}
	if first.Content[0].Input["q"] != "x" || first.StopReason != "tool_use" {
		t.Fatalf("tool_use = %+v stop=%q", first.Content[0], first.StopReason)
	}
	if first.Usage.InputTokens == 0 {
		t.Fatalf("usage = %+v", first.Usage)
	}

	status, raw = postJSON(t, srv.AnthropicURL()+"/v1/messages", map[string]any{
		"model":      "client-model",
		"max_tokens": 64,
		"messages": []any{
			map[string]any{"role": "user", "content": "hi"},
			map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": first.Content[0].ID, "content": "ok"}}},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("second status = %d body = %s", status, raw)
	}
	var second struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
	}
	if err := json.Unmarshal(raw, &second); err != nil {
		t.Fatalf("decode second: %v: %s", err, raw)
	}
	if len(second.Content) != 1 || second.Content[0].Type != "text" || second.Content[0].Text != "done" || second.StopReason != "end_turn" {
		t.Fatalf("second payload = %s", raw)
	}
	if got := len(recordsOfType(sess, session.TypeToolCall)); got != 1 {
		t.Fatalf("tool calls = %d, want 1", got)
	}
	if stats := srv.Stats(); stats.Steps != 2 {
		t.Fatalf("steps = %d, want 2", stats.Steps)
	}
}

func TestProxyMockAnthropicStream(t *testing.T) {
	target := &Target{
		Protocol: "mock",
		ID:       "claude-mock",
		Mock: []llm.MockStep{
			{Tool: "lookup", Args: map[string]any{"q": "x"}},
			{Text: "done"},
		},
	}
	srv, _ := startTestProxy(t, target, nil)
	status, raw := postJSON(t, srv.AnthropicURL()+"/v1/messages", map[string]any{
		"model":      "client-model",
		"max_tokens": 64,
		"stream":     true,
		"messages":   []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, raw)
	}
	body := string(raw)
	for _, want := range []string{"event: message_start", `"type":"tool_use"`, `"type":"input_json_delta"`, "event: message_stop"} {
		if !strings.Contains(body, want) {
			t.Fatalf("SSE missing %q:\n%s", want, body)
		}
	}
	parsed := llm.ParseSSE("anthropic", raw)
	if len(parsed.ToolCalls) != 1 || parsed.ToolCalls[0].Name != "lookup" || !strings.Contains(toolArgs(parsed.ToolCalls[0]), `"x"`) {
		t.Fatalf("parsed SSE tool calls = %+v\n%s", parsed.ToolCalls, body)
	}

	status, raw = postJSON(t, srv.AnthropicURL()+"/v1/messages", map[string]any{
		"model":      "client-model",
		"max_tokens": 64,
		"stream":     true,
		"messages":   []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK {
		t.Fatalf("second status = %d body = %s", status, raw)
	}
	body = string(raw)
	for _, want := range []string{`"type":"text_delta"`, `"text":"done"`, "event: message_stop"} {
		if !strings.Contains(body, want) {
			t.Fatalf("SSE missing %q:\n%s", want, body)
		}
	}
	parsed = llm.ParseSSE("anthropic", raw)
	if parsed.Text != "done" || parsed.Usage.InputTokens == 0 {
		t.Fatalf("parsed SSE = %+v\n%s", parsed, body)
	}
}

func TestProxyMockGoogle(t *testing.T) {
	target := &Target{
		Protocol: "mock",
		ID:       "gemini-mock",
		Mock: []llm.MockStep{
			{Tool: "lookup", Args: map[string]any{"q": "x"}},
			{Text: "done"},
		},
	}
	srv, sess := startTestProxy(t, target, nil)

	status, raw := postJSON(t, srv.GoogleURL()+"/v1beta/models/gemini-mock:generateContent", map[string]any{
		"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": "hi"}}}},
	})
	if status != http.StatusOK {
		t.Fatalf("first status = %d body = %s", status, raw)
	}
	var first struct {
		Candidates []struct {
			Content struct {
				Role  string `json:"role"`
				Parts []struct {
					FunctionCall struct {
						Name string         `json:"name"`
						Args map[string]any `json:"args"`
					} `json:"functionCall"`
				} `json:"parts"`
			} `json:"content"`
			FinishReason string `json:"finishReason"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(raw, &first); err != nil {
		t.Fatalf("decode: %v: %s", err, raw)
	}
	if len(first.Candidates) != 1 || first.Candidates[0].Content.Role != "model" {
		t.Fatalf("google payload = %s", raw)
	}
	parts := first.Candidates[0].Content.Parts
	if len(parts) != 1 || parts[0].FunctionCall.Name != "lookup" || parts[0].FunctionCall.Args["q"] != "x" {
		t.Fatalf("parts = %+v", parts)
	}
	if first.Candidates[0].FinishReason != "STOP" || first.UsageMetadata.PromptTokenCount == 0 {
		t.Fatalf("candidate = %+v", first.Candidates[0])
	}

	status, raw = postJSON(t, srv.GoogleURL()+"/v1beta/models/gemini-mock:generateContent", map[string]any{
		"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": "hi"}}}},
	})
	if status != http.StatusOK {
		t.Fatalf("second status = %d body = %s", status, raw)
	}
	var second struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &second); err != nil {
		t.Fatalf("decode second: %v: %s", err, raw)
	}
	if len(second.Candidates) != 1 || len(second.Candidates[0].Content.Parts) != 1 || second.Candidates[0].Content.Parts[0].Text != "done" {
		t.Fatalf("second payload = %s", raw)
	}
	if got := len(recordsOfType(sess, session.TypeToolCall)); got != 1 {
		t.Fatalf("tool calls = %d, want 1", got)
	}
}

func TestProxyMockGoogleStream(t *testing.T) {
	target := &Target{
		Protocol: "mock",
		ID:       "gemini-mock",
		Mock:     []llm.MockStep{{Text: "streamed"}},
	}
	srv, _ := startTestProxy(t, target, nil)
	status, raw := postJSON(t, srv.GoogleURL()+"/v1beta/models/gemini-mock:streamGenerateContent", map[string]any{
		"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": "hi"}}}},
	})
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, raw)
	}
	body := string(raw)
	if !strings.HasPrefix(body, "data: ") || !strings.Contains(body, `"text":"streamed"`) {
		t.Fatalf("google SSE = %s", body)
	}
	if strings.Contains(body, "chat.completion") || strings.Contains(body, `"choices"`) {
		t.Fatalf("google SSE leaked OpenAI shape: %s", body)
	}
	if parsed := llm.ParseSSE("google", raw); parsed.Text != "streamed" {
		t.Fatalf("parsed google SSE = %+v\n%s", parsed, body)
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
	target := &Target{Protocol: "mock", ID: "mock", Mock: []llm.MockStep{{Text: "ok"}, {Text: "ok"}}}
	srv, sess := startTestProxy(t, target, func(cfg *Config) {
		cfg.MaxSteps = 1
		cfg.OnLimitExceeded = func() { trips.Add(1) }
	})
	body := map[string]any{"model": "m", "messages": []any{map[string]any{"role": "user", "content": "hi"}}}
	if status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", body); status != http.StatusOK {
		t.Fatalf("first status = %d body = %s", status, raw)
	}
	// Reaching max_steps in a completed response is not an overrun: the trip
	// only happens when the next request asks for another step.
	if got := trips.Load(); got != 0 {
		t.Fatalf("OnLimitExceeded calls after first response = %d, want 0", got)
	}
	if got := srv.LimitReason(); got != "" {
		t.Fatalf("limit reason after first response = %q, want empty", got)
	}
	if errs := recordsOfType(sess, session.TypeError); len(errs) != 0 {
		t.Fatalf("error records after first response = %+v", errs)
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

func TestProxyMaxStepsAtLimitWithoutFurtherRequest(t *testing.T) {
	var trips atomic.Int64
	target := &Target{Protocol: "mock", ID: "mock", Mock: []llm.MockStep{{Text: "ok"}}}
	srv, sess := startTestProxy(t, target, func(cfg *Config) {
		cfg.MaxSteps = 1
		cfg.OnLimitExceeded = func() { trips.Add(1) }
	})
	body := map[string]any{"model": "m", "messages": []any{map[string]any{"role": "user", "content": "hi"}}}
	status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", body)
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, raw)
	}
	if got := srv.Stats().Steps; got != 1 {
		t.Fatalf("steps = %d, want 1", got)
	}
	if got := trips.Load(); got != 0 {
		t.Fatalf("OnLimitExceeded calls = %d, want 0", got)
	}
	if got := srv.LimitReason(); got != "" {
		t.Fatalf("limit reason = %q, want empty", got)
	}
	if errs := recordsOfType(sess, session.TypeError); len(errs) != 0 {
		t.Fatalf("error records = %+v, want none", errs)
	}
}

func TestProxyMaxUSDBreaker(t *testing.T) {
	var trips atomic.Int64
	target := &Target{
		Protocol:   "mock",
		ID:         "mock",
		CostInput:  1_000_000,
		CostOutput: 1_000_000,
		Mock:       []llm.MockStep{{Text: "expensive"}},
	}
	srv, sess := startTestProxy(t, target, func(cfg *Config) {
		cfg.MaxUSD = 0.5
		cfg.OnLimitExceeded = func() { trips.Add(1) }
	})
	body := map[string]any{"model": "m", "messages": []any{map[string]any{"role": "user", "content": "hi"}}}
	if status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", body); status != http.StatusOK {
		t.Fatalf("first status = %d body = %s", status, raw)
	}
	if got := trips.Load(); got != 0 {
		t.Fatalf("OnLimitExceeded calls after first response = %d, want 0", got)
	}
	if errs := recordsOfType(sess, session.TypeError); len(errs) != 0 {
		t.Fatalf("error records after first response = %+v", errs)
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
	target := &Target{Protocol: "mock", ID: "mock", Mock: []llm.MockStep{{Text: "ok"}, {Text: "ok"}}}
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

func toolArgs(c llm.ToolCall) string {
	if c.RawArguments != "" {
		return c.RawArguments
	}
	return fmt.Sprint(c.Arguments)
}

// B2: a repeated history message must record each tool result id once.
func TestB2ToolResultRecordedOnce(t *testing.T) {
	target := &Target{Protocol: "mock", ID: "mock", Mock: []llm.MockStep{{Text: "ok"}}}
	srv, sess := startTestProxy(t, target, nil)
	body := map[string]any{
		"model": "m",
		"messages": []any{
			map[string]any{"role": "user", "content": "hi"},
			map[string]any{"role": "tool", "tool_call_id": "call_1", "name": "read_file", "content": "one"},
			map[string]any{"role": "tool", "tool_call_id": "call_1", "name": "read_file", "content": "two"},
		},
	}
	postJSON(t, srv.OpenAIURL()+"/chat/completions", body)
	postJSON(t, srv.OpenAIURL()+"/chat/completions", body)
	results := recordsOfType(sess, session.TypeToolResult)
	if len(results) != 1 {
		t.Fatalf("tool result records = %d, want 1: %+v", len(results), results)
	}
}

// B3: Gemini requests must not get a body model field and use the stripped path.
func TestB3GoogleForwardNoBodyModel(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"ok"}]}}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1}}`)
	}))
	defer upstream.Close()
	target := &Target{Protocol: "google", ID: "gemini-real", BaseURL: upstream.URL}
	srv, _ := startTestProxy(t, target, nil)
	status, raw := postJSON(t, srv.GoogleURL()+"/v1beta/models/client-model:generateContent", map[string]any{
		"model":    "client-model",
		"contents": []any{map[string]any{"role": "user", "parts": []any{map[string]any{"text": "hi"}}}},
	})
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, raw)
	}
	if gotPath != "/v1beta/models/gemini-real:generateContent" {
		t.Fatalf("upstream path = %q", gotPath)
	}
	if _, ok := gotBody["model"]; ok {
		t.Fatalf("gemini body must not contain model: %+v", gotBody)
	}
}

// B12: SSE response capture is bounded to maxBodyBytes while the client still
// receives the full stream.
func TestB12SSECaptureIsBounded(t *testing.T) {
	old := maxBodyBytes
	maxBodyBytes = 512
	defer func() { maxBodyBytes = old }()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for i := 0; i < 50; i++ {
			fmt.Fprintf(w, "data: %s\n\n", `{"choices":[{"delta":{"content":"chunk"}}]}`)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	target := &Target{Protocol: "openai", ID: "m", BaseURL: upstream.URL + "/v1"}
	srv, sess := startTestProxy(t, target, nil)
	status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model": "m", "stream": true, "messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK || len(raw) < 200 {
		t.Fatalf("status = %d response length = %d", status, len(raw))
	}
	for _, rec := range recordsOfType(sess, session.TypeModel) {
		if fmt.Sprint(rec.Attrs["eval.model.phase"]) != "response" {
			continue
		}
		b, err := sess.Payloads.Get(rec.Payload)
		if err != nil {
			t.Fatal(err)
		}
		if len(b) > 512 {
			t.Fatalf("captured SSE payload = %d bytes, want <= 512", len(b))
		}
		return
	}
	t.Fatal("missing response record")
}

func TestProxyRetryAfterExtraAndReasoningRecord(t *testing.T) {
	var attempts atomic.Int32
	var got map[string]any
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		_ = json.NewDecoder(r.Body).Decode(&got)
		if n == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"busy"}`)
			return
		}
		_, _ = io.WriteString(w, `{"id":"r1","choices":[{"message":{"content":"answer","reasoning_content":"hidden thought"}}],"usage":{"prompt_tokens":2,"completion_tokens":3}}`)
	}))
	defer upstream.Close()
	target := &Target{Protocol: "openai", ID: "upstream-model", BaseURL: upstream.URL, APIKey: "sk-test",
		Extra: map[string]any{"thinking": map[string]any{"type": "disabled"}}}
	srv, sess := startTestProxy(t, target, func(cfg *Config) {
		cfg.Retry = llm.RetryPolicy{MaxRetries: 2, BaseDelay: time.Millisecond, MaxDelay: 5 * time.Millisecond}
		cfg.Gate = llm.NewGate(1, 0)
	})
	status, raw := postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model": "client-model", "messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK || !strings.Contains(string(raw), `"answer"`) {
		t.Fatalf("status=%d body=%s", status, raw)
	}
	if attempts.Load() != 2 {
		t.Fatalf("upstream attempts = %d, want 2", attempts.Load())
	}
	if got["model"] != "upstream-model" {
		t.Fatalf("rewritten model = %#v", got["model"])
	}
	thinking, _ := got["thinking"].(map[string]any)
	if thinking["type"] != "disabled" {
		t.Fatalf("extra not merged into upstream request: %#v", got)
	}
	if got := countModelPhase(sess, "reasoning"); got != 1 {
		t.Fatalf("reasoning records = %d, want 1", got)
	}
	for _, rec := range recordsOfType(sess, session.TypeModel) {
		if fmt.Sprint(rec.Attrs["eval.model.phase"]) == "response" {
			if fmt.Sprint(rec.Attrs["eval.model.reasoning_chars"]) != fmt.Sprint(len("hidden thought")) {
				t.Fatalf("reasoning_chars = %#v", rec.Attrs["eval.model.reasoning_chars"])
			}
		}
	}
}

func TestProxyTargetTimeoutIsApplied(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer upstream.Close()
	target := &Target{Protocol: "openai", ID: "m", BaseURL: upstream.URL + "/v1", Timeout: 50 * time.Millisecond}
	srv, _ := startTestProxy(t, target, func(cfg *Config) {
		cfg.Retry = llm.RetryPolicy{MaxAttempts: 1}
	})
	started := time.Now()
	status, _ := postJSON(t, srv.OpenAIURL()+"/chat/completions", map[string]any{
		"model": "m", "messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", status)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("proxy timeout not applied; request took %s", elapsed)
	}
}

func TestProxyMaxTokensDecoupledFromOutputLimit(t *testing.T) {
	var openAIBody, anthropicBody map[string]any
	openaiSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		openAIBody = map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&openAIBody)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
	}))
	defer openaiSrv.Close()
	openTarget := &Target{Protocol: "openai", ID: "m", BaseURL: openaiSrv.URL + "/v1", OutputLimit: 65536}
	openSrv, _ := startTestProxy(t, openTarget, nil)
	status, raw := postJSON(t, openSrv.OpenAIURL()+"/chat/completions", map[string]any{
		"model": "m", "messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK {
		t.Fatalf("status = %d body = %s", status, raw)
	}
	if _, ok := openAIBody["max_tokens"]; ok {
		t.Fatalf("limits.output leaked into proxy max_tokens: %#v", openAIBody)
	}

	anthropicSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		anthropicBody = map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&anthropicBody)
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"ok"}]}`)
	}))
	defer anthropicSrv.Close()
	anthropicTarget := &Target{Protocol: "anthropic", ID: "claude", BaseURL: anthropicSrv.URL, OutputLimit: 65536}
	anthropicProxy, _ := startTestProxy(t, anthropicTarget, nil)
	status, raw = postJSON(t, anthropicProxy.AnthropicURL()+"/v1/messages", map[string]any{
		"model": "claude", "messages": []any{map[string]any{"role": "user", "content": "hi"}},
	})
	if status != http.StatusOK {
		t.Fatalf("anthropic status = %d body = %s", status, raw)
	}
	if anthropicBody["max_tokens"] != float64(4096) {
		t.Fatalf("anthropic fallback max_tokens = %v, want 4096", anthropicBody["max_tokens"])
	}
}
