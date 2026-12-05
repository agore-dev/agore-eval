package config

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/benchlock"
	"github.com/agore-dev/agore-eval/internal/core"
)

func writeFile(t *testing.T, dir, name, body string) string {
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

func minimalFiles(t *testing.T) (dir string, evalPath string) {
	t.Helper()
	dir = t.TempDir()
	writeFile(t, dir, "provider.yaml", `
apiVersion: agore-eval/v2
kind: Provider
metadata: {name: openai}
protocol: openai
base_url: https://api.example/v1
api_key_env: OPENAI_API_KEY
`)
	writeFile(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: m1}
provider: openai
id: model-1
cost: {input: 1, output: 2}
`)
	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: shell}
driver:
  type: acp
  command: ["sh", "-c", "cat"]
skills:
  install: .skills
  env: SKILL_DIR
`)
	writeFile(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\ndescription: test\n---\n")
	writeFile(t, dir, "skill.yaml", `
apiVersion: agore-eval/v2
kind: Skill
metadata: {name: pdf}
path: ./skills/pdf
`)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: echo}
cases:
  - id: hello
    turns:
      - input: hello
    expected: {text: hello}
  - id: world
    turns:
      - input: world
    expected: {text: world}
scorers:
  - ref: exact
    args: {value: "{{ .Case.Expected.text }}"}
`)
	evalPath = writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: matrix, version: "1"}
definitions:
  providers: {openai: ./provider.yaml}
  agents: {shell: ./agent.yaml}
  models: {m1: ./model.yaml}
  skills: {pdf: ./skill.yaml}
  benchmarks: {echo: ./benchmark.yaml}
base:
  benchmark: echo
  agent: shell
matrix:
  model: [m1]
  skill: [none, pdf]
trials: 2
`)
	return dir, evalPath
}

func TestLoadMatrix(t *testing.T) {
	_, evalPath := minimalFiles(t)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	if ld.Hash == "" {
		t.Fatal("hash is empty")
	}
	cells, err := ld.Plan()
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) != 2 {
		t.Fatalf("cells = %d, want 2", len(cells))
	}
	if cells[0].Skill != "none" || cells[1].Skill != "pdf" {
		t.Fatalf("skills = %q, %q", cells[0].Skill, cells[1].Skill)
	}
	cases, err := ld.BenchmarkCases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 || cases[0].ID != "hello" {
		t.Fatalf("cases = %+v", cases)
	}
}

func TestImplicitModelsDevModel(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: shell}
driver: {type: acp, command: ["sh", "-c", "cat"]}
`)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: one}
cases:
  - id: c
    turns:
      - input: hi
scorers:
  - ref: contains
    args: {text: hi}
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: implicit}
definitions:
  agents: {shell: ./agent.yaml}
  benchmarks: {one: ./benchmark.yaml}
base:
  benchmark: one
  agent: shell
matrix:
  model: [openai/gpt-4o]
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	m := ld.Models["openai/gpt-4o"]
	if m == nil || m.Ref != "models.dev:openai/gpt-4o" {
		t.Fatalf("model = %+v", m)
	}
	cells, err := ld.Plan()
	if err != nil || len(cells) != 1 || cells[0].Model != "openai/gpt-4o" {
		t.Fatalf("cells = %+v, err = %v", cells, err)
	}
}

func TestDataExpansion(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "data.jsonl", "{\"q\":\"a\",\"a\":\"a\"}\n{\"q\":\"b\",\"a\":\"b\"}\n")
	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: shell}
driver: {type: acp, command: ["sh", "-c", "cat"]}
`)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: data}
data: {source: file, path: ./data.jsonl}
cases:
  - id: "{{ .RowIndex }}"
    turns:
      - input: "{{ .Row.q }}"
    expected: {answer: "{{ .Row.a }}"}
scorers:
  - ref: contains
    args: {text: "{{ .Case.Expected.answer }}"}
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: data}
definitions:
  agents: {shell: ./agent.yaml}
  benchmarks: {data: ./benchmark.yaml}
base: {benchmark: data, agent: shell}
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	cases, err := ld.BenchmarkCases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 {
		t.Fatalf("cases = %d", len(cases))
	}
	if cases[0].FirstInput() != "a" || cases[0].Expected["answer"] != "a" || cases[0].ID != "0" {
		t.Fatalf("case = %+v", cases[0])
	}
}

func TestDuplicateExpandedIDsAreSuffixed(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "data.jsonl", "{\"q\":\"a\"}\n{\"q\":\"b\"}\n")
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: dup}
data: {source: file, path: ./data.jsonl}
cases:
  - id: same
    turns:
      - input: "{{ .Row.q }}"
scorers:
  - ref: contains
    args: {text: "{{ .Row.q }}"}
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: dup}
definitions:
  benchmarks: {dup: ./benchmark.yaml}
base: {benchmark: dup}
matrix:
  model: [openai/gpt-4o]
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	cases, err := ld.BenchmarkCases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 || cases[0].ID != "same" || cases[1].ID != "same#2" {
		t.Fatalf("cases = %+v", cases)
	}
}

func TestValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "no agent or model axis",
			body: `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: x}
definitions:
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b}
`,
			want: "agent or model",
		},
		{
			name: "skill without agent",
			body: `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: x}
definitions:
  skills: {pdf: ./skill.yaml}
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b, skill: pdf}
matrix:
  model: [openai/gpt-4o]
`,
			want: "requires an agent",
		},
		{
			name: "base and matrix",
			body: `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: x}
definitions:
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b, model: openai/gpt-4o}
matrix:
  model: [openai/gpt-4o]
`,
			want: "both base and matrix",
		},
		{
			name: "undefined agent",
			body: `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: x}
definitions:
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b, agent: missing}
`,
			want: "undefined",
		},
		{
			name: "unknown field",
			body: `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: x}
definitions:
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b}
baseline: true
`,
			want: "field baseline not found",
		},
		{
			name: "bad api version",
			body: `
apiVersion: agore-eval/v1
kind: Evaluation
metadata: {name: x}
definitions:
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b, model: openai/gpt-4o}
`,
			want: "unsupported apiVersion",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := minimalFiles(t)
			writeFile(t, dir, "bad.yaml", tc.body)
			_, err := Load(filepath.Join(dir, "bad.yaml"))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want contains %q", err, tc.want)
			}
		})
	}
}

func TestInvalidMetric(t *testing.T) {
	dir, evalPath := minimalFiles(t)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: echo}
cases:
  - id: hello
    turns:
      - input: hello
scorers:
  - ref: exact
    args: {value: hello}
metrics:
  - name: Bad-Name
    type: mean
    source: score
`)
	_, err := Load(evalPath)
	if err == nil || !strings.Contains(err.Error(), "metric name") {
		t.Fatalf("err = %v", err)
	}
}

func TestSkillRequiresInstallAndEnv(t *testing.T) {
	dir, evalPath := minimalFiles(t)
	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: shell}
driver: {type: acp, command: ["sh", "-c", "cat"]}
skills: {install: .skills}
`)
	_, err := Load(evalPath)
	if err == nil || !strings.Contains(err.Error(), "skills.env") {
		t.Fatalf("err = %v", err)
	}
}

func TestRenderValue(t *testing.T) {
	data := TemplateData{Case: core.CaseSpec{ID: "c", Turns: []core.TurnSpec{{Input: "hello"}}}}
	v, err := RenderValue(map[string]any{
		"text": "{{ .Case.Input }}",
		"nested": map[string]any{
			"list": []any{"x-{{ .Case.Input }}"},
		},
	}, data)
	if err != nil {
		t.Fatal(err)
	}
	m := v.(map[string]any)
	if m["text"] != "hello" {
		t.Fatalf("text = %v", m["text"])
	}
	if _, err := Render("{{ .Case.Missing }}", data); err == nil {
		t.Fatal("expected missing key error")
	}
}

func TestBuiltinAgentRequiresModel(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: builtin}
driver: {type: builtin}
`)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
cases:
  - id: c
    turns:
      - input: hi
scorers:
  - ref: contains
    args: {text: hi}
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: b}
definitions:
  agents: {builtin: ./agent.yaml}
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b, agent: builtin}
`)
	_, err := Load(evalPath)
	if err == nil || !strings.Contains(err.Error(), "requires a model") {
		t.Fatalf("err = %v", err)
	}
}

func TestMockModelValidation(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: builtin}
driver: {type: builtin, tools: [list_dir]}
`)
	writeFile(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - tool: list_dir
    args: {path: "."}
  - final: "workspace listed"
`)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
cases:
  - id: c
    turns:
      - input: hi
scorers:
  - ref: contains
    args: {text: hi}
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: b}
definitions:
  agents: {builtin: ./agent.yaml}
  models: {mock: ./model.yaml}
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b, agent: builtin, model: mock}
`)
	if _, err := Load(evalPath); err != nil {
		t.Fatal(err)
	}

	writeFile(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
`)
	_, err := Load(evalPath)
	if err == nil || !strings.Contains(err.Error(), "mock step") {
		t.Fatalf("err = %v", err)
	}
}

func TestBuiltinNoToolsValidation(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: builtin}
driver: {type: builtin, tools: [none]}
`)
	writeFile(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - final: "42"
`)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
cases:
  - id: c
    turns:
      - input: hi
scorers:
  - ref: contains
    args: {text: "42"}
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: b}
definitions:
  agents: {builtin: ./agent.yaml}
  models: {mock: ./model.yaml}
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b, agent: builtin, model: mock}
`)
	if _, err := Load(evalPath); err != nil {
		t.Fatal(err)
	}

	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: builtin}
driver: {type: builtin, tools: [none, list_dir]}
`)
	_, err := Load(evalPath)
	if err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("err = %v", err)
	}
}

func TestAnswerAndCommandValidation(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
prompt: "Put your final answer within \\boxed{}."
answer: {extract: boxed, fallback: last_integer}
cases:
  - id: c
    turns:
      - input: hi
scorers:
  - ref: command
    args: {command: ["./grader"]}
`)
	if _, err := LoadBenchmarkFile(path); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
answer: {extract: nope}
cases:
  - id: c
    turns:
      - input: hi
scorers:
  - ref: exact
`)
	if _, err := LoadBenchmarkFile(path); err == nil || !strings.Contains(err.Error(), "answer.extract") {
		t.Fatalf("err = %v", err)
	}
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
cases:
  - id: c
    turns:
      - input: hi
scorers:
  - ref: command
`)
	if _, err := LoadBenchmarkFile(path); err == nil || !strings.Contains(err.Error(), "requires args.command") {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigHashIncludesLock(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
cases:
  - id: c
    turns:
      - input: hi
scorers:
  - ref: exact
    args: {value: hi}
`)
	writeFile(t, dir, "benchmark.lock.json", `{"schema":"agore-eval.benchmark-lock/v1","data":{"repo":"a/b","revision":"one"}}`)
	writeFile(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - final: hi
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: e}
definitions:
  models: {mock: ./model.yaml}
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b, model: mock}
`)
	first, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "benchmark.lock.json", `{"schema":"agore-eval.benchmark-lock/v1","data":{"repo":"a/b","revision":"two"}}`)
	second, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	if first.Hash == second.Hash {
		t.Fatal("config hash did not change with lock contents")
	}
}

func TestLocalLockBlocksEval(t *testing.T) {
	dir := t.TempDir()
	bench := writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
cases:
  - id: c
    turns:
      - input: hi
scorers:
  - ref: exact
    args: {value: hi}
`)
	writeFile(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - final: hi
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: e}
definitions:
  models: {mock: ./model.yaml}
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b, model: mock}
`)
	local, err := benchlock.ScanLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := benchlock.Save(benchlock.Path(bench), &benchlock.File{Schema: benchlock.Schema, Local: local}); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(evalPath); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "benchmark.yaml", string(mustRead(t, bench))+"\n# drift\n")
	_, err = Load(evalPath)
	if err == nil || !strings.Contains(err.Error(), "differ from benchmark.lock.json") {
		t.Fatalf("err = %v", err)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestLetterTemplate(t *testing.T) {
	got, err := Render("{{ letter 3 }}", TemplateData{})
	if err != nil {
		t.Fatal(err)
	}
	if got != "D" {
		t.Fatalf("letter = %q, want D", got)
	}
}

func TestCustomMetricSchema(t *testing.T) {
	dir, evalPath := minimalFiles(t)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: echo}
cases:
  - id: hello
    turns:
      - input: hello
scorers:
  - ref: exact
    args: {value: hello}
metrics:
  - name: total
    type: count
    format: integer
  - name: exact_pass_rate
    type: rate
    numerator: {scorer: exact, scorer_status: pass}
    denominator: {scorer: exact}
    format: percent
  - name: p95_latency
    type: percentile
    source: usage.latency_ms
    percentile: 95
    format: ms
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	b := ld.Benchmark()
	if b == nil || len(b.Metrics) != 3 {
		t.Fatalf("metrics = %+v", b)
	}
	if b.Metrics[0].Name != "total" || b.Metrics[1].Type != "rate" || b.Metrics[2].Percentile != 95 {
		t.Fatalf("metrics = %+v", b.Metrics)
	}
}

func TestInvalidMetricSchema(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"bad type", "type: unknown\n    source: score", "unsupported type"},
		{"bad source", "type: mean\n    source: usage.missing", "unsupported source"},
		{"missing source", "type: mean", "source is required"},
		{"bad percentile", "type: percentile\n    source: usage.latency_ms\n    percentile: 0", "percentile"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, evalPath := minimalFiles(t)
			writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: echo}
cases:
  - id: hello
    turns:
      - input: hello
scorers:
  - ref: exact
    args: {value: hello}
metrics:
  - name: custom
    `+tc.body+`
`)
			_, err := Load(evalPath)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want contains %q", err, tc.want)
			}
		})
	}
}
