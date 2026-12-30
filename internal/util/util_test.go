package util

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFileAtomicReturnsRenameError(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "target")
	if err := os.Mkdir(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dest, "keep"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(dest, []byte("payload"), 0o644); err == nil {
		t.Fatal("WriteFileAtomic swallowed rename error over a non-empty directory")
	}
	if err := WriteFileAtomicOnce(dest, []byte("payload"), 0o644); err != nil {
		t.Fatalf("WriteFileAtomicOnce should tolerate existing destination: %v", err)
	}
	if info, err := os.Stat(dest); err != nil || !info.IsDir() {
		t.Fatalf("destination changed unexpectedly: %v %v", info, err)
	}
}

func TestBaseEnvWhitelistAndIsolatedTemp(t *testing.T) {
	t.Setenv("AGORE_EVAL_SECRET_TEST", "do-not-leak")
	t.Setenv("PATH", "/usr/bin:/bin")
	home, tmp, cleanup, err := NewIsolatedTemp("agore-eval-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		t.Fatalf("home dir = %v err=%v", info, err)
	}
	env := strings.Join(BaseEnv(home, tmp), "\n")
	if strings.Contains(env, "AGORE_EVAL_SECRET_TEST") || strings.Contains(env, "do-not-leak") {
		t.Fatalf("BaseEnv leaked host environment:\n%s", env)
	}
	for _, want := range []string{"HOME=" + home, "TMPDIR=" + tmp, "PATH=/usr/bin:/bin"} {
		if !strings.Contains(env, want) {
			t.Fatalf("BaseEnv missing %q:\n%s", want, env)
		}
	}
	cleanup()
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("cleanup left home dir: %v", err)
	}
}
