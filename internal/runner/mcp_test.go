package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/mcptest"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
)

// TestMCPHelperProcess is the re-exec entry point for the mock stdio MCP server
// and the mock CLI agent.
func TestMCPHelperProcess(t *testing.T) {
	if !mcptest.Requested() {
		return
	}
	mcptest.Main()
}

func mcpHelperCommand(t *testing.T) string {
	t.Helper()
	binary, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	return binary
}

func mcpDefinition(t *testing.T) string {
	return fmt.Sprintf(`
apiVersion: agore-eval/v2
kind: MCP
metadata: {name: mock}
command: [%q, "-test.run=TestMCPHelperProcess"]
env: {AGORE_EVAL_MCP_HELPER: "1", AGORE_EVAL_MCP_ROLE: stdio}
`, mcpHelperCommand(t))
}

func TestRunBuiltinMCP(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mcp.yaml", mcpDefinition(t))
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: builtin}
driver:
  kind: builtin
  tools: [none]
limits: {max_steps: 6}
`)
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - tool: set_value
    args: {value: kept}
  - final: stored
  - tool: get_value
    args: {}
  - final: done
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: mcp}
cases:
  - id: keep-state
    turns:
      - input: store the value
      - input: read the value
scorers:
  - ref: contains
    args: {text: done}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: builtin-mcp}
definitions:
  agents: {builtin: ./agent.yaml}
  models: {mock: ./model.yaml}
  mcps: {mock: ./mcp.yaml}
  benchmarks: {mcp: ./benchmark.yaml}
base: {benchmark: mcp, agent: builtin, model: mock, mcp: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
	records := resultRecords(t, st, results[0])
	assertMCPRecords(t, records)
	// The gateway records canonical mcp:<server>/<tool> calls; the builtin
	// runtime must not add a second raw-name record for the same call.
	for _, raw := range []string{"set_value", "get_value"} {
		if hasTool(records, raw) {
			t.Fatalf("raw MCP tool %q duplicated in session.jsonl", raw)
		}
	}
}

func TestRunBuiltinMCPExactTrajectory(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mcp.yaml", mcpDefinition(t))
	write(t, dir, "agent.yaml", `
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: builtin}
driver:
  kind: builtin
  tools: [none]
limits: {max_steps: 6}
`)
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - tool: set_value
    args: {value: kept}
  - tool: get_value
    args: {}
  - final: "value=kept"
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: mcp-exact}
cases:
  - id: exact
    input: store then read
    trajectory:
      - tool: mcp:mock/set_value
        args: {value: kept}
      - tool: mcp:mock/get_value
scorers:
  - ref: trajectory
    args: {match: exact}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: builtin-mcp-exact}
definitions:
  agents: {builtin: ./agent.yaml}
  models: {mock: ./model.yaml}
  mcps: {mock: ./mcp.yaml}
  benchmarks: {mcp: ./benchmark.yaml}
base: {benchmark: mcp, agent: builtin, model: mock, mcp: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
	var calls []string
	for _, rec := range resultRecords(t, st, results[0]) {
		if rec.Type == session.TypeToolCall {
			calls = append(calls, fmt.Sprint(rec.Attrs["gen_ai.tool.name"]))
		}
	}
	want := []string{"mcp:mock/set_value", "mcp:mock/get_value"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("tool calls = %v, want exactly %v", calls, want)
	}
}

func TestRunCLIMCP(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mcp.yaml", mcpDefinition(t))
	write(t, dir, "agent.yaml", fmt.Sprintf(`
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: cli}
driver:
  kind: cli
  command: [%q, "-test.run=TestMCPHelperProcess"]
  env:
    AGORE_EVAL_MCP_HELPER: "1"
    AGORE_EVAL_MCP_ROLE: client
    AGORE_EVAL_MCP_CLIENT_TURN: "{{ .Turn }}"
limits: {timeout_s: 60}
`, mcpHelperCommand(t)))
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: mcp}
cases:
  - id: cli-keep-state
    turns:
      - input: store the value
      - input: read the value
scorers:
  - ref: contains
    args: {text: kept-across-turns}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: cli-mcp}
definitions:
  agents: {cli: ./agent.yaml}
  mcps: {mock: ./mcp.yaml}
  benchmarks: {mcp: ./benchmark.yaml}
base: {benchmark: mcp, agent: cli, mcp: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
	if !strings.Contains(results[0].Final, "kept-across-turns") {
		t.Fatalf("final = %q", results[0].Final)
	}
	assertMCPRecords(t, resultRecords(t, st, results[0]))
}

func TestRunCLIMCPProxyDedup(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mcp.yaml", mcpDefinition(t))
	write(t, dir, "agent.yaml", fmt.Sprintf(`
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: cli}
driver:
  kind: cli
  command: [%q, "-test.run=TestMCPHelperProcess"]
  env:
    AGORE_EVAL_MCP_HELPER: "1"
    AGORE_EVAL_MCP_ROLE: llm
limits: {timeout_s: 60}
`, mcpHelperCommand(t)))
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - tool: set_value
    args: {value: dedup}
  - final: done
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: mcp}
cases:
  - id: cli-proxy
    input: store the value
    trajectory:
      - tool: mcp:mock/set_value
        args: {value: dedup}
scorers:
  - ref: trajectory
    args: {match: exact}
  - ref: contains
    args: {text: done}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: cli-mcp-proxy}
definitions:
  agents: {cli: ./agent.yaml}
  models: {mock: ./model.yaml}
  mcps: {mock: ./mcp.yaml}
  benchmarks: {mcp: ./benchmark.yaml}
base: {benchmark: mcp, agent: cli, model: mock, mcp: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
	var calls, resultsCount int
	for _, rec := range resultRecords(t, st, results[0]) {
		switch {
		case rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.tool.name"] == "mcp:mock/set_value":
			calls++
		case rec.Type == session.TypeToolResult && rec.Attrs["gen_ai.tool.name"] == "mcp:mock/set_value":
			resultsCount++
		case rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.tool.name"] == "set_value":
			t.Fatalf("proxy recorded duplicate raw tool call: %+v", rec)
		case rec.Type == session.TypeToolResult && rec.Attrs["gen_ai.tool.name"] == "set_value":
			t.Fatalf("proxy recorded duplicate raw tool result: %+v", rec)
		}
	}
	if calls != 1 || resultsCount != 1 {
		t.Fatalf("canonical MCP records calls=%d results=%d, want 1/1", calls, resultsCount)
	}
}

func TestRunCLIMCPNamespacedToolDedup(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mcp.yaml", strings.Replace(mcpDefinition(t), "metadata: {name: mock}", "metadata: {name: memory}", 1))
	write(t, dir, "agent.yaml", fmt.Sprintf(`
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: cli}
driver:
  kind: cli
  command: [%q, "-test.run=TestMCPHelperProcess"]
  env:
    AGORE_EVAL_MCP_HELPER: "1"
    AGORE_EVAL_MCP_ROLE: llm
limits: {timeout_s: 60}
`, mcpHelperCommand(t)))
	write(t, dir, "model.yaml", `
apiVersion: agore-eval/v2
kind: Model
metadata: {name: mock}
protocol: mock
mock:
  - tool: mcp__memory__set_value
    args: {value: dedup}
  - final: done
`)
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: mcp-namespaced}
cases:
  - id: cli-namespaced
    input: store the value
    trajectory:
      - tool: mcp:memory/set_value
        args: {value: dedup}
scorers:
  - ref: trajectory
    args: {match: exact}
  - ref: contains
    args: {text: done}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: cli-mcp-namespaced}
definitions:
  agents: {cli: ./agent.yaml}
  models: {mock: ./model.yaml}
  mcps: {memory: ./mcp.yaml}
  benchmarks: {mcp: ./benchmark.yaml}
base: {benchmark: mcp, agent: cli, model: mock, mcp: memory}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v", results)
	}
	var calls []string
	for _, rec := range resultRecords(t, st, results[0]) {
		if rec.Type == session.TypeToolCall {
			calls = append(calls, fmt.Sprint(rec.Attrs["gen_ai.tool.name"]))
		}
	}
	want := []string{"mcp:memory/set_value"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("tool calls = %v, want exactly %v", calls, want)
	}
}

func TestRunMCPRunLifecycle(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mcp.yaml", strings.Replace(mcpDefinition(t), "kind: MCP", "kind: MCP\nlifecycle: run", 1))
	write(t, dir, "agent.yaml", fmt.Sprintf(`
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: cli}
driver:
  kind: cli
  command: [%q, "-test.run=TestMCPHelperProcess"]
  env:
    AGORE_EVAL_MCP_HELPER: "1"
    AGORE_EVAL_MCP_ROLE: client
    AGORE_EVAL_MCP_CLIENT_TURN: "{{ .Turn }}"
limits: {timeout_s: 60}
`, mcpHelperCommand(t)))
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: mcp}
cases:
  - id: first
    input: store
  - id: second
    input: store
scorers:
  - ref: contains
    args: {text: stored}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: cli-mcp-run}
definitions:
  agents: {cli: ./agent.yaml}
  mcps: {mock: ./mcp.yaml}
  benchmarks: {mcp: ./benchmark.yaml}
base: {benchmark: mcp, agent: cli, mcp: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st, Concurrency: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %+v", results)
	}
	for _, result := range results {
		if result.Status != core.StatusPassed {
			t.Fatalf("result = %+v", result)
		}
		var recorded bool
		for _, rec := range resultRecords(t, st, result) {
			if rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.tool.name"] == "mcp:mock/set_value" {
				recorded = true
			}
		}
		if !recorded {
			t.Fatalf("session %s missing its own MCP record", result.SessionID)
		}
	}
}

func TestRunMCPRunLifecycleMultiTurnConcurrent(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mcp.yaml", strings.Replace(mcpDefinition(t), "kind: MCP", "kind: MCP\nlifecycle: run", 1))
	write(t, dir, "agent.yaml", fmt.Sprintf(`
apiVersion: agore-eval/v2
kind: Agent
metadata: {name: cli}
driver:
  kind: cli
  command: [%q, "-test.run=TestMCPHelperProcess"]
  env:
    AGORE_EVAL_MCP_HELPER: "1"
    AGORE_EVAL_MCP_ROLE: client
    AGORE_EVAL_MCP_CLIENT_TURN: "{{ .Turn }}"
limits: {timeout_s: 60}
`, mcpHelperCommand(t)))
	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: mcp}
cases:
  - id: first
    turns:
      - input: store one
      - input: read one
  - id: second
    turns:
      - input: store two
      - input: read two
scorers:
  - ref: contains
    args: {text: kept-across-turns}
`)
	ld := loadEval(t, dir, `
apiVersion: agore-eval/v2
kind: Evaluation
metadata: {name: cli-mcp-run-multiturn}
definitions:
  agents: {cli: ./agent.yaml}
  mcps: {mock: ./mcp.yaml}
  benchmarks: {mcp: ./benchmark.yaml}
base: {benchmark: mcp, agent: cli, mcp: mock}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st, Concurrency: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("results = %+v", results)
	}
	for _, result := range results {
		if result.Status != core.StatusPassed {
			t.Fatalf("result = %+v", result)
		}
		var setTurn, getTurn, getResultTurn int
		for _, rec := range resultRecords(t, st, result) {
			switch {
			case rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.mcp.tool"] == "set_value":
				setTurn = rec.Turn
			case rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.mcp.tool"] == "get_value":
				getTurn = rec.Turn
			case rec.Type == session.TypeToolResult && rec.Attrs["gen_ai.mcp.tool"] == "get_value":
				getResultTurn = rec.Turn
			}
		}
		if setTurn != 1 || getTurn != 2 || getResultTurn != 2 {
			t.Fatalf("case %s turns set=%d get=%d getResult=%d, want 1/2/2", result.CaseID, setTurn, getTurn, getResultTurn)
		}
	}
}

func TestWriteMCPConfig(t *testing.T) {
	dir := t.TempDir()
	url := "http://127.0.0.1:1234/mcp/sqlite"
	path, err := writeMCPConfig(dir, &config.Agent{MCP: &config.MCPInstall{Config: "cfg/mcp.json"}}, "sqlite", url)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "cfg", "mcp.json"); path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Servers map[string]struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatal(err)
	}
	server := doc.Servers["sqlite"]
	if server.Type != "http" || server.URL != url {
		t.Fatalf("config = %s", body)
	}
	if _, err := os.Stat(filepath.Join(dir, ".mcp.json")); !os.IsNotExist(err) {
		t.Fatalf("custom path should not also write .mcp.json")
	}
}

func assertMCPRecords(t *testing.T, records []session.Record) {
	t.Helper()
	var setCall, getResult bool
	for _, rec := range records {
		switch rec.Type {
		case session.TypeToolCall:
			if rec.Attrs["gen_ai.mcp.server"] != "mock" {
				continue
			}
			switch rec.Attrs["gen_ai.mcp.tool"] {
			case "set_value":
				if rec.Attrs["gen_ai.tool.name"] == "mcp:mock/set_value" && rec.Turn == 1 {
					setCall = true
				}
			case "get_value":
				if rec.Attrs["gen_ai.tool.name"] != "mcp:mock/get_value" || rec.Turn != 2 {
					t.Fatalf("get_value call = %+v", rec)
				}
			}
		case session.TypeToolResult:
			if rec.Attrs["gen_ai.tool.name"] != "mcp:mock/get_value" {
				continue
			}
			if rec.Status != "ok" || rec.Turn != 2 {
				t.Fatalf("get_value result = %+v", rec)
			}
			if got := textFromAttr(rec.Attrs["gen_ai.tool.call.result"]); !strings.Contains(got, "kept") {
				t.Fatalf("get_value result content = %q, attrs = %+v", got, rec.Attrs)
			}
			getResult = true
		}
	}
	if !setCall || !getResult {
		t.Fatalf("MCP records incomplete: setCall=%v getResult=%v", setCall, getResult)
	}
}

func hasTool(records []session.Record, name string) bool {
	for _, rec := range records {
		if rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.tool.name"] == name {
			return true
		}
	}
	return false
}

func textFromAttr(v any) string {
	m, _ := v.(map[string]any)
	content, _ := m["content"].([]any)
	var parts []string
	for _, raw := range content {
		block, _ := raw.(map[string]any)
		if text, ok := block["text"].(string); ok {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n")
}
