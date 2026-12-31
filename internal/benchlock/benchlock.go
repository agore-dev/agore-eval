package benchlock

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/dataset"
	"github.com/agore-dev/agore-eval/internal/util"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const Schema = "agore-eval.benchmark-lock/v1"

type File struct {
	Schema string            `json:"schema"`
	Data   *Data             `json:"data,omitempty"`
	Local  map[string]string `json:"local,omitempty"`
}
type Data struct {
	Repo     string `json:"repo"`
	Revision string `json:"revision"`
	Config   string `json:"config,omitempty"`
	Split    string `json:"split,omitempty"`
	Rows     int    `json:"rows,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
}

func Path(benchmarkPath string) string {
	return filepath.Join(filepath.Dir(benchmarkPath), "benchmark.lock.json")
}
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
func Save(path string, f *File) error {
	if f.Schema == "" {
		f.Schema = Schema
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return util.WriteFileAtomic(path, b, 0o644)
}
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
func LocalFiles(dir string, extra ...string) ([]string, error) {
	var files []string
	for _, name := range []string{"benchmark.yaml", "benchmark.yml"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && !info.IsDir() {
			files = append(files, name)
			break
		}
	}
	for _, path := range extra {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		var abs string
		if filepath.IsAbs(path) {
			abs = path
		} else if _, err := os.Stat(filepath.Join(dir, path)); err == nil {
			abs, _ = filepath.Abs(filepath.Join(dir, path))
		} else {
			abs, _ = filepath.Abs(path)
		}
		absDir, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(absDir, abs)
		if err != nil {
			return nil, err
		}
		files = append(files, filepath.ToSlash(rel))
	}
	err := filepath.Walk(filepath.Join(dir, "grader"), func(path string, info os.FileInfo, err error) error {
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
		if info.Name() == ".DS_Store" {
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
	dedup := files[:0]
	for i, f := range files {
		if i > 0 && f == files[i-1] {
			continue
		}
		dedup = append(dedup, f)
	}
	return dedup, nil
}
func ScanLocal(dir string, extra ...string) (map[string]string, error) {
	files, err := LocalFiles(dir, extra...)
	if err != nil {
		return nil, err
	}
	return HashFiles(dir, files)
}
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

// Extra returns files present in got but not recorded in want, sorted.
func Extra(want, got map[string]string) []string {
	var extra []string
	for k := range got {
		if _, ok := want[k]; !ok {
			extra = append(extra, k)
		}
	}
	sort.Strings(extra)
	return extra
}
func HashBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

type SyncData struct {
	Source string
	Repo   string
	Config string
	Split  string
	Limit  int
	Path   string
}
type SyncOptions struct {
	Path      string
	SourceDir string
	Name      string
	Data      *SyncData
	Apply     bool
	Offline   bool
}
type Change struct {
	Channel string
	Item    string
	Detail  string
}
type SyncReport struct {
	Path    string
	Name    string
	Applied bool
	Clean   bool
	Changes []Change
}

func Sync(ctx context.Context, opts SyncOptions) (*SyncReport, error) {
	lockPath := Path(opts.Path)
	lock, err := Load(lockPath)
	if err != nil {
		return nil, err
	}
	rep := &SyncReport{Path: opts.Path, Name: opts.Name}
	var extra []string
	if opts.Data != nil && opts.Data.Path != "" {
		extra = append(extra, opts.Data.Path)
	}
	if opts.Apply {
		if lock == nil {
			lock = &File{Schema: Schema}
		}
		if opts.Data != nil && opts.Data.Source == "huggingface" {
			if opts.Offline {
				if lock.Data == nil {
					return nil, fmt.Errorf("--apply for a huggingface benchmark requires network access")
				}
			} else if err := applyData(ctx, opts.Data, lock, rep); err != nil {
				return nil, err
			}
		}
		local, err := ScanLocal(opts.SourceDir, extra...)
		if err != nil {
			return nil, err
		}
		lock.Local = local
		if err := Save(lockPath, lock); err != nil {
			return nil, err
		}
		rep.Applied = true
		rep.Clean = true
		return rep, nil
	}
	if lock == nil {
		rep.Changes = append(rep.Changes, Change{Channel: "lock", Item: opts.Name, Detail: "benchmark.lock.json is missing"})
		return rep, nil
	}
	got, err := ScanLocal(opts.SourceDir, extra...)
	if err != nil {
		return nil, err
	}
	changed, missing := Compare(lock.Local, got)
	for _, k := range changed {
		rep.Changes = append(rep.Changes, Change{Channel: "local", Item: k, Detail: "modified since lock"})
	}
	for _, k := range missing {
		rep.Changes = append(rep.Changes, Change{Channel: "local", Item: k, Detail: "missing"})
	}
	for _, k := range Extra(lock.Local, got) {
		rep.Changes = append(rep.Changes, Change{Channel: "local", Item: k, Detail: "not recorded in lock"})
	}
	if !opts.Offline && opts.Data != nil && opts.Data.Source == "huggingface" {
		if err := checkData(ctx, opts.Data, lock, rep); err != nil {
			return nil, err
		}
	}
	sort.Slice(rep.Changes, func(i, j int) bool {
		if rep.Changes[i].Channel != rep.Changes[j].Channel {
			return rep.Changes[i].Channel < rep.Changes[j].Channel
		}
		return rep.Changes[i].Item < rep.Changes[j].Item
	})
	rep.Clean = len(rep.Changes) == 0
	return rep, nil
}
func applyData(ctx context.Context, d *SyncData, lock *File, rep *SyncReport) error {
	if d.Limit > 0 {
		return fmt.Errorf("data.select.limit cannot be combined with benchmark.lock.json; remove limit before sealing the lock")
	}
	if lock.Data == nil {
		lock.Data = &Data{Repo: d.Repo}
	}
	lock.Data.Repo = d.Repo
	revision := lock.Data.Revision
	if revision == "" {
		latest, err := dataset.LatestRevision(ctx, d.Repo)
		if err != nil {
			return err
		}
		revision = latest
	}
	src := dataset.Source{
		Source: "huggingface", Repo: d.Repo, Config: firstNonEmpty(d.Config, lock.Data.Config),
		Split: firstNonEmpty(d.Split, lock.Data.Split), Limit: d.Limit, Revision: revision, Refresh: true,
	}
	cfg, split, err := dataset.ResolveSplit(ctx, src)
	if err != nil {
		return err
	}
	src.Config, src.Split = cfg, split
	rows, err := dataset.Fetch(ctx, src)
	if err != nil {
		return fmt.Errorf("data at pinned revision may have changed; update benchmark.lock.json revision first: %w", err)
	}
	h, err := dataset.HashRows(rows)
	if err != nil {
		return err
	}
	if lock.Data.SHA256 != "" && lock.Data.SHA256 != h {
		rep.Changes = append(rep.Changes, Change{Channel: "data", Item: d.Repo, Detail: "hash resealed"})
	}
	lock.Data.Revision = revision
	lock.Data.Config = cfg
	lock.Data.Split = split
	lock.Data.Rows = len(rows)
	lock.Data.SHA256 = h
	return nil
}
func checkData(ctx context.Context, d *SyncData, lock *File, rep *SyncReport) error {
	if lock.Data == nil {
		rep.Changes = append(rep.Changes, Change{Channel: "data", Item: d.Repo, Detail: "not pinned in lock"})
		return nil
	}
	if lock.Data.Rows == 0 || lock.Data.SHA256 == "" {
		rep.Changes = append(rep.Changes, Change{Channel: "data", Item: lock.Data.Repo, Detail: "row count/hash not recorded"})
	}
	latest, err := dataset.LatestRevision(ctx, lock.Data.Repo)
	if err != nil {
		return err
	}
	if latest != lock.Data.Revision {
		rep.Changes = append(rep.Changes, Change{Channel: "data", Item: lock.Data.Repo, Detail: fmt.Sprintf("revision %s -> %s", short(lock.Data.Revision), short(latest))})
	}
	return nil
}
func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
