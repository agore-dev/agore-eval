// Package store persists evaluation runs as one directory per run:
//
//	<out>/<run-id>/run.json
//	<out>/<run-id>/results.jsonl
package store

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
)

const (
	RunFile     = "run.json"
	ResultsFile = "results.jsonl"
)

type Store struct {
	Dir string
	mu  sync.Mutex
}

func New(dir string) *Store {
	if dir == "" {
		dir = "runs"
	}
	return &Store{Dir: dir}
}

func (s *Store) RunDir(runID string) string {
	return filepath.Join(s.Dir, filepath.Base(runID))
}

// Create writes the run metadata and creates the results file.
func (s *Store) Create(run *core.Run) error {
	dir := s.RunDir(run.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if run.ResultsFile == "" {
		run.ResultsFile = ResultsFile
	}
	if err := writeJSON(filepath.Join(dir, RunFile), run); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, run.ResultsFile), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

// Append adds one result to the run's JSONL file.
func (s *Store) Append(run *core.Run, result *core.Result) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.RunDir(run.ID), run.ResultsFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// Finish updates the run metadata with its finish time.
func (s *Store) Finish(run *core.Run) error {
	return writeJSON(filepath.Join(s.RunDir(run.ID), RunFile), run)
}

// Results reads all results of a run.
func (s *Store) Results(run *core.Run) ([]core.Result, error) {
	path := filepath.Join(s.RunDir(run.ID), run.ResultsFile)
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []core.Result
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 64*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r core.Result
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("decode %s: %w", path, err)
		}
		out = append(out, r)
	}
	return out, sc.Err()
}

// Load reads a run by id, directory, run.json path, or "latest".
func (s *Store) Load(ref string) (*core.Run, error) {
	dir, err := s.Resolve(ref)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(dir, RunFile))
	if err != nil {
		return nil, err
	}
	var run core.Run
	if err := json.Unmarshal(b, &run); err != nil {
		return nil, err
	}
	if run.ResultsFile == "" {
		run.ResultsFile = ResultsFile
	}
	return &run, nil
}

// Resolve maps a reference to a run directory.
func (s *Store) Resolve(ref string) (string, error) {
	if ref == "" || ref == "latest" {
		runs, err := s.List()
		if err != nil {
			return "", err
		}
		if len(runs) == 0 {
			return "", fmt.Errorf("no runs found in %s", s.Dir)
		}
		return s.RunDir(runs[0].ID), nil
	}
	if info, err := os.Stat(ref); err == nil {
		if info.IsDir() {
			if _, err := os.Stat(filepath.Join(ref, RunFile)); err == nil {
				return ref, nil
			}
		}
		if filepath.Base(ref) == RunFile {
			return filepath.Dir(ref), nil
		}
	}
	candidate := filepath.Join(s.Dir, filepath.Base(ref))
	if info, err := os.Stat(candidate); err == nil && info.IsDir() {
		return candidate, nil
	}
	runs, err := s.List()
	if err != nil {
		return "", err
	}
	for _, run := range runs {
		if run.ID == ref {
			return s.RunDir(run.ID), nil
		}
	}
	return "", fmt.Errorf("run %q not found in %s", ref, s.Dir)
}

// List returns run metadata sorted newest first.
func (s *Store) List() ([]core.Run, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []core.Run
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, e.Name(), RunFile))
		if err != nil {
			continue
		}
		var run core.Run
		if err := json.Unmarshal(b, &run); err != nil {
			continue
		}
		if run.ResultsFile == "" {
			run.ResultsFile = ResultsFile
		}
		out = append(out, run)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].ID > out[j].ID
		}
		return out[i].StartedAt.After(out[j].StartedAt)
	})
	return out, nil
}

// WriteFile writes a report artifact into the run directory.
func (s *Store) WriteFile(run *core.Run, name string, b []byte) (string, error) {
	path := filepath.Join(s.RunDir(run.ID), name)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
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

// Now is a test seam for run timestamps.
var Now = time.Now
