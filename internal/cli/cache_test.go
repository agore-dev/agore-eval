package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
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

func backdateCLICacheEntry(t *testing.T, path string, ts time.Time) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	doc["created_at"] = ts.UTC().Format(time.RFC3339Nano)
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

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

func writeEvalBody(t *testing.T, dir, extraTop, scorer string) string {
	t.Helper()
	path := filepath.Join(dir, "eval.yaml")
	if scorer == "" {
		scorer = `    - ref: contains
      args: {text: done}`
	}
	body := fmt.Sprintf(`
name: cli-cache
%s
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
  scorers:
%s
base: {agent: solver, model: mock}
`, extraTop, scorer)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeEvalFile(t *testing.T, dir string) string {
	t.Helper()
	return writeEvalBody(t, dir, "", "")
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

func runEval(t *testing.T, outDir string, flags []string, evalPath string) string {
	t.Helper()
	args := append([]string{"--out", outDir, "eval", "--quiet"}, flags...)
	args = append(args, evalPath)
	text, err := runCLI(t, args...)
	if err != nil {
		t.Fatalf("eval %v: %v", flags, err)
	}
	return text
}

func TestEvalCLICacheModesAndReportOutput(t *testing.T) {
	evalPath := writeEvalFile(t, t.TempDir())
	cacheDir := filepath.Join(t.TempDir(), "cache")
	t.Setenv("AGORE_EVAL_CACHE_DIR", cacheDir)
	t.Setenv("AGORE_EVAL_CACHE_TTL", "")
	t.Setenv("AGORE_EVAL_CACHE_SALT", "")
	out1 := filepath.Join(t.TempDir(), "out1")
	text := runEval(t, out1, nil, evalPath)
	if !strings.Contains(text, "Cache:") {
		t.Fatalf("terminal output missing cache line:\n%s", text)
	}
	first := latestResult(t, out1)
	summaryPath := filepath.Join(out1, first.RunID, "summary.json")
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
	md, err := os.ReadFile(filepath.Join(out1, first.RunID, "report.md"))
	if err != nil || !strings.Contains(string(md), "Cache: 0/1 rollouts hit") {
		t.Fatalf("report.md missing cache info: %v\n%s", err, md)
	}
	// Default --cache=on and explicit on both hit read-write entries.
	for _, flags := range [][]string{{"--cache", "on"}, {"--cache", "read"}} {
		out := filepath.Join(t.TempDir(), "hit")
		runEval(t, out, flags, evalPath)
		if r := latestResult(t, out); r.Cache == nil || !r.Cache.RolloutHit {
			t.Fatalf("%v did not hit: %+v", flags, r.Cache)
		}
	}
	// refresh bypasses existing entries and writes fresh ones.
	outRefresh := filepath.Join(t.TempDir(), "refresh")
	runEval(t, outRefresh, []string{"--cache", "refresh"}, evalPath)
	if r := latestResult(t, outRefresh); r.Cache == nil || r.Cache.RolloutHit {
		t.Fatalf("refresh mode hit cache: %+v", r.Cache)
	}
	outAfterRefresh := filepath.Join(t.TempDir(), "after-refresh")
	runEval(t, outAfterRefresh, []string{"--cache", "read"}, evalPath)
	if r := latestResult(t, outAfterRefresh); r.Cache == nil || !r.Cache.RolloutHit {
		t.Fatalf("read after refresh did not hit: %+v", r.Cache)
	}
	// --cache=off, --no-cache, and --no-cache overriding --cache=refresh never read or write.
	offDir := filepath.Join(t.TempDir(), "offcache")
	t.Setenv("AGORE_EVAL_CACHE_DIR", offDir)
	for _, flags := range [][]string{{"--cache", "off"}, {"--no-cache"}, {"--cache", "refresh", "--no-cache"}} {
		out := filepath.Join(t.TempDir(), "off")
		runEval(t, out, flags, evalPath)
		if r := latestResult(t, out); r.Cache != nil && r.Cache.RolloutHit {
			t.Fatalf("%v hit cache", flags)
		}
	}
	if stats, _ := cache.NewLocalStore("").Stats(); stats.Rollouts != 0 {
		t.Fatalf("off mode wrote cache: %+v", stats)
	}
	// read mode on a fresh directory never writes.
	readDir := filepath.Join(t.TempDir(), "readcache")
	t.Setenv("AGORE_EVAL_CACHE_DIR", readDir)
	outRead := filepath.Join(t.TempDir(), "read")
	runEval(t, outRead, []string{"--cache", "read"}, evalPath)
	if r := latestResult(t, outRead); r.Cache != nil && r.Cache.RolloutHit {
		t.Fatalf("read mode hit empty cache: %+v", r.Cache)
	}
	if stats, _ := cache.NewLocalStore("").Stats(); stats.Rollouts != 0 {
		t.Fatalf("read mode wrote cache: %+v", stats)
	}
	// Invalid mode reports all valid values.
	badOut, err := runCLI(t, "--out", filepath.Join(t.TempDir(), "bad"), "eval", "--quiet", "--cache", "bogus", evalPath)
	if err == nil {
		t.Fatalf("invalid --cache accepted: %s", badOut)
	}
	for _, want := range []string{"on", "off", "read", "refresh", "rollout"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("invalid --cache error %q missing %q", err.Error(), want)
		}
	}
}

func TestEvalCLICacheRolloutModeRescoring(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "calls.txt")
	script := filepath.Join(dir, "grader", "grade.sh")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte(`#!/bin/sh
echo run >> "$1"
cat >/dev/null
printf '%s\n' '{"value":1,"label":"pass","rationale":"ok"}'
`), 0o755); err != nil {
		t.Fatal(err)
	}
	scorer := fmt.Sprintf(`    - ref: command
      args: {command: ["./grader/grade.sh", %q]}`, marker)
	evalPath := writeEvalBody(t, dir, "", scorer)
	cacheDir := filepath.Join(t.TempDir(), "cache")
	t.Setenv("AGORE_EVAL_CACHE_DIR", cacheDir)
	// First run stores rollout and score.
	runEval(t, filepath.Join(t.TempDir(), "one"), nil, evalPath)
	if got := cacheCallLines(marker); got != 1 {
		t.Fatalf("initial command calls = %d", got)
	}
	// rollout mode reuses rollout trajectory but skips score reads and rewrites score cache.
	out2 := filepath.Join(t.TempDir(), "two")
	runEval(t, out2, []string{"--cache", "rollout"}, evalPath)
	r2 := latestResult(t, out2)
	if r2.Cache == nil || !r2.Cache.RolloutHit || r2.Cache.ScoredCached {
		t.Fatalf("rollout mode cache = %+v", r2.Cache)
	}
	if got := cacheCallLines(marker); got != 2 {
		t.Fatalf("rollout mode should rescore, calls = %d", got)
	}
	// read mode now hits both the rollout and the score written by rollout mode.
	out3 := filepath.Join(t.TempDir(), "three")
	runEval(t, out3, []string{"--cache", "read"}, evalPath)
	r3 := latestResult(t, out3)
	if r3.Cache == nil || !r3.Cache.RolloutHit || !r3.Cache.ScoredCached {
		t.Fatalf("read after rollout mode cache = %+v", r3.Cache)
	}
	if got := cacheCallLines(marker); got != 2 {
		t.Fatalf("read mode rescored, calls = %d", got)
	}
}

func cacheCallLines(path string) int {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	text := strings.TrimSpace(string(b))
	if text == "" {
		return 0
	}
	return len(strings.Split(text, "\n"))
}

func TestEvalYAMLCacheConfigAndEnvPrecedence(t *testing.T) {
	dir := t.TempDir()
	evalPath := writeEvalBody(t, dir, "cache:\n  ttl: 14d\n  salt: yaml-salt\n", "")
	cacheDir := filepath.Join(t.TempDir(), "cache")
	t.Setenv("AGORE_EVAL_CACHE_DIR", cacheDir)
	t.Setenv("AGORE_EVAL_CACHE_TTL", "")
	t.Setenv("AGORE_EVAL_CACHE_SALT", "")
	out1 := filepath.Join(t.TempDir(), "one")
	runEval(t, out1, nil, evalPath)
	key := latestResult(t, out1).Cache.RolloutKey
	if key == "" {
		t.Fatal("missing rollout key")
	}
	// Adjusting cache.ttl keeps rollout/score cache keys intact and still hits.
	evalPath = writeEvalBody(t, dir, "cache:\n  ttl: 7d\n  salt: yaml-salt\n", "")
	out2 := filepath.Join(t.TempDir(), "two")
	runEval(t, out2, []string{"--cache", "read"}, evalPath)
	if r := latestResult(t, out2); r.Cache == nil || !r.Cache.RolloutHit || r.Cache.RolloutKey != key {
		t.Fatalf("ttl change broke cache key/hit: %+v", r.Cache)
	}
	// Changing yaml salt changes the rollout key and misses.
	evalPath = writeEvalBody(t, dir, "cache:\n  ttl: 7d\n  salt: yaml-salt-2\n", "")
	out3 := filepath.Join(t.TempDir(), "three")
	runEval(t, out3, []string{"--cache", "on"}, evalPath)
	if r := latestResult(t, out3); r.Cache.RolloutKey == key {
		t.Fatal("yaml salt change did not change rollout key")
	}
	// Environment salt overrides yaml salt.
	t.Setenv("AGORE_EVAL_CACHE_SALT", "env-salt")
	envDir := filepath.Join(t.TempDir(), "envcache")
	t.Setenv("AGORE_EVAL_CACHE_DIR", envDir)
	evalA := writeEvalBody(t, dir, "cache:\n  salt: yaml-a\n", "")
	outA := filepath.Join(t.TempDir(), "envA")
	runEval(t, outA, nil, evalA)
	outB := filepath.Join(t.TempDir(), "envB")
	runEval(t, outB, nil, evalA)
	if r := latestResult(t, outB); r.Cache == nil || !r.Cache.RolloutHit {
		t.Fatalf("env salt run did not hit: %+v", r.Cache)
	}
	evalB := writeEvalBody(t, dir, "cache:\n  salt: yaml-b\n", "")
	outC := filepath.Join(t.TempDir(), "envC")
	runEval(t, outC, nil, evalB)
	if r := latestResult(t, outC); r.Cache == nil || !r.Cache.RolloutHit {
		t.Fatalf("env salt should override yaml salt and hit: %+v", r.Cache)
	}
	// Environment TTL overrides yaml TTL.
	ttlDir := filepath.Join(t.TempDir(), "ttlcache")
	t.Setenv("AGORE_EVAL_CACHE_DIR", ttlDir)
	t.Setenv("AGORE_EVAL_CACHE_SALT", "")
	t.Setenv("AGORE_EVAL_CACHE_TTL", "")
	evalTTL := writeEvalBody(t, dir, "cache:\n  ttl: 1h\n", "")
	outTTL := filepath.Join(t.TempDir(), "ttl")
	runEval(t, outTTL, nil, evalTTL)
	ttlKey := latestResult(t, outTTL).Cache.RolloutKey
	entryPath := filepath.Join(ttlDir, "rollouts", ttlKey[:2], ttlKey+".json")
	old := time.Now().Add(-48 * time.Hour)
	backdateCLICacheEntry(t, entryPath, old)
	// eval.yaml cache.ttl=1h ignores the 48h-old entry.
	outYAMLTTL := filepath.Join(t.TempDir(), "yamlttl")
	runEval(t, outYAMLTTL, []string{"--cache", "read"}, evalTTL)
	if r := latestResult(t, outYAMLTTL); r.Cache != nil && r.Cache.RolloutHit {
		t.Fatalf("eval.yaml ttl did not expire entry: %+v", r.Cache)
	}
	backdateCLICacheEntry(t, entryPath, old)
	t.Setenv("AGORE_EVAL_CACHE_TTL", "72h")
	outEnvTTL := filepath.Join(t.TempDir(), "envttl")
	runEval(t, outEnvTTL, []string{"--cache", "read"}, evalTTL)
	if r := latestResult(t, outEnvTTL); r.Cache == nil || !r.Cache.RolloutHit {
		t.Fatalf("env ttl override did not hit: %+v", r.Cache)
	}
	backdateCLICacheEntry(t, entryPath, old)
	t.Setenv("AGORE_EVAL_CACHE_TTL", "1h")
	outExpired := filepath.Join(t.TempDir(), "expired")
	runEval(t, outExpired, []string{"--cache", "read"}, evalTTL)
	if r := latestResult(t, outExpired); r.Cache != nil && r.Cache.RolloutHit {
		t.Fatalf("expired ttl entry hit: %+v", r.Cache)
	}
}

func TestCacheSubcommandsStatsPruneClear(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "cache")
	t.Setenv("AGORE_EVAL_CACHE_DIR", cacheDir)
	evalPath := writeEvalFile(t, t.TempDir())
	out := filepath.Join(t.TempDir(), "out")
	runEval(t, out, nil, evalPath)
	text, err := runCLI(t, "cache", "stats", "--json")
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
	if stats.Dir != cacheDir || stats.Rollouts != 1 || stats.Objects == 0 {
		t.Fatalf("stats = %+v", stats)
	}
	// Add an unreferenced object and verify prune dry-run and GC.
	storeLocal := cache.NewLocalStore("")
	orphanHash, err := storeLocal.PutBlob([]byte("orphan"))
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := storeLocal.BlobPath(orphanHash); ok {
		old := time.Now().Add(-10 * time.Minute)
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	text, err = runCLI(t, "cache", "prune", "--max-size", "2GB", "--max-age", "30d", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "dry-run") || !strings.Contains(text, "objects=1") {
		t.Fatalf("prune dry-run output = %q", text)
	}
	if stats, _ := storeLocal.Stats(); stats.OrphanObjects != 1 {
		t.Fatalf("dry-run removed orphan: %+v", stats)
	}
	text, err = runCLI(t, "cache", "prune", "--max-size", "2GB", "--max-age", "30d")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "pruned") || !strings.Contains(text, "objects=1") {
		t.Fatalf("prune output = %q", text)
	}
	if stats, _ := storeLocal.Stats(); stats.OrphanObjects != 0 || stats.Rollouts != 1 {
		t.Fatalf("after prune stats = %+v", stats)
	}
	if _, err := runCLI(t, "cache", "clear"); err != nil {
		t.Fatal(err)
	}
	if stats, _ := storeLocal.Stats(); stats.TotalBytes != 0 || stats.Objects != 0 || stats.Rollouts != 0 || stats.Scores != 0 {
		t.Fatalf("all clear stats = %+v", stats)
	}
	// Removed options are rejected.
	if _, err := runCLI(t, "cache", "stats", "--cache-dir", cacheDir); err == nil {
		t.Fatal("cache stats should reject --cache-dir")
	}
	if _, err := runCLI(t, "cache", "clear", "--scope", "all"); err == nil {
		t.Fatal("cache clear should reject --scope")
	}
}
