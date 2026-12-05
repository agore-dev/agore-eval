package syncbench

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/agore-dev/agore-eval/internal/benchlock"
	"github.com/agore-dev/agore-eval/internal/config"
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

func TestCheckAndApplyLocal(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b, version: "1.0.0"}
cases:
  - id: c
    turns:
      - input: hi
scorers:
  - ref: exact
    args: {value: hi}
`)
	local, err := benchlock.ScanLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := benchlock.Save(benchlock.Path(path), &benchlock.File{Schema: benchlock.Schema, Local: local}); err != nil {
		t.Fatal(err)
	}
	rep, err := Run(context.Background(), Options{Path: path, Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Clean {
		t.Fatalf("expected clean, got %+v", rep.Changes)
	}

	write(t, dir, "benchmark.yaml", `
apiVersion: agore-eval/v2
kind: Benchmark
metadata: {name: b, version: "1.0.0"}
cases:
  - id: c
    turns:
      - input: changed
scorers:
  - ref: exact
    args: {value: hi}
`)
	rep, err = Run(context.Background(), Options{Path: path, Offline: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Clean {
		t.Fatal("expected drift")
	}

	rep, err = Run(context.Background(), Options{Path: path, Version: "1.1.0", Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Applied {
		t.Fatal("expected apply")
	}
	bench, err := config.LoadBenchmarkFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bench.Metadata.Version != "1.1.0" {
		t.Fatalf("version = %q", bench.Metadata.Version)
	}
}
