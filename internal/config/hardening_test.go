package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/benchlock"
)

func TestVerifyLocalLockDetectsExtraGraderFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "benchmark.yaml", `
name: b
cases:
  - id: c
    input: hi
scorers:
  - ref: exact
    args: {value: hi}
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
name: extra-lock
models:
  mock:
    protocol: mock
    script: [{text: hi}]
benchmark: ./benchmark.yaml
base: {model: mock}
`)
	local, err := benchlock.ScanLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := benchlock.Save(benchlock.Path(filepath.Join(dir, "benchmark.yaml")), &benchlock.File{Schema: benchlock.Schema, Local: local}); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(evalPath); err != nil {
		t.Fatalf("clean lock rejected: %v", err)
	}
	writeFile(t, dir, "grader/extra.sh", "#!/bin/sh\necho extra\n")
	if _, err := Load(evalPath); err == nil || !strings.Contains(err.Error(), "extra: grader/extra.sh") {
		t.Fatalf("extra grader file not rejected: %v", err)
	}
}

func TestVerifyLocalLockTracksLocalDataPath(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "data.jsonl", "{\"q\":\"a\"}\n")
	writeFile(t, dir, "benchmark.yaml", `
name: data-lock
data:
  path: ./data.jsonl
  map: {input: "{{ .Row.q }}"}
scorers: [{ref: exact, args: {value: a}}]
`)
	evalPath := writeFile(t, dir, "eval.yaml", `
name: data-lock-eval
models: {mock: {protocol: mock, script: [{text: a}]}}
benchmark: ./benchmark.yaml
base: {model: mock}
`)
	bench, err := LoadBenchmarkFile(filepath.Join(dir, "benchmark.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	local, err := benchlock.ScanLocal(bench.SourceDir, bench.Data.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := local["data.jsonl"]; !ok {
		t.Fatalf("local data file not scanned: %+v", local)
	}
	if err := benchlock.Save(bench.LockPath, &benchlock.File{Schema: benchlock.Schema, Local: local}); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(evalPath); err != nil {
		t.Fatalf("clean data lock rejected: %v", err)
	}
	writeFile(t, dir, "data.jsonl", "{\"q\":\"changed\"}\n")
	if _, err := Load(evalPath); err == nil || !strings.Contains(err.Error(), "modified: data.jsonl") {
		t.Fatalf("data file drift not rejected: %v", err)
	}
}
