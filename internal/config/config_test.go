package config

import (
	"context"
	"fmt"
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

func TestLoadSingleFileMatrixAndLocations(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\ndescription: test\n---\n")
	writeFile(t, dir, "benchmark.yaml", `
name: echo
cases:
  - id: hello
    input: hello
    expected: {text: hello}
scorers:
  - ref: exact
    args: {value: "{{ .Case.Expected.text }}"}
metrics: [pass_rate, mean_score]
`)
	writeFile(t, dir, "agent.yaml", `
driver: cli
command: ["sh", "-c", "cat"]
`)
	writeFile(t, dir, "model.yaml", `
protocol: mock
script:
  - text: hello
`)
	writeFile(t, dir, "mcp.yaml", `
command: ["sh", "-c", "cat"]
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
name: matrix
version: "1"
trials: 2
agents:
  shell: ./agent.yaml
models:
  mock: ./model.yaml
skills:
  pdf: ./skills/pdf
mcps:
  echo: ./mcp.yaml
benchmark: ./benchmark.yaml
base:
  agent: shell
matrix:
  model: [mock]
  skill: [none, pdf]
  mcp: [none, echo]
`)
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
	if len(cells) != 4 {
		t.Fatalf("cells = %d, want 4", len(cells))
	}
	if cells[0].Skill != "none" || cells[1].MCP != "echo" {
		t.Fatalf("cells = %+v", cells)
	}
	cases, err := ld.BenchmarkCases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 1 || cases[0].ID != "hello" {
		t.Fatalf("cases = %+v", cases)
	}
	for _, key := range []string{"models.mock", "matrix.skill", "benchmark.cases[0]", "agents.shell", "skills.pdf"} {
		loc, ok := ld.Location(key)
		if !ok || loc.Line < 1 || loc.File == "" {
			t.Fatalf("location %q = %+v ok=%v", key, loc, ok)
		}
	}
}

func TestInlineDefinitionsAndTemplate(t *testing.T) {
	dir := t.TempDir()
	evalPath := writeFile(t, dir, "eval.yaml", `
name: inline
agents:
  solver:
    driver: builtin
    tools: [list_dir]
    limits: {max_steps: 3}
models:
  mock:
    protocol: mock
    script:
      - tool: list_dir
        args: {path: "."}
      - text: done
benchmark:
  name: b
  cases:
    - id: c-{{ .RowIndex }}
      input: "row {{ .RowIndex }}"
  scorers:
    - ref: contains
      args: {text: done}
base:
  agent: solver
  model: mock
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	if ld.Agents["solver"].Driver != "builtin" || ld.Models["mock"].Script[1].Text != "done" {
		t.Fatalf("inline defs = %+v %+v", ld.Agents["solver"], ld.Models["mock"])
	}
	if _, ok := ld.Location("agents.solver"); !ok {
		t.Fatal("missing agents.solver location")
	}
	if _, ok := ld.Location("benchmark.scorers[0]"); !ok {
		t.Fatal("missing benchmark.scorers[0] location")
	}
}

func TestDataExpansionAndTemplates(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "data.jsonl", "{\"q\":\"a\",\"a\":\"a\"}\n{\"q\":\"b\",\"a\":\"b\"}\n")
	benchPath := writeFile(t, dir, "benchmark.yaml", `
name: data
data:
  path: ./data.jsonl
  map:
    id: "{{ .RowIndex }}"
    input: "{{ .Row.q }}"
    expected: {answer: "{{ .Row.a }}"}
scorers:
  - ref: contains
    args: {text: "{{ .Case.Expected.answer }}"}
`)
	b, err := LoadBenchmarkFile(benchPath)
	if err != nil {
		t.Fatal(err)
	}
	cases, err := b.ExpandCases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 || cases[0].Input != "a" || cases[0].Expected["answer"] != "a" || cases[0].ID != "0" {
		t.Fatalf("cases = %+v", cases)
	}
	if got, err := Render("{{ letter 3 }}", TemplateData{}); err != nil || got != "D" {
		t.Fatalf("letter = %q, %v", got, err)
	}
	if _, err := Render("{{ .Case.Missing }}", TemplateData{}); err == nil {
		t.Fatal("expected missing key error")
	}
}

func TestDuplicateExpandedIDs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "data.jsonl", "{\"q\":\"a\"}\n{\"q\":\"b\"}\n")
	benchPath := writeFile(t, dir, "benchmark.yaml", `
name: dup
data:
  path: ./data.jsonl
  map:
    id: same
    input: "{{ .Row.q }}"
scorers:
  - ref: contains
    args: {text: "{{ .Row.q }}"}
`)
	b, err := LoadBenchmarkFile(benchPath)
	if err != nil {
		t.Fatal(err)
	}
	cases, err := b.ExpandCases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 2 || cases[0].ID != "same" || cases[1].ID != "same#2" {
		t.Fatalf("cases = %+v", cases)
	}
}

func TestValidationLocationRealLine(t *testing.T) {
	dir := t.TempDir()
	body := `name: loc
benchmark:
  cases:
    - id: c
      input: hi
  scorers:
    - ref: exact
      args: {value: hi}
base:
  agent: missing
`
	path := writeFile(t, dir, "eval.yaml", body)
	_, issues := LoadDetailed(path)
	if len(issues) == 0 || issues[0].Stage != "eval.schema" {
		t.Fatalf("issues = %+v", issues)
	}
	if !strings.Contains(issues[0].Message, "undefined") {
		t.Fatalf("message = %q", issues[0].Message)
	}
	if issues[0].Loc == nil || issues[0].Loc.Line != 10 {
		t.Fatalf("loc = %+v, want line 10", issues[0].Loc)
	}
}

func TestValidationErrors(t *testing.T) {
	bench := `benchmark:
  cases:
    - id: c
      input: hi
  scorers:
    - ref: anonymous
`
	_ = bench
	cases := []struct {
		name string
		body string
		want string
	}{
		{"old schema", "apiVersion: agore-eval/v2\nkind: Evaluation\nmetadata: {name: x}\n", "field apiVersion not found"},
		{"missing name", "name: \"\"\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\nbase: {model: openai/gpt-4o}\n", "name is required"},
		{"no axis", "name: x\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\n", "agent or model"},
		{"skill without agent", "name: x\nskills: {pdf: ./pdf}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\nmatrix: {model: [openai/gpt-4o], skill: [pdf]}\n", "requires an agent"},
		{"base and matrix", "name: x\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\nbase: {model: openai/gpt-4o}\nmatrix: {model: [openai/gpt-4o]}\n", "both base and matrix"},
		{"undefined agent", "name: x\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\nbase: {agent: missing, model: openai/gpt-4o}\n", "undefined"},
		{"unknown benchmark field", "name: x\nbenchmark:\n  baseline: true\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\nbase: {model: openai/gpt-4o}\n", "field baseline not found"},
		{"unknown metric", "name: x\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\n  metrics: [nope]\nbase: {model: openai/gpt-4o}\n", "unknown metric"},
		{"duplicate scorer", "name: x\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact}, {ref: exact}]\nbase: {model: openai/gpt-4o}\n", "duplicate scorer id"},
		{"mock script", "name: x\nmodels: {m: {protocol: mock}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\nbase: {model: m}\n", "script step"},
		{"builtin no model", "name: x\nagents: {a: {driver: builtin}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\nbase: {agent: a}\n", "requires a model"},
		{"builtin none mix", "name: x\nagents: {a: {driver: builtin, tools: [none, list_dir]}}\nmodels: {m: {protocol: mock, script: [{text: hi}]}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\nbase: {agent: a, model: m}\n", "cannot be combined"},
		{"mcp invalid", "name: x\nmcps: {m: {command: [sh], url: https://a}}\nagents: {a: {driver: builtin}}\nmodels: {m: {protocol: mock, script: [{text: hi}]}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\nbase: {agent: a, model: m, mcp: m}\n", "mutually exclusive"},
		{"answer regex", "name: x\nbenchmark:\n  answer: {extract: regex, pattern: \"(\"}\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: hi}}]\nbase: {model: openai/gpt-4o}\n", "not a valid regular expression"},
		{"required scorer arg", "name: x\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: command}]\nbase: {model: openai/gpt-4o}\n", "requires args.command"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "pdf/SKILL.md", "---\nname: pdf\n---\n")
			path := writeFile(t, dir, "eval.yaml", tc.body)
			_, err := Load(path)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want contains %q", err, tc.want)
			}
		})
	}
}

func TestCacheConfigParsingAndValidation(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "eval.yaml", `
name: cache-config
cache:
  ttl: 14d
  salt: sampling-a
models:
  mock:
    protocol: mock
    script: [{text: ok}]
benchmark:
  cases: [{id: c, input: hi}]
  scorers: [{ref: contains, args: {text: ok}}]
base: {model: mock}
`)
	ld, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if ld.Evaluation.Cache.TTL != "14d" || ld.Evaluation.Cache.Salt != "sampling-a" {
		t.Fatalf("cache config = %+v", ld.Evaluation.Cache)
	}
	for _, ttl := range []string{"soon", "-1h"} {
		badPath := writeFile(t, dir, "bad-"+ttl+".yaml", `
name: bad-cache
cache:
  ttl: "`+ttl+`"
models:
  mock:
    protocol: mock
    script: [{text: ok}]
benchmark:
  cases: [{id: c, input: hi}]
  scorers: [{ref: contains, args: {text: ok}}]
base: {model: mock}
`)
		if _, err := Load(badPath); err == nil || !strings.Contains(err.Error(), "cache.ttl") {
			t.Fatalf("ttl %q error = %v", ttl, err)
		}
	}
}

func TestConfigHashReusesSkillSkipFilter(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\ndescription: v1\n---\n")
	evalPath := writeFile(t, dir, "eval.yaml", `
name: skill-hash
skills: {pdf: ./skills/pdf}
models: {m: {protocol: mock, script: [{text: ok}]}}
agents: {a: {driver: builtin, tools: [none]}}
benchmark:
  cases: [{id: c, input: hi}]
  scorers: [{ref: contains, args: {text: ok}}]
base: {agent: a, model: m, skill: pdf}
`)
	first, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "skills/pdf/tests/test_skill.py", "ignored test")
	writeFile(t, dir, "skills/pdf/evals/benchmark.yaml", "ignored eval")
	second, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	if first.Hash != second.Hash {
		t.Fatal("config hash changed after writing skill tests/ and evals/")
	}
	writeFile(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\ndescription: v2\n---\nchanged\n")
	third, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	if first.Hash == third.Hash {
		t.Fatal("config hash ignored a SKILL.md change")
	}
}

func TestConfigHashIncludesLockAndBlocksDrift(t *testing.T) {
	dir := t.TempDir()
	bench := writeFile(t, dir, "benchmark.yaml", `
name: b
cases:
  - id: c
    input: hi
scorers:
  - ref: exact
    args: {value: hi}
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
name: e
models:
  mock:
    protocol: mock
    script: [{text: hi}]
benchmark: ./benchmark.yaml
base: {model: mock}
`)
	first, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "benchmark.lock.json", `{"schema":"agore-eval.benchmark-lock/v1","data":{"repo":"a/b","revision":"one"}}`)
	second, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	if first.Hash == second.Hash {
		t.Fatal("config hash did not include lock")
	}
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
	f, _ := os.OpenFile(bench, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString("\n# drift\n")
	f.Close()
	if _, err := Load(evalPath); err == nil || !strings.Contains(err.Error(), "differ from benchmark.lock.json") {
		t.Fatalf("err = %v", err)
	}
}

func TestModelParamsAndSkillDir(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\n---\n")
	writeFile(t, dir, "model.yaml", `
protocol: openai
base_url: https://api.example/v1
id: custom-model
params: {temperature: 0.25, max_tokens: 512}
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
name: custom
models:
  custom: ./model.yaml
skills:
  pdf: ./skills/pdf
benchmark:
  cases: [{id: c, input: hi}]
  scorers: [{ref: exact}]
matrix: {model: [custom]}
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	m := ld.Models["custom"]
	if m.Params.Temperature == nil || *m.Params.Temperature != 0.25 || m.Params.MaxTokens != 512 {
		t.Fatalf("params = %+v", m.Params)
	}
	if m.Transport.TimeoutS != DefaultModelTimeoutS {
		t.Fatalf("default transport timeout = %d, want %d", m.Transport.TimeoutS, DefaultModelTimeoutS)
	}
	if got := ld.Skills["pdf"].Path; got != filepath.Join(dir, "skills", "pdf") {
		t.Fatalf("skill path = %q", got)
	}
	if _, err := Render("{{ .Case.ID }}", TemplateData{Case: core.CaseSpec{ID: "x"}}); err != nil {
		t.Fatal(err)
	}
}

func TestLoadModelResilienceFieldsAndProviderModelRef(t *testing.T) {
	dir := t.TempDir()
	evalPath := writeFile(t, dir, "eval.yaml", `
name: resilience
models:
  glm:
    provider: zhipuai
    protocol: openai
    id: glm-4-flash
    base_url: https://open.bigmodel.cn/api/paas/v4
    api_key_env: ZHIPUAI_API_KEY
    params:
      temperature: 0
      extra:
        thinking: {type: disabled}
    transport:
      timeout_s: 45
      rate_limit:
        concurrency: 2
        rpm: 30
  catalog:
    zhipuai/glm-4-flash
benchmark:
  cases:
    - id: c
      input: hi
  scorers:
    - ref: exact
      args: {value: ok}
matrix:
  model: [glm, catalog]
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	m := ld.Models["glm"]
	if m.Transport.RateLimit.Concurrency != 2 || m.Transport.RateLimit.RPM != 30 || m.Transport.TimeoutS != 45 {
		t.Fatalf("resilience fields = %+v", m)
	}
	thinking, _ := m.Params.Extra["thinking"].(map[string]any)
	if thinking["type"] != "disabled" {
		t.Fatalf("params.extra = %#v", m.Params.Extra)
	}
	if got := ld.Models["catalog"].Ref; got != "models.dev:zhipuai/glm-4-flash" {
		t.Fatalf("provider/model ref = %q", got)
	}
}

func TestLoadModelRejectsNegativeRateLimitAndTimeout(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ name, body string }{
		{"rate_limit", "transport: {rate_limit: {concurrency: -1}}"},
		{"timeout", "transport: {timeout_s: -5}"},
	} {
		path := writeFile(t, dir, tc.name+".yaml", `
name: bad
models:
  m:
    protocol: openai
    id: m
    base_url: https://example.test/v1
    `+tc.body+`
benchmark:
  cases: [{id: c, input: hi}]
  scorers: [{ref: exact, args: {value: ok}}]
base: {model: m}
`)
		if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "must be non-negative") {
			t.Fatalf("%s: err = %v", tc.name, err)
		}
	}
}

func TestLoadEvaluationConcurrencyPacingAndRetry(t *testing.T) {
	dir := t.TempDir()
	path := writeFile(t, dir, "eval.yaml", `
name: serial
concurrency: 1
models:
  glm:
    protocol: openai
    id: glm-4-flash
    base_url: https://api.example.test/v4
    transport:
      rate_limit:
        concurrency: 1
        min_interval_ms: 3000
      retry:
        max_attempts: 8
        base_delay_ms: 1500
        max_delay_ms: 20000
  m:
    protocol: mock
    script: [{text: ok}]
benchmark:
  cases: [{id: c, input: hi}]
  scorers: [{ref: exact, args: {value: ok}}]
base: {model: m}
`)
	ld, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if ld.Evaluation.Concurrency != 1 {
		t.Fatalf("concurrency = %d, want 1", ld.Evaluation.Concurrency)
	}
	glm := ld.Models["glm"]
	if glm.Transport.RateLimit.Concurrency != 1 || glm.Transport.RateLimit.MinIntervalMS != 3000 {
		t.Fatalf("rate_limit = %+v", glm.Transport.RateLimit)
	}
	if glm.Transport.Retry.MaxAttempts != 8 || glm.Transport.Retry.BaseDelayMS != 1500 || glm.Transport.Retry.MaxDelayMS != 20000 {
		t.Fatalf("retry = %+v", glm.Transport.Retry)
	}
}

func TestLoadRejectsNegativeConcurrencyPacingAndRetry(t *testing.T) {
	cases := []struct{ name, top, model, want string }{
		{"concurrency", "concurrency: -1\n", "", "concurrency must be non-negative"},
		{"min_interval", "", "    transport: {rate_limit: {min_interval_ms: -1}}\n", "rate_limit must be non-negative"},
		{"max_attempts", "", "    transport: {retry: {max_attempts: -1}}\n", "retry must be non-negative"},
		{"base_delay", "", "    transport: {retry: {base_delay_ms: -1}}\n", "retry must be non-negative"},
		{"max_delay", "", "    transport: {retry: {max_delay_ms: -1}}\n", "retry must be non-negative"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeFile(t, dir, "eval.yaml", `
name: bad
`+tc.top+`models:
  m:
    protocol: openai
    id: m
    base_url: https://example.test/v1
`+tc.model+`benchmark:
  cases: [{id: c, input: hi}]
  scorers: [{ref: exact, args: {value: ok}}]
base: {model: m}
`)
			if _, err := Load(path); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want contains %q", err, tc.want)
			}
		})
	}
}

func TestBuiltinDefaultMaxStepsAndWorkspaceTreeConfig(t *testing.T) {
	dir := t.TempDir()
	evalPath := writeFile(t, dir, "eval.yaml", `
name: defaults
agents:
  defaulted:
    driver: builtin
    tools: [none]
  explicit:
    driver: builtin
    tools: [none]
    workspace_tree:
      enabled: false
      max_entries: 25
    limits: {max_steps: 7}
  scalarOff:
    driver: builtin
    tools: [none]
    workspace_tree: false
models:
  mock:
    protocol: mock
    script:
      - text: ok
benchmark:
  cases:
    - id: c
      input: hi
  scorers:
    - ref: exact
      args: {value: ok}
base: {agent: defaulted, model: mock}
`)
	ld, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	def := ld.Agents["defaulted"]
	if def.Limits.MaxSteps != DefaultBuiltinMaxSteps || DefaultBuiltinMaxSteps != 20 {
		t.Fatalf("default max_steps = %d, want 20", def.Limits.MaxSteps)
	}
	if !def.WorkspaceTreeEnabled() || def.WorkspaceTreeLimit() != 200 || def.WorkspaceTree.MaxEntries != 200 {
		t.Fatalf("default workspace tree = enabled:%v limit:%d raw:%d", def.WorkspaceTreeEnabled(), def.WorkspaceTreeLimit(), def.WorkspaceTree.MaxEntries)
	}
	exp := ld.Agents["explicit"]
	if exp.Limits.MaxSteps != 7 {
		t.Fatalf("explicit max_steps = %d, want 7", exp.Limits.MaxSteps)
	}
	if exp.WorkspaceTreeEnabled() || exp.WorkspaceTreeLimit() != 25 {
		t.Fatalf("explicit workspace tree = enabled:%v limit:%d", exp.WorkspaceTreeEnabled(), exp.WorkspaceTreeLimit())
	}
	if scalar := ld.Agents["scalarOff"]; scalar.WorkspaceTreeEnabled() || scalar.WorkspaceTreeLimit() != 200 {
		t.Fatalf("scalar workspace tree = enabled:%v limit:%d", scalar.WorkspaceTreeEnabled(), scalar.WorkspaceTreeLimit())
	}
}

func TestWorkspaceTreeMaxEntriesRejectsNegative(t *testing.T) {
	dir := t.TempDir()
	evalPath := writeFile(t, dir, "eval.yaml", `
name: negative-tree
agents:
  solver:
    driver: builtin
    tools: [none]
    workspace_tree: {max_entries: -1}
models:
  mock:
    protocol: mock
    script: [{text: ok}]
benchmark:
  cases: [{id: c, input: hi}]
  scorers: [{ref: exact, args: {value: ok}}]
base: {agent: solver, model: mock}
`)
	if _, err := Load(evalPath); err == nil || !strings.Contains(err.Error(), "workspace_tree.max_entries") {
		t.Fatalf("err = %v, want workspace_tree.max_entries validation error", err)
	}
}

func TestRemovedSchemaFieldsAndDataValidation(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{
			"agent temperature removed",
			"name: x\nagents: {a: {driver: builtin, temperature: 0}}\nmodels: {m: {protocol: mock, script: [{text: ok}]}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {agent: a, model: m}\n",
			"field temperature not found",
		},
		{
			"model timeout_s removed",
			"name: x\nmodels: {m: {protocol: openai, id: m, base_url: https://example.test/v1, timeout_s: 10}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: m}\n",
			"field timeout_s not found",
		},
		{
			"mcp transport removed",
			"name: x\nagents: {a: {driver: builtin}}\nmodels: {m: {protocol: mock, script: [{text: ok}]}}\nmcps: {s: {transport: stdio, command: [sh]}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {agent: a, model: m, mcp: s}\n",
			"field transport not found",
		},
		{
			"benchmark data source removed",
			"name: x\nbenchmark:\n  data: {source: file, path: ./data.jsonl}\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: openai/gpt-4o}\n",
			"field source not found",
		},
		{
			"agent legacy workspace tree field removed",
			"name: x\nagents: {a: {driver: builtin, include_" + "workspace_tree: false}}\nmodels: {m: {protocol: mock, script: [{text: ok}]}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {agent: a, model: m}\n",
			"field include_" + "workspace_tree not found",
		},
		{
			"agent workspace_tree unknown field",
			"name: x\nagents: {a: {driver: builtin, workspace_tree: {bogus: true}}}\nmodels: {m: {protocol: mock, script: [{text: ok}]}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {agent: a, model: m}\n",
			"field bogus not found in workspace_tree",
		},
		{
			"model top-level rate_limit removed",
			"name: x\nmodels: {m: {protocol: openai, id: m, base_url: https://example.test/v1, rate_limit: {rpm: 5}}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: m}\n",
			"field rate_limit not found",
		},
		{
			"benchmark data both hf and path",
			"name: x\nbenchmark:\n  data: {hf: {repo: a/b, split: test}, path: ./data.jsonl}\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: openai/gpt-4o}\n",
			"mutually exclusive",
		},
		{
			"benchmark data missing source",
			"name: x\nbenchmark:\n  data: {map: {input: hi}}\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: openai/gpt-4o}\n",
			"data.hf or data.path is required",
		},
		{
			"benchmark data map missing",
			"name: x\nbenchmark:\n  data: {hf: {repo: a/b, split: test}}\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: openai/gpt-4o}\n",
			"data.map is required",
		},
		{
			"benchmark data with cases",
			"name: x\nbenchmark:\n  data: {hf: {repo: a/b, split: test}, map: {input: hi}}\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: openai/gpt-4o}\n",
			"data.map",
		},
		{
			"benchmark data map invalid",
			"name: x\nbenchmark:\n  data: {hf: {repo: a/b, split: test}, map: {id: c}}\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: openai/gpt-4o}\n",
			"data.map: input or turns is required",
		},
		{
			"benchmark old data repo removed",
			"name: x\nbenchmark:\n  data: {repo: a/b}\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: openai/gpt-4o}\n",
			"field repo not found",
		},
		{
			"benchmark old data limit removed",
			"name: x\nbenchmark:\n  data: {path: ./data.jsonl, limit: 5}\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: openai/gpt-4o}\n",
			"field limit not found",
		},
		{
			"mcp stdio headers conflict",
			"name: x\nagents: {a: {driver: builtin}}\nmodels: {m: {protocol: mock, script: [{text: ok}]}}\nmcps: {s: {command: [sh], headers: {X: y}}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {agent: a, model: m, mcp: s}\n",
			"headers are only valid with url",
		},
		{
			"mcp http env conflict",
			"name: x\nagents: {a: {driver: builtin}}\nmodels: {m: {protocol: mock, script: [{text: ok}]}}\nmcps: {s: {url: https://example.test, env: {KEY: v}}}\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {agent: a, model: m, mcp: s}\n",
			"env is only valid with command",
		},
		{
			"benchmark hf missing split",
			"name: x\nbenchmark:\n  data: {hf: {repo: a/b}, map: {input: hi}}\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: openai/gpt-4o}\n",
			"data.hf.split is required",
		},
		{
			"benchmark select limit negative",
			"name: x\nbenchmark:\n  data: {hf: {repo: a/b, split: test}, select: {limit: -1}, map: {input: hi}}\n  scorers: [{ref: exact, args: {value: ok}}]\nbase: {model: openai/gpt-4o}\n",
			"data.select.limit must be non-negative",
		},
		{
			"removed file scorer alias",
			"name: x\nbenchmark:\n  cases: [{id: c, input: hi}]\n  scorers: [{ref: file_exists, args: {path: out.txt}}]\nbase: {model: openai/gpt-4o}\n",
			"unknown grader",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeFile(t, dir, "eval.yaml", tc.body)
			if _, err := Load(path); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want contains %q", err, tc.want)
			}
		})
	}
}

func TestDataSelectLimitAndTemplateRenderingFields(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "data.jsonl", "{\"id\":\"a\",\"q\":\"one\",\"cat\":\"math\",\"sys\":\"be exact\"}\n{\"id\":\"b\",\"q\":\"two\",\"cat\":\"code\",\"sys\":\"be brief\"}\n")
	benchPath := writeFile(t, dir, "benchmark.yaml", `
name: mapped
data:
  path: ./data.jsonl
  select:
    limit: 1
  map:
    id: "case-{{ .Row.id }}"
    system: "{{ .Row.sys }}"
    input: "{{ .Row.q }}"
    expected:
      nested:
        items:
          - "{{ .Row.cat }}"
          - "prefix-{{ .Row.id }}"
          - 42
    tags: ["cat-{{ .Row.cat }}", "id-{{ .Row.id }}"]
    metadata:
      source: "{{ .Row.cat }}"
scorers:
  - ref: contains
    args: {text: "{{ .Row.q }}"}
`)
	b, err := LoadBenchmarkFile(benchPath)
	if err != nil {
		t.Fatal(err)
	}
	cases, err := b.ExpandCases(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 1 {
		t.Fatalf("limit did not apply to local data: %+v", cases)
	}
	c := cases[0]
	if c.ID != "case-a" || c.System != "be exact" || c.Input != "one" {
		t.Fatalf("rendered case = %+v", c)
	}
	if len(c.Tags) != 2 || c.Tags[0] != "cat-math" || c.Tags[1] != "id-a" {
		t.Fatalf("rendered tags = %+v", c.Tags)
	}
	nested, ok := c.Expected["nested"].(map[string]any)
	if !ok {
		t.Fatalf("expected nested map = %#v", c.Expected["nested"])
	}
	items, ok := nested["items"].([]any)
	if !ok || len(items) != 3 || items[0] != "math" || items[1] != "prefix-a" || fmt.Sprint(items[2]) != "42" {
		t.Fatalf("rendered []any = %#v", nested["items"])
	}
	if c.Metadata["source"] != "math" {
		t.Fatalf("rendered metadata = %+v", c.Metadata)
	}
}

func TestConfigHashTracksBenchmarkDefinitionChanges(t *testing.T) {
	dir := t.TempDir()
	benchPath := writeFile(t, dir, "benchmark.yaml", `
name: hash-b
cases: [{id: c, input: hi}]
scorers: [{ref: exact, args: {value: hi}}]
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
name: hash-e
models: {mock: {protocol: mock, script: [{text: hi}]}}
benchmark: ./benchmark.yaml
base: {model: mock}
`)
	first, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "benchmark.yaml", `
name: hash-b
cases: [{id: c, input: changed}]
scorers: [{ref: exact, args: {value: hi}}]
`)
	if err := os.Remove(benchlock.Path(benchPath)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	second, err := Load(evalPath)
	if err != nil {
		t.Fatal(err)
	}
	if first.Hash == second.Hash {
		t.Fatal("config hash ignored benchmark.yaml change")
	}
}
