package drivers

import (
	"github.com/agore-dev/agore-eval/internal/config"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type workspaceTreeEntry struct {
	path  string
	isDir bool
}

func workspaceTreePrompt(workspace, skillDir string, maxEntries int) string {
	entries := collectWorkspaceTree(workspace, skillDir)
	if len(entries) == 0 {
		return ""
	}
	if maxEntries <= 0 {
		maxEntries = config.DefaultWorkspaceTreeMaxEntries
	}
	totalFiles, totalDirs := 0, 0
	for _, e := range entries {
		if e.isDir {
			totalDirs++
		} else {
			totalFiles++
		}
	}
	shown := entries
	truncated := 0
	if len(shown) > maxEntries {
		truncated = len(shown) - maxEntries
		shown = shown[:maxEntries]
	}
	var b strings.Builder
	b.WriteString("Workspace files (")
	b.WriteString(pluralCount(totalFiles, "file", "files"))
	b.WriteString(", ")
	b.WriteString(pluralCount(totalDirs, "directory", "directories"))
	b.WriteString("):\n")
	for _, e := range shown {
		b.WriteString("- ")
		b.WriteString(e.path)
		if e.isDir {
			b.WriteString("/")
		}
		b.WriteString("\n")
	}
	if truncated > 0 {
		b.WriteString("- ... (")
		b.WriteString(strconv.Itoa(truncated))
		b.WriteString(" more entries truncated)\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func pluralCount(n int, singular string, plural ...string) string {
	word := singular
	if n != 1 && len(plural) > 0 {
		word = plural[0]
	}
	return strconv.Itoa(n) + " " + word
}

func collectWorkspaceTree(workspace, skillDir string) []workspaceTreeEntry {
	if strings.TrimSpace(workspace) == "" {
		return nil
	}
	skillRel := ""
	if strings.TrimSpace(skillDir) != "" {
		absWS, errWS := filepath.Abs(workspace)
		absSkill, errSkill := filepath.Abs(skillDir)
		if errWS == nil && errSkill == nil {
			if rel, err := filepath.Rel(absWS, absSkill); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				skillRel = filepath.ToSlash(rel)
			}
		}
	}
	var entries []workspaceTreeEntry
	_ = filepath.WalkDir(workspace, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if path == workspace {
			return nil
		}
		rel, err := filepath.Rel(workspace, path)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if skillRel != "" && (rel == skillRel || strings.HasPrefix(rel, skillRel+"/")) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if workspaceTreeExcluded(d.Name(), d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		entries = append(entries, workspaceTreeEntry{path: rel, isDir: d.IsDir()})
		return nil
	})
	sort.Slice(entries, func(i, j int) bool { return entries[i].path < entries[j].path })
	return entries
}

// workspaceTreeExcluded mirrors InstallSkill's metadata filter and additionally
// hides common dependency/cache directories and generated MCP config files.
func workspaceTreeExcluded(name string, isDir bool) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch name {
	case "node_modules", "__pycache__", "evals", "tests":
		return true
	}
	if isDir {
		return false
	}
	matched, err := filepath.Match("*_test.*", name)
	return err == nil && matched
}
