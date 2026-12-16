package inspect

import (
	"net/url"
	"path/filepath"
	"strings"
)

func relativePath(workspace, path string) string {
	if path == "" { return "" }
	if workspace != "" {
		if rel, err := filepath.Rel(workspace, path); err == nil { return strings.TrimPrefix(filepath.ToSlash(rel), "./") }
	}
	return strings.TrimPrefix(filepath.ToSlash(path), "./")
}
func fileURI(path string) string {
	if path == "" { return "" }
	abs, err := filepath.Abs(path)
	if err != nil { abs = path }
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}).String()
}
func artifactLocation(workspace, path string) (string, string) {
	rel := strings.TrimPrefix(relativePath(workspace, path), "/")
	if rel == "" { rel = filepath.Base(path) }
	if strings.HasPrefix(rel, "../") { return rel, "" }
	return rel, "%SRCROOT%"
}
