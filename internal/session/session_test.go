package session

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPayloadStore(t *testing.T) {
	s := &PayloadStore{dir: t.TempDir()}
	ref, err := s.Put([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	ref2, err := s.Put([]byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if ref != ref2 {
		t.Fatalf("refs differ: %s %s", ref, ref2)
	}
	b, err := s.Get(ref)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "hello" {
		t.Fatalf("payload = %q", b)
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
	b, err := os.ReadFile(filepath.Join(dst, "out", "a.txt"))
	if err != nil || string(b) != "a" {
		t.Fatalf("restored = %q err=%v", b, err)
	}
	if target, err := os.Readlink(filepath.Join(dst, "link")); err != nil || target != "out/a.txt" {
		t.Fatalf("symlink = %q err=%v", target, err)
	}

	if err := os.WriteFile(filepath.Join(src, "out", "a.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "out", "b.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := w.Snapshot(src)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := w.Diff(first, second)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 2 {
		t.Fatalf("changes = %+v", changes)
	}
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
	if _, err := s.Append(Record{Type: TypeProtocol, Turn: 0, Attrs: map[string]any{AttrProtocolDirection: "client_to_agent"}, Payload: ref}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(Record{Type: TypeSessionStart, Attrs: map[string]any{"gen_ai.agent.name": "test"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	opened, err := Open(dir)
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
	b, err := opened.Payloads.Get(records[0].Payload)
	if err != nil || len(b) == 0 {
		t.Fatalf("payload err=%v", err)
	}
}

func TestStateAt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "session")
	s, err := Create(dir, Manifest{Protocol: "builtin"})
	if err != nil {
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
	_, _ = s.Append(Record{Type: TypeWorkspaceSnapshot, Turn: 0, Attrs: map[string]any{AttrWorkspaceTree: tree}})
	_, _ = s.EmitPayload(Record{Type: TypeMessage, Turn: 1, Attrs: map[string]any{AttrMessageRole: "user"}}, []byte("hi"))
	_, _ = s.EmitPayload(Record{Type: TypeMessage, Turn: 1, Attrs: map[string]any{AttrMessageRole: "assistant"}}, []byte("hello"))
	state, err := s.StateAt(3)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Messages) != 2 || state.Messages[0].Text != "hi" || state.Messages[1].Text != "hello" {
		t.Fatalf("state = %+v", state)
	}
	if len(state.Workspace.Entries) != 1 {
		t.Fatalf("tree = %+v", state.Workspace)
	}
}
