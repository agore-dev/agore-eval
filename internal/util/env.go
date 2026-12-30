package util

import (
	"os"
	"path/filepath"
	"runtime"
)

// NewIsolatedTemp creates an isolated HOME and TMPDIR outside the workspace
// so subprocesses never inherit the host user's home directory. The cleanup
// function removes the whole isolated tree.
func NewIsolatedTemp(prefix string) (home, tmp string, cleanup func(), err error) {
	root := os.TempDir()
	// Prefer the system temp root over a caller-controlled TMPDIR so the
	// isolated directories never live inside the host's configured TMPDIR.
	if runtime.GOOS != "windows" {
		if info, statErr := os.Stat("/tmp"); statErr == nil && info.IsDir() {
			root = "/tmp"
		}
	}
	base, err := os.MkdirTemp(root, prefix)
	if err != nil {
		return "", "", nil, err
	}
	home = filepath.Join(base, "home")
	tmp = filepath.Join(base, "tmp")
	if err := os.MkdirAll(home, 0o700); err != nil {
		_ = os.RemoveAll(base)
		return "", "", nil, err
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		_ = os.RemoveAll(base)
		return "", "", nil, err
	}
	return home, tmp, func() { _ = os.RemoveAll(base) }, nil
}

// BaseEnv returns a strict minimal environment whitelist for subprocesses:
// PATH, LANG, LC_ALL from the host plus isolated HOME and TMPDIR values.
func BaseEnv(home, tmp string) []string {
	out := make([]string, 0, 8)
	for _, k := range []string{"PATH", "LANG", "LC_ALL"} {
		if v, ok := os.LookupEnv(k); ok {
			out = append(out, k+"="+v)
		}
	}
	out = append(out, "HOME="+home, "TMPDIR="+tmp)
	if runtime.GOOS == "windows" {
		for _, k := range []string{"SYSTEMROOT", "COMSPEC", "PATHEXT"} {
			if v, ok := os.LookupEnv(k); ok {
				out = append(out, k+"="+v)
			}
		}
		out = append(out, "TEMP="+tmp, "TMP="+tmp)
	}
	return out
}
