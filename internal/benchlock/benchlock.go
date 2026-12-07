// Package benchlock reads and writes benchmark.lock.json, the single source of
// truth for the upstream data revision and grader inputs of a benchmark.
package benchlock

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const Schema = "agore-eval.benchmark-lock/v1"

// File is the persisted lock.
type File struct {
	Schema   string            `json:"schema"`
	Data     *Data             `json:"data,omitempty"`
	Upstream []Upstream        `json:"upstream,omitempty"`
	Local    map[string]string `json:"local,omitempty"`
}

// Data pins one dataset revision and the hash of the rows that were read.
type Data struct {
	Repo     string `json:"repo"`
	Revision string `json:"revision"`
	Config   string `json:"config,omitempty"`
	Split    string `json:"split,omitempty"`
	Rows     int    `json:"rows,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
}

// Upstream pins files copied or referenced from another repository.
type Upstream struct {
	Kind  string            `json:"kind"`
	Repo  string            `json:"repo"`
	Ref   string            `json:"ref"`
	Files map[string]string `json:"files,omitempty"`
}

// Path returns the conventional lock path for a benchmark file.
func Path(benchmarkPath string) string {
	return filepath.Join(filepath.Dir(benchmarkPath), "benchmark.lock.json")
}

// Load reads a lock file. A missing file is not an error: it returns nil.
func Load(path string) (*File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if f.Schema == "" {
		f.Schema = Schema
	}
	if f.Schema != Schema {
		return nil, fmt.Errorf("%s: unsupported lock schema %q (want %s)", path, f.Schema, Schema)
	}
	return &f, nil
}

// Save writes a lock atomically.
func Save(path string, f *File) error {
	if f.Schema == "" {
		f.Schema = Schema
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// HashFile returns the lowercase hex SHA-256 of a file's contents.
func HashFile(path string) (string, error) {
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

// HashFiles hashes paths relative to dir. Missing files are an error.
func HashFiles(dir string, paths []string) (map[string]string, error) {
	out := make(map[string]string, len(paths))
	for _, p := range paths {
		rel := filepath.ToSlash(p)
		h, err := HashFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rel, err)
		}
		out[rel] = h
	}
	return out, nil
}

// LocalFiles returns the files that make up the benchmark contract and its
// grader, relative to the benchmark directory.
func LocalFiles(dir string) ([]string, error) {
	var files []string
	for _, name := range []string{"benchmark.yaml", "benchmark.yml"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			files = append(files, name)
			break
		}
	}
	graderDir := filepath.Join(dir, "grader")
	err := filepath.Walk(graderDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info.IsDir() {
			switch info.Name() {
			case ".git", ".venv", "__pycache__", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		switch info.Name() {
		case ".DS_Store":
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// ScanLocal hashes the benchmark contract and grader files.
func ScanLocal(dir string) (map[string]string, error) {
	files, err := LocalFiles(dir)
	if err != nil {
		return nil, err
	}
	return HashFiles(dir, files)
}

// Compare reports whether two hash maps differ, returning changed and missing
// keys relative to want.
func Compare(want, got map[string]string) (changed, missing []string) {
	for k, v := range want {
		gv, ok := got[k]
		if !ok {
			missing = append(missing, k)
			continue
		}
		if !strings.EqualFold(gv, v) {
			changed = append(changed, k)
		}
	}
	sort.Strings(changed)
	sort.Strings(missing)
	return changed, missing
}

// HashBytes returns the lowercase hex SHA-256 of b.
func HashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
