package benchlock

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncLocalCheckAndApply(t *testing.T) {
	dir := t.TempDir()
	benchPath := filepath.Join(dir, "benchmark.yaml")
	body := "name: b\ncases:\n  - id: c\n    input: hi\nscorers:\n  - ref: exact\n    args: {value: hi}\n"
	if err := os.WriteFile(benchPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := SyncOptions{Path: benchPath, SourceDir: dir, Name: "b", Offline: true}
	rep, err := Sync(context.Background(), opts)
	if err != nil || rep.Clean {
		t.Fatalf("missing lock report = %+v err=%v", rep, err)
	}
	opts.Apply = true
	if rep, err = Sync(context.Background(), opts); err != nil || !rep.Applied {
		t.Fatalf("apply = %+v err=%v", rep, err)
	}
	opts.Apply = false
	if rep, err = Sync(context.Background(), opts); err != nil || !rep.Clean {
		t.Fatalf("clean report = %+v err=%v", rep, err)
	}
	if err := os.WriteFile(benchPath, []byte(body+"# drift\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rep, err = Sync(context.Background(), opts); err != nil || rep.Clean || len(rep.Changes) == 0 {
		t.Fatalf("drift report = %+v err=%v", rep, err)
	}
	if b, _ := os.ReadFile(benchPath); !strings.Contains(string(b), "# drift") {
		t.Fatal("sync modified benchmark YAML")
	}
}

func TestSyncLocksLocalDataPath(t *testing.T) {
	dir := t.TempDir()
	benchPath := filepath.Join(dir, "benchmark.yaml")
	dataPath := filepath.Join(dir, "data.jsonl")
	if err := os.WriteFile(benchPath, []byte("name: b\ndata:\n  path: ./data.jsonl\n  map: {input: hi}\nscorers: [{ref: exact, args: {value: hi}}]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataPath, []byte("{\"q\":\"one\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts := SyncOptions{Path: benchPath, SourceDir: dir, Name: "b", Offline: true,
		Data: &SyncData{Source: "file", Path: dataPath}}
	opts.Apply = true
	if rep, err := Sync(context.Background(), opts); err != nil || !rep.Applied {
		t.Fatalf("apply = %+v err=%v", rep, err)
	}
	lock, err := Load(Path(benchPath))
	if err != nil || lock == nil {
		t.Fatalf("lock = %+v err=%v", lock, err)
	}
	if _, ok := lock.Local["data.jsonl"]; !ok {
		t.Fatalf("lock missing local data file: %+v", lock.Local)
	}
	opts.Apply = false
	if rep, err := Sync(context.Background(), opts); err != nil || !rep.Clean {
		t.Fatalf("clean report = %+v err=%v", rep, err)
	}
	if err := os.WriteFile(dataPath, []byte("{\"q\":\"two\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rep, err := Sync(context.Background(), opts); err != nil || rep.Clean || len(rep.Changes) == 0 {
		t.Fatalf("data drift report = %+v err=%v", rep, err)
	}
}
