package session

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTree(t *testing.T, w *Workspace, entries map[string]Entry) string {
	t.Helper()
	b, err := json.Marshal(Tree{Entries: entries})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(b)
	hx := hex.EncodeToString(sum[:])
	if err := os.MkdirAll(filepath.Join(w.dir, "trees"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.dir, "trees", hx+".json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return "sha256:" + hx
}

func TestWorkspaceRestoreRejectsEscapingSymlinksAndSymlinkThenWrite(t *testing.T) {
	w := NewWorkspace(filepath.Join(t.TempDir(), "workspace"))
	outside := t.TempDir()
	blob, err := w.blobs.Put([]byte("evil"))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"../outside.txt", "../../etc/passwd", "/tmp/absolute-escape"} {
		ref := writeTree(t, w, map[string]Entry{
			"escape":     {Type: "symlink", Target: target, Mode: 0o777},
			"escape/pwn": {Type: "file", Blob: blob, Mode: 0o644},
		})
		dest := filepath.Join(t.TempDir(), "dest")
		if err := w.Restore(ref, dest); err == nil {
			t.Fatalf("escaping symlink target %q was accepted", target)
		}
		if _, err := os.Stat(filepath.Join(outside, "outside.txt")); !os.IsNotExist(err) {
			t.Fatalf("restore escaped outside workspace via %q", target)
		}
	}
	// A safe internal symlink competing with a directory path must never
	// redirect the subsequent file write outside the workspace.
	ref := writeTree(t, w, map[string]Entry{
		"sub":      {Type: "dir", Mode: 0o755},
		"link":     {Type: "symlink", Target: "sub", Mode: 0o777},
		"link/pwn": {Type: "file", Blob: blob, Mode: 0o644},
	})
	dest := filepath.Join(t.TempDir(), "dest")
	if err := w.Restore(ref, dest); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "link", "pwn"))
	if err != nil || string(data) != "evil" {
		t.Fatalf("restored link/pwn = %q err=%v", data, err)
	}
	if info, err := os.Lstat(filepath.Join(dest, "link")); err != nil || !info.IsDir() {
		t.Fatalf("link path was replaced by symlink: %v %v", info, err)
	}
}

func TestSafeJoinAllowsDotDotPrefixFileNames(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"..foo", "dir/..bar", "a/..b/c"} {
		if _, err := safeJoin(root, rel); err != nil {
			t.Fatalf("safeJoin(%q) rejected a safe name: %v", rel, err)
		}
	}
	for _, rel := range []string{"../escape", "a/../../escape", "/abs", "."} {
		if _, err := safeJoin(root, rel); err == nil {
			t.Fatalf("safeJoin(%q) accepted traversal", rel)
		}
	}
}

func TestMaterializeRejectsSymlinkAndNonRegularEntries(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "manifest.json"), []byte(`{"schema":"agore-eval.session/v1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "session.jsonl"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(target, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(src, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := Materialize(src, filepath.Join(t.TempDir(), "dst"), Manifest{}); err == nil || !strings.Contains(err.Error(), "non-regular") {
		t.Fatalf("Materialize accepted symlink: %v", err)
	}
}

func TestSnapshotIgnoresDefaultDirsAndEnforcesFileLimit(t *testing.T) {
	w := NewWorkspace(filepath.Join(t.TempDir(), "workspace"))
	src := t.TempDir()
	for _, rel := range []string{".git/config", "node_modules/pkg/index.js", "__pycache__/x.pyc"} {
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "keep.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	ref, err := w.Snapshot(src)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := w.LoadTree(ref)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tree.Entries["keep.txt"]; !ok {
		t.Fatalf("snapshot missing keep.txt: %+v", tree.Entries)
	}
	for p := range tree.Entries {
		for _, ignored := range []string{".git/", "node_modules/", "__pycache__/"} {
			if strings.HasPrefix(p, ignored) {
				t.Fatalf("snapshot included ignored path %q", p)
			}
		}
	}
	big := filepath.Join(src, "big.bin")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxSnapshotFileBytes + 1); err != nil {
		f.Close()
		t.Fatal(err)
	}
	_ = f.Close()
	if _, err := w.Snapshot(src); err == nil || !strings.Contains(err.Error(), "snapshot file limit") {
		t.Fatalf("oversized file snapshot err = %v", err)
	}
}
