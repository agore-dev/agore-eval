package sandbox

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyDirCopiesFilesAndModes(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "run.sh"), []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	dst := t.TempDir()
	if err := copyDir(src, dst); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dst, "run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o100 == 0 {
		t.Fatalf("executable bit lost: %v", info.Mode())
	}
}

func TestInstallSkillFiltersEvalTestsDotfilesAndTestFiles(t *testing.T) {
	src := t.TempDir()
	files := []string{
		"SKILL.md",
		"references/guide.md",
		"references/nested/data.txt",
		"scripts/run.py",
		"assets/logo.bin",
	}
	for _, rel := range files {
		path := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { t.Fatal(err) }
		if err := os.WriteFile(path, []byte(rel), 0o644); err != nil { t.Fatal(err) }
	}
	skipped := []string{
		"evals/benchmark.yaml",
		"evals/rubrics/rubric.md",
		"evals/scripts/grade_x.py",
		"tests/test_skill.py",
		"__pycache__/skill.pyc",
		"scripts/__pycache__/run.pyc",
		".git/config",
		".DS_Store",
		"foo_test.py",
		"scripts/bar_test.go",
		"references/.hidden",
	}
	for _, rel := range skipped {
		path := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { t.Fatal(err) }
		if err := os.WriteFile(path, []byte("secret"), 0o644); err != nil { t.Fatal(err) }
	}
	ws := t.TempDir()
	dst, err := InstallSkill(ws, src, ".agore-eval/skills", "demo")
	if err != nil { t.Fatal(err) }
	if dst != filepath.Join(ws, ".agore-eval", "skills", "demo") {
		t.Fatalf("install dir = %q", dst)
	}
	for _, rel := range files {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s installed: %v", rel, err)
		}
	}
	for _, rel := range skipped {
		if _, err := os.Stat(filepath.Join(dst, filepath.FromSlash(rel))); !os.IsNotExist(err) {
			t.Fatalf("forbidden %s was installed (err=%v)", rel, err)
		}
	}
}

func TestCopyDirRejectsSymlinks(t *testing.T) {
	src := t.TempDir()
	target := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(target, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(src, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := copyDir(src, t.TempDir()); err == nil {
		t.Fatal("symlink fixture should be rejected")
	}
}
