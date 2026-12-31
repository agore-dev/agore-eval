package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/cache"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
)

func backdateRolloutEntry(t *testing.T, path string, ts time.Time) {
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

func runWithCache(t *testing.T, ldPath string, cacheDir string, mode cache.Mode, trials int, catalog *models.Catalog) ([]core.Result, *store.Store, string) {
	t.Helper()
	ld, err := config.Load(ldPath)
	if err != nil {
		t.Fatal(err)
	}
	st := store.New(t.TempDir())
	c, err := cache.Open(cache.Options{Dir: cacheDir, Mode: mode, Scope: cache.ScopeAll})
	if err != nil {
		t.Fatal(err)
	}
	_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st, Catalog: catalog, Cache: c, Trials: trials})
	if err != nil {
		t.Fatal(err)
	}
	return results, st, ld.Hash
}

func resultBySkill(results []core.Result, skill string) *core.Result {
	for i := range results {
		if results[i].Cell.Skill == skill {
			return &results[i]
		}
	}
	return nil
}

func TestRolloutCacheHitPreservesUsageAndMaterializesSession(t *testing.T) {
	dir := t.TempDir()
	evalPath := write(t, dir, "eval.yaml", `
name: cache-usage
agents:
  solver:
    driver: builtin
    tools: [list_dir]
    limits: {max_steps: 5}
models:
  mock:
    protocol: mock
    cost: {input: 1000000, output: 1000000}
    script:
      - tool: list_dir
        args: {path: "."}
      - text: done
benchmark:
  cases:
    - id: c1
      input: hello
  scorers:
    - ref: contains
      args: {text: done}
base: {agent: solver, model: mock}
`)
	cacheDir := filepath.Join(t.TempDir(), "cache")
	first, firstStore, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if len(first) != 1 || first[0].Status != core.StatusPassed {
		t.Fatalf("first = %+v", first)
	}
	if first[0].Cache == nil || first[0].Cache.RolloutHit || first[0].Cache.RolloutKey == "" {
		t.Fatalf("first cache info = %+v", first[0].Cache)
	}
	if first[0].Usage.InputTokens == 0 || first[0].Usage.Steps != 2 || first[0].Usage.CostUSD <= 0 {
		t.Fatalf("first usage = %+v", first[0].Usage)
	}
	second, secondStore, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if len(second) != 1 || second[0].Status != core.StatusPassed {
		t.Fatalf("second = %+v", second)
	}
	info := second[0].Cache
	if info == nil || !info.RolloutHit || info.RolloutKey != first[0].Cache.RolloutKey {
		t.Fatalf("second cache info = %+v", info)
	}
	if info.SavedCostUSD != first[0].Usage.CostUSD || info.SavedLatencyMS != first[0].Usage.LatencyMS {
		t.Fatalf("saved = %+v, usage = %+v", info, first[0].Usage)
	}
	if second[0].Usage != first[0].Usage {
		t.Fatalf("cached usage = %+v, want %+v", second[0].Usage, first[0].Usage)
	}
	if second[0].Final != first[0].Final || second[0].SessionID == first[0].SessionID {
		t.Fatalf("cached result = %+v", second[0])
	}
	sessPath := filepath.Join(secondStore.RunDir(second[0].RunID), second[0].SessionPath)
	sess, err := session.Read(sessPath)
	if err != nil {
		t.Fatal(err)
	}
	if sess.Manifest.SessionID != second[0].SessionID {
		t.Fatalf("session manifest id = %q result id = %q", sess.Manifest.SessionID, second[0].SessionID)
	}
	records, err := sess.Records()
	if err != nil || len(records) == 0 {
		t.Fatalf("records = %d err=%v", len(records), err)
	}
	var calls int
	for _, rec := range records {
		if rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.tool.name"] == "list_dir" {
			calls++
		}
	}
	if calls != 1 {
		t.Fatalf("materialized tool calls = %d", calls)
	}
	// The first run directory remains untouched and self-contained.
	if _, err := session.Read(filepath.Join(firstStore.RunDir(first[0].RunID), first[0].SessionPath)); err != nil {
		t.Fatal(err)
	}
}

func TestSkillCacheInvalidationAndMetadataFiltering(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\ndescription: v1\n---\nV1 instructions\n")
	marker := filepath.Join(t.TempDir(), "calls.txt")
	write(t, dir, "grader/grade.sh", `#!/bin/sh
echo run >> "$1"
cat >/dev/null
printf '%s\n' '{"value":1,"label":"pass","rationale":"ok"}'
`)
	if err := os.Chmod(filepath.Join(dir, "grader", "grade.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	evalPath := write(t, dir, "eval.yaml", fmt.Sprintf(`
name: skill-cache
agents:
  solver:
    driver: builtin
    tools: [none]
    skills: {install: .skills}
    limits: {max_steps: 3}
models:
  mock:
    protocol: mock
    script:
      - text: done
skills:
  pdf: ./skills/pdf
benchmark:
  cases:
    - id: c1
      input: solve
  scorers:
    - ref: command
      args: {command: ["./grader/grade.sh", %q]}
base: {agent: solver, model: mock}
matrix:
  skill: [none, pdf]
`, marker))
	cacheDir := filepath.Join(t.TempDir(), "cache")
	results, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if len(results) != 2 {
		t.Fatalf("results = %d", len(results))
	}
	for _, r := range results {
		if r.Status != core.StatusPassed || r.Cache == nil || r.Cache.RolloutHit || r.Cache.ScoredCached {
			t.Fatalf("first result cache = %+v", r)
		}
	}
	if lines, _ := os.ReadFile(marker); len(strings.Split(strings.TrimSpace(string(lines)), "\n")) != 2 {
		t.Fatalf("initial command calls = %q", lines)
	}
	// Second run hits both rollout and score caches for both cells.
	results, _, _ = runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	for _, r := range results {
		if !r.Cache.RolloutHit || !r.Cache.ScoredCached {
			t.Fatalf("second run should hit rollout+score: %+v", r.Cache)
		}
	}
	if b, _ := os.ReadFile(marker); len(strings.Split(strings.TrimSpace(string(b)), "\n")) != 2 {
		t.Fatalf("second run executed command: %q", b)
	}
	// Changes under tests/ and evals/ must not invalidate any cache key.
	write(t, dir, "skills/pdf/tests/test_skill.py", "changed test")
	write(t, dir, "skills/pdf/evals/benchmark.yaml", "changed eval")
	results, _, _ = runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	for _, r := range results {
		if !r.Cache.RolloutHit || !r.Cache.ScoredCached {
			t.Fatalf("tests/evals change should not miss: %+v", r.Cache)
		}
	}
	// Changing SKILL.md invalidates only the skill-enabled cell; baseline stays cached.
	write(t, dir, "skills/pdf/SKILL.md", "---\nname: pdf\ndescription: v2\n---\nV2 instructions\n")
	results, _, _ = runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	none := resultBySkill(results, "none")
	pdf := resultBySkill(results, "pdf")
	if none == nil || pdf == nil {
		t.Fatalf("results = %+v", results)
	}
	if !none.Cache.RolloutHit || !none.Cache.ScoredCached {
		t.Fatalf("baseline should stay cached: %+v", none.Cache)
	}
	if pdf.Cache.RolloutHit {
		t.Fatalf("changed skill should miss rollout cache: %+v", pdf.Cache)
	}
	if b, _ := os.ReadFile(marker); len(strings.Split(strings.TrimSpace(string(b)), "\n")) != 3 {
		t.Fatalf("only changed skill cell should rescore, calls=%q", b)
	}
}

func TestScoreCacheIsolatesRubricAndCommandChanges(t *testing.T) {
	dir := t.TempDir()
	var judgeCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := judgeCalls.Add(1)
		_, _ = io.WriteString(w, fmt.Sprintf(`{"choices":[{"message":{"content":"{\"score\":0.8,\"label\":\"pass\",\"rationale\":\"call-%d\"}"}}],"usage":{"prompt_tokens":100,"completion_tokens":50}}`, n))
	}))
	defer srv.Close()
	t.Setenv("AGORE_EVAL_JUDGE_API_KEY", "test-judge-key")
	t.Setenv("AGORE_EVAL_JUDGE_BASE_URL", "")
	marker := filepath.Join(t.TempDir(), "cmd-calls.txt")
	write(t, dir, "rubric.md", "rubric-v1")
	write(t, dir, "grader/grade.sh", `#!/bin/sh
echo run >> "$1"
cat >/dev/null
printf '%s\n' '{"value":1,"label":"pass","rationale":"ok"}'
`)
	if err := os.Chmod(filepath.Join(dir, "grader", "grade.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	evalBody := func(rubricModelExtra string) string {
		return fmt.Sprintf(`
name: score-cache
agents:
  solver:
    driver: builtin
    tools: [none]
    limits: {max_steps: 3}
models:
  mock:
    protocol: mock
    script:
      - text: done
  judge-m:
    provider: openai
    id: judge-model
    protocol: openai
    base_url: %s
    api_key_env: TEST_JUDGE_CACHE_KEY
%s
benchmark:
  cases:
    - id: c1
      input: solve
  scorers:
    - id: judge1
      ref: llm_judge
      args: {model: judge-m, rubric: ./rubric.md, samples: 1}
    - id: cmd1
      ref: command
      args: {command: ["./grader/grade.sh", %q]}
base: {agent: solver, model: mock}
`, srv.URL, rubricModelExtra, marker)
	}
	evalPath := write(t, dir, "eval.yaml", evalBody(""))
	catalog := &models.Catalog{Models: map[string]models.Model{"judge-m": {Provider: "openai", ID: "judge-m", CostInput: 1000000, CostOutput: 1000000}}}
	cacheDir := filepath.Join(t.TempDir(), "cache")
	run := func(trials int) []core.Result {
		results, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, trials, catalog)
		return results
	}
	r1 := run(0)
	if len(r1) != 1 || r1[0].Status != core.StatusPassed {
		t.Fatalf("r1 = %+v", r1)
	}
	if judgeCalls.Load() != 1 {
		t.Fatalf("initial judge calls = %d", judgeCalls.Load())
	}
	if lines := readLines(marker); lines != 1 {
		t.Fatalf("initial command calls = %d", lines)
	}
	if r1[0].Usage.JudgeCostUSD <= 0 || r1[0].Usage.CostUSD <= 0 {
		t.Fatalf("r1 usage = %+v", r1[0].Usage)
	}
	r2 := run(0)
	if r2[0].Cache == nil || !r2[0].Cache.RolloutHit || !r2[0].Cache.ScoredCached {
		t.Fatalf("r2 cache = %+v", r2[0].Cache)
	}
	if r2[0].Usage != r1[0].Usage {
		t.Fatalf("r2 usage = %+v, want %+v", r2[0].Usage, r1[0].Usage)
	}
	if judgeCalls.Load() != 1 || readLines(marker) != 1 {
		t.Fatalf("r2 executed judge=%d cmd=%d", judgeCalls.Load(), readLines(marker))
	}
	if r2[0].Cache.SavedCostUSD <= 0 {
		t.Fatalf("r2 saved cost = %+v", r2[0].Cache)
	}
	// Rubric change: rollout + command cache hit, only llm_judge reruns.
	write(t, dir, "rubric.md", "rubric-v2")
	r3 := run(0)
	if !r3[0].Cache.RolloutHit || judgeCalls.Load() != 2 || readLines(marker) != 1 {
		t.Fatalf("r3 cache=%+v judge=%d cmd=%d", r3[0].Cache, judgeCalls.Load(), readLines(marker))
	}
	// Command script change: rollout + llm_judge cache hit, only command reruns.
	write(t, dir, "grader/grade.sh", `#!/bin/sh
# changed script
echo run >> "$1"
cat >/dev/null
printf '%s\n' '{"value":1,"label":"pass","rationale":"ok"}'
`)
	r4 := run(0)
	if !r4[0].Cache.RolloutHit || judgeCalls.Load() != 2 || readLines(marker) != 2 {
		t.Fatalf("r4 cache=%+v judge=%d cmd=%d", r4[0].Cache, judgeCalls.Load(), readLines(marker))
	}
	// Judge temperature change invalidates only llm_judge; rollout stays cached.
	evalPath = write(t, dir, "eval.yaml", evalBody("    params: {temperature: 0.7}"))
	r5 := run(0)
	if !r5[0].Cache.RolloutHit || judgeCalls.Load() != 3 || readLines(marker) != 2 {
		t.Fatalf("r5 cache=%+v judge=%d cmd=%d", r5[0].Cache, judgeCalls.Load(), readLines(marker))
	}
}

func readLines(path string) int {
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

func TestScoreCacheInvalidatesJudgeUnderlyingModel(t *testing.T) {
	dir := t.TempDir()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{\"score\":0.5,\"label\":\"pass\",\"rationale\":\"ok\"}"}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`)
	}))
	defer srv.Close()
	t.Setenv("AGORE_EVAL_JUDGE_API_KEY", "test-judge-key")
	t.Setenv("AGORE_EVAL_JUDGE_BASE_URL", "")
	eval := func(modelID string) string {
		return fmt.Sprintf(`
name: alias-cache
agents:
  solver:
    driver: builtin
    tools: [none]
models:
  mock:
    protocol: mock
    script: [{text: done}]
  judge-a:
    provider: openai
    id: %s
    protocol: openai
    base_url: %s
    api_key_env: TEST_JUDGE_KEY
benchmark:
  cases: [{id: c1, input: solve}]
  scorers:
    - ref: llm_judge
      args: {model: judge-a, rubric: "v1"}
base: {agent: solver, model: mock}
`, modelID, srv.URL)
	}
	evalPath := write(t, dir, "eval.yaml", eval("judge-model-a"))
	cacheDir := filepath.Join(t.TempDir(), "cache")
	runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if calls.Load() != 1 {
		t.Fatalf("judge calls after repeat = %d", calls.Load())
	}
	evalPath = write(t, dir, "eval.yaml", eval("judge-model-b"))
	results, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if !results[0].Cache.RolloutHit || results[0].Cache.ScoredCached || calls.Load() != 2 {
		t.Fatalf("underlying model change did not invalidate: cache=%+v calls=%d", results[0].Cache, calls.Load())
	}
}

func TestTrialsExpansionReusesExistingTrials(t *testing.T) {
	dir := t.TempDir()
	evalPath := write(t, dir, "eval.yaml", `
name: trials-cache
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
`)
	cacheDir := filepath.Join(t.TempDir(), "cache")
	first, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 1, nil)
	if len(first) != 1 || first[0].Trial != 1 {
		t.Fatalf("first = %+v", first)
	}
	expanded, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 3, nil)
	if len(expanded) != 3 {
		t.Fatalf("expanded trials = %d", len(expanded))
	}
	for _, r := range expanded {
		if r.Trial == 1 && (r.Cache == nil || !r.Cache.RolloutHit) {
			t.Fatalf("trial 1 should reuse cache: %+v", r.Cache)
		}
		if r.Trial > 1 && (r.Cache == nil || r.Cache.RolloutHit) {
			t.Fatalf("trial %d should execute: %+v", r.Trial, r.Cache)
		}
	}
	again, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 3, nil)
	for _, r := range again {
		if r.Cache == nil || !r.Cache.RolloutHit {
			t.Fatalf("trial %d should hit after expansion: %+v", r.Trial, r.Cache)
		}
	}
}

func TestErrorAndMaxStepsResultsAreNotCached(t *testing.T) {
	dir := t.TempDir()
	evalPath := write(t, dir, "eval.yaml", `
name: error-cache
agents:
  solver:
    driver: builtin
    tools: [list_dir]
    limits: {max_steps: 1}
models:
  mock:
    protocol: mock
    script:
      - tool: list_dir
        args: {path: "."}
      - text: never
benchmark:
  cases: [{id: c1, input: loop}]
  scorers: [{ref: contains, args: {text: never}}]
base: {agent: solver, model: mock}
`)
	cacheDir := filepath.Join(t.TempDir(), "cache")
	first, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if len(first) != 1 || first[0].Status != core.StatusError {
		t.Fatalf("first = %+v", first)
	}
	second, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if len(second) != 1 || second[0].Status != core.StatusError {
		t.Fatalf("second = %+v", second)
	}
	if second[0].Cache != nil && second[0].Cache.RolloutHit {
		t.Fatalf("error result wrongly cached: %+v", second[0].Cache)
	}
	store := cache.NewLocalStore(cacheDir)
	stats, err := store.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Rollouts != 0 {
		t.Fatalf("rollout entries = %d, want 0", stats.Rollouts)
	}
}

func TestMaxUSDBreakerIsNotCached(t *testing.T) {
	dir := t.TempDir()
	evalPath := write(t, dir, "eval.yaml", `
name: max-usd-cache
agents:
  solver:
    driver: builtin
    tools: [none]
    limits: {max_steps: 3, max_usd: 0.000001}
models:
  mock:
    protocol: mock
    cost: {input: 1000000, output: 1000000}
    script: [{text: done}]
benchmark:
  cases: [{id: c1, input: solve}]
  scorers: [{ref: contains, args: {text: done}}]
base: {agent: solver, model: mock}
`)
	cacheDir := filepath.Join(t.TempDir(), "cache")
	first, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if first[0].Status != core.StatusError || !strings.Contains(first[0].Error, "max_usd") {
		t.Fatalf("first = %+v", first[0])
	}
	second, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if second[0].Cache != nil && second[0].Cache.RolloutHit {
		t.Fatalf("max_usd result wrongly cached: %+v", second[0].Cache)
	}
	stats, _ := cache.NewLocalStore(cacheDir).Stats()
	if stats.Rollouts != 0 {
		t.Fatalf("rollout entries = %d", stats.Rollouts)
	}
}

func TestCacheScopeIsolation(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "scope-calls.txt")
	write(t, dir, "grader/grade.sh", `#!/bin/sh
echo run >> "$1"
cat >/dev/null
printf '%s\n' '{"value":1,"label":"pass","rationale":"ok"}'
`)
	if err := os.Chmod(filepath.Join(dir, "grader", "grade.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	evalPath := write(t, dir, "eval.yaml", fmt.Sprintf(`
name: scope-cache
agents: {solver: {driver: builtin, tools: [none], limits: {max_steps: 3}}}
models: {mock: {protocol: mock, script: [{text: done}]}}
benchmark:
  cases: [{id: c1, input: solve}]
  scorers:
    - ref: command
      args: {command: ["./grader/grade.sh", %q]}
base: {agent: solver, model: mock}
`, marker))
	runScope := func(cacheDir string, scope cache.Scope, mode cache.Mode) core.Result {
		t.Helper()
		ld := loadEvalPath(t, evalPath)
		st := store.New(t.TempDir())
		c, err := cache.Open(cache.Options{Dir: cacheDir, Mode: mode, Scope: scope})
		if err != nil {
			t.Fatal(err)
		}
		_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st, Cache: c})
		if err != nil || len(results) != 1 {
			t.Fatalf("run = %+v err=%v", results, err)
		}
		return results[0]
	}
	// rollout-only scope: rollout hits, score reruns every time.
	roDir := filepath.Join(t.TempDir(), "rollout")
	runScope(roDir, cache.ScopeRollout, cache.ModeReadWrite)
	r2 := runScope(roDir, cache.ScopeRollout, cache.ModeReadWrite)
	if r2.Cache == nil || !r2.Cache.RolloutHit || r2.Cache.ScoredCached || readLines(marker) != 2 {
		t.Fatalf("rollout scope r2 cache=%+v calls=%d", r2.Cache, readLines(marker))
	}
	// score-only scope: rollout reruns, score hits after first execution.
	_ = os.Remove(marker)
	scoreDir := filepath.Join(t.TempDir(), "score")
	runScope(scoreDir, cache.ScopeScore, cache.ModeReadWrite)
	s2 := runScope(scoreDir, cache.ScopeScore, cache.ModeReadWrite)
	if s2.Cache == nil || s2.Cache.RolloutHit || !s2.Cache.ScoredCached || readLines(marker) != 1 {
		t.Fatalf("score scope s2 cache=%+v calls=%d", s2.Cache, readLines(marker))
	}
}

func TestCacheModesSaltTTLAndCorruptFallback(t *testing.T) {
	dir := t.TempDir()
	evalPath := write(t, dir, "eval.yaml", `
name: modes-cache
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
`)
	run := func(cacheDir string, opts cache.Options, trials int) []core.Result {
		t.Helper()
		ld, err := config.Load(evalPath)
		if err != nil {
			t.Fatal(err)
		}
		if opts.Dir == "" && cacheDir != "" {
			opts.Dir = cacheDir
		}
		c, err := cache.Open(opts)
		if err != nil {
			t.Fatal(err)
		}
		st := store.New(t.TempDir())
		_, results, err := Run(context.Background(), Options{Loaded: ld, Store: st, Cache: c, Trials: trials})
		if err != nil {
			t.Fatal(err)
		}
		return results
	}
	// off never reads or writes.
	offDir := filepath.Join(t.TempDir(), "off")
	r := run(offDir, cache.Options{Dir: offDir, Mode: cache.ModeOff}, 0)
	if r[0].Cache != nil {
		t.Fatalf("off cache info = %+v", r[0].Cache)
	}
	if stats, _ := cache.NewLocalStore(offDir).Stats(); stats.Rollouts != 0 {
		t.Fatalf("off wrote cache: %+v", stats)
	}
	// read misses and does not write.
	readDir := filepath.Join(t.TempDir(), "read")
	r = run(readDir, cache.Options{Dir: readDir, Mode: cache.ModeRead}, 0)
	if r[0].Cache != nil && r[0].Cache.RolloutHit {
		t.Fatal("read hit on empty cache")
	}
	if stats, _ := cache.NewLocalStore(readDir).Stats(); stats.Rollouts != 0 {
		t.Fatalf("read wrote cache: %+v", stats)
	}
	// read-write then read hit, refresh bypasses read and refreshes entry.
	rwDir := filepath.Join(t.TempDir(), "rw")
	run(rwDir, cache.Options{Dir: rwDir, Mode: cache.ModeReadWrite}, 0)
	r = run(rwDir, cache.Options{Dir: rwDir, Mode: cache.ModeRead}, 0)
	if !r[0].Cache.RolloutHit {
		t.Fatal("read mode should hit")
	}
	r = run(rwDir, cache.Options{Dir: rwDir, Mode: cache.ModeRefresh}, 0)
	if r[0].Cache.RolloutHit {
		t.Fatal("refresh mode must bypass cache reads")
	}
	r = run(rwDir, cache.Options{Dir: rwDir, Mode: cache.ModeRead}, 0)
	if !r[0].Cache.RolloutHit {
		t.Fatal("read after refresh should hit")
	}
	// salt changes rollout key.
	saltDir := filepath.Join(t.TempDir(), "salt")
	r1 := run(saltDir, cache.Options{Dir: saltDir, Mode: cache.ModeReadWrite, Salt: "one"}, 0)
	r2 := run(saltDir, cache.Options{Dir: saltDir, Mode: cache.ModeReadWrite, Salt: "two"}, 0)
	if r1[0].Cache.RolloutHit || r2[0].Cache.RolloutHit || r1[0].Cache.RolloutKey == r2[0].Cache.RolloutKey {
		t.Fatalf("salt keys: %+v %+v", r1[0].Cache, r2[0].Cache)
	}
	// TTL ignores old entries.
	ttlDir := filepath.Join(t.TempDir(), "ttl")
	firstTTL := run(ttlDir, cache.Options{Dir: ttlDir, Mode: cache.ModeReadWrite}, 0)
	key := firstTTL[0].Cache.RolloutKey
	entryPath := filepath.Join(ttlDir, "rollouts", key[:2], key+".json")
	old := time.Now().Add(-48 * time.Hour)
	backdateRolloutEntry(t, entryPath, old)
	expired := run(ttlDir, cache.Options{Dir: ttlDir, Mode: cache.ModeRead, TTL: 24 * time.Hour}, 0)
	if expired[0].Cache != nil && expired[0].Cache.RolloutHit {
		t.Fatal("expired cache entry should miss")
	}
	// Corrupt entry falls back to miss and reruns cleanly.
	if err := os.WriteFile(entryPath, []byte("{not-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	corrupt := run(ttlDir, cache.Options{Dir: ttlDir, Mode: cache.ModeReadWrite}, 0)
	if corrupt[0].Status != core.StatusPassed || (corrupt[0].Cache != nil && corrupt[0].Cache.RolloutHit) {
		t.Fatalf("corrupt fallback = %+v", corrupt[0])
	}
}

func TestTransportSettingsDoNotInvalidateRolloutCache(t *testing.T) {
	dir := t.TempDir()
	body := func(transport string) string {
		return fmt.Sprintf(`
name: transport-cache
models:
  mock:
    protocol: mock
    script: [{text: done}]
%s
benchmark:
  cases: [{id: c1, input: hello}]
  scorers: [{ref: contains, args: {text: done}}]
base: {model: mock}
`, transport)
	}
	evalPath := write(t, dir, "eval.yaml", body(""))
	cacheDir := filepath.Join(t.TempDir(), "cache")
	first, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if len(first) != 1 || first[0].Cache == nil || first[0].Cache.RolloutHit {
		t.Fatalf("first = %+v", first)
	}
	write(t, dir, "eval.yaml", body(`    transport:
      timeout_s: 5
      retry: {max_attempts: 2, base_delay_ms: 1, max_delay_ms: 1}
      rate_limit: {concurrency: 1, rpm: 1}`))
	second, _, _ := runWithCache(t, evalPath, cacheDir, cache.ModeReadWrite, 0, nil)
	if len(second) != 1 || second[0].Cache == nil || !second[0].Cache.RolloutHit {
		t.Fatalf("transport change invalidated rollout cache: %+v", second)
	}
	if first[0].Cache.RolloutKey != second[0].Cache.RolloutKey {
		t.Fatalf("rollout key changed: %q != %q", first[0].Cache.RolloutKey, second[0].Cache.RolloutKey)
	}
}
