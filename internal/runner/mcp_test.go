package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
)

func TestMCPHelperProcess(t *testing.T) {
	if !runnerMcptestRequested() {
		return
	}
	runnerMcptestMain()
}

func mcpHelperCommand(t *testing.T) string {
	t.Helper()
	binary, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	return binary
}

func TestRunBuiltinMCPStdio(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mcp.yaml", fmt.Sprintf(`
command: [%q, "-test.run=TestMCPHelperProcess"]
env: {AGORE_EVAL_MCP_HELPER: "1", AGORE_EVAL_MCP_ROLE: stdio}
`, mcpHelperCommand(t)))
	ld := loadEval(t, dir, `
name: builtin-mcp
agents:
  solver:
    driver: builtin
    tools: [none]
    mcp: {config: .mcp.json}
    limits: {max_steps: 6}
models:
  mock:
    protocol: mock
    script:
      - tool: set_value
        args: {value: kept}
      - text: stored
      - tool: get_value
        args: {}
      - text: "value=kept"
mcps:
  memory: ./mcp.yaml
benchmark:
  cases:
    - id: keep-state
      turns:
        - input: store the value
        - input: read the value
  scorers:
    - ref: contains
      args: {text: "value=kept"}
base: {agent: solver, model: mock, mcp: memory}
`)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v err=%v", results, err)
	}
	records := resultRecords(t, st, results[0])
	var setTurn, getTurn, callCount int
	for _, rec := range records {
		if rec.Type != session.TypeToolCall {
			continue
		}
		name := fmt.Sprint(rec.Attrs["gen_ai.tool.name"])
		if name == "set_value" || name == "get_value" {
			t.Fatalf("raw MCP tool duplicated: %+v", rec)
		}
		if name == "mcp:memory/set_value" {
			callCount++
			setTurn = rec.Turn
		}
		if name == "mcp:memory/get_value" {
			callCount++
			getTurn = rec.Turn
		}
	}
	if callCount != 2 || setTurn != 1 || getTurn != 2 {
		t.Fatalf("MCP calls=%d turns set=%d get=%d", callCount, setTurn, getTurn)
	}
}

// B8 + CLI integration: ToolNames initializes the backend, then the CLI's own
// initialize through the gateway is answered from the cache.
func TestRunCLIMCPDuplicateInitialize(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "mcp.yaml", fmt.Sprintf(`
command: [%q, "-test.run=TestMCPHelperProcess"]
env: {AGORE_EVAL_MCP_HELPER: "1", AGORE_EVAL_MCP_ROLE: stdio}
`, mcpHelperCommand(t)))
	ld := loadEval(t, dir, fmt.Sprintf(`
name: cli-mcp
agents:
  cli:
    driver: cli
    command: [%q, "-test.run=TestMCPHelperProcess"]
    env:
      AGORE_EVAL_MCP_HELPER: "1"
      AGORE_EVAL_MCP_ROLE: client
      AGORE_EVAL_MCP_CLIENT_TURN: "{{ .Turn }}"
    limits: {timeout_s: 60}
models:
  mock:
    protocol: mock
    script: [{text: done}]
mcps:
  memory: ./mcp.yaml
benchmark:
  cases:
    - id: keep-state
      turns:
        - input: store the value
        - input: read the value
  scorers:
    - ref: contains
      args: {text: kept-across-turns}
base: {agent: cli, model: mock, mcp: memory}
`, mcpHelperCommand(t)))
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("results = %+v err=%v", results, err)
	}
	if !strings.Contains(results[0].Final, "kept-across-turns") {
		t.Fatalf("final = %q", results[0].Final)
	}
	var canonical int
	for _, rec := range resultRecords(t, st, results[0]) {
		if rec.Type == session.TypeToolCall && strings.HasPrefix(fmt.Sprint(rec.Attrs["gen_ai.tool.name"]), "mcp:memory/") {
			canonical++
		}
	}
	if canonical != 2 {
		t.Fatalf("canonical MCP calls = %d, want 2", canonical)
	}
}
