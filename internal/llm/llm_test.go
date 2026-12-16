package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestChatURL(t *testing.T) {
	cases := map[string]string{
		"":                                            "https://api.openai.com/v1/chat/completions",
		"https://api.openai.com":                      "https://api.openai.com/v1/chat/completions",
		"https://api.openai.com/v1":                   "https://api.openai.com/v1/chat/completions",
		"https://api.example.com/v4":                  "https://api.example.com/v4/chat/completions",
		"https://api.example.com/v2":                  "https://api.example.com/v2/chat/completions",
		"https://api.example.com/v1beta/openai":       "https://api.example.com/v1beta/openai/chat/completions",
		"https://api.example.com/openai/v1/":          "https://api.example.com/openai/v1/chat/completions",
		"https://api.example.com/v1/chat/completions": "https://api.example.com/v1/chat/completions",
	}
	for in, want := range cases {
		if got := ChatURL(in); got != want {
			t.Errorf("ChatURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestChatGoogleFunctionResponseWrapping(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"ok"}]}}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1}}`)
	}))
	defer srv.Close()
	req := Request{
		Protocol: "google", Model: "gemini", BaseURL: srv.URL,
		Messages: []Message{
			{Role: "tool", Name: "obj", Content: `{"ok":true}`},
			{Role: "tool", Name: "num", Content: `42`},
			{Role: "tool", Name: "arr", Content: `[1,2]`},
			{Role: "tool", Name: "bool", Content: `true`},
		},
	}
	if _, err := NewClient().Chat(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	contents := got["contents"].([]any)
	parts := contents[0].(map[string]any)["parts"].([]any)
	if len(parts) != 4 {
		t.Fatalf("parts = %+v", parts)
	}
	want := map[string]string{"obj": "object", "num": "42", "arr": "[1,2]", "bool": "true"}
	for _, raw := range parts {
		fr := raw.(map[string]any)["functionResponse"].(map[string]any)
		name := fr["name"].(string)
		resp, ok := fr["response"].(map[string]any)
		if !ok {
			t.Fatalf("%s response is not an object: %#v", name, fr["response"])
		}
		switch name {
		case "obj":
			if resp["ok"] != true {
				t.Fatalf("obj response = %#v", resp)
			}
		default:
			if resp["output"] != want[name] || len(resp) != 1 {
				t.Fatalf("%s response = %#v, want output=%q", name, resp, want[name])
			}
		}
	}
}

func TestChatGoogleJSONMimeType(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"{}"}]}}],"usageMetadata":{"promptTokenCount":1,"candidatesTokenCount":1}}`)
	}))
	defer srv.Close()
	req := Request{Protocol: "google", Model: "gemini", BaseURL: srv.URL, JSON: true, Messages: []Message{{Role: "user", Content: "hi"}}}
	if _, err := NewClient().Chat(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	gen, _ := got["generationConfig"].(map[string]any)
	if gen == nil || gen["responseMimeType"] != "application/json" {
		t.Fatalf("generationConfig = %#v", got["generationConfig"])
	}
}

func TestParseSSE(t *testing.T) {
	for _, protocol := range []string{"openai", "anthropic", "google"} {
		resp := Response{ResponseID: "r1", Model: "m", Text: "hello", Usage: Usage{InputTokens: 3, OutputTokens: 4}}
		parsed := ParseSSE(protocol, EncodeMockSSE(protocol, "m", resp))
		if parsed.Text != "hello" || parsed.Usage.InputTokens != 3 || parsed.Usage.OutputTokens != 4 {
			t.Fatalf("%s SSE parsed = %+v", protocol, parsed)
		}
	}
	raw := []byte("data: {\"id\":\"x\",\"choices\":[{\"delta\":{\"content\":\"hel\"}}]}\n\n" +
		"data: {\"id\":\"x\",\"choices\":[{\"delta\":{\"content\":\"lo\"}}]}\n\n" +
		"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":3}}\n\n" +
		"data: [DONE]\n\n")
	parsed := ParseSSE("openai", raw)
	if parsed.Text != "hello" || parsed.ResponseID != "x" || parsed.Usage.InputTokens != 2 || parsed.Usage.OutputTokens != 3 {
		t.Fatalf("openai SSE = %+v", parsed)
	}
	toolResp := Response{ResponseID: "r2", Model: "m", ToolCalls: []ToolCall{{ID: "c1", Name: "read_file", Arguments: map[string]any{"path": "a.txt"}}}}
	for _, protocol := range []string{"openai", "anthropic", "google"} {
		parsed := ParseSSE(protocol, EncodeMockSSE(protocol, "m", toolResp))
		if len(parsed.ToolCalls) != 1 || parsed.ToolCalls[0].Name != "read_file" || parsed.ToolCalls[0].Arguments["path"] != "a.txt" {
			t.Fatalf("%s SSE tool calls = %+v", protocol, parsed.ToolCalls)
		}
	}
}

func TestMockChatConcurrent(t *testing.T) {
	steps := make([]MockStep, 64)
	for i := range steps {
		steps[i] = MockStep{Text: "ok"}
	}
	m := NewMock("", steps)
	var wg sync.WaitGroup
	errs := make(chan error, 32)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := m.Chat(context.Background(), Request{Model: "shared"})
			if err != nil {
				errs <- err
				return
			}
			if resp.Model != "shared" {
				errs <- &modelMismatchError{got: resp.Model}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if m.Model != "shared" {
		t.Fatalf("mock model = %q", m.Model)
	}
}

type modelMismatchError struct{ got string }

func (e *modelMismatchError) Error() string { return "mock response model = " + e.got }
