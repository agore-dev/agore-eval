package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/cache"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/store"
	"github.com/agore-dev/agore-eval/internal/ui"
)

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	ui.Init(true)
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func writeEvalFile(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "eval.yaml")
	body := `
name: cli-cache
agents:
  solver:
    driver: builtin
    tools: [none]
    limits: {max_steps: 3}
models:
  mock:
    protocol: mock
    script: [{text: done}]
benchmark:
  cases: [{id: c1, input: solve}]
  scorers: [{ref: contains, args: {text: done}}]
base: {agent: solver, model: mock}
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func latestResult(t *testing.T, outDir string) core.Result {
	t.Helper()
	st := store.New(outDir)
	run, err := st.Load("latest")
	if err != nil {
		t.Fatal(err)
	}
	results, err := st.Results(run)
	if err != nil || len(results) == 0 {
		t.Fatalf("results = %+v err=%v", results, err)
	}
	return results[0]
}

func TestEvalCLICacheFlagsAndReportOutput(t *testing.T) {
	evalPath := writeEvalFile(t, t.TempDir())
	cacheDir := filepath.Join(t.TempDir(), "cache")
	out1 := filepath.Join(t.TempDir(), "out1")
	text, err := runCLI(t, "--out", out1, "eval", "--quiet", "--cache-dir", cacheDir, "--cache-mode", "read-write", evalPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Cache:") {
		t.Fatalf("terminal output missing cache line:\n%s", text)
	}
	summaryPath := filepath.Join(out1, latestResult(t, out1).RunID, "summary.json")
	b, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	var summary report.Summary
	if err := json.Unmarshal(b, &summary); err != nil {
		t.Fatal(err)
	}
	if summary.Total.Cache.RolloutsTotal != 1 || summary.Total.Cache.RolloutsHit != 0 {
		t.Fatalf("summary cache = %+v", summary.Total.Cache)
	}
	md, err := os.ReadFile(filepath.Join(out1, latestResult(t, out1).RunID, "report.md"))
	if err != nil || !strings.Contains(string(md), "Cache: 0/1 rollouts hit") {
		t.Fatalf("report.md missing cache info: %v\n%s", err, md)
	}
	out2 := filepath.Join(t.TempDir(), "out2")
	if _, err := runCLI(t, "--out", out2, "eval", "--quiet", "--cache-dir", cacheDir, "--cache-mode", "read", evalPath); err != nil {
		t.Fatal(err)
	}
	if r := latestResult(t, out2); r.Cache == nil || !r.Cache.RolloutHit {
		t.Fatalf("read mode did not hit: %+v", r.Cache)
	}
	// refresh bypasses existing entries.
	out3 := filepath.Join(t.TempDir(), "out3")
	if _, err := runCLI(t, "--out", out3, "eval", "--quiet", "--cache-dir", cacheDir, "--cache-mode", "refresh", evalPath); err != nil {
		t.Fatal(err)
	}
	if r := latestResult(t, out3); r.Cache == nil || r.Cache.RolloutHit {
		t.Fatalf("refresh mode hit cache: %+v", r.Cache)
	}
	// --no-cache and --cache-mode off never read or write.
	offDir := filepath.Join(t.TempDir(), "offcache")
	for _, flags := range [][]string{{"--no-cache"}, {"--cache-mode", "off"}} {
		out := filepath.Join(t.TempDir(), "off")
		args := append([]string{"--out", out, "eval", "--quiet", "--cache-dir", offDir}, flags...)
		args = append(args, evalPath)
		if _, err := runCLI(t, args...); err != nil {
			t.Fatal(err)
		}
		if r := latestResult(t, out); r.Cache != nil && r.Cache.RolloutHit {
			t.Fatalf("%v hit cache", flags)
		}
	}
	if stats, _ := cache.NewLocalStore(offDir).Stats(); stats.Rollouts != 0 {
		t.Fatalf("off mode wrote cache: %+v", stats)
	}
	// Salt changes keys and misses.
	saltDir := filepath.Join(t.TempDir(), "saltcache")
	for i, salt := range []string{"a", "b"} {
		out := filepath.Join(t.TempDir(), "salt")
		if _, err := runCLI(t, "--out", out, "eval", "--quiet", "--cache-dir", saltDir, "--cache-salt", salt, evalPath); err != nil {
			t.Fatal(err)
		}
		if r := latestResult(t, out); r.Cache == nil || r.Cache.RolloutHit {
			t.Fatalf("salt %d unexpectedly hit: %+v", i, r.Cache)
		}
	}
	// TTL ignores old entries.
	ttlDir := filepath.Join(t.TempDir(), "ttlcache")
	outTTL := filepath.Join(t.TempDir(), "ttl1")
	if _, err := runCLI(t, "--out", outTTL, "eval", "--quiet", "--cache-dir", ttlDir, evalPath); err != nil {
		t.Fatal(err)
	}
	key := latestResult(t, outTTL).Cache.RolloutKey
	entryPath := filepath.Join(ttlDir, "rollouts", key[:2], key+".json")
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(entryPath, old, old); err != nil {
		t.Fatal(err)
	}
	outExpired := filepath.Join(t.TempDir(), "expired")
	if _, err := runCLI(t, "--out", outExpired, "eval", "--quiet", "--cache-dir", ttlDir, "--cache-mode", "read", "--cache-ttl", "24h", evalPath); err != nil {
		t.Fatal(err)
	}
	if r := latestResult(t, outExpired); r.Cache != nil && r.Cache.RolloutHit {
		t.Fatalf("ttl expired entry hit: %+v", r.Cache)
	}
}

func TestCacheSubcommandsStatsPruneClear(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache")
	evalPath := writeEvalFile(t, t.TempDir())
	out := filepath.Join(t.TempDir(), "out")
	if _, err := runCLI(t, "--out", out, "eval", "--quiet", "--cache-dir", cacheDir, evalPath); err != nil {
		t.Fatal(err)
	}
	text, err := runCLI(t, "cache", "stats", "--cache-dir", cacheDir, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var stats struct {
		Dir string `json:"dir"`
		cache.Stats
	}
	if err := json.Unmarshal([]byte(text), &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Rollouts != 1 || stats.Objects == 0 {
		t.Fatalf("stats = %+v", stats)
	}
	// Add an unreferenced object and verify prune dry-run and GC.
	storeLocal := cache.NewLocalStore(cacheDir)
	if _, err := storeLocal.PutBlob([]byte("orphan")); err != nil {
		t.Fatal(err)
	}
	text, err = runCLI(t, "cache", "prune", "--cache-dir", cacheDir, "--max-size", "2GB", "--max-age", "30d", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "dry-run") || !strings.Contains(text, "objects=1") {
		t.Fatalf("prune dry-run output = %q", text)
	}
	if stats, _ := storeLocal.Stats(); stats.OrphanObjects != 1 {
		t.Fatalf("dry-run removed orphan: %+v", stats)
	}
	text, err = runCLI(t, "cache", "prune", "--cache-dir", cacheDir, "--max-size", "2GB", "--max-age", "30d")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "pruned") || !strings.Contains(text, "objects=1") {
		t.Fatalf("prune output = %q", text)
	}
	if stats, _ := storeLocal.Stats(); stats.OrphanObjects != 0 || stats.Rollouts != 1 {
		t.Fatalf("after prune stats = %+v", stats)
	}
	// Clear rollout keeps score scope (and GCs orphaned blobs).
	if _, err := runCLI(t, "cache", "clear", "--cache-dir", cacheDir, "--scope", "rollout"); err != nil {
		t.Fatal(err)
	}
	if stats, _ := storeLocal.Stats(); stats.Rollouts != 0 {
		t.Fatalf("rollout clear stats = %+v", stats)
	}
	if _, err := runCLI(t, "cache", "clear", "--cache-dir", cacheDir, "--scope", "all"); err != nil {
		t.Fatal(err)
	}
	if stats, _ := storeLocal.Stats(); stats.TotalBytes != 0 || stats.Objects != 0 {
		t.Fatalf("all clear stats = %+v", stats)
	}
	if _, err := runCLI(t, "cache", "clear", "--cache-dir", cacheDir, "--scope", "bogus"); err == nil {
		t.Fatal("invalid clear scope should fail")
	}
}
