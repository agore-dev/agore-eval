package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
)

func loadEvalPath(t *testing.T, path string) *config.Loaded {
	t.Helper()
	ld, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return ld
}

func TestReplaySkipsMCPReinstallsSkillAndRestoresCleanWorkspace(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\ndescription: test\n---\nV1 skill\n")
	write(t, dir, "fixture/a.txt", "remove me")
	write(t, dir, "mcp.yaml", fmt.Sprintf(`
command: [%q, "-test.run=TestMCPHelperProcess"]
env: {AGORE_EVAL_MCP_HELPER: "1", AGORE_EVAL_MCP_ROLE: stdio}
`, mcpHelperCommand(t)))
	evalPath := write(t, dir, "eval.yaml", `
name: replay-clean
agents:
  solver:
    driver: builtin
    tools: [shell]
    mcp: {config: .mcp.json}
    skills: {install: .skills}
    limits: {max_steps: 4}
models:
  mock:
    protocol: mock
    script:
      - tool: shell
        args: {command: "rm a.txt"}
      - text: done
skills:
  pdf: ./skills/pdf
mcps:
  memory: ./mcp.yaml
benchmark:
  cases:
    - id: clean
      input: clean workspace
      workspace: ./fixture
  scorers:
    - ref: contains
      args: {text: done}
base: {agent: solver, model: mock, skill: pdf, mcp: memory}
`)
	ld := loadEvalPath(t, evalPath)
	st := store.New(t.TempDir())
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st})
	if err != nil || len(results) != 1 || results[0].Status != core.StatusPassed {
		t.Fatalf("initial run = %+v err=%v", results, err)
	}
	first := results[0]
	// Make replay tempting to fail if side effects still run:
	// add a stale fixture file, a new skill file, and break the MCP server command.
	write(t, dir, "fixture/b.txt", "stale fixture file")
	write(t, dir, "skills/pdf/extra.txt", "new skill file")
	write(t, dir, "mcp.yaml", `command: ["/nonexistent/agore-eval-mcp-server"]`)
	ld2 := loadEvalPath(t, evalPath)
	replay := &Replay{RunDir: filepath.Join(st.Dir, first.RunID), Results: map[string]core.Result{}}
	replay.Results[ReplayKey(first.CaseID, first.Cell, first.Trial)] = first
	second := store.New(t.TempDir())
	_, replayed, err := Run(context.Background(), Options{Loaded: ld2, Store: second, Replay: replay, KeepWorkspace: true})
	if err != nil || len(replayed) != 1 || replayed[0].Status != core.StatusPassed || replayed[0].Final != "done" {
		t.Fatalf("replayed = %+v err=%v", replayed, err)
	}
	r := replayed[0]
	if r.SessionPath == "" || r.SessionPath == first.SessionPath {
		t.Fatalf("replayed session path = %q", r.SessionPath)
	}
	if _, err := session.Read(filepath.Join(second.RunDir(r.RunID), r.SessionPath)); err != nil {
		t.Fatalf("replayed session not materialized: %v", err)
	}
	var ws string
	for _, a := range r.Artifacts {
		if a.Kind == "workspace" {
			ws = a.Path
		}
	}
	if ws == "" {
		t.Fatal("missing kept workspace artifact")
	}
	if _, err := os.Stat(filepath.Join(ws, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("deleted fixture file leaked back into replay workspace: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws, "b.txt")); !os.IsNotExist(err) {
		t.Fatalf("current fixture file was copied into replay workspace: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws, ".skills", "pdf", "extra.txt")); !os.IsNotExist(err) {
		t.Fatalf("replay reinstalled skill over restored tree: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(ws, ".skills", "pdf", "SKILL.md")); err != nil || string(b) != "---\nname: pdf\ndescription: test\n---\nV1 skill\n" {
		t.Fatalf("restored skill = %q err=%v", b, err)
	}
}
