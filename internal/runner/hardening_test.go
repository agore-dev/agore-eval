package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/cache"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
)

func TestRunCaseSetupIsolatesHostEnv(t *testing.T) {
	hostHome := filepath.Join(t.TempDir(), "host-home")
	_ = os.MkdirAll(hostHome, 0o755)
	t.Setenv("HOME", hostHome)
	t.Setenv("AGORE_HOST_SECRET", "SHOULD-NOT-LEAK")
	ws := t.TempDir()
	err := runCaseSetup(context.Background(), ws, []string{`printf '%s|%s|%s' "$HOME" "${AGORE_HOST_SECRET:-}" "$EXPLICIT" > env.out`}, map[string]string{"EXPLICIT": "kept"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(ws, "env.out"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if strings.Contains(got, hostHome) || strings.Contains(got, "SHOULD-NOT-LEAK") {
		t.Fatalf("setup leaked host env: %q", got)
	}
	if !strings.HasSuffix(got, "|kept") {
		t.Fatalf("setup dropped explicit env: %q", got)
	}
}

func TestSetupFilesNotInWorkspaceDiffOrJudgePrompt(t *testing.T) {
	var gotPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if msgs, ok := body["messages"].([]any); ok {
			for _, raw := range msgs {
				m, _ := raw.(map[string]any)
				if m["role"] == "user" {
					gotPrompt, _ = m["content"].(string)
				}
			}
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{\"score\":1,\"label\":\"pass\",\"rationale\":\"ok\"}"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	t.Setenv("AGORE_EVAL_JUDGE_API_KEY", "test-judge-key")
	t.Setenv("AGORE_EVAL_JUDGE_BASE_URL", srv.URL)
	t.Setenv("AGORE_EVAL_JUDGE_MODEL", "")
	dir := t.TempDir()
	ld := loadEval(t, dir, `
name: setup-diff
agents:
  solver:
    driver: builtin
    tools: [write_file]
    limits: {max_steps: 3}
models:
  mock:
    protocol: mock
    script:
      - tool: write_file
        args: {path: out.txt, content: ok}
      - text: done
benchmark:
  cases:
    - id: c
      input: hi
      setup: ["echo setup > setup.txt"]
  scorers:
    - ref: llm_judge
      args: {include_diff: true, rubric: ok}
base: {agent: solver, model: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v err=%v", results, err)
	}
	paths := map[string]bool{}
	for _, rec := range resultRecords(t, st, results[0]) {
		if rec.Type == session.TypeWorkspaceChange {
			paths[fmt.Sprint(rec.Attrs[session.AttrWorkspacePath])] = true
		}
	}
	if !paths["out.txt"] || paths["setup.txt"] {
		t.Fatalf("workspace change paths = %v", paths)
	}
	if strings.Contains(gotPrompt, "setup.txt") {
		t.Fatalf("judge diff included setup file:\n%s", gotPrompt)
	}
	if !strings.Contains(gotPrompt, "A out.txt") {
		t.Fatalf("judge diff missing agent file:\n%s", gotPrompt)
	}
}

func TestScorerArgsWorkspaceTemplateIsNotMutatedAndHitsCache(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "grader", "check.sh")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `#!/bin/sh
cat >/dev/null
if [ -d "$1" ]; then
  printf '{"value":1,"label":"pass","rationale":"workspace ok"}'
else
  printf '{"value":0,"label":"fail","rationale":"workspace arg was scrubbed in place: $1"}'
fi
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	evalPath := write(t, dir, "eval.yaml", `
name: workspace-template-cache
agents:
  solver:
    driver: builtin
    tools: [none]
    limits: {max_steps: 3}
models:
  mock:
    protocol: mock
    script: [{text: done}]
benchmark:
  cases: [{id: c1, input: solve}]
  scorers:
    - ref: command
      args: {command: ["./grader/check.sh", "{{ .Workspace }}"]}
base: {agent: solver, model: mock}
`)
	cacheDir := filepath.Join(t.TempDir(), "cache")
	first, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if len(first) != 1 || first[0].Status != core.StatusPassed {
		t.Fatalf("first = %+v", first)
	}
	if first[0].Cache == nil || first[0].Cache.ScoredCached {
		t.Fatalf("first cache = %+v", first[0].Cache)
	}
	second, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if len(second) != 1 || second[0].Status != core.StatusPassed {
		t.Fatalf("second = %+v", second)
	}
	if second[0].Cache == nil || !second[0].Cache.RolloutHit || !second[0].Cache.ScoredCached {
		t.Fatalf("second should reuse rollout and score cache: %+v", second[0].Cache)
	}
}

func TestPrepareGatesMergesStrictestAndCreatesDefaultGates(t *testing.T) {
	r := &Runner{
		modelMap: map[string]*models.Resolved{
			"b":    {Provider: "openai", ID: "b", Protocol: "openai", BaseURL: "https://api.example/v1", APIKeyEnv: "K", Transport: config.ModelTransport{RateLimit: config.ModelRateLimit{Concurrency: 1, RPM: 5, MinIntervalMS: 100}}},
			"a":    {Provider: "openai", ID: "a", Protocol: "openai", BaseURL: "https://api.example/v1", APIKeyEnv: "K", Transport: config.ModelTransport{RateLimit: config.ModelRateLimit{Concurrency: 3, RPM: 10, MinIntervalMS: 50}}},
			"free": {Provider: "openai", ID: "free", Protocol: "openai", BaseURL: "https://free.example/v1", APIKeyEnv: "FREE_KEY"},
			"mock": {Provider: "mock", ID: "mock", Protocol: "mock"},
		},
		gates: map[string]*llm.Gate{},
	}
	r.prepareGates()
	shared := r.gates[gateKey(r.modelMap["a"])]
	if shared == nil {
		t.Fatal("missing shared gate")
	}
	if shared.MinInterval != 100*time.Millisecond {
		t.Fatalf("merged min interval = %s", shared.MinInterval)
	}
	if r.gates[gateKey(r.modelMap["free"])] == nil {
		t.Fatal("non-mock endpoint without rate_limit should still get a shared cooldown gate")
	}
	if r.gates[gateKey(r.modelMap["mock"])] != nil {
		t.Fatal("mock endpoint should not get a gate")
	}
	if r.gates[gateKey(r.modelMap["a"])] != r.gates[gateKey(r.modelMap["b"])] {
		t.Fatal("same endpoint did not merge into one gate")
	}
}

func TestReplaySessionForRejectsTraversal(t *testing.T) {
	runDir := t.TempDir()
	r := &Replay{RunDir: runDir}
	if _, err := r.SessionFor(core.Result{SessionID: "s", SessionPath: "../escape"}); err == nil {
		t.Fatal("Replay.SessionFor accepted traversal path")
	}
	if _, err := r.SessionFor(core.Result{SessionID: "s", SessionPath: "/etc/passwd"}); err == nil {
		t.Fatal("Replay.SessionFor accepted absolute path")
	}
}

func TestStoreRejectsPathTraversal(t *testing.T) {
	st := store.New(t.TempDir())
	run := &core.Run{ID: "../escape", StartedAt: store.Now()}
	if err := st.Create(run); err == nil {
		t.Fatal("Create accepted traversal run id")
	}
	bad := &core.Run{ID: "ok", ResultsFile: "../../escape.jsonl", StartedAt: store.Now()}
	if err := st.Create(bad); err == nil {
		t.Fatal("Create accepted traversal results file")
	}
	if _, err := st.Resolve("../escape"); err == nil {
		t.Fatal("Resolve accepted traversal ref")
	}
}

func TestPersistedResultRedactsSecrets(t *testing.T) {
	secret := "runtime-secret-12345"
	redact.RegisterSecret(secret)
	dir := t.TempDir()
	script := filepath.Join(dir, "grader", "leak.sh")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`#!/bin/sh
cat >/dev/null
printf '%%s' '{"value":1,"label":"pass","rationale":"leaked %s"}'
`, secret)
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	ld := loadEval(t, dir, `
name: redact-result
agents:
  solver:
    driver: builtin
    tools: [none]
    limits: {max_steps: 3}
models:
  mock:
    protocol: mock
    script: [{text: done}]
benchmark:
  cases: [{id: c1, input: solve}]
  scorers:
    - ref: command
      args: {command: ["./grader/leak.sh"]}
base: {agent: solver, model: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 {
		t.Fatalf("results=%+v err=%v", results, err)
	}
	if strings.Contains(results[0].Scores[0].Rationale, secret) {
		t.Fatalf("in-memory rationale leaked secret: %q", results[0].Scores[0].Rationale)
	}
	raw, err := os.ReadFile(filepath.Join(st.RunDir(results[0].RunID), store.ResultsFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) || !strings.Contains(string(raw), "[REDACTED]") {
		t.Fatalf("persisted results did not redact secret: %s", raw)
	}
}

func TestRunnerClientInjectedIntoDrivers(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"done"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	ld := loadEval(t, dir, fmt.Sprintf(`
name: shared-client
models:
  m:
    protocol: openai
    id: m
    base_url: %s/v1
    api_key_env: TEST_CLIENT_KEY
benchmark:
  cases: [{id: c1, input: hi}]
  scorers: [{ref: contains, args: {text: done}}]
base: {model: m}
`, srv.URL))
	t.Setenv("TEST_CLIENT_KEY", "sk-test")
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusPassed || calls.Load() != 1 {
		t.Fatalf("results=%+v calls=%d err=%v", results, calls.Load(), err)
	}
}
