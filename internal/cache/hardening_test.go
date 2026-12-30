package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
)

func TestScrubMapDeepCopiesAndScrubsWorkspace(t *testing.T) {
	args := map[string]any{
		"path": "/tmp/ws-a/out.txt",
		"nested": map[string]any{
			"items": []any{"/tmp/ws-a/a.txt", map[string]any{"p": "/tmp/ws-a/b.txt"}},
		},
		"list": []string{"/tmp/ws-a/c.txt"},
	}
	origPath := args["path"].(string)
	k1, err := ComputeScoreKey(ScoreKeyInput{
		GraderImplVersion: "command/v1", ScorerType: "command",
		Spec: SpecKey{Ref: "command", Args: args}, Rollout: RolloutEvidence{Final: "ok"},
		WorkspacePath: "/tmp/ws-a",
	})
	if err != nil {
		t.Fatal(err)
	}
	if args["path"].(string) != origPath {
		t.Fatalf("ComputeScoreKey mutated caller args: %v", args["path"])
	}
	if args["nested"].(map[string]any)["items"].([]any)[0] != "/tmp/ws-a/a.txt" {
		t.Fatalf("nested slice mutated: %v", args["nested"])
	}
	otherArgs := map[string]any{
		"path": "/tmp/ws-b/out.txt",
		"nested": map[string]any{
			"items": []any{"/tmp/ws-b/a.txt", map[string]any{"p": "/tmp/ws-b/b.txt"}},
		},
		"list": []string{"/tmp/ws-b/c.txt"},
	}
	k2, err := ComputeScoreKey(ScoreKeyInput{
		GraderImplVersion: "command/v1", ScorerType: "command",
		Spec: SpecKey{Ref: "command", Args: otherArgs}, Rollout: RolloutEvidence{Final: "ok"},
		WorkspacePath: "/tmp/ws-b",
	})
	if err != nil {
		t.Fatal(err)
	}
	if k1 != k2 {
		t.Fatal("scrubbed workspace paths produced different score keys")
	}
}

func TestNormalizeBaseURLAndSensitiveNames(t *testing.T) {
	got := NormalizeBaseURL("https://user:pass@API.Example.com/v1/?api_key=secret&x=1#frag")
	for _, bad := range []string{"user", "pass", "secret", "frag"} {
		if strings.Contains(got, bad) {
			t.Fatalf("normalized URL %q contains %q", got, bad)
		}
	}
	if !strings.Contains(got, "x=1") || !strings.HasPrefix(got, "https://api.example.com/v1") {
		t.Fatalf("normalized URL = %q", got)
	}
	for _, name := range []string{"API_PASS", "DB_PWD", "AWS_CREDENTIAL", "GITHUB_PAT", "SESSION_ID", "JWT", "COOKIE_VALUE", "SIGNING_KEY", "BEARER_VALUE"} {
		if !IsSensitiveName(name) {
			t.Fatalf("expected %q sensitive", name)
		}
	}
	for _, name := range []string{"PATH", "SAFE", "COMPAT_MODE"} {
		if IsSensitiveName(name) {
			t.Fatalf("unexpected sensitive %q", name)
		}
	}
	in := RolloutKeyInput{
		Agent: AgentKey{Env: map[string]string{"SAFE": "1", "GITHUB_PAT": "secret"}},
		Model: ModelKey{Provider: "openai", ID: "m", Protocol: "openai", BaseURL: "https://user:pass@api.example.com/v1?token=secret"},
		MCP:   &MCPKey{Name: "mcp", URL: "https://user:pass@mcp.example.com/mcp?api_key=secret&x=1"},
	}
	k1, err := ComputeRolloutKey(in)
	if err != nil {
		t.Fatal(err)
	}
	in2 := in
	in2.Agent.Env = map[string]string{"SAFE": "1", "GITHUB_PAT": "other"}
	in2.Model.BaseURL = "https://api.example.com/v1"
	in2.MCP = &MCPKey{Name: "mcp", URL: "https://mcp.example.com/mcp?x=1"}
	k2, _ := ComputeRolloutKey(in2)
	if k1 != k2 {
		t.Fatal("userinfo/sensitive query/headers should normalize to same key")
	}
}

func TestMaterializeBlobRejectsTamperedAndSymlinkBlobs(t *testing.T) {
	store := NewLocalStore(t.TempDir())
	c, err := Open(Options{Backend: store, Mode: ModeReadWrite})
	if err != nil {
		t.Fatal(err)
	}
	key := testKey("tamper")
	src := createSessionDir(t)
	if err := c.SaveRollout(key, RolloutData{Final: "done", Usage: core.Usage{InputTokens: 1}, SessionDir: src}); err != nil {
		t.Fatal(err)
	}
	match, ok := c.LookupRollout(key)
	if !ok {
		t.Fatal("lookup failed")
	}
	var targetHash string
	for _, h := range match.rec.Session.Files {
		targetHash = h
		break
	}
	blobPath := store.blobPath(targetHash)
	if err := os.Chmod(blobPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(blobPath, []byte("tampered"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := c.MaterializeRollout(match, filepath.Join(t.TempDir(), "dest"), session.Manifest{SessionID: "new"}); err == nil {
		t.Fatal("tampered blob was materialized")
	}
	// Symlink blob must be rejected even if the target contents match the hash.
	content := []byte("session.jsonl-original")
	sum := sha256.Sum256(content)
	realHash := hex.EncodeToString(sum[:])
	realPath := store.blobPath(realHash)
	if err := os.MkdirAll(filepath.Dir(realPath), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, content, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, realPath); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	match.rec.Session.Files["evil"] = realHash
	if err := c.MaterializeRollout(match, filepath.Join(t.TempDir(), "dest2"), session.Manifest{SessionID: "new"}); err == nil {
		t.Fatal("symlink blob was materialized")
	}
}

func TestLocalStorePermissionsAndManifestBlobSkipped(t *testing.T) {
	store := NewLocalStore(t.TempDir())
	c, _ := Open(Options{Backend: store, Mode: ModeReadWrite})
	key := testKey("perms")
	src := createSessionDir(t)
	if err := c.SaveRollout(key, RolloutData{Final: "done", SessionDir: src}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(store.Root()); err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("cache root mode = %v err=%v", info, err)
	}
	match, ok := c.LookupRollout(key)
	if !ok {
		t.Fatal("lookup failed")
	}
	if _, found := match.rec.Session.Files["manifest.json"]; found {
		t.Fatal("SaveRollout stored redundant manifest.json blob")
	}
	for _, h := range match.rec.Session.Files {
		info, err := os.Stat(store.blobPath(h))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o444 {
			t.Fatalf("blob mode = %v, want 0400/0444 read-only", info.Mode().Perm())
		}
	}
	entryPath := filepath.Join(store.Root(), KindRollout, key[:2], key+".json")
	if info, err := os.Stat(entryPath); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("entry mode = %v err=%v", info, err)
	}
}

func TestPruneGraceAndCreatedAtTTL(t *testing.T) {
	store := NewLocalStore(t.TempDir())
	c, _ := Open(Options{Backend: store, Mode: ModeReadWrite, TTL: time.Hour})
	key := testKey("created-ttl")
	if err := c.SaveScore(key, core.Score{GraderID: "command", Value: 1, Status: "scored"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.Root(), KindScore, key[:2], key+".json")
	// Refresh mtime: TTL must still follow CreatedAt.
	old := time.Now().Add(-2 * time.Hour)
	backdateEntryCreatedAt(t, path, old)
	if err := os.Chtimes(path, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.LookupScore(key); ok {
		t.Fatal("mtime refresh extended CreatedAt-based TTL")
	}
	// Fresh orphan blob is protected by grace period; old orphan is reclaimed.
	freshHash, err := store.PutBlob([]byte("fresh-orphan"))
	if err != nil {
		t.Fatal(err)
	}
	oldHash, err := store.PutBlob([]byte("old-orphan"))
	if err != nil {
		t.Fatal(err)
	}
	oldBlobPath := store.blobPath(oldHash)
	oldTime := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(oldBlobPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	res, err := store.Prune(PruneOptions{MaxAge: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if res.RemovedScores != 1 {
		t.Fatalf("expired entry not removed: %+v", res)
	}
	if has, _ := store.HasBlob(freshHash); !has {
		t.Fatal("fresh orphan blob was pruned inside grace period")
	}
	if has, _ := store.HasBlob(oldHash); has {
		t.Fatal("old orphan blob was not reclaimed")
	}
	// After the grace period passes the fresh orphan is removed too.
	later := time.Now().Add(10 * time.Minute)
	res, err = store.Prune(PruneOptions{Now: later})
	if err != nil {
		t.Fatal(err)
	}
	if has, _ := store.HasBlob(freshHash); has {
		t.Fatal("orphan blob survived past grace period")
	}
}

func TestPruneDeletesEntriesBeforeOrphans(t *testing.T) {
	store := NewLocalStore(t.TempDir())
	hash, err := store.PutBlob([]byte("ref"))
	if err != nil {
		t.Fatal(err)
	}
	p, _ := store.BlobPath(hash)
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	key := testKey("entry-order")
	rec, _ := json.Marshal(map[string]any{"schema": SchemaScoreEntry, "key": key, "created_at": old, "blobs": []string{hash}})
	if err := store.PutEntry(KindScore, key, rec); err != nil {
		t.Fatal(err)
	}
	ep := filepath.Join(store.Root(), KindScore, key[:2], key+".json")
	if err := os.Chtimes(ep, old, old); err != nil {
		t.Fatal(err)
	}
	res, err := store.Prune(PruneOptions{MaxAge: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if res.RemovedScores != 1 || res.RemovedObjects != 1 {
		t.Fatalf("prune result = %+v", res)
	}
	stats, _ := store.Stats()
	if stats.Scores != 0 || stats.Objects != 0 {
		t.Fatalf("after prune stats = %+v", stats)
	}
}
