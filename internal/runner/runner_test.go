package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/drivers"
	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func loadEval(t *testing.T, dir, body string) *config.Loaded {
	t.Helper()
	path := write(t, dir, "eval.yaml", body)
	ld, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return ld
}

func resultSession(t *testing.T, st *store.Store, r core.Result) *session.Session {
	t.Helper()
	sess, err := session.Read(filepath.Join(st.RunDir(r.RunID), r.SessionPath))
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func resultRecords(t *testing.T, st *store.Store, r core.Result) []session.Record {
	t.Helper()
	records, err := resultSession(t, st, r).Records()
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func mockEval(t *testing.T, dir string, script string, tools string, cases string) *config.Loaded {
	t.Helper()
	return loadEval(t, dir, fmt.Sprintf(`
name: demo
agents:
  solver:
    driver: builtin
    tools: %s
    limits: {max_steps: 5}
models:
  mock:
    protocol: mock
    script:
%s
benchmark:
  cases:
%s
  scorers:
    - ref: contains
      args: {text: done}
  metrics: [pass_rate, mean_score, latency_ms]
base:
  agent: solver
  model: mock
`, tools, script, cases))
}

func TestRunBuiltinMockMatrixFilterAndRecords(t *testing.T) {
	dir := t.TempDir()
	ld := mockEval(t, dir, "      - tool: list_dir\n        args: {path: \".\"}\n      - text: done",
		"[list_dir]", "    - id: keep\n      input: keep\n    - id: drop\n      input: drop")
	st := store.New(t.TempDir())
	run, results, err := Run(context.Background(), Options{Loaded: ld, Store: st, Filter: regexp.MustCompile("keep"), Trials: 2})
	if err != nil || len(results) != 2 || len(run.Cells) != 1 {
		t.Fatalf("run=%+v results=%d err=%v", run, len(results), err)
	}
	for _, r := range results {
		if r.Status != core.StatusPassed || r.Final != "done" || r.Usage.Steps != 2 || r.Usage.InputTokens == 0 {
			t.Fatalf("result = %+v", r)
		}
		calls := 0
		for _, rec := range resultRecords(t, st, r) {
			if rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.tool.name"] == "list_dir" {
				calls++
			}
		}
		if calls != 1 {
			t.Fatalf("tool calls = %d", calls)
		}
	}
	// case setup executes once and workspace changes are recorded.
	ld2 := mockEval(t, dir, "      - tool: write_file\n        args: {path: out.txt, content: ok}\n      - text: done",
		"[write_file]", "    - id: art\n      input: make file\n      setup: [\"echo setup > setup.txt\"]")
	st2 := store.New(t.TempDir())
	_, results, err = Run(context.Background(), Options{Loaded: ld2, Store: st2})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v err=%v", results, err)
	}
	var snapshots int
	for _, rec := range resultRecords(t, st2, results[0]) {
		if rec.Type == session.TypeWorkspaceSnapshot {
			snapshots++
		}
	}
	if snapshots < 2 {
		t.Fatalf("workspace snapshots = %d", snapshots)
	}
}

// B1: concurrent workers copy CaseSpec.Turns before prepending the prompt.
func TestB1ConcurrentCaseTurnsNotMutated(t *testing.T) {
	dir := t.TempDir()
	ld := loadEval(t, dir, `
name: race
agents:
  solver:
    driver: builtin
    tools: [none]
    limits: {max_steps: 4}
models:
  mock:
    protocol: mock
    script:
      - text: first reply
      - text: done
benchmark:
  prompt: "PROMPT:"
  cases:
    - id: multi
      turns:
        - input: first
        - input: second
  scorers:
    - ref: contains
      args: {text: done}
base:
  agent: solver
  model: mock
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st, Trials: 8, Concurrency: 8})
	if err != nil || len(results) != 8 {
		t.Fatalf("results=%d err=%v", len(results), err)
	}
	for _, r := range results {
		if r.Input != "PROMPT:\n\nfirst" {
			t.Fatalf("input = %q, want prompt prepended exactly once", r.Input)
		}
		if r.Status != core.StatusPassed {
			t.Fatalf("result = %+v", r)
		}
	}
}

func TestRunSkillInstallAndWorkspaceReplay(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\ndescription: test\n---\n")
	ld := loadEval(t, dir, `
name: skill-ws
agents:
  solver:
    driver: builtin
    tools: [none]
    skills: {install: .skills, env: SKILL_DIR}
    limits: {max_steps: 3}
models:
  mock:
    protocol: mock
    script:
      - text: done
skills:
  pdf: ./skills/pdf
benchmark:
  cases:
    - id: install
      input: install
      expected: {answer: done}
  scorers:
    - ref: contains
      args: {text: "{{ .Case.Expected.answer }}"}
    - ref: file
      args: {path: .skills/pdf/SKILL.md}
base:
  agent: solver
  model: mock
  skill: pdf
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v err=%v", results, err)
	}
	replay := &Replay{RunDir: filepath.Join(st.Dir, results[0].RunID), Results: map[string]core.Result{}}
	for _, r := range results {
		replay.Results[ReplayKey(r.CaseID, r.Cell, r.Trial)] = r
	}
	second := store.New(t.TempDir())
	_, replayed, err := Run(context.Background(), Options{Loaded: ld, Store: second, Replay: replay})
	if err != nil || len(replayed) != 1 || replayed[0].Status != core.StatusPassed || replayed[0].Final != "done" {
		t.Fatalf("replayed = %+v err=%v", replayed, err)
	}
}

func TestRunSkillInstallExcludedFromWorkspaceDiff(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\ndescription: test\n---\n")
	write(t, dir, "skills/pdf/references/guide.md", "guide")
	write(t, dir, "skills/pdf/scripts/helper.py", "print('ok')\n")
	write(t, dir, "skills/pdf/evals/benchmark.yaml", "secret")
	ld := loadEval(t, dir, `
name: skill-diff
agents:
  solver:
    driver: builtin
    tools: [write_file]
    skills: {install: .skills, env: SKILL_DIR}
    limits: {max_steps: 4}
models:
  mock:
    protocol: mock
    script:
      - tool: write_file
        args: {path: out.txt, content: ok}
      - text: done
skills:
  pdf: ./skills/pdf
benchmark:
  cases:
    - id: install
      input: install
  scorers:
    - ref: exact
      args: {value: done}
base:
  agent: solver
  model: mock
  skill: pdf
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v err=%v", results, err)
	}
	paths := map[string]string{}
	for _, rec := range resultRecords(t, st, results[0]) {
		if rec.Type != session.TypeWorkspaceChange {
			continue
		}
		path := fmt.Sprint(rec.Attrs[session.AttrWorkspacePath])
		paths[path] = fmt.Sprint(rec.Attrs[session.AttrWorkspaceOp])
		if strings.HasPrefix(path, ".skills/") || strings.HasPrefix(path, ".agore-eval/") {
			t.Fatalf("installed skill leaked into workspace diff: %s (%v)", path, rec.Attrs)
		}
	}
	if paths["out.txt"] != "write" {
		t.Fatalf("workspace diff paths = %v, want only agent-written out.txt", paths)
	}
}

func TestRunModelAxisAndPrompt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"42"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	ld := loadEval(t, dir, fmt.Sprintf(`
name: model
models:
  m:
    protocol: openai
    id: m
    base_url: %s/v1
    cost: {input: 1, output: 2}
benchmark:
  prompt: "Solve."
  answer: {extract: last_integer}
  cases:
    - id: sum
      system: "be brief"
      input: "2+2"
      expected: {answer: "42"}
  scorers:
    - ref: exact
      args: {value: "{{ .Case.Expected.answer }}"}
matrix:
  model: [m]
`, srv.URL))
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v err=%v", results, err)
	}
	r := results[0]
	if r.Usage.InputTokens != 10 || r.Usage.OutputTokens != 5 || r.Usage.CostUSD != (10*1+5*2)/1_000_000.0 {
		t.Fatalf("usage = %+v", r.Usage)
	}
	if !strings.Contains(r.Input, "Solve.") || r.Answer != "42" {
		t.Fatalf("input=%q answer=%q", r.Input, r.Answer)
	}
}

// B4: judge cost is tracked separately and never trips agent max_usd.
func TestB4JudgeCostNotCountedAgainstAgentMaxUSD(t *testing.T) {
	judgeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{\"score\":0.9,\"label\":\"pass\",\"rationale\":\"good\",\"evidence\":[\"e1\"]}"}}],"usage":{"prompt_tokens":10,"completion_tokens":0}}`)
	}))
	defer judgeSrv.Close()
	t.Setenv("TEST_JUDGE_KEY", "test-key")
	catalog := &models.Catalog{
		Providers: map[string]models.Provider{
			"openai": {ID: "openai", API: judgeSrv.URL, Protocol: "openai", Env: []string{"TEST_JUDGE_KEY"}},
		},
		Models: map[string]models.Model{
			"openai/gpt-4o-mini": {Provider: "openai", ID: "gpt-4o-mini", CostInput: 1_000_000, CostOutput: 0},
		},
	}
	dir := t.TempDir()
	ld := loadEval(t, dir, `
name: judge-cost
agents:
  solver:
    driver: builtin
    tools: [none]
    limits: {max_steps: 2, max_usd: 0.5}
models:
  mock:
    protocol: mock
    script:
      - text: done
benchmark:
  cases:
    - id: c
      input: hi
  scorers:
    - ref: llm_judge
      args: {model: openai/gpt-4o-mini, rubric: be right}
base:
  agent: solver
  model: mock
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st, Catalog: catalog})
	if err != nil || len(results) != 1 {
		t.Fatalf("results=%+v err=%v", results, err)
	}
	r := results[0]
	if r.Status != core.StatusPassed {
		t.Fatalf("judge cost wrongly failed subject max_usd: %+v", r)
	}
	if r.Usage.JudgeCostUSD != 10 || r.Usage.CostUSD != 10 {
		t.Fatalf("usage = %+v, want judge cost 10", r.Usage)
	}
}

func TestRunCaseSetupHonorsDeadline(t *testing.T) {
	dir := t.TempDir()
	ld := loadEval(t, dir, `
name: setup-timeout
agents:
  solver:
    driver: builtin
    tools: [none]
    limits: {timeout_s: 1}
models:
  mock:
    protocol: mock
    script: [{text: ok}]
benchmark:
  cases:
    - id: slow
      input: hi
      setup: ["sleep 3"]
  scorers:
    - ref: exact
      args: {value: ok}
base: {agent: solver, model: mock}
`)
	st := store.New(t.TempDir())
	start := time.Now()
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusError {
		t.Fatalf("results = %+v err=%v", results, err)
	}
	if elapsed := time.Since(start); elapsed > 2500*time.Millisecond {
		t.Fatalf("setup took %s", elapsed)
	}
	if !strings.Contains(results[0].Error, "setup") || !strings.Contains(results[0].Error, "timed out") {
		t.Fatalf("error = %q", results[0].Error)
	}
}

type boomDriver struct{}

func (boomDriver) Name() string { return "boom" }
func (boomDriver) Run(context.Context, *drivers.Context) (*core.Outcome, error) {
	return nil, errors.New("boom")
}

func TestRunDriverNilOutcomeDoesNotPanic(t *testing.T) {
	old := newDriver
	newDriver = func(string) (drivers.Driver, error) { return boomDriver{}, nil }
	defer func() { newDriver = old }()
	dir := t.TempDir()
	ld := loadEval(t, dir, `
name: boom
agents:
  solver:
    driver: builtin
    tools: [none]
    limits: {max_steps: 1}
models:
  mock:
    protocol: mock
    script: [{text: done}]
benchmark:
  cases:
    - id: c
      input: hi
  scorers:
    - ref: exact
      args: {value: done}
base: {agent: solver, model: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 {
		t.Fatalf("results=%+v err=%v", results, err)
	}
	if results[0].Status != core.StatusError || results[0].Error != "boom" {
		t.Fatalf("result = %+v", results[0])
	}
}

var _ = json.Marshal

func TestRunLLMJudgeNamedModelIncludeDiffExtraAndDefaultTemp(t *testing.T) {
	var gotBody map[string]any
	var gotPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		if msgs, ok := gotBody["messages"].([]any); ok && len(msgs) > 0 {
			for _, raw := range msgs {
				m, _ := raw.(map[string]any)
				if m["role"] == "user" {
					gotPrompt, _ = m["content"].(string)
				}
			}
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{\"score\":0.9,\"label\":\"pass\",\"rationale\":\"workspace contains file\",\"evidence\":[\"out.txt\"]}"}}],"usage":{"prompt_tokens":8,"completion_tokens":4}}`)
	}))
	defer srv.Close()
	t.Setenv("TEST_JUDGE_LOCAL_KEY", "sk-local")
	dir := t.TempDir()
	ld := loadEval(t, dir, fmt.Sprintf(`
name: judge-workspace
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
        args: {path: out.txt, content: "hello judge"}
      - text: done
  judge-local:
    protocol: openai
    id: glm-judge
    base_url: %s/v1
    api_key_env: TEST_JUDGE_LOCAL_KEY
    params:
      extra:
        thinking: {type: disabled}
    transport:
      timeout_s: 30
benchmark:
  cases:
    - id: c
      input: "%s judge workspace prompt"
  scorers:
    - ref: llm_judge
      args:
        model: judge-local
        include_diff: true
        include_files: [out.txt]
        rubric: verify the workspace artifact
base: {agent: solver, model: mock}
`, srv.URL, t.Name()))
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results=%+v err=%v", results, err)
	}
	if gotBody["model"] != "glm-judge" {
		t.Fatalf("judge body model = %#v", gotBody["model"])
	}
	if temp, ok := gotBody["temperature"].(float64); !ok || temp != 0 {
		t.Fatalf("judge default temperature = %#v, want 0", gotBody["temperature"])
	}
	thinking, _ := gotBody["thinking"].(map[string]any)
	if thinking["type"] != "disabled" {
		t.Fatalf("judge extra thinking missing: %#v", gotBody["thinking"])
	}
	for _, want := range []string{"WORKSPACE DIFF:", "A out.txt", "+hello judge", "WORKSPACE FILES:", "--- out.txt ---", "hello judge"} {
		if !strings.Contains(gotPrompt, want) {
			t.Fatalf("judge prompt missing %q:\n%s", want, gotPrompt)
		}
	}
}

func TestRunSharedModelGateBetweenSubjectAndJudge(t *testing.T) {
	var active, maxActive, missingExtra atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := active.Add(1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer active.Add(-1)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if thinking, _ := body["thinking"].(map[string]any); thinking["type"] != "disabled" {
			missingExtra.Add(1)
		}
		time.Sleep(15 * time.Millisecond)
		if body["response_format"] != nil {
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{\"score\":1,\"label\":\"pass\",\"rationale\":\"ok\",\"evidence\":[\"e1\"]}"}}],"usage":{"prompt_tokens":2,"completion_tokens":2}}`)
			return
		}
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"done"}}],"usage":{"prompt_tokens":2,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	t.Setenv("TEST_GLM_KEY", "sk-glm")
	dir := t.TempDir()
	ld := loadEval(t, dir, fmt.Sprintf(`
name: shared-gate
models:
  weak:
    protocol: openai
    id: glm-4-flash
    base_url: %s/v1
    api_key_env: TEST_GLM_KEY
    params:
      extra:
        thinking: {type: disabled}
    transport:
      rate_limit:
        concurrency: 1
        rpm: 0
benchmark:
  cases:
    - {id: c1, input: "%s case 1"}
    - {id: c2, input: "%s case 2"}
    - {id: c3, input: "%s case 3"}
    - {id: c4, input: "%s case 4"}
  scorers:
    - ref: llm_judge
      args: {model: weak, rubric: keep quality}
base: {model: weak}
`, srv.URL, t.Name(), t.Name(), t.Name(), t.Name()))
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st, Concurrency: 4})
	if err != nil || len(results) != 4 {
		t.Fatalf("results=%d err=%v", len(results), err)
	}
	for _, r := range results {
		if r.Status != core.StatusPassed {
			t.Fatalf("result = %+v", r)
		}
	}
	if maxActive.Load() > 1 {
		t.Fatalf("shared gate allowed %d concurrent upstream requests", maxActive.Load())
	}
	if missingExtra.Load() != 0 {
		t.Fatalf("extra thinking missing on %d requests", missingExtra.Load())
	}
}

func TestRunnerModelTargetAndGateIsolation(t *testing.T) {
	r := &Runner{modelMap: map[string]*models.Resolved{
		"a": {Provider: "zhipuai", ID: "glm", Protocol: "openai", BaseURL: "https://api.example/v4", APIKeyEnv: "ZHIPUAI_API_KEY",
			Transport: config.ModelTransport{TimeoutS: 45, RateLimit: config.ModelRateLimit{Concurrency: 2, RPM: 10}}, Params: models.Params{Extra: map[string]any{"thinking": map[string]any{"type": "disabled"}}}},
		"b": {Provider: "zai", ID: "glm", Protocol: "openai", BaseURL: "https://other.example/v4", APIKeyEnv: "ZAI_API_KEY",
			Transport: config.ModelTransport{RateLimit: config.ModelRateLimit{Concurrency: 1}}},
		"c": {Provider: "zhipuai", ID: "glm-alt", Protocol: "openai", BaseURL: "https://api.example/v4/", APIKeyEnv: "ZHIPUAI_API_KEY",
			Transport: config.ModelTransport{RateLimit: config.ModelRateLimit{Concurrency: 1}}},
	}, gates: map[string]*llm.Gate{}}
	ta := r.modelTarget("a")
	if ta == nil || ta.Timeout != 45*time.Second || ta.Gate == nil || ta.Extra["thinking"] == nil {
		t.Fatalf("target a = %+v", ta)
	}
	tb := r.modelTarget("b")
	if tb == nil || tb.Gate == nil {
		t.Fatalf("target b = %+v", tb)
	}
	if ta.Gate == tb.Gate {
		t.Fatal("different endpoints must not share a rate gate")
	}
	tc := r.modelTarget("c")
	if tc == nil || tc.Gate != ta.Gate {
		t.Fatal("same base_url and api_key_env must share one rate gate for subject and judge")
	}
}

func TestRunMaxStepsCLIOverrideAndDiagnostics(t *testing.T) {
	dir := t.TempDir()
	ld := loadEval(t, dir, `
name: max-steps-override
agents:
  solver:
    driver: builtin
    tools: [list_dir]
    limits: {max_steps: 5}
models:
  mock:
    protocol: mock
    script:
      - tool: list_dir
        args: {path: "."}
      - tool: list_dir
        args: {path: "."}
      - tool: list_dir
        args: {path: "."}
      - tool: list_dir
        args: {path: "."}
      - text: done
benchmark:
  cases:
    - id: c
      input: hi
  scorers:
    - ref: exact
      args: {value: done}
base: {agent: solver, model: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st, MaxSteps: 2})
	if err != nil || len(results) != 1 {
		t.Fatalf("results=%+v err=%v", results, err)
	}
	r := results[0]
	if r.Status != core.StatusError {
		t.Fatalf("status = %s, want error", r.Status)
	}
	for _, want := range []string{"agent max_steps exceeded", "steps=2", "max_steps=2", "last_tool=list_dir"} {
		if !strings.Contains(r.Error, want) {
			t.Fatalf("error missing %q: %q", want, r.Error)
		}
	}
	if r.Usage.Steps != 2 {
		t.Fatalf("steps = %d, want 2", r.Usage.Steps)
	}
	if got := ld.Agents["solver"].Limits.MaxSteps; got != 5 {
		t.Fatalf("loaded agent max_steps mutated to %d, want 5", got)
	}
}

func TestBuildEnvOmitsRemovedModelKeyEnvVariable(t *testing.T) {
	r := &Runner{run: &core.Run{ID: "run_env"}}
	env, err := r.buildEnv(nil, &drivers.ModelTarget{Protocol: "openai", BaseURL: "https://upstream.example/v1", APIKeyEnv: "DEEPSEEK_API_KEY"}, config.TemplateData{}, "", job{cse: core.CaseSpec{ID: "c1"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"AGORE_EVAL_MODEL_API_KEY", "AGORE_EVAL_MODEL_API_KEY_ENV"} {
		if _, ok := env[removed]; ok {
			t.Fatalf("removed variable %s still injected: %+v", removed, env)
		}
	}
	if env["AGORE_EVAL_MODEL_BASE_URL"] != "https://upstream.example/v1" {
		t.Fatalf("AGORE_EVAL_MODEL_BASE_URL = %q", env["AGORE_EVAL_MODEL_BASE_URL"])
	}
}
