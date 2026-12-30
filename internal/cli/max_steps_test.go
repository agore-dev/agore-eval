package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/ui"
)

func TestEvalMaxStepsFlagOverridesBuiltinAgent(t *testing.T) {
	ui.Init(true)
	dir := t.TempDir()
	evalYAML := `
name: cli-max-steps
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
      - text: done
benchmark:
  cases:
    - id: c
      input: hi
  scorers:
    - ref: exact
      args: {value: done}
base: {agent: solver, model: mock}
`
	if err := os.WriteFile(filepath.Join(dir, "eval.yaml"), []byte(evalYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWD) }()

	cmd := NewRootCmd()
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"--out", "runs", "eval", "--quiet", "--max-steps", "2", "eval.yaml"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "runs"))
	if err != nil {
		t.Fatal(err)
	}
	var resultsPath string
	for _, e := range entries {
		if e.IsDir() {
			resultsPath = filepath.Join(dir, "runs", e.Name(), "results.jsonl")
			break
		}
	}
	if resultsPath == "" {
		t.Fatal("run directory not created")
	}
	raw, err := os.ReadFile(resultsPath)
	if err != nil {
		t.Fatal(err)
	}
	var results []core.Result
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var r core.Result
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		results = append(results, r)
	}
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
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
}
