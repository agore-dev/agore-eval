package inspect

import (
	"net/url"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func relativePath(workspace, path string) string {
	if path == "" {
		return ""
	}
	if workspace != "" {
		if rel, err := filepath.Rel(workspace, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(path)
}

func fileURI(path string) string {
	if path == "" {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}).String()
}

func artifactLocation(workspace, path string) (string, string) {
	rel := relativePath(workspace, path)
	if rel != "" && !filepath.IsAbs(rel) && rel != ".." && !strings.HasPrefix(rel, "../") {
		return rel, "%SRCROOT%"
	}
	return fileURI(path), ""
}

func withTrailingSlash(path string) string {
	if path == "" || strings.HasSuffix(path, "/") {
		return path
	}
	return path + "/"
}

func shortCommit(commit string) string {
	if commit == "" || commit == "none" || commit == "unknown" {
		return "none"
	}
	if len(commit) > 8 {
		return commit[:8]
	}
	return commit
}

func shortHash(hash string) string {
	if len(hash) > 12 {
		return hash[:12]
	}
	return hash
}

func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= width {
		return s
	}
	return ansi.Truncate(s, width, "…")
}
