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
