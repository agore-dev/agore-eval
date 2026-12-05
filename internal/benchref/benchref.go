// Package benchref parses benchmark references. A reference is either a local
// path (must start with ./, ../, /, ~/, .\, or a drive letter) or a remote
// org/repo identifier. A trailing @version is an exact semver.
package benchref

import (
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

type Kind string

const (
	Path Kind = "path"
	Repo Kind = "repo"
)

type Ref struct {
	Kind    Kind
	Path    string // Kind == Path
	Repo    string // Kind == Repo, org/repo
	Version string // canonical semver without leading v; empty for a path
}

var (
	driveRE   = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	versionRE = regexp.MustCompile(`^v?\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
)

// Parse parses a benchmark reference.
func Parse(arg string) (Ref, error) {
	if strings.TrimSpace(arg) == "" {
		return Ref{}, fmt.Errorf("benchmark reference is required")
	}
	if isPath(arg) {
		path, version, err := splitVersion(arg, true)
		if err != nil {
			return Ref{}, err
		}
		return Ref{Kind: Path, Path: path, Version: version}, nil
	}
	name, version, err := splitVersion(arg, false)
	if err != nil {
		return Ref{}, err
	}
	if version == "" {
		return Ref{}, fmt.Errorf("remote benchmark reference %q requires an explicit @version", name)
	}
	parts := strings.Split(name, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return Ref{}, fmt.Errorf("invalid benchmark reference %q: use ./path or org/repo", arg)
	}
	return Ref{Kind: Repo, Repo: name, Version: version}, nil
}

func isPath(arg string) bool {
	for _, prefix := range []string{"./", "../", "/", "~/", ".\\", "..\\"} {
		if strings.HasPrefix(arg, prefix) {
			return true
		}
	}
	return driveRE.MatchString(arg)
}

func splitVersion(arg string, path bool) (string, string, error) {
	i := strings.LastIndex(arg, "@")
	if i < 0 {
		return arg, "", nil
	}
	name, suffix := arg[:i], arg[i+1:]
	if strings.EqualFold(suffix, "latest") {
		return "", "", fmt.Errorf("@latest is not supported; use an exact version")
	}
	if path && !looksLikeVersion(suffix) {
		return arg, "", nil
	}
	if name == "" {
		return "", "", fmt.Errorf("benchmark reference is missing a name before @")
	}
	if suffix == "" {
		return "", "", fmt.Errorf("empty version after @")
	}
	version, ok := normalizeVersion(suffix)
	if !ok {
		return "", "", fmt.Errorf("invalid version %q (want vMAJOR.MINOR.PATCH)", suffix)
	}
	return name, version, nil
}

func looksLikeVersion(s string) bool {
	if s == "" {
		return false
	}
	if s[0] >= '0' && s[0] <= '9' {
		return true
	}
	return len(s) > 1 && (s[0] == 'v' || s[0] == 'V') && s[1] >= '0' && s[1] <= '9'
}

func normalizeVersion(s string) (string, bool) {
	if !versionRE.MatchString(s) {
		return "", false
	}
	if !strings.HasPrefix(s, "v") {
		s = "v" + s
	}
	if !semver.IsValid(s) {
		return "", false
	}
	return strings.TrimPrefix(semver.Canonical(s), "v"), true
}

// Compare returns -1, 0, or 1 for two canonical versions.
func Compare(a, b string) int {
	return semver.Compare("v"+a, "v"+b)
}

// IsValidVersion reports whether s is a complete semver (v prefix optional).
func IsValidVersion(s string) bool {
	_, ok := normalizeVersion(s)
	return ok
}
