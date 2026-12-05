package runner

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
)

func resultSession(t *testing.T, st *store.Store, r core.Result) *session.Session {
	t.Helper()
	sess, err := session.Open(filepath.Join(st.RunDir(r.RunID), r.SessionPath))
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func mustRecords(t *testing.T, sess *session.Session) []session.Record {
	t.Helper()
	records, err := sess.Records()
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func resultRecords(t *testing.T, st *store.Store, r core.Result) []session.Record {
	t.Helper()
	sess := resultSession(t, st, r)
	records, err := sess.Records()
	if err != nil {
		t.Fatal(err)
	}
	return records
}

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

func TestRunAgentMatrix(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: agore-eval}
driver: {protocol: builtin, tools: [none]}
limits: {max_steps: 2}
`)
	write(t, dir, "m1.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: m1}
protocol: mock
mock: [{final: hello}]
`)
	write(t, dir, "m2.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: m2}
protocol: mock
mock: [{final: hello}]
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: echo}
cases:
  - id: hello-1
    input: hello
    expected: {text: hello}
  - id: hello-2
    input: hello
    expected: {text: hello}
scorers:
  - ref: exact
    args: {value: "{{ .Case.Expected.text }}"}
metrics: [pass_rate, mean_score, latency_ms]
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: matrix}
definitions:
  agents: {agore-eval: ./agent.yaml}
  models: {m1: ./m1.yaml, m2: ./m2.yaml}
  benchmarks: {echo: ./benchmark.yaml}
base: {benchmark: echo, agent: agore-eval}
matrix:
  model: [m1, m2]
`)
	st := store.New(t.TempDir())
	run, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Cells) != 2 || len(results) != 4 {
		t.Fatalf("run = %+v results=%d", run, len(results))
	}
	for _, r := range results {
		if r.Status != core.StatusPassed {
			t.Fatalf("result = %+v", r)
		}
		if r.Usage.CostUSD != 0 {
			t.Fatalf("unexpected cost: %+v", r.Usage)
		}
	}
	stored, err := st.Results(run)
	if err != nil || len(stored) != 4 {
		t.Fatalf("stored = %d, err = %v", len(stored), err)
	}
}

func TestRunSkillInstall(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "skill/SKILL.md", "---\nname: pdf\ndescription: test\n---\n")
	write(t, dir, "skill.yaml", `
apiVersion: agore-eval/v2
kind: Skill
metadata: {name: pdf}
path: ./skill
`)
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: agore-eval}
driver: {protocol: builtin, tools: [none]}
skills: {install: .skills, env: SKILL_DIR}
limits: {max_steps: 2}
`)
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock: [{final: done}]
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: skill}
cases:
  - id: install
    input: install
scorers:
  - ref: file_exists
    args: {path: .skills/pdf/SKILL.md}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: skill}
definitions:
  agents: {agore-eval: ./agent.yaml}
  models: {mock: ./model.yaml}
  skills: {pdf: ./skill.yaml}
  benchmarks: {skill: ./benchmark.yaml}
base: {benchmark: skill, agent: agore-eval, model: mock, skill: pdf}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
}

func TestRunAgentError(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: agore-eval}
driver: {protocol: builtin, tools: [none]}
limits: {max_steps: 2}
`)
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock: [{final: done}]
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: one}
cases:
  - id: c
    input: hi
scorers:
  - ref: regex
    args: {pattern: "["}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: broken}
definitions:
  agents: {agore-eval: ./agent.yaml}
  models: {mock: ./model.yaml}
  benchmarks: {one: ./benchmark.yaml}
base: {benchmark: one, agent: agore-eval, model: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusError || results[0].Error == "" {
		t.Fatalf("results = %+v", results)
	}
}

func TestRunFilterAndTrials(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: agore-eval}
driver: {protocol: builtin, tools: [none]}
limits: {max_steps: 2}
`)
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock: [{final: done}]
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: echo}
cases:
  - id: keep
    input: keep
  - id: drop
    input: drop
scorers:
  - ref: contains
    args: {text: done}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: filter}
definitions:
  agents: {agore-eval: ./agent.yaml}
  models: {mock: ./model.yaml}
  benchmarks: {echo: ./benchmark.yaml}
base: {benchmark: echo, agent: agore-eval, model: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{
		Loaded: ld, Store: st, Trials: 3, Filter: mustRegexp(t, "keep"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 3 {
		t.Fatalf("results = %d, want 3", len(results))
	}
	for _, r := range results {
		if r.CaseID != "keep" {
			t.Fatalf("case = %q", r.CaseID)
		}
	}
	st = store.New(t.TempDir())
	_, results, err = Run(context.Background(), Options{Loaded: ld, Store: st, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].CaseID != "keep" {
		t.Fatalf("results = %+v", results)
	}
}

func mustRegexp(t *testing.T, pattern string) *regexp.Regexp {
	t.Helper()
	re, err := regexp.Compile(pattern)
	if err != nil {
		t.Fatal(err)
	}
	return re
}

func TestRunModelAxis(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"4"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	write(t, dir, "provider.yaml", `
apiVersion: agore-eval/v2
kind: Provider
metadata: {name: local}
protocol: openai
base_url: `+srv.URL+`/v1
`)
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: m}
provider: local
id: m
cost: {input: 1, output: 2}
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: math}
cases:
  - id: sum
    input: 2+2
    expected: {answer: "4"}
scorers:
  - ref: contains
    args: {text: "{{ .Case.Expected.answer }}"}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: model}
definitions:
  providers: {local: ./provider.yaml}
  models: {m: ./model.yaml}
  benchmarks: {math: ./benchmark.yaml}
base: {benchmark: math}
matrix:
  model: [m]
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
	if results[0].Usage.InputTokens != 10 || results[0].Usage.OutputTokens != 5 {
		t.Fatalf("usage = %+v", results[0].Usage)
	}
	if results[0].Usage.CostUSD != (10*1+5*2)/1_000_000.0 {
		t.Fatalf("cost = %v", results[0].Usage.CostUSD)
	}
}

func TestModelTargetTemperatureFallback(t *testing.T) {
	driverTemp := 0.7
	paramsTemp := 0.2
	ld := &config.Loaded{Agents: map[string]*config.Agent{
		"cli": {
			Driver: config.AgentDriver{KindField: "cli", Temperature: &driverTemp},
		},
	}}
	r := &Runner{
		ld: ld,
		modelMap: map[string]*models.Resolved{
			"m": {
				Provider: "openai",
				ID:       "m",
				Protocol: "openai",
				Params:   models.Params{},
				Limits:   models.Limits{Output: 128},
			},
			"m-params": {
				Provider: "openai",
				ID:       "m-params",
				Protocol: "openai",
				Params:   models.Params{Temperature: &paramsTemp},
				Limits:   models.Limits{Output: 128},
			},
			"mock": {
				Provider: "mock",
				ID:       "mock",
				Protocol: "mock",
				Params:   models.Params{},
			},
		},
	}

	tests := []struct {
		name     string
		agent    string
		model    string
		wantTemp *float64
	}{
		{name: "cli falls back to driver temperature", agent: "cli", model: "m", wantTemp: &driverTemp},
		{name: "model params win over driver temperature", agent: "cli", model: "m-params", wantTemp: &paramsTemp},
		{name: "direct model axis has no agent fallback", model: "m"},
		{name: "mock model ignores driver temperature", agent: "cli", model: "mock"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, target, err := r.target(core.Cell{Agent: tt.agent, Model: tt.model})
			if err != nil {
				t.Fatal(err)
			}
			if target == nil {
				t.Fatal("target is nil")
			}
			if tt.wantTemp == nil {
				if target.Temperature != nil {
					t.Fatalf("temperature = %v, want nil", *target.Temperature)
				}
				return
			}
			if target.Temperature == nil {
				t.Fatalf("temperature = nil, want %v", *tt.wantTemp)
			}
			if *target.Temperature != *tt.wantTemp {
				t.Fatalf("temperature = %v, want %v", *target.Temperature, *tt.wantTemp)
			}
		})
	}
}

func TestRunBuiltinMock(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "agent-builtin.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: agore-eval}
driver:
  type: builtin
  tools: [list_dir]
limits: {max_steps: 5}
`)
	write(t, dir, "model-mock.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - tool: list_dir
    args: {path: "."}
  - final: "workspace listed"
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: first}
cases:
  - id: list-workspace
    input: "List the workspace"
scorers:
  - ref: contains
    args: {text: "workspace listed"}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: builtin}
definitions:
  agents: {agore-eval: ./agent-builtin.yaml}
  models: {mock: ./model-mock.yaml}
  benchmarks: {first: ./benchmark.yaml}
base: {benchmark: first, agent: agore-eval, model: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
	if results[0].Final != "workspace listed" {
		t.Fatalf("final = %q", results[0].Final)
	}
	if results[0].Usage.Steps != 2 || results[0].Usage.InputTokens == 0 {
		t.Fatalf("usage = %+v", results[0].Usage)
	}
	var calls int
	for _, rec := range resultRecords(t, st, results[0]) {
		if rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.tool.name"] == "list_dir" {
			calls++
		}
		if rec.Time.IsZero() || rec.Seq == 0 {
			t.Fatalf("record is not normalized: %+v", rec)
		}
	}
	if calls != 1 {
		t.Fatalf("tool calls = %d", calls)
	}
}

func TestRunBuiltinSkill(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\ndescription: test skill\n---\nUse the pdf skill.\n")
	write(t, dir, "agent-builtin.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: agore-eval}
driver:
  type: builtin
  tools: [list_dir]
skills: {install: .skills, env: SKILL_DIR}
limits: {max_steps: 5}
`)
	write(t, dir, "model-mock.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - tool: load_skill
    args: {name: pdf}
  - final: "skill loaded"
`)
	write(t, dir, "skill.yaml", `
apiVersion: agore-eval/v2
kind: Skill
metadata: {name: pdf}
path: ./skills/pdf
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: skill}
cases:
  - id: use-skill
    input: "Use the pdf skill"
scorers:
  - ref: contains
    args: {text: "skill loaded"}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: builtin-skill}
definitions:
  agents: {agore-eval: ./agent-builtin.yaml}
  models: {mock: ./model-mock.yaml}
  skills: {pdf: ./skill.yaml}
  benchmarks: {skill: ./benchmark.yaml}
base: {benchmark: skill, agent: agore-eval, model: mock, skill: pdf}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
	var skillCall bool
	for _, rec := range resultRecords(t, st, results[0]) {
		if rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.tool.name"] == "load_skill" && rec.Attrs["gen_ai.skill.name"] == "pdf" {
			skillCall = true
		}
	}
	if !skillCall {
		t.Fatalf("skill call not recorded")
	}
}

func TestRunCaseSetupEveryDriver(t *testing.T) {
	t.Run("builtin", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: builtin}
driver:
  kind: builtin
  tools: [none]
limits: {max_steps: 2}
`)
		write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock: [{final: "setup done"}]
`)
		write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: setup-builtin}
cases:
  - id: setup-once
    input: run setup
    setup:
      - "echo setup >> setup.txt"
scorers:
  - ref: file
    args: {path: setup.txt, equals: setup}
`)
		ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: setup-builtin}
definitions:
  agents: {builtin: ./agent.yaml}
  models: {mock: ./model.yaml}
  benchmarks: {setup: ./benchmark.yaml}
base: {benchmark: setup, agent: builtin, model: mock}
`)
		st := store.New(t.TempDir())
		_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].Status != core.StatusPassed {
			t.Fatalf("results = %+v", results)
		}
	})

	t.Run("cli", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: cli}
driver:
  kind: cli
  command: ["sh", "-c", "cat setup.txt"]
limits: {timeout_s: 30}
`)
		write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: setup-cli}
cases:
  - id: setup-once
    input: run setup
    setup:
      - "echo setup >> setup.txt"
scorers:
  - ref: file
    args: {path: setup.txt, equals: setup}
  - ref: exact
    args: {value: setup}
`)
		ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: setup-cli}
definitions:
  agents: {cli: ./agent.yaml}
  benchmarks: {setup: ./benchmark.yaml}
base: {benchmark: setup, agent: cli}
`)
		st := store.New(t.TempDir())
		_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].Status != core.StatusPassed {
			t.Fatalf("results = %+v", results)
		}
		// A second run of setup would append to the file and fail both scorers.
		if results[0].Final != "setup" {
			t.Fatalf("final = %q (setup must run exactly once)", results[0].Final)
		}
	})

	t.Run("model", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock: [{final: "setup done"}]
`)
		write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: setup-model}
cases:
  - id: setup-once
    input: run setup
    setup:
      - "echo setup >> setup.txt"
scorers:
  - ref: file
    args: {path: setup.txt, equals: setup}
`)
		ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: setup-model}
definitions:
  models: {mock: ./model.yaml}
  benchmarks: {setup: ./benchmark.yaml}
base: {benchmark: setup, model: mock}
`)
		st := store.New(t.TempDir())
		_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].Status != core.StatusPassed {
			t.Fatalf("results = %+v", results)
		}
	})
}

func TestRunCaseSetupRespectsCaseTimeout(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: cli}
driver:
  kind: cli
  command: ["sh", "-c", "echo ok"]
limits: {timeout_s: 1}
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: setup-timeout}
cases:
  - id: slow-setup
    input: run setup
    setup:
      - "sleep 3"
scorers:
  - ref: exact
    args: {value: ok}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: setup-timeout}
definitions:
  agents: {cli: ./agent.yaml}
  benchmarks: {setup: ./benchmark.yaml}
base: {benchmark: setup, agent: cli}
`)
	st := store.New(t.TempDir())
	start := time.Now()
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 2500*time.Millisecond {
		t.Fatalf("setup run took %s, want about 1s", elapsed)
	}
	if len(results) != 1 || results[0].Status != core.StatusError {
		t.Fatalf("results = %+v", results)
	}
	if !strings.Contains(results[0].Error, "setup") || !strings.Contains(results[0].Error, "timed out") {
		t.Fatalf("error = %q, want a setup timeout", results[0].Error)
	}
}

func TestRunPromptAndAnswerExtraction(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: agore-eval}
driver:
  type: builtin
  instruction: "Solve it."
  tools: [none]
limits: {max_steps: 1}
`)
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - final: "So the answer is \\boxed{42}."
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: boxed}
prompt: |
  Put your final answer within \\boxed{}.
answer: {extract: boxed, fallback: last_integer}
cases:
  - id: c
    input: "6 * 7"
    expected: {answer: "42"}
scorers:
  - ref: exact
    args: {value: "{{ .Case.Expected.answer }}"}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: prompt}
definitions:
  agents: {agore-eval: ./agent.yaml}
  models: {mock: ./model.yaml}
  benchmarks: {boxed: ./benchmark.yaml}
base: {benchmark: boxed, agent: agore-eval, model: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
	if results[0].Answer != "42" {
		t.Fatalf("answer = %q", results[0].Answer)
	}
	if !strings.Contains(results[0].Input, "Put your final answer") || !strings.Contains(results[0].Input, "6 * 7") {
		t.Fatalf("input = %q", results[0].Input)
	}
}

func TestRunMultiTurnTrajectory(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: agore-eval}
driver:
  type: builtin
  tools: [list_dir]
limits: {max_steps: 5}
`)
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - tool: list_dir
    args: {path: "."}
  - final: "first done"
  - final: "second done"
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: turns}
cases:
  - id: two-turns
    turns:
      - input: first
        trajectory:
          - tool: list_dir
            args: {path: "."}
      - input: second
scorers:
  - ref: contains
    args: {text: "second done"}
  - ref: trajectory
    args: {match: in_order}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: turns}
definitions:
  agents: {agore-eval: ./agent.yaml}
  models: {mock: ./model.yaml}
  benchmarks: {turns: ./benchmark.yaml}
base: {benchmark: turns, agent: agore-eval, model: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
	r := results[0]
	if r.Final != "second done" {
		t.Fatalf("final = %q", r.Final)
	}
	sess := resultSession(t, st, r)
	records, err := sess.Records()
	if err != nil {
		t.Fatal(err)
	}
	var turns []int
	assistant := 0
	for _, rec := range records {
		if rec.Type == session.TypeToolCall {
			turns = append(turns, rec.Turn)
			if rec.Attrs["gen_ai.tool.call.arguments"] == nil {
				t.Fatalf("tool args not captured: %+v", rec)
			}
		}
		if rec.Type == session.TypeMessage && rec.Attrs[session.AttrMessageRole] == "assistant" {
			assistant++
		}
	}
	if len(turns) != 1 || turns[0] != 1 || assistant != 2 {
		t.Fatalf("turns = %+v assistant=%d", turns, assistant)
	}
}

func TestRunReplay(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: agore-eval}
driver: {protocol: builtin, tools: [none]}
limits: {max_steps: 2}
`)
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock: [{final: replay}]
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: echo}
cases:
  - id: replay
    input: replay
scorers:
  - ref: contains
    args: {text: replay}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: replay}
definitions:
  agents: {agore-eval: ./agent.yaml}
  models: {mock: ./model.yaml}
  benchmarks: {echo: ./benchmark.yaml}
base: {benchmark: echo, agent: agore-eval, model: mock}
`)
	first := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: first})
	if err != nil {
		t.Fatal(err)
	}
	replay := &Replay{RunDir: filepath.Join(first.Dir, results[0].RunID), Results: map[string]core.Result{}}
	for _, result := range results {
		replay.Results[ReplayKey(result.CaseID, result.Cell, result.Trial)] = result
	}
	second := store.New(t.TempDir())
	_, replayed, err := Run(context.Background(), Options{Loaded: ld, Store: second, Replay: replay})
	if err != nil {
		t.Fatal(err)
	}
	if len(replayed) != 1 || replayed[0].Final != "replay" || replayed[0].Status != core.StatusPassed {
		t.Fatalf("replayed = %+v", replayed)
	}
}

func TestRunRecordWorkspace(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: agore-eval}
driver: {protocol: builtin, tools: [write_file]}
limits: {max_steps: 3}
`)
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - tool: write_file
    args: {path: out.txt, content: ok}
  - final: done
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: artifact}
cases:
  - id: artifact
    input: make a file
scorers:
  - ref: file_contains
    args: {path: out.txt, text: ok}
  - ref: contains
    args: {text: done}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: artifact}
definitions:
  agents: {agore-eval: ./agent.yaml}
  models: {mock: ./model.yaml}
  benchmarks: {artifact: ./benchmark.yaml}
base: {benchmark: artifact, agent: agore-eval, model: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].SessionPath == "" {
		t.Fatalf("results = %+v", results)
	}
	sess := resultSession(t, st, results[0])
	var snapshots int
	for _, rec := range mustRecords(t, sess) {
		if rec.Type == session.TypeWorkspaceSnapshot {
			snapshots++
		}
	}
	if snapshots < 2 {
		t.Fatalf("workspace snapshots = %d", snapshots)
	}
	replay := &Replay{RunDir: filepath.Join(st.Dir, results[0].RunID), Results: map[string]core.Result{}}
	for _, result := range results {
		replay.Results[ReplayKey(result.CaseID, result.Cell, result.Trial)] = result
	}
	second := store.New(t.TempDir())
	_, replayed, err := Run(context.Background(), Options{Loaded: ld, Store: second, Replay: replay})
	if err != nil {
		t.Fatal(err)
	}
	if len(replayed) != 1 || replayed[0].Status != core.StatusPassed {
		t.Fatalf("replayed = %+v", replayed)
	}
}
