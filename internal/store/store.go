package store

import (
	"bufio"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/util"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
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
func validRunID(id string) bool {
	return id != "" && id != "." && id != ".." && filepath.Base(id) == id && !strings.ContainsAny(id, `/\`)
}
func safeJoinUnder(base, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" {
		return "", fmt.Errorf("store: empty relative path")
	}
	if filepath.IsAbs(rel) {
		return "", fmt.Errorf("store: path %q must be relative", rel)
	}
	clean := filepath.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("store: path %q escapes directory", rel)
	}
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == ".." {
			return "", fmt.Errorf("store: path %q escapes directory", rel)
		}
	}
	full := filepath.Join(base, clean)
	within, err := filepath.Rel(base, full)
	if err != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("store: path %q escapes directory", rel)
	}
	return full, nil
}
func (s *Store) RunDir(runID string) string {
	if !validRunID(runID) {
		runID = "_invalid"
	}
	return filepath.Join(s.Dir, runID)
}
func (s *Store) runDir(runID string) (string, error) {
	if !validRunID(runID) {
		return "", fmt.Errorf("store: invalid run id %q", runID)
	}
	return filepath.Join(s.Dir, runID), nil
}
func (s *Store) resultsPath(run *core.Run) (string, error) {
	if run == nil {
		return "", fmt.Errorf("store: run is required")
	}
	dir, err := s.runDir(run.ID)
	if err != nil {
		return "", err
	}
	name := run.ResultsFile
	if name == "" {
		name = ResultsFile
	}
	return safeJoinUnder(dir, name)
}
func (s *Store) Create(run *core.Run) error {
	dir, err := s.runDir(run.ID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if run.ResultsFile == "" {
		run.ResultsFile = ResultsFile
	}
	resultsPath, err := safeJoinUnder(dir, run.ResultsFile)
	if err != nil {
		return err
	}
	if err := util.WriteJSON(filepath.Join(dir, RunFile), run); err != nil {
		return err
	}
	f, err := os.OpenFile(resultsPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}
func (s *Store) Append(run *core.Run, result *core.Result) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	path, err := s.resultsPath(run)
	if err != nil {
		return err
	}
	clean := *result
	clean.Error = redact.Redact(clean.Error)
	clean.Final = redact.Redact(clean.Final)
	if len(result.Scores) > 0 {
		clean.Scores = append([]core.Score(nil), result.Scores...)
		for i := range clean.Scores {
			clean.Scores[i].Rationale = redact.Redact(clean.Scores[i].Rationale)
		}
	}
	b, err := json.Marshal(&clean)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}
func (s *Store) Finish(run *core.Run) error {
	dir, err := s.runDir(run.ID)
	if err != nil {
		return err
	}
	return util.WriteJSON(filepath.Join(dir, RunFile), run)
}
func (s *Store) Results(run *core.Run) ([]core.Result, error) {
	path, err := s.resultsPath(run)
	if err != nil {
		return nil, err
	}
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
func (s *Store) withinStore(p string) bool {
	base, err := filepath.Abs(s.Dir)
	if err != nil {
		return false
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(base, abs)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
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
	for _, part := range strings.Split(filepath.ToSlash(ref), "/") {
		if part == ".." {
			return "", fmt.Errorf("run %q escapes runs directory", ref)
		}
	}
	if info, err := os.Stat(ref); err == nil {
		if s.withinStore(ref) {
			if info.IsDir() {
				if _, err := os.Stat(filepath.Join(ref, RunFile)); err == nil {
					return ref, nil
				}
			}
			if filepath.Base(ref) == RunFile {
				return filepath.Dir(ref), nil
			}
		} else {
			return "", fmt.Errorf("run %q escapes runs directory", ref)
		}
	}
	candidate, err := safeJoinUnder(s.Dir, ref)
	if err != nil {
		return "", fmt.Errorf("run %q: %w", ref, err)
	}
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
func (s *Store) WriteFile(run *core.Run, name string, b []byte) (string, error) {
	dir, err := s.runDir(run.ID)
	if err != nil {
		return "", err
	}
	path, err := safeJoinUnder(dir, name)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

var Now = time.Now
