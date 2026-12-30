package graders

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
)

func TestCommandScriptInfoInterpreterModeAndStableArgs(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "grader", "score.py")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("print(1)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "output.txt")
	args := map[string]any{"command": []string{"python3", "grader/score.py", marker}}
	fileHash, dirHash := CommandScriptInfo(dir, "", args)
	if fileHash == "" || dirHash == "" {
		t.Fatalf("interpreter mode hashes = %q / %q", fileHash, dirHash)
	}
	// Runtime output arguments outside the benchmark directory must not
	// perturb script hashes.
	if err := os.WriteFile(marker, []byte("runtime"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileHash2, dirHash2 := CommandScriptInfo(dir, "", args)
	if fileHash2 != fileHash || dirHash2 != dirHash {
		t.Fatal("runtime output file changed command script hash")
	}
	if err := os.WriteFile(script, []byte("print(2)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fileHash3, dirHash3 := CommandScriptInfo(dir, "", args)
	if fileHash3 == fileHash || dirHash3 == dirHash {
		t.Fatal("script change did not invalidate hashes")
	}
}

func TestGradeFileRejectsSymlinkEscape(t *testing.T) {
	ws := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("TOP-SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(ws, "out.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	gc := &core.GradeContext{Workspace: ws}
	s, err := (Builtin{Ref: "file_contains", Args: map[string]any{"path": "out.txt", "text": "TOP-SECRET"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 0 || s.Label == "pass" {
		t.Fatalf("symlink escape passed file grader: %+v", s)
	}
}

func TestResolveRubricDoesNotFallbackToWorkspace(t *testing.T) {
	baseDir := t.TempDir()
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "rubric.md"), []byte("UNTRUSTED-WORKSPACE-RUBRIC"), 0o644); err != nil {
		t.Fatal(err)
	}
	client := &fakeJudgeClient{}
	gc := &core.GradeContext{
		Case: core.CaseSpec{Input: "q"}, Final: "a", BaseDir: baseDir, Workspace: ws, Judge: client,
	}
	s, err := (Builtin{Ref: "llm_judge", Args: map[string]any{"model": "m", "rubric": "./rubric.md"}}).Grade(context.Background(), gc)
	if err != nil || s.Status != "scored" {
		t.Fatalf("score = %+v err=%v", s, err)
	}
	if strings.Contains(client.prompt, "UNTRUSTED-WORKSPACE-RUBRIC") {
		t.Fatalf("rubric fell back to untrusted workspace:\n%s", client.prompt)
	}
	if !strings.Contains(client.prompt, "./rubric.md") {
		t.Fatalf("rubric literal path missing from prompt:\n%s", client.prompt)
	}
}

func TestJudgeWorkspaceFilesSkipsSymlinkEscape(t *testing.T) {
	ws := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("OUTSIDE-SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(ws, "secret.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "ok.txt"), []byte("SAFE-CONTENT"), 0o644); err != nil {
		t.Fatal(err)
	}
	gc := &core.GradeContext{Workspace: ws}
	got := judgeWorkspaceFiles(gc, []string{"*.txt"}, 1<<20)
	if strings.Contains(got, "OUTSIDE-SECRET") {
		t.Fatalf("judge files followed symlink outside workspace:\n%s", got)
	}
	if !strings.Contains(got, "SAFE-CONTENT") {
		t.Fatalf("judge files missing regular file:\n%s", got)
	}
}

func TestMatchGlobSegmentsMemoized(t *testing.T) {
	pattern := strings.Repeat("**/", 25) + "target.txt"
	name := strings.Repeat("seg/", 40) + "target.txt"
	start := time.Now()
	if !matchGlob(pattern, name) {
		t.Fatal("expected glob match")
	}
	if time.Since(start) > time.Second {
		t.Fatalf("matchGlob took too long: %s", time.Since(start))
	}
	if matchGlob(pattern, strings.Repeat("seg/", 40)+"other.txt") {
		t.Fatal("unexpected glob match")
	}
}

func TestCommandGraderIsolatesHomeAndTemp(t *testing.T) {
	hostHome := filepath.Join(t.TempDir(), "host-home")
	hostTmp := filepath.Join(t.TempDir(), "host-tmp")
	if err := os.MkdirAll(hostHome, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(hostTmp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", hostHome)
	t.Setenv("TMPDIR", hostTmp)
	dir := t.TempDir()
	script := filepath.Join(dir, "check.sh")
	body := fmt.Sprintf(`#!/bin/sh
cat >/dev/null
if [ "$HOME" != %q ] && [ "$TMPDIR" != %q ] && [ -d "$HOME" ] && [ -d "$TMPDIR" ]; then
  printf '{"value":1,"label":"pass","rationale":"isolated"}'
else
  printf '{"value":0,"label":"fail","rationale":"host env leaked: HOME=%s TMPDIR=%s"}'
fi
`, hostHome, hostTmp, "$HOME", "$TMPDIR")
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	gc := &core.GradeContext{Workspace: ws, BaseDir: dir, Final: "done"}
	s, err := (Builtin{Ref: "command", Args: map[string]any{"command": []any{"./check.sh"}}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 1 || s.Label != "pass" {
		t.Fatalf("command grader leaked host env: %+v", s)
	}
}
