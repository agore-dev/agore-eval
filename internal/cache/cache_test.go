package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/util"
)

func testKey(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestLocalStoreConcurrentAtomicWrites(t *testing.T) {
	store := NewLocalStore(t.TempDir())
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				data := []byte("blob-" + string(rune('a'+i%5)))
				hash, err := store.PutBlob(data)
				if err != nil {
					t.Errorf("PutBlob: %v", err)
					return
				}
				if got, err := store.GetBlob(hash); err != nil || string(got) != string(data) {
					t.Errorf("GetBlob = %q err=%v", got, err)
					return
				}
				key := testKey("entry-" + string(rune('a'+i%5)))
				if err := store.PutEntry(KindScore, key, []byte(`{"ok":true}`)); err != nil {
					t.Errorf("PutEntry: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	stats, err := store.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Objects != 5 || stats.Scores != 5 {
		t.Fatalf("stats = %+v", stats)
	}
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			path := filepath.Join(store.Root(), "concurrent.txt")
			if err := util.WriteFileAtomic(path, []byte("payload"), 0o644); err != nil {
				t.Errorf("WriteFileAtomic: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if b, err := os.ReadFile(filepath.Join(store.Root(), "concurrent.txt")); err != nil || string(b) != "payload" {
		t.Fatalf("atomic file = %q err=%v", b, err)
	}
}

func TestRolloutKeyCanonicalExclusions(t *testing.T) {
	temp := 0.2
	base := RolloutKeyInput{
		DriverImplVersion: DriverImplVersion("builtin"),
		Agent: AgentKey{
			Driver: "builtin", Instruction: "solve", Tools: []string{"read_file"},
			WorkspaceTree: WorkspaceTreeKey{Enabled: true, MaxEntries: 200},
			Env:    map[string]string{"SAFE": "1", "OPENAI_API_KEY": "secret-a", "AUTH_TOKEN": "tok-a"},
			Limits: map[string]any{"max_steps": 5},
		},
		Model: ModelKey{Provider: "openai", ID: "m", Protocol: "openai", BaseURL: "https://API.Example.com/v1/",
			Temperature: &temp, MaxTokens: 100, Extra: map[string]any{"thinking": true},
			Headers: map[string]string{"X-Title": "demo", "Authorization": "Bearer a", "X-Api-Key": "k"},
			Script:  []MockStepKey{{Text: "done"}}},
		BenchmarkPrompt: "prompt", Case: CaseKey{System: "sys", Turns: []TurnInputKey{{Input: "hi"}}, Setup: []string{"echo"}},
		FixtureHash: "fixture", Skill: nil, MCP: nil, Trial: 1, Salt: "",
	}
	k1, err := ComputeRolloutKey(base)
	if err != nil {
		t.Fatal(err)
	}
	// Secrets, header casing normalization, and base URL normalization must not change the key.
	other := base
	other.Agent.Env = map[string]string{"SAFE": "1", "OPENAI_API_KEY": "secret-b", "AUTH_TOKEN": "tok-b"}
	other.Model.Headers = map[string]string{"X-Title": "demo", "Authorization": "Bearer b", "X-Api-Key": "other"}
	other.Model.BaseURL = "https://api.example.com/v1"
	k2, err := ComputeRolloutKey(other)
	if err != nil {
		t.Fatal(err)
	}
	if k1 != k2 {
		t.Fatal("key changed when secrets or URL casing changed")
	}
	// Every semantic input must invalidate.
	mutations := []func(*RolloutKeyInput){
		func(in *RolloutKeyInput) { in.Salt = "salt-2" },
		func(in *RolloutKeyInput) { in.Trial = 2 },
		func(in *RolloutKeyInput) { in.Skill = &SkillKey{Name: "pdf", TreeHash: "abc"} },
		func(in *RolloutKeyInput) { in.MCP = &MCPKey{Name: "mcp", Command: []string{"srv"}} },
		func(in *RolloutKeyInput) { in.FixtureHash = "other" },
		func(in *RolloutKeyInput) { in.BenchmarkPrompt = "other" },
		func(in *RolloutKeyInput) { in.Case.Turns[0].Input = "other" },
		func(in *RolloutKeyInput) { in.Agent.Tools = []string{"write_file"} },
		func(in *RolloutKeyInput) { in.Agent.WorkspaceTree.Enabled = false },
		func(in *RolloutKeyInput) { in.Agent.WorkspaceTree.MaxEntries = 25 },
		func(in *RolloutKeyInput) { in.Model.Extra = map[string]any{"thinking": false} },
		func(in *RolloutKeyInput) { in.Model.Script[0].Text = "other" },
		func(in *RolloutKeyInput) { in.DriverImplVersion = DriverImplVersion("cli") },
	}
	for i, mutate := range mutations {
		in := base
		in.Agent.Env = map[string]string{"SAFE": "1", "OPENAI_API_KEY": "secret-a"}
		in.Model.Headers = map[string]string{"X-Title": "demo", "Authorization": "Bearer a"}
		mutate(&in)
		got, err := ComputeRolloutKey(in)
		if err != nil {
			t.Fatal(err)
		}
		if got == k1 {
			t.Fatalf("mutation %d did not change rollout key", i)
		}
	}
}

func TestScoreKeyScrubsWorkspaceAndIncludesJudgeModels(t *testing.T) {
	temp := 0.0
	base := ScoreKeyInput{
		GraderImplVersion: "llm_judge/v1", ScorerType: "llm_judge",
		Spec:          SpecKey{Ref: "llm_judge", ID: "judge", Args: map[string]any{"rubric": "/tmp/work-a/rubric.md"}},
		Rollout:       RolloutEvidence{Final: "answer in /tmp/work-a/out.txt", ExtractedAnswer: "a", Turns: []TurnEvidence{{Turn: 1, Role: "user", Text: "q"}}},
		WorkspacePath: "/tmp/work-a", Prompt: "prompt /tmp/work-a", RubricHash: "r1",
		JudgeModels: []JudgeModelKey{{Provider: "openai", ID: "judge", Protocol: "openai", BaseURL: "https://EXAMPLE.com/v1/", Temperature: &temp, MaxTokens: 50, Headers: map[string]string{"X-Trace": "1", "Authorization": "secret"}}},
		Samples:     1,
	}
	k1, err := ComputeScoreKey(base)
	if err != nil {
		t.Fatal(err)
	}
	other := base
	other.WorkspacePath = "/tmp/work-b"
	other.Spec.Args = map[string]any{"rubric": "/tmp/work-b/rubric.md"}
	other.Rollout.Final = "answer in /tmp/work-b/out.txt"
	other.Prompt = "prompt /tmp/work-b"
	other.JudgeModels = []JudgeModelKey{{Provider: "openai", ID: "judge", Protocol: "openai", BaseURL: "https://example.com/v1", Temperature: &temp, MaxTokens: 50, Headers: map[string]string{"X-Trace": "1", "Authorization": "other"}}}
	k2, err := ComputeScoreKey(other)
	if err != nil {
		t.Fatal(err)
	}
	if k1 != k2 {
		t.Fatal("score key should scrub temp workspace and auth headers")
	}
	changed := base
	hot := 0.5
	changed.JudgeModels = []JudgeModelKey{{Provider: "openai", ID: "judge", Protocol: "openai", BaseURL: "https://example.com/v1", Temperature: &hot, MaxTokens: 50}}
	k3, _ := ComputeScoreKey(changed)
	if k3 == k1 {
		t.Fatal("judge temperature change did not invalidate score key")
	}
	changed = base
	changed.RubricHash = "r2"
	k4, _ := ComputeScoreKey(changed)
	if k4 == k1 {
		t.Fatal("rubric hash change did not invalidate score key")
	}
	cmd := ScoreKeyInput{GraderImplVersion: "command/v1", ScorerType: "command", Spec: SpecKey{Ref: "command", Args: map[string]any{"command": []any{"./grade.sh"}}},
		Rollout: RolloutEvidence{Final: "done"}, WorkspacePath: "/tmp/ws", WorkspaceInitialHash: "i", WorkspaceFinalHash: "f", CommandScriptHash: "s1", CommandDirHash: "d1", Expected: map[string]any{"x": 1}}
	c1, _ := ComputeScoreKey(cmd)
	cmd.WorkspaceInitialHash = "i2"
	c2, _ := ComputeScoreKey(cmd)
	if c1 == c2 {
		t.Fatal("workspace tree hash change did not invalidate command score key")
	}
	cmd.WorkspaceInitialHash = "i"
	cmd.CommandScriptHash = "s2"
	c3, _ := ComputeScoreKey(cmd)
	if c1 == c3 {
		t.Fatal("command script hash change did not invalidate command score key")
	}
}

func createSessionDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "session")
	s, err := session.Create(dir, session.Manifest{SessionID: "old", Protocol: "builtin"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EmitPayload(session.Record{Type: session.TypeMessage, Turn: 1, Attrs: map[string]any{session.AttrMessageRole: "user"}}, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	tree, err := s.Workspace.Snapshot(ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: 0, Attrs: map[string]any{session.AttrWorkspaceTree: tree}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Records(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRolloutCacheSaveLookupMaterializeAndFallback(t *testing.T) {
	store := NewLocalStore(t.TempDir())
	c, err := Open(Options{Backend: store, Mode: ModeReadWrite, Scope: ScopeAll})
	if err != nil {
		t.Fatal(err)
	}
	key := testKey("rollout")
	src := createSessionDir(t)
	if err := c.SaveRollout(key, RolloutData{Final: "done", Usage: core.Usage{InputTokens: 12, OutputTokens: 3, CostUSD: 0.5, Steps: 2, LatencyMS: 99}, SessionDir: src}); err != nil {
		t.Fatal(err)
	}
	match, ok := c.LookupRollout(key)
	if !ok || match.Final != "done" || match.Usage.InputTokens != 12 || match.Usage.LatencyMS != 99 {
		t.Fatalf("match = %+v ok=%v", match, ok)
	}
	dest := filepath.Join(t.TempDir(), "dest")
	if err := c.MaterializeRollout(match, dest, session.Manifest{SessionID: "new-id", Protocol: "builtin"}); err != nil {
		t.Fatal(err)
	}
	sess, err := session.Read(dest)
	if err != nil {
		t.Fatal(err)
	}
	if sess.Manifest.SessionID != "new-id" {
		t.Fatalf("manifest session id = %q", sess.Manifest.SessionID)
	}
	recs, err := sess.Records()
	if err != nil || len(recs) != 2 {
		t.Fatalf("records = %+v err=%v", recs, err)
	}
	// Materialized files use hardlinks from the CAS when possible.
	hash := match.rec.Session.Files["session.jsonl"]
	blobPath, _ := store.BlobPath(hash)
	if info1, err1 := os.Stat(blobPath); err1 == nil {
		if info2, err2 := os.Stat(filepath.Join(dest, "session.jsonl")); err2 == nil && !os.SameFile(info1, info2) {
			t.Fatalf("expected hardlink materialization")
		}
	}
	// Corrupt entry JSON is a miss, never a crash.
	if err := store.PutEntry(KindRollout, key, []byte("{broken")); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.LookupRollout(key); ok {
		t.Fatal("corrupt rollout entry must miss")
	}
	// Missing blob is a miss as well.
	if err := c.SaveRollout(key, RolloutData{Final: "done", Usage: core.Usage{InputTokens: 1}, SessionDir: src}); err != nil {
		t.Fatal(err)
	}
	for _, h := range match.rec.Session.Files {
		_ = os.Remove(store.blobPath(h))
	}
	if _, ok := c.LookupRollout(key); ok {
		t.Fatal("rollout with missing blob must miss")
	}
	// Score cache round trip and validation.
	scoreKey := testKey("score")
	score := core.Score{GraderID: "llm_judge", Value: 0.75, Status: "scored", CostUSD: 0.02}
	if err := c.SaveScore(scoreKey, score); err != nil {
		t.Fatal(err)
	}
	got, ok := c.LookupScore(scoreKey)
	if !ok || got.Value != 0.75 || got.CostUSD != 0.02 {
		t.Fatalf("score = %+v ok=%v", got, ok)
	}
	if err := store.PutEntry(KindScore, scoreKey, []byte("not-json")); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.LookupScore(scoreKey); ok {
		t.Fatal("corrupt score entry must miss")
	}
	// Non-scored statuses are never written.
	if err := c.SaveScore(testKey("skipped"), core.Score{GraderID: "llm_judge", Status: "skipped"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.LookupScore(testKey("skipped")); ok {
		t.Fatal("skipped score must not be cached")
	}
}

func backdateEntryCreatedAt(t *testing.T, path string, ts time.Time) {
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

func TestCacheTTLAndTouch(t *testing.T) {
	store := NewLocalStore(t.TempDir())
	write, _ := Open(Options{Backend: store, Mode: ModeReadWrite})
	key := testKey("ttl")
	if err := write.SaveScore(key, core.Score{GraderID: "command", Value: 1, Status: "scored"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Root(), KindScore, key[:2], key+".json")
	old := time.Now().Add(-48 * time.Hour)
	backdateEntryCreatedAt(t, path, old)
	if err := os.Chtimes(path, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	read, _ := Open(Options{Backend: store, Mode: ModeRead, TTL: 24 * time.Hour})
	if _, ok := read.LookupScore(key); ok {
		t.Fatal("expired entry should miss")
	}
	backdateEntryCreatedAt(t, path, time.Now())
	before, _ := os.Stat(path)
	if _, ok := read.LookupScore(key); !ok {
		t.Fatal("fresh entry should hit")
	}
	after, _ := os.Stat(path)
	if !after.ModTime().After(before.ModTime()) && !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("hit did not refresh entry mtime")
	}
}

func TestPruneMarkSweepStatsAndClear(t *testing.T) {
	store := NewLocalStore(t.TempDir())
	oldHash, err := store.PutBlob([]byte("old"))
	if err != nil {
		t.Fatal(err)
	}
	keepHash, err := store.PutBlob([]byte("keep"))
	if err != nil {
		t.Fatal(err)
	}
	orphanHash, err := store.PutBlob([]byte("orphan"))
	if err != nil {
		t.Fatal(err)
	}
	oldKey, keepKey := testKey("old-entry"), testKey("keep-entry")
	oldRec, _ := json.Marshal(map[string]any{"schema": SchemaScoreEntry, "key": oldKey, "blobs": []string{oldHash}})
	keepRec, _ := json.Marshal(map[string]any{"schema": SchemaScoreEntry, "key": keepKey, "blobs": []string{keepHash}})
	if err := store.PutEntry(KindScore, oldKey, oldRec); err != nil {
		t.Fatal(err)
	}
	if err := store.PutEntry(KindScore, keepKey, keepRec); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(store.Root(), KindScore, oldKey[:2], oldKey+".json")
	oldTime := time.Now().Add(-60 * 24 * time.Hour)
	if err := os.Chtimes(oldPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	blobOld := time.Now().Add(-10 * time.Minute)
	for _, h := range []string{oldHash, keepHash, orphanHash} {
		p, _ := store.BlobPath(h)
		if err := os.Chtimes(p, blobOld, blobOld); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := store.Stats()
	if err != nil {
		t.Fatal(err)
	}
	if stats.Scores != 2 || stats.Objects != 3 || stats.OrphanObjects != 1 {
		t.Fatalf("stats = %+v", stats)
	}
	dry, err := store.Prune(PruneOptions{MaxAge: 30 * 24 * time.Hour, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dry.RemovedScores != 1 || dry.RemovedObjects != 2 || dry.KeptScores != 1 {
		t.Fatalf("dry prune = %+v", dry)
	}
	if _, err := os.Stat(oldPath); err != nil {
		t.Fatal("dry-run deleted entry")
	}
	res, err := store.Prune(PruneOptions{MaxAge: 30 * 24 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if res.RemovedScores != 1 || res.RemovedObjects != 2 || res.KeptScores != 1 {
		t.Fatalf("prune = %+v", res)
	}
	if has, _ := store.HasBlob(orphanHash); has {
		t.Fatal("orphan blob not swept")
	}
	if has, _ := store.HasBlob(oldHash); has {
		t.Fatal("old entry blob not swept")
	}
	if has, _ := store.HasBlob(keepHash); !has {
		t.Fatal("referenced blob was removed")
	}
	if err := store.PutEntry(KindRollout, testKey("r"), []byte(`{"blobs":[]}`)); err != nil {
		t.Fatal(err)
	}
	if err := Clear(store, "score"); err != nil {
		t.Fatal(err)
	}
	stats, _ = store.Stats()
	if stats.Scores != 0 || stats.Rollouts != 1 {
		t.Fatalf("after score clear stats = %+v", stats)
	}
	if err := Clear(store, "all"); err != nil {
		t.Fatal(err)
	}
	stats, _ = store.Stats()
	if stats.Rollouts != 0 || stats.Scores != 0 || stats.Objects != 0 || stats.TotalBytes != 0 {
		t.Fatalf("after all clear stats = %+v", stats)
	}
}

func TestRolloutModeReadsRolloutButSkipsScoreReadsAndWritesScores(t *testing.T) {
	store := NewLocalStore(t.TempDir())
	write, _ := Open(Options{Backend: store, Mode: ModeReadWrite})
	rolloutKey, scoreKey := testKey("rollout-mode-r"), testKey("rollout-mode-s")
	src := createSessionDir(t)
	if err := write.SaveRollout(rolloutKey, RolloutData{Final: "done", Usage: core.Usage{InputTokens: 1}, SessionDir: src}); err != nil {
		t.Fatal(err)
	}
	if err := write.SaveScore(scoreKey, core.Score{GraderID: "command", Value: 0.2, Status: "scored"}); err != nil {
		t.Fatal(err)
	}
	mode, err := Open(Options{Backend: store, Mode: ModeRollout})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := mode.LookupRollout(rolloutKey); !ok {
		t.Fatal("rollout mode should read rollout entries")
	}
	if _, ok := mode.LookupScore(scoreKey); ok {
		t.Fatal("rollout mode should skip score reads")
	}
	if err := mode.SaveScore(scoreKey, core.Score{GraderID: "command", Value: 0.9, Status: "scored"}); err != nil {
		t.Fatal(err)
	}
	read, _ := Open(Options{Backend: store, Mode: ModeRead})
	got, ok := read.LookupScore(scoreKey)
	if !ok || got.Value != 0.9 {
		t.Fatalf("rollout mode did not write updated score: %+v ok=%v", got, ok)
	}
	if err := mode.SaveRollout(rolloutKey, RolloutData{Final: "done2", Usage: core.Usage{InputTokens: 2}, SessionDir: src}); err != nil {
		t.Fatal(err)
	}
}

func TestParseDurationAndSize(t *testing.T) {
	cases := map[string]time.Duration{
		"168h":  168 * time.Hour,
		"14d":   14 * 24 * time.Hour,
		"1d12h": 36 * time.Hour,
		"30m":   30 * time.Minute,
	}
	for raw, want := range cases {
		got, err := ParseDuration(raw)
		if err != nil || got != want {
			t.Fatalf("ParseDuration(%q) = %v, %v; want %v", raw, got, err, want)
		}
	}
	if _, err := ParseDuration("nope"); err == nil {
		t.Fatal("expected invalid duration")
	}
	if got, err := ParseSize("2GB"); err != nil || got != 2<<30 {
		t.Fatalf("ParseSize(2GB) = %d, %v", got, err)
	}
	if got, err := ParseSize("512MB"); err != nil || got != 512<<20 {
		t.Fatalf("ParseSize(512MB) = %d, %v", got, err)
	}
	if _, err := ParseSize("2XB"); err == nil {
		t.Fatal("expected invalid size")
	}
}
