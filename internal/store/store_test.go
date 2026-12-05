package store

import (
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
)

func TestStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	st := New(dir)
	run := &core.Run{
		ID:         "run_1",
		Evaluation: "eval",
		StartedAt:  time.Now().UTC(),
		Cells:      []core.Cell{{Agent: "a", Benchmark: "b"}},
		Trials:     1,
	}
	if err := st.Create(run); err != nil {
		t.Fatal(err)
	}
	r := &core.Result{ID: "r1", RunID: run.ID, CaseID: "c", Status: core.StatusPassed}
	if err := st.Append(run, r); err != nil {
		t.Fatal(err)
	}
	finished := time.Now().UTC()
	run.FinishedAt = &finished
	if err := st.Finish(run); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.Load("run_1")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != run.ID || loaded.FinishedAt == nil {
		t.Fatalf("loaded = %+v", loaded)
	}
	results, err := st.Results(loaded)
	if err != nil || len(results) != 1 || results[0].ID != "r1" {
		t.Fatalf("results = %+v, err = %v", results, err)
	}
	list, err := st.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	path, err := st.Resolve("latest")
	if err != nil {
		t.Fatal(err)
	}
	if path != st.RunDir("run_1") {
		t.Fatalf("path = %q", path)
	}
	if _, err := st.Resolve("missing"); err == nil {
		t.Fatal("expected missing run error")
	}
}

func TestWriteFile(t *testing.T) {
	st := New(t.TempDir())
	run := &core.Run{ID: "run_2", StartedAt: time.Now().UTC()}
	if err := st.Create(run); err != nil {
		t.Fatal(err)
	}
	path, err := st.WriteFile(run, "report.md", []byte("# hi\n"))
	if err != nil {
		t.Fatal(err)
	}
	if path == "" {
		t.Fatal("empty path")
	}
}
