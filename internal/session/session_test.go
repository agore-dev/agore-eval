package session

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestPayloadStore(t *testing.T) {
	s := &PayloadStore{dir: t.TempDir()}
	ref, err := s.Put([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	ref2, _ := s.Put([]byte("hello"))
	if ref != ref2 {
		t.Fatalf("refs differ: %s %s", ref, ref2)
	}
	b, err := s.Get(ref)
	if err != nil || string(b) != "hello" {
		t.Fatalf("payload = %q err=%v", b, err)
	}
}

func TestWorkspaceSnapshotRestoreDiff(t *testing.T) {
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "out", "a.txt"), []byte("a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("out/a.txt", filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(filepath.Join(t.TempDir(), "workspace"))
	first, err := w.Snapshot(src)
	if err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	if err := w.Restore(first, dst); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "out", "a.txt")); err != nil || string(b) != "a" {
		t.Fatalf("restored = %q err=%v", b, err)
	}
	if target, err := os.Readlink(filepath.Join(dst, "link")); err != nil || target != "out/a.txt" {
		t.Fatalf("symlink = %q err=%v", target, err)
	}
	_ = os.WriteFile(filepath.Join(src, "out", "a.txt"), []byte("b"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "out", "b.txt"), []byte("new"), 0o644)
	second, err := w.Snapshot(src)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := w.Diff(first, second)
	if err != nil || len(changes) != 2 {
		t.Fatalf("changes = %+v err=%v", changes, err)
	}
	if got, err := w.Snapshot(t.TempDir()); err != nil || got != "" {
		t.Fatalf("empty snapshot = %q err=%v, want empty ref", got, err)
	}
}

func TestPayloadStoreConcurrentPut(t *testing.T) {
	s := &PayloadStore{dir: filepath.Join(t.TempDir(), "payloads")}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 8; j++ {
				ref, err := s.Put([]byte("concurrent-payload"))
				if err != nil { t.Errorf("Put: %v", err); return }
				b, err := s.Get(ref)
				if err != nil || string(b) != "concurrent-payload" { t.Errorf("Get = %q err=%v", b, err); return }
			}
		}()
	}
	wg.Wait()
}

func TestWorkspaceRestoreCleansExistingDestination(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "present.txt"), []byte("yes"), 0o644); err != nil { t.Fatal(err) }
	w := NewWorkspace(filepath.Join(t.TempDir(), "workspace"))
	ref, err := w.Snapshot(src)
	if err != nil { t.Fatal(err) }
	dest := t.TempDir()
	if err := os.WriteFile(filepath.Join(dest, "stale.txt"), []byte("stale"), 0o644); err != nil { t.Fatal(err) }
	if err := os.MkdirAll(filepath.Join(dest, "stale-dir"), 0o755); err != nil { t.Fatal(err) }
	if err := w.Restore(ref, dest); err != nil { t.Fatal(err) }
	if _, err := os.Stat(filepath.Join(dest, "stale.txt")); !os.IsNotExist(err) { t.Fatalf("stale file survived restore: %v", err) }
	if _, err := os.Stat(filepath.Join(dest, "stale-dir")); !os.IsNotExist(err) { t.Fatalf("stale directory survived restore: %v", err) }
	if b, err := os.ReadFile(filepath.Join(dest, "present.txt")); err != nil || string(b) != "yes" { t.Fatalf("restored file = %q err=%v", b, err) }
}

func TestSessionAppendRead(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "session")
	s, err := Create(dir, Manifest{Protocol: "builtin"})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := s.PutPayload([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(Record{Type: TypeProtocol, Attrs: map[string]any{AttrProtocolDirection: "client_to_agent"}, Payload: ref}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(Record{Type: TypeSessionStart, Attrs: map[string]any{"gen_ai.agent.name": "test"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	opened, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	records, err := opened.Records()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[0].Seq != 1 || records[1].Seq != 2 {
		t.Fatalf("records = %+v", records)
	}
	if _, err := opened.Append(Record{Type: TypeMessage}); err == nil {
		t.Fatal("read-only session accepted a write")
	}
}

// B11: Read must never create or modify session.jsonl, and writes are buffered
// and flushed when records are read or the session closes.
func TestB11ReadOnlyDoesNotCreateAndWritesFlush(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "session")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"schema":"agore-eval.session/v1","session_id":"s","trace_id":"t","protocol":"mock"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	readOnly, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "session.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("Read created session.jsonl: %v", err)
	}
	if recs, err := readOnly.Records(); err != nil || len(recs) != 0 {
		t.Fatalf("records = %+v err=%v", recs, err)
	}
	_ = readOnly.Close()

	writer, err := Create(filepath.Join(t.TempDir(), "s2"), Manifest{})
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(filepath.Join(writer.Dir, "session.jsonl"), time.Now().Add(-time.Hour), time.Now().Add(-time.Hour))
	for i := 0; i < 5; i++ {
		if _, err := writer.Append(Record{Type: TypeMessage}); err != nil {
			t.Fatal(err)
		}
	}
	recs, err := writer.Records()
	if err != nil || len(recs) != 5 {
		t.Fatalf("flushed records = %d err=%v", len(recs), err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
}
