package cli

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/ui"
)

func TestEvalCLIConcurrencyPrecedence(t *testing.T) {
	ui.Init(true)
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
	t.Setenv("TEST_CLI_CONCURRENCY_KEY", "sk-test")
	dir := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWD) }()
	body := fmt.Sprintf(`
name: cli-conc
concurrency: 1
models:
  m:
    protocol: openai
    id: m
    base_url: %s/v1
    api_key_env: TEST_CLI_CONCURRENCY_KEY
benchmark:
  cases:
    - {id: c1, input: one}
    - {id: c2, input: two}
    - {id: c3, input: three}
  scorers:
    - ref: contains
      args: {text: ok}
base: {model: m}
`, srv.URL)
	if err := os.WriteFile("eval.yaml", []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) {
		t.Helper()
		cmd := NewRootCmd()
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("cli %v: %v", args, err)
		}
	}
	run("--out", "runs", "eval", "--quiet", "--cache=off", "eval.yaml")
	if got := maxActive.Load(); got != 1 {
		t.Fatalf("eval.yaml concurrency=1 max active = %d, want 1", got)
	}
	active.Store(0)
	maxActive.Store(0)
	run("--out", "runs", "eval", "--quiet", "--cache=off", "--concurrency", "2", "eval.yaml")
	if got := maxActive.Load(); got < 2 {
		t.Fatalf("--concurrency 2 max active = %d, want >= 2", got)
	}
}
