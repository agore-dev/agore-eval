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
  kind: cli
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
    input: hello
    expected: {text: hello}
  - id: world
    input: world
    expected: {text: world}
scorers:
  - ref: exact
    args: {value: "{{ .Case.Expected.text }}"}
metrics: [pass_rate, mean_score]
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
driver: {kind: cli, command: ["sh", "-c", "cat"]}
`)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: one}
cases:
  - id: c
    input: hi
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
driver: {kind: cli, command: ["sh", "-c", "cat"]}
`)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: data}
data: {source: file, path: ./data.jsonl}
cases:
  - id: "{{ .RowIndex }}"
    input: "{{ .Row.q }}"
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
	if cases[0].Input != "a" || cases[0].Expected["answer"] != "a" || cases[0].ID != "0" {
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
    input: "{{ .Row.q }}"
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

func TestUnknownMetric(t *testing.T) {
	dir, evalPath := minimalFiles(t)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: echo}
cases:
  - id: hello
    input: hello
scorers:
  - ref: exact
    args: {value: hello}
metrics: [not_a_metric]
`)
	_, err := Load(evalPath)
	if err == nil || !strings.Contains(err.Error(), "unknown metric") {
		t.Fatalf("err = %v", err)
	}
}

func TestSkillInstallEnvOptional(t *testing.T) {
	dir, evalPath := minimalFiles(t)
	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: shell}
driver: {kind: cli, command: ["sh", "-c", "cat"]}
skills: {install: .skills}
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatalf("skills.env should be optional: %v", err)
	}
	if got := ld.Agents["shell"].Skills.Env; got != "" {
		t.Fatalf("skills.env = %q, want empty", got)
	}

	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: shell}
driver: {kind: cli, command: ["sh", "-c", "cat"]}
skills: {install: .skills, env: "not a name"}
`)
	if _, err := Load(evalPath); err == nil || !strings.Contains(err.Error(), "not a valid environment variable name") {
		t.Fatalf("err = %v", err)
	}
}

func TestAgentDriverKind(t *testing.T) {
	cases := []struct {
		name string
		in   AgentDriver
		want string
	}{
		{name: "kind wins", in: AgentDriver{KindField: "cli", Protocol: "builtin", Type: "acp"}, want: "cli"},
		{name: "protocol alias", in: AgentDriver{Protocol: "builtin", Type: "acp"}, want: "builtin"},
		{name: "type alias", in: AgentDriver{Type: "builtin"}, want: "builtin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.in.Kind(); got != tc.want {
				t.Fatalf("Kind() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAgentLimitsTimeoutCompat(t *testing.T) {
	dir, evalPath := minimalFiles(t)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := ld.Agents["shell"].Limits.TimeoutS; got != 300 {
		t.Fatalf("default TimeoutS = %d, want 300", got)
	}

	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: shell}
driver: {kind: cli, command: ["sh", "-c", "cat"]}
skills:
  install: .skills
  env: SKILL_DIR
limits: {wall_clock_s: 600}
`)
	ld, err = Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := ld.Agents["shell"].Limits.TimeoutS; got != 600 {
		t.Fatalf("backfilled TimeoutS = %d, want 600", got)
	}

	writeFile(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: shell}
driver: {kind: cli}
skills:
  install: .skills
  env: SKILL_DIR
`)
	_, err = Load(evalPath)
	if err == nil || !strings.Contains(err.Error(), "driver.command is required") {
		t.Fatalf("err = %v", err)
	}
}

func TestRenderValue(t *testing.T) {
	data := TemplateData{Case: core.CaseSpec{ID: "c", Input: "hello"}}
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
    input: hi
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
    input: hi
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
    input: hi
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
    input: hi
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
    input: hi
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
    input: hi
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
    input: hi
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
    input: hi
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

func TestFourAxisMatrix(t *testing.T) {
	dir, evalPath := minimalFiles(t)
	writeFile(t, dir, "mcp.yaml", `
apiVersion: agore-eval/v2
kind: MCP
metadata: {name: echo}
command: ["sh", "-c", "cat"]
env: {MCP_TOKEN: test}
lifecycle: session
`)
	writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: four-axis}
definitions:
  providers: {openai: ./provider.yaml}
  agents: {shell: ./agent.yaml}
  models: {m1: ./model.yaml}
  skills: {pdf: ./skill.yaml}
  mcps: {echo: ./mcp.yaml}
  benchmarks: {echo: ./benchmark.yaml}
base:
  benchmark: echo
  agent: shell
matrix:
  model: [m1]
  skill: [none, pdf]
  mcp: [none, echo]
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	cells, err := ld.Plan()
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) != 4 {
		t.Fatalf("cells = %d, want 4", len(cells))
	}
	got := make([]string, 0, len(cells))
	for _, c := range cells {
		got = append(got, c.Skill+"/"+c.MCP)
	}
	want := []string{"none/none", "none/echo", "pdf/none", "pdf/echo"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("axes = %v, want %v", got, want)
		}
	}
	if label := cells[1].Label(); !strings.Contains(label, "mcp=echo") {
		t.Fatalf("label = %q, want mcp=echo", label)
	}
	if label := cells[0].Label(); strings.Contains(label, "mcp=") {
		t.Fatalf("label = %q, want no mcp for none", label)
	}
}

func TestSkillDirectoryReference(t *testing.T) {
	dir, evalPath := minimalFiles(t)
	writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: dir-skill}
definitions:
  providers: {openai: ./provider.yaml}
  agents: {shell: ./agent.yaml}
  models: {m1: ./model.yaml}
  skills: {pdf: ./skills/pdf}
  benchmarks: {echo: ./benchmark.yaml}
base:
  benchmark: echo
  agent: shell
matrix:
  model: [m1]
  skill: [none, pdf]
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	s := ld.Skills["pdf"]
	if s == nil {
		t.Fatal("skill pdf was not loaded")
	}
	wantPath := filepath.Join(dir, "skills", "pdf")
	if s.Kind != "Skill" || s.Metadata.Name != "pdf" || s.Path != wantPath || s.SourcePath != wantPath {
		t.Fatalf("skill = %+v, want path %s", s, wantPath)
	}
}

func TestLoadMCPDefinition(t *testing.T) {
	dir, evalPath := minimalFiles(t)
	writeFile(t, dir, "mcp.yaml", `
apiVersion: agore-eval/v2
kind: MCP
metadata: {name: echo, description: test}
command: ["sh", "-c", "cat"]
env: {MCP_TOKEN: test}
lifecycle: run
`)
	writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: mcp-load}
definitions:
  providers: {openai: ./provider.yaml}
  agents: {shell: ./agent.yaml}
  models: {m1: ./model.yaml}
  skills: {pdf: ./skill.yaml}
  mcps: {echo: ./mcp.yaml}
  benchmarks: {echo: ./benchmark.yaml}
base:
  benchmark: echo
  agent: shell
matrix:
  model: [m1]
  mcp: [none, echo]
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	m := ld.MCPs["echo"]
	if m == nil || m.Kind != "MCP" || len(m.Command) != 3 || m.Env["MCP_TOKEN"] != "test" || m.Lifecycle != "run" {
		t.Fatalf("mcp = %+v", m)
	}
	if m.SourcePath != filepath.Join(dir, "mcp.yaml") {
		t.Fatalf("source path = %q", m.SourcePath)
	}
}

func TestMCPValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			name: "command and url",
			body: `
apiVersion: agore-eval/v2
kind: MCP
metadata: {name: echo}
command: ["sh", "-c", "cat"]
url: https://example.com/mcp
`,
			want: "mutually exclusive",
		},
		{
			name: "missing command and url",
			body: `
apiVersion: agore-eval/v2
kind: MCP
metadata: {name: echo}
`,
			want: "command or url is required",
		},
		{
			name: "bad lifecycle",
			body: `
apiVersion: agore-eval/v2
kind: MCP
metadata: {name: echo}
command: ["sh", "-c", "cat"]
lifecycle: forever
`,
			want: "lifecycle",
		},
		{
			name: "bad url",
			body: `
apiVersion: agore-eval/v2
kind: MCP
metadata: {name: echo}
url: file:///tmp/mcp
`,
			want: "http://",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, _ := minimalFiles(t)
			writeFile(t, dir, "mcp.yaml", tc.body)
			evalPath := writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: bad-mcp}
definitions:
  agents: {shell: ./agent.yaml}
  models: {m1: ./model.yaml}
  skills: {pdf: ./skill.yaml}
  mcps: {echo: ./mcp.yaml}
  benchmarks: {echo: ./benchmark.yaml}
base: {benchmark: echo, agent: shell, model: m1, mcp: echo}
`)
			_, err := Load(evalPath)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want contains %q", err, tc.want)
			}
		})
	}
}

func TestMCPRequiresAgentAxis(t *testing.T) {
	dir, evalPath := minimalFiles(t)
	writeFile(t, dir, "mcp.yaml", `
apiVersion: agore-eval/v2
kind: MCP
metadata: {name: echo}
command: ["sh", "-c", "cat"]
`)
	writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: mcp-no-agent}
definitions:
  models: {m1: ./model.yaml}
  mcps: {echo: ./mcp.yaml}
  benchmarks: {echo: ./benchmark.yaml}
base: {benchmark: echo, model: m1, mcp: echo}
`)
	_, err := Load(evalPath)
	if err == nil || !strings.Contains(err.Error(), "requires an agent axis") {
		t.Fatalf("err = %v", err)
	}
}

func TestAnswerRegexValidation(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
answer: {extract: regex, pattern: "answer:\\s*([0-9]+)"}
cases:
  - id: c
    input: hi
scorers:
  - ref: exact
`)
	if _, err := LoadBenchmarkFile(path); err != nil {
		t.Fatalf("valid regex rejected: %v", err)
	}
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
answer: {extract: regex}
cases:
  - id: c
    input: hi
scorers:
  - ref: exact
`)
	if _, err := LoadBenchmarkFile(path); err == nil || !strings.Contains(err.Error(), "answer.pattern is required") {
		t.Fatalf("err = %v", err)
	}
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
answer: {extract: regex, pattern: "("}
cases:
  - id: c
    input: hi
scorers:
  - ref: exact
`)
	if _, err := LoadBenchmarkFile(path); err == nil || !strings.Contains(err.Error(), "not a valid regular expression") {
		t.Fatalf("err = %v", err)
	}
}

func TestDuplicateScorerIDsRejected(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
cases:
  - id: c
    input: hi
scorers:
  - ref: exact
  - ref: exact
`)
	if _, err := LoadBenchmarkFile(path); err == nil || !strings.Contains(err.Error(), "duplicate scorer id") {
		t.Fatalf("err = %v", err)
	}
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
cases:
  - id: c
    input: hi
scorers:
  - {id: short, ref: exact}
  - id: long
    ref: contains
    args: {text: hi}
`)
	if _, err := LoadBenchmarkFile(path); err != nil {
		t.Fatalf("explicit ids rejected: %v", err)
	}
}

func TestModelParamsWithoutProvider(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: custom}
protocol: openai
base_url: https://api.example/v1
id: custom-model
params: {temperature: 0.25, max_tokens: 512}
`)
	writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b}
cases:
  - id: c
    input: hi
scorers:
  - ref: exact
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: custom}
definitions:
  models: {custom: ./model.yaml}
  benchmarks: {b: ./benchmark.yaml}
base: {benchmark: b, model: custom}
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	m := ld.Models["custom"]
	if m.Params.Temperature == nil || *m.Params.Temperature != 0.25 || m.Params.MaxTokens != 512 {
		t.Fatalf("params = %+v", m.Params)
	}

	writeFile(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: custom}
id: custom-model
`)
	if _, err := Load(evalPath); err == nil || !strings.Contains(err.Error(), "provider is required unless protocol and base_url") {
		t.Fatalf("err = %v", err)
	}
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

func TestScorerMetricValidation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		metrics string
		wantErr string
	}{
		{name: "known scorer", metrics: "scorer.unit_test"},
		{name: "missing scorer", metrics: "scorer.missing", wantErr: "unknown scorer"},
		{name: "pass at k", metrics: "pass@k, pass^k, pass_rate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, evalPath := minimalFiles(t)
			writeFile(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: echo}
cases:
  - id: hello
    input: hello
scorers:
  - id: unit_test
    ref: exact
    args: {value: hello}
metrics: [`+tc.metrics+`]
`)
			_, err := Load(evalPath)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("load: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want contains %q", err, tc.wantErr)
			}
		})
	}
}
