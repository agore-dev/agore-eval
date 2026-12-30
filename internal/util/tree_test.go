package util

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTreeHashExecutableBitAndContent(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, body string, mode os.FileMode) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("scripts/run.sh", "echo hi\n", 0o755)
	write("docs/a.md", "hello", 0o644)
	h1, err := TreeHash(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Non-executable permission bits and timestamps do not participate.
	if err := os.Chmod(filepath.Join(dir, "docs", "a.md"), 0o600); err != nil {
		t.Fatal(err)
	}
	h2, err := TreeHash(dir, nil)
	if err != nil || h1 != h2 {
		t.Fatalf("non-exec permission changed hash: %v %v", h1, h2)
	}
	// Executable bit participates.
	if err := os.Chmod(filepath.Join(dir, "scripts", "run.sh"), 0o644); err != nil {
		t.Fatal(err)
	}
	h3, _ := TreeHash(dir, nil)
	if h3 == h1 {
		t.Fatal("executable bit did not change hash")
	}
	// Content participates.
	if err := os.WriteFile(filepath.Join(dir, "docs", "a.md"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	h4, _ := TreeHash(dir, nil)
	if h4 == h2 {
		t.Fatal("content did not change hash")
	}
	// Skip callback filters entries.
	filtered, err := TreeHash(dir, func(rel string, isDir bool) bool {
		return filepath.ToSlash(rel) == "scripts" || filepath.ToSlash(rel) == "scripts/run.sh"
	})
	if err != nil {
		t.Fatal(err)
	}
	if filtered == h4 {
		t.Fatal("skip callback did not change hash")
	}
}
