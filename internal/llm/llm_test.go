package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientRetry429RetryAfterAndJitter(t *testing.T) {
	var attempts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts <= 2 {
			w.Header().Set("Retry-After", "1") // capped by RetryMax in the test
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"rate limited"}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	client := NewClient()
	client.RetryBase = time.Millisecond
	client.RetryMax = 5 * time.Millisecond
	client.MaxRetries = 3
	var statuses []int
	start := time.Now()
	res, err := client.Chat(context.Background(), Request{
		Protocol: "openai", Model: "m", BaseURL: srv.URL, Messages: []Message{{Role: "user", Content: "hi"}},
		OnResponse: func(status int, _ []byte) { statuses = append(statuses, status) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "ok" || attempts != 3 {
		t.Fatalf("text=%q attempts=%d", res.Text, attempts)
	}
	if len(statuses) != 3 || statuses[0] != 429 || statuses[2] != 200 {
		t.Fatalf("statuses = %v", statuses)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Retry-After cap was not respected: %s", elapsed)
	}
}

func TestClientRetryTransportErrorAndContext(t *testing.T) {
	var calls int
	client := NewClient()
	client.RetryBase = time.Millisecond
	client.RetryMax = 2 * time.Millisecond
	client.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("temporary transport failure")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"recovered"}}]}`)), Request: r}, nil
	})}
	res, err := client.Chat(context.Background(), Request{Protocol: "openai", Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}})
	if err != nil || res.Text != "recovered" || calls != 2 {
		t.Fatalf("res=%+v err=%v calls=%d", res, err, calls)
	}

	alwaysFail := NewClient()
	alwaysFail.RetryBase = time.Second
	alwaysFail.RetryMax = time.Second
	alwaysFail.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("still down")
	})}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = alwaysFail.Chat(ctx, Request{Protocol: "openai", Model: "m", Messages: []Message{{Role: "user", Content: "hi"}}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("context cancellation took %s", elapsed)
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if d, ok := ParseRetryAfter("2", now); !ok || d != 2*time.Second {
		t.Fatalf("seconds = %v ok=%v", d, ok)
	}
	date := now.Add(3 * time.Second).Format(http.TimeFormat)
	if d, ok := ParseRetryAfter(date, now); !ok || d != 3*time.Second {
		t.Fatalf("http-date = %v ok=%v", d, ok)
	}
	if _, ok := ParseRetryAfter("nonsense", now); ok {
		t.Fatal("invalid Retry-After accepted")
	}
}

func TestChatOpenAIExtraAndReasoningContent(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"final","reasoning_content":"chain of thought"}}],"usage":{"prompt_tokens":2,"completion_tokens":3}}`)
	}))
	defer srv.Close()
	resp, err := NewClient().Chat(context.Background(), Request{
		Protocol: "openai", Model: "glm-test", BaseURL: srv.URL, Messages: []Message{{Role: "user", Content: "hi"}},
		Extra: map[string]any{"thinking": map[string]any{"type": "disabled"}, "model": "hijack", "messages": "hijack"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Text != "final" || resp.Reasoning != "chain of thought" {
		t.Fatalf("response = %+v", resp)
	}
	if got["model"] != "glm-test" {
		t.Fatalf("extra overrode model: %#v", got["model"])
	}
	if _, ok := got["messages"].([]any); !ok {
		t.Fatalf("extra overrode messages: %#v", got["messages"])
	}
	thinking, _ := got["thinking"].(map[string]any)
	if thinking["type"] != "disabled" {
		t.Fatalf("extra thinking missing: %#v", got["thinking"])
	}
}

func TestParseReasoningContentNonStreamAndSSE(t *testing.T) {
	raw := []byte(`{"id":"r1","choices":[{"message":{"content":"answer","reasoning_content":"thought"}}],"usage":{"prompt_tokens":1,"completion_tokens":2}}`)
	parsed := ParseResponse("openai", raw)
	if parsed.Reasoning != "thought" || parsed.Text != "answer" {
		t.Fatalf("parsed response = %+v", parsed)
	}
	sse := []byte("data: {\"id\":\"r1\",\"choices\":[{\"delta\":{\"reasoning_content\":\"think \"}}]}\n\n" +
		"data: {\"id\":\"r1\",\"choices\":[{\"delta\":{\"reasoning_content\":\"more\",\"content\":\"ans\"}}]}\n\n" +
		"data: [DONE]\n\n")
	streamed := ParseSSE("openai", sse)
	if streamed.Reasoning != "think more" || streamed.Text != "ans" {
		t.Fatalf("streamed response = %+v", streamed)
	}
	anth := []byte("data: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"thinking_delta\",\"thinking\":\"plan\"}}\n\n")
	if got := ParseSSE("anthropic", anth); got.Reasoning != "plan" {
		t.Fatalf("anthropic reasoning = %+v", got)
	}
}

func TestGateConcurrencyAndRPM(t *testing.T) {
	gate := NewGate(2, 0)
	var active, maxActive atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := gate.Acquire(context.Background())
			if err != nil {
				t.Errorf("acquire: %v", err)
				return
			}
			cur := active.Add(1)
			for {
				prev := maxActive.Load()
				if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(10 * time.Millisecond)
			active.Add(-1)
			release()
		}()
	}
	wg.Wait()
	if maxActive.Load() > 2 {
		t.Fatalf("max active = %d, want <= 2", maxActive.Load())
	}

	rpmGate := NewGate(0, 2)
	rpmGate.Window = 40 * time.Millisecond
	start := time.Now()
	for i := 0; i < 3; i++ {
		release, err := rpmGate.Acquire(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		release()
	}
	if elapsed := time.Since(start); elapsed < 25*time.Millisecond {
		t.Fatalf("RPM gate did not delay third request: %s", elapsed)
	}
}

func TestGateMinIntervalPacingAndCancel(t *testing.T) {
	gate := NewGate(1, 0, 60*time.Millisecond)
	start := time.Now()
	for i := 0; i < 3; i++ {
		release, err := gate.Acquire(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		release()
	}
	if elapsed := time.Since(start); elapsed < 110*time.Millisecond {
		t.Fatalf("min interval pacing elapsed = %s, want >= 2 intervals", elapsed)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := gate.Acquire(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("acquire during pacing err = %v, want deadline exceeded", err)
	}
}

func TestGateCooldownBlocksSharedEndpoint(t *testing.T) {
	gate := NewGate(2, 0)
	gate.Cooldown(80 * time.Millisecond)
	start := time.Now()
	release, err := gate.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release()
	if elapsed := time.Since(start); elapsed < 70*time.Millisecond {
		t.Fatalf("cooldown elapsed = %s, want >= 80ms", elapsed)
	}
	var nilGate *Gate
	nilGate.Cooldown(time.Second)
}

func TestNewClientTransportTunedAndBlocksCrossHostRedirects(t *testing.T) {
	client := NewClient()
	tr, ok := client.HTTP.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("transport = %T, want *http.Transport", client.HTTP.Transport)
	}
	if tr.MaxIdleConns != 128 || tr.MaxIdleConnsPerHost != 32 || tr.IdleConnTimeout != 90*time.Second {
		t.Fatalf("transport tuning = maxIdle:%d perHost:%d idle:%s", tr.MaxIdleConns, tr.MaxIdleConnsPerHost, tr.IdleConnTimeout)
	}
	if client.HTTP.CheckRedirect == nil {
		t.Fatal("CheckRedirect is nil")
	}
}

func TestClientCrossHostRedirectDoesNotLeakAPIKey(t *testing.T) {
	var destHits atomic.Int32
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		destHits.Add(1)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"leaked"}}]}`)
	}))
	defer dest.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dest.URL+"/v1/chat/completions", http.StatusTemporaryRedirect)
	}))
	defer origin.Close()
	client := NewClient()
	client.MaxRetries = 0
	_, err := client.Chat(context.Background(), Request{
		Protocol: "openai", Model: "m", BaseURL: origin.URL, APIKey: "sk-secret",
		Headers:  map[string]string{"x-api-key": "secret-key", "x-goog-api-key": "google-key"},
		Messages: []Message{{Role: "user", Content: "hi"}},
	})
	if err == nil {
		t.Fatal("expected cross-host redirect to stop with an HTTP error")
	}
	if got := destHits.Load(); got != 0 {
		t.Fatalf("cross-host redirect reached destination %d times, want 0", got)
	}
}

func TestClientGateReleasesSemaphoreDuring429Backoff(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"busy"}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	gate := NewGate(1, 0)
	client := NewClient()
	client.MaxRetries = 2
	client.RetryBase = 500 * time.Millisecond
	client.RetryMax = 500 * time.Millisecond
	firstStatus := make(chan int, 1)
	firstDone := make(chan error, 1)
	go func() {
		_, err := client.Chat(context.Background(), Request{
			Protocol: "openai", Model: "m", BaseURL: srv.URL, Messages: []Message{{Role: "user", Content: "first"}},
			Gate: gate,
			OnResponse: func(status int, _ []byte) {
				select {
				case firstStatus <- status:
				default:
				}
			},
		})
		firstDone <- err
	}()
	status := <-firstStatus
	if status != http.StatusTooManyRequests {
		t.Fatalf("first status = %d, want 429", status)
	}
	deadline := time.Now().Add(time.Second)
	for {
		gate.mu.Lock()
		cooling := gate.nextAllowed.After(time.Now())
		gate.mu.Unlock()
		if cooling {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("429 retry never set shared cooldown")
		}
		time.Sleep(time.Millisecond)
	}
	if held := len(gate.sem); held != 0 {
		t.Fatalf("gate semaphore is held during 429 backoff (%d/%d slots in use)", held, cap(gate.sem))
	}
	if _, err := client.Chat(context.Background(), Request{
		Protocol: "openai", Model: "m", BaseURL: srv.URL, Messages: []Message{{Role: "user", Content: "second"}},
		Gate: gate,
	}); err != nil {
		t.Fatalf("second chat: %v", err)
	}
	if err := <-firstDone; err != nil {
		t.Fatalf("first chat: %v", err)
	}
	if got := requests.Load(); got != 3 {
		t.Fatalf("requests = %d, want 3", got)
	}
}

func TestClientRetryReacquiresGateRPMWindow(t *testing.T) {
	var mu sync.Mutex
	var requestTimes []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requestTimes = append(requestTimes, time.Now())
		n := len(requestTimes)
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"busy"}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	gate := NewGate(0, 1)
	gate.Window = 220 * time.Millisecond
	client := NewClient()
	res, err := client.Chat(context.Background(), Request{
		Protocol: "openai", Model: "m", BaseURL: srv.URL, Messages: []Message{{Role: "user", Content: "hi"}}, Gate: gate,
		Retry: RetryPolicy{MaxAttempts: 2, BaseDelay: 5 * time.Millisecond, MaxDelay: 5 * time.Millisecond},
	})
	if err != nil || res.Text != "ok" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	mu.Lock()
	times := append([]time.Time(nil), requestTimes...)
	mu.Unlock()
	if len(times) != 2 {
		t.Fatalf("request times = %d, want 2", len(times))
	}
	if gap := times[1].Sub(times[0]); gap < 150*time.Millisecond {
		t.Fatalf("retry gap = %s, want retry to wait for the RPM window", gap)
	}
}

func TestClientRetryReacquiresGateCooldown(t *testing.T) {
	var mu sync.Mutex
	var requestTimes []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requestTimes = append(requestTimes, time.Now())
		n := len(requestTimes)
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"busy"}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	gate := NewGate(1, 0)
	client := NewClient()
	cooled := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		_, err := client.Chat(context.Background(), Request{
			Protocol: "openai", Model: "m", BaseURL: srv.URL, Messages: []Message{{Role: "user", Content: "hi"}}, Gate: gate,
			Retry: RetryPolicy{MaxAttempts: 2, BaseDelay: 30 * time.Millisecond, MaxDelay: 30 * time.Millisecond},
			OnResponse: func(status int, _ []byte) {
				if status == http.StatusTooManyRequests {
					select {
					case cooled <- struct{}{}:
					default:
					}
				}
			},
		})
		done <- err
	}()
	<-cooled
	gate.Cooldown(150 * time.Millisecond)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	times := append([]time.Time(nil), requestTimes...)
	mu.Unlock()
	if len(times) != 2 {
		t.Fatalf("request times = %d, want 2", len(times))
	}
	if gap := times[1].Sub(times[0]); gap < 110*time.Millisecond {
		t.Fatalf("retry gap = %s, want retry to wait for cooldown", gap)
	}
}

func TestClientModelRetryPolicyAnd429Cooldown(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) <= 5 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"busy"}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"recovered"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	gate := NewGate(2, 0)
	client := NewClient()
	client.RetryBase = time.Millisecond
	client.RetryMax = 150 * time.Millisecond
	done := make(chan error, 1)
	go func() {
		res, err := client.Chat(context.Background(), Request{
			Protocol: "openai", Model: "m", BaseURL: srv.URL, Messages: []Message{{Role: "user", Content: "hi"}}, Gate: gate,
			Retry: RetryPolicy{MaxAttempts: 8, BaseDelay: time.Millisecond, MaxDelay: 150 * time.Millisecond},
		})
		if err == nil && res.Text != "recovered" {
			err = errors.New("unexpected response: " + res.Text)
		}
		done <- err
	}()
	cooled := false
	deadline := time.Now().Add(120 * time.Millisecond)
	for time.Now().Before(deadline) {
		gate.mu.Lock()
		next := gate.nextAllowed
		gate.mu.Unlock()
		if next.After(time.Now().Add(40 * time.Millisecond)) {
			cooled = true
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !cooled {
		t.Fatal("429 retry did not advance shared gate cooldown")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := attempts.Load(); got != 6 {
		t.Fatalf("attempts = %d, want 6", got)
	}
}
