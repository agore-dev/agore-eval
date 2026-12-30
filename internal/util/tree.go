package util

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// TreeHash computes a deterministic hash of a directory tree. Only the POSIX
// relative path, the executable bit (mode&0111 != 0), and file content SHA-256
// participate in the digest, so the result is stable across operating systems
// and independent of file timestamps, ownership, and non-executable permission
// bits. The optional skip callback mirrors sandbox filtering rules.
func TreeHash(root string, skip func(rel string, isDir bool) bool) (string, error) {
	if strings.TrimSpace(root) == "" {
		sum := sha256.Sum256(nil)
		return hex.EncodeToString(sum[:]), nil
	}
	info, err := os.Stat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", nil
	}
	var entries []string
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if skip != nil && skip(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		posix := filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			entries = append(entries, "l\x00"+posix+"\x00"+target+"\n")
		case info.IsDir():
			entries = append(entries, "d\x00"+posix+"\n")
		case info.Mode().IsRegular():
			exec := "0"
			if info.Mode()&0o111 != 0 {
				exec = "1"
			}
			sum, err := fileSHA256(path)
			if err != nil {
				return err
			}
			entries = append(entries, "f\x00"+posix+"\x00"+exec+"\x00"+sum+"\n")
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(entries)
	h := sha256.New()
	for _, entry := range entries {
		h.Write([]byte(entry))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func FileSHA256(path string) (string, error) { return fileSHA256(path) }
