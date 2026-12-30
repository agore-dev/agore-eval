package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/store"
)

func TestRunEvalConcurrencyPrecedence(t *testing.T) {
	var active, maxActive atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := active.Add(1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		active.Add(-1)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	t.Setenv("TEST_CONC_KEY", "sk-test")
	dir := t.TempDir()
	ld := loadEval(t, dir, fmt.Sprintf(`
name: conc
concurrency: 1
models:
  m:
    protocol: openai
    id: m
    base_url: %s/v1
    api_key_env: TEST_CONC_KEY
benchmark:
  cases:
    - {id: c1, input: one}
    - {id: c2, input: two}
    - {id: c3, input: three}
  scorers:
    - ref: contains
      args: {text: ok}
base: {model: m}
`, srv.URL))
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: store.New(t.TempDir())})
	if err != nil || len(results) != 3 {
		t.Fatalf("results=%d err=%v", len(results), err)
	}
	if got := maxActive.Load(); got != 1 {
		t.Fatalf("eval.yaml concurrency=1 allowed max active %d, want 1", got)
	}
	active.Store(0)
	maxActive.Store(0)
	_, results, err = Run(context.Background(), Options{Loaded: ld, Store: store.New(t.TempDir()), Concurrency: 2})
	if err != nil || len(results) != 3 {
		t.Fatalf("explicit concurrency results=%d err=%v", len(results), err)
	}
	if got := maxActive.Load(); got < 2 {
		t.Fatalf("explicit concurrency=2 allowed max active %d, want >= 2", got)
	}
}

func TestRunMinIntervalPacing(t *testing.T) {
	times := make(chan time.Time, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		times <- time.Now()
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	t.Setenv("TEST_PACE_KEY", "sk-test")
	dir := t.TempDir()
	ld := loadEval(t, dir, fmt.Sprintf(`
name: pacing
models:
  m:
    protocol: openai
    id: m
    base_url: %s/v1
    api_key_env: TEST_PACE_KEY
    transport:
      rate_limit:
        min_interval_ms: 80
benchmark:
  cases:
    - {id: c1, input: one}
    - {id: c2, input: two}
    - {id: c3, input: three}
  scorers:
    - ref: contains
      args: {text: ok}
base: {model: m}
`, srv.URL))
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: store.New(t.TempDir()), Concurrency: 3})
	if err != nil || len(results) != 3 {
		t.Fatalf("results=%d err=%v", len(results), err)
	}
	var stamps []time.Time
	for i := 0; i < 3; i++ {
		stamps = append(stamps, <-times)
	}
	sort.Slice(stamps, func(i, j int) bool { return stamps[i].Before(stamps[j]) })
	for i := 1; i < len(stamps); i++ {
		if gap := stamps[i].Sub(stamps[i-1]); gap < 60*time.Millisecond {
			t.Fatalf("request %d gap = %s, want >= 80ms pacing (allow jitter)", i, gap)
		}
	}
}

func TestPreparePreRegistersGateAndRetryForJudge(t *testing.T) {
	dir := t.TempDir()
	ld := loadEval(t, dir, `
name: pregate
models:
  weak:
    protocol: openai
    id: glm-4-flash
    base_url: https://api.example.test/v4
    api_key_env: TEST_GLM_KEY
    transport:
      rate_limit:
        min_interval_ms: 150
      retry:
        max_attempts: 8
        base_delay_ms: 10
        max_delay_ms: 50
benchmark:
  cases: [{id: c1, input: hi}]
  scorers: [{ref: exact, args: {value: ok}}]
base: {model: weak}
`)
	r := &Runner{ld: ld, modelMap: map[string]*models.Resolved{}, modelErrs: map[string]error{}, gates: map[string]*llm.Gate{}}
	if err := r.prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	m := r.modelMap["weak"]
	if m == nil {
		t.Fatal("model was not resolved")
	}
	key := gateKey(m)
	gate := r.gates[key]
	if gate == nil {
		t.Fatal("prepare did not pre-register gate for min_interval_ms model")
	}
	if gate.MinInterval != 150*time.Millisecond {
		t.Fatalf("gate min interval = %s, want 150ms", gate.MinInterval)
	}
	if r.gateForResolved(m) != gate {
		t.Fatal("judge gate lookup did not reuse pre-registered gate")
	}
	target := r.modelTarget("weak")
	if target == nil || target.Gate != gate {
		t.Fatalf("subject target gate = %+v, want pre-registered gate", target)
	}
	if target.Retry.MaxAttempts != 8 || target.Retry.BaseDelay != 10*time.Millisecond || target.Retry.MaxDelay != 50*time.Millisecond {
		t.Fatalf("target retry = %+v", target.Retry)
	}
}

func TestRunModelRetryOverrides429(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) <= 5 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"code":"1305","message":"too many requests"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	t.Setenv("TEST_RETRY_KEY", "sk-test")
	dir := t.TempDir()
	ld := loadEval(t, dir, fmt.Sprintf(`
name: retry
models:
  glm:
    protocol: openai
    id: glm-4.7-flash
    base_url: %s/v1
    api_key_env: TEST_RETRY_KEY
    transport:
      retry:
        max_attempts: 6
        base_delay_ms: 1
        max_delay_ms: 5
benchmark:
  cases: [{id: c1, input: hi}]
  scorers: [{ref: contains, args: {text: ok}}]
base: {model: glm}
`, srv.URL))
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: store.New(t.TempDir())})
	if err != nil || len(results) != 1 || results[0].Status != "passed" {
		t.Fatalf("results=%+v err=%v", results, err)
	}
	if got := attempts.Load(); got != 6 {
		t.Fatalf("attempts = %d, want 6", got)
	}
}

func TestRunJudgeNamedModelRetry(t *testing.T) {
	var judgeAttempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["response_format"] == nil {
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"done"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
			return
		}
		if judgeAttempts.Add(1) <= 5 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":{"code":"1305"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{\"score\":1,\"label\":\"pass\",\"rationale\":\"ok\",\"evidence\":[\"e1\"]}"}}],"usage":{"prompt_tokens":2,"completion_tokens":2}}`)
	}))
	defer srv.Close()
	t.Setenv("TEST_JUDGE_KEY", "sk-test")
	dir := t.TempDir()
	ld := loadEval(t, dir, fmt.Sprintf(`
name: judge-retry
models:
  weak:
    protocol: openai
    id: glm-4.7-flash
    base_url: %s/v1
    api_key_env: TEST_JUDGE_KEY
    transport:
      retry:
        max_attempts: 6
        base_delay_ms: 1
        max_delay_ms: 5
benchmark:
  cases: [{id: c1, input: question}]
  scorers:
    - ref: llm_judge
      args: {model: weak, rubric: ok}
base: {model: weak}
`, srv.URL))
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: store.New(t.TempDir())})
	if err != nil || len(results) != 1 || results[0].Status != "passed" {
		t.Fatalf("results=%+v err=%v", results, err)
	}
	if got := judgeAttempts.Load(); got != 6 {
		t.Fatalf("judge attempts = %d, want 6", got)
	}
}
