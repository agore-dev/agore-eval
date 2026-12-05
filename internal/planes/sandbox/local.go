package sandbox

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// PrepareWorkspace creates an isolated workspace for a case. If fixture is
// non-empty it is copied into the workspace; otherwise an empty temp dir is
// returned. The caller owns cleanup.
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
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("fixture path escapes source: %s", path)
		}
		target := filepath.Join(dst, rel)
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("fixture symlink is not allowed: %s", path)
		}
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
		if err != nil {
			in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		in.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
}

// Diff returns a simple file -> size/hash summary for the workspace.
func Diff(dir string) (map[string]int64, error) {
	out := map[string]int64{}
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		out[rel] = info.Size()
		return nil
	})
	return out, err
}

// InstallSkill copies a skill package into installDir under the workspace and
// returns the destination path. installDir must stay inside the workspace.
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
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	if err := copyDir(skillPath, dst); err != nil {
		return "", err
	}
	return dst, nil
}
