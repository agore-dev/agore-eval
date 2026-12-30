package session

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/agore-dev/agore-eval/internal/util"
)

// Materialize copies a session directory into destDir and writes a fresh
// manifest (typically with the current result's session ID). It is used when
// replaying a recorded session into a new self-contained run directory.
func Materialize(srcDir, destDir string, m Manifest) error {
	if strings.TrimSpace(srcDir) == "" {
		return fmt.Errorf("session: source directory is empty")
	}
	if m.Schema == "" {
		m.Schema = Schema
	}
	if m.SessionID == "" {
		m.SessionID = util.NewID("ses")
	}
	if m.TraceID == "" {
		m.TraceID = util.NewID("tr")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	err := filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("session: refuses non-regular entry %q", path)
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if filepath.ToSlash(rel) == "manifest.json" {
			return nil
		}
		clean := filepath.Clean(rel)
		if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return fmt.Errorf("session: unsafe path %q", rel)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		target := filepath.Join(destDir, clean)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, b, 0o644); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	return util.WriteJSON(filepath.Join(destDir, "manifest.json"), m)
}
