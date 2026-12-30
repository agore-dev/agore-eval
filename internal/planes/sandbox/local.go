package sandbox

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxCopyFiles = 10000
	maxCopyBytes = 256 << 20
)

func PrepareWorkspace(root, fixture, runID, caseID string) (string, func(), error) {
	if root == "" {
		root = os.TempDir()
	}
	dir, err := os.MkdirTemp(root, "agore-eval-"+runID+"-"+caseID+"-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	if fixture == "" {
		return dir, cleanup, nil
	}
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
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer root.Close()
	return copyDirFilteredRoot(src, root, ".", skip)
}

func copyDirFilteredRoot(src string, dstRoot *os.Root, dstPrefix string, skip func(rel string, isDir bool) bool) error {
	srcRoot, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer srcRoot.Close()
	files, total := 0, int64(0)
	return fs.WalkDir(srcRoot.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		rel := path.Clean(p)
		if rel == ".." || strings.HasPrefix(rel, "../") {
			return fmt.Errorf("fixture path escapes source: %s", p)
		}
		if skip != nil && skip(rel, d.IsDir()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := srcRoot.Lstat(rel)
		if err != nil {
			return err
		}
		target := rel
		if dstPrefix != "" && dstPrefix != "." {
			target = path.Join(dstPrefix, rel)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("fixture symlink is not allowed: %s", rel)
		}
		if info.IsDir() {
			return dstRoot.MkdirAll(target, info.Mode().Perm()|0o700)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("fixture non-regular file is not allowed: %s", rel)
		}
		files++
		if files > maxCopyFiles {
			return fmt.Errorf("fixture exceeds maximum file count (%d)", maxCopyFiles)
		}
		if info.Size() > maxCopyBytes-total {
			return fmt.Errorf("fixture exceeds maximum total size (%d bytes)", maxCopyBytes)
		}
		if dir := path.Dir(target); dir != "." {
			if err := dstRoot.MkdirAll(dir, 0o755); err != nil {
				return err
			}
		}
		in, err := srcRoot.Open(rel)
		if err != nil {
			return err
		}
		out, err := dstRoot.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			_ = in.Close()
			return err
		}
		remaining := maxCopyBytes - total
		n, copyErr := io.Copy(out, io.LimitReader(in, remaining+1))
		closeErr := out.Close()
		_ = in.Close()
		if copyErr != nil {
			return copyErr
		}
		if n > remaining {
			return fmt.Errorf("fixture exceeds maximum total size (%d bytes)", maxCopyBytes)
		}
		total += n
		_ = closeErr
		return nil
	})
}

func InstallSkill(workspace, skillPath, installDir, name string) (string, error) {
	if skillPath == "" {
		return "", nil
	}
	if installDir == "" {
		installDir = ".agore-eval/skills"
	}
	clean := filepath.Clean(installDir)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("skill install dir %q must be relative to the workspace", installDir)
	}
	if name == "" {
		name = filepath.Base(skillPath)
	}
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", fmt.Errorf("skill name %q is not a valid directory name", name)
	}
	dst := filepath.Join(workspace, clean, name)
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return "", err
	}
	defer root.Close()
	dstRel := path.Join(filepath.ToSlash(clean), name)
	if err := root.MkdirAll(dstRel, 0o755); err != nil {
		return "", err
	}
	if err := copyDirFilteredRoot(skillPath, root, dstRel, SkipSkillEntry); err != nil {
		return "", err
	}
	return dst, nil
}

// SkipSkillEntry mirrors agore-skill's filefilter funnel so evaluation
// metadata, tests, and VCS metadata never leak into the subject sandbox.
func SkipSkillEntry(rel string, isDir bool) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, p := range parts {
		if strings.HasPrefix(p, ".") || p == "evals" || p == "tests" || p == "__pycache__" {
			return true
		}
	}
	if isDir {
		return false
	}
	matched, err := filepath.Match("*_test.*", filepath.Base(rel))
	return err == nil && matched
}

func skipSkillEntry(rel string, isDir bool) bool { return SkipSkillEntry(rel, isDir) }
