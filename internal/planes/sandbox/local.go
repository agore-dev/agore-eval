package sandbox

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func PrepareWorkspace(root, fixture, runID, caseID string) (string, func(), error) {
	if root == "" { root = os.TempDir() }
	dir, err := os.MkdirTemp(root, "agore-eval-"+runID+"-"+caseID+"-")
	if err != nil { return "", nil, err }
	cleanup := func() { _ = os.RemoveAll(dir) }
	if fixture == "" { return dir, cleanup, nil }
	if err := copyDir(fixture, dir); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("copy fixture: %w", err)
	}
	return dir, cleanup, nil
}
func copyDir(src, dst string) error {
	return copyDirFiltered(src, dst, nil)
}
func copyDirFiltered(src, dst string, skip func(rel string, isDir bool) bool) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil { return err }
		rel, err := filepath.Rel(src, path)
		if err != nil { return err }
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) { return fmt.Errorf("fixture path escapes source: %s", path) }
		if skip != nil && rel != "." && skip(rel, info.IsDir()) {
			if info.IsDir() { return filepath.SkipDir }
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.Mode()&os.ModeSymlink != 0 { return fmt.Errorf("fixture symlink is not allowed: %s", path) }
		if info.IsDir() { return os.MkdirAll(target, info.Mode().Perm()) }
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil { return err }
		in, err := os.Open(path)
		if err != nil { return err }
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		in.Close()
		if copyErr != nil { return copyErr }
		return closeErr
	})
}
func InstallSkill(workspace, skillPath, installDir, name string) (string, error) {
	if skillPath == "" { return "", nil }
	if installDir == "" { installDir = ".agore-eval/skills" }
	clean := filepath.Clean(installDir)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) { return "", fmt.Errorf("skill install dir %q must be relative to the workspace", installDir) }
	if name == "" { name = filepath.Base(skillPath) }
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." { return "", fmt.Errorf("skill name %q is not a valid directory name", name) }
	dst := filepath.Join(workspace, clean, name)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil { return "", err }
	if err := copyDirFiltered(skillPath, dst, SkipSkillEntry); err != nil { return "", err }
	return dst, nil
}
// SkipSkillEntry mirrors agore-skill's filefilter funnel so evaluation
// metadata, tests, and VCS metadata never leak into the subject sandbox.
func SkipSkillEntry(rel string, isDir bool) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, p := range parts {
		if strings.HasPrefix(p, ".") || p == "evals" || p == "tests" || p == "__pycache__" { return true }
	}
	if isDir { return false }
	matched, err := filepath.Match("*_test.*", filepath.Base(rel))
	return err == nil && matched
}

func skipSkillEntry(rel string, isDir bool) bool { return SkipSkillEntry(rel, isDir) }
