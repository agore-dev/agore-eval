// Package syncbench checks and reseals benchmark.lock.json. It never advances
// an existing pin automatically: check reports drift, apply recomputes hashes
// for the pinned revisions and records local files.
package syncbench

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/agore-dev/agore-eval/internal/benchlock"
	"github.com/agore-dev/agore-eval/internal/benchref"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/dataset"
)

type Options struct {
	Path    string
	Version string
	Apply   bool
	Offline bool
}

type Change struct {
	Channel string
	Item    string
	Detail  string
}

type Report struct {
	Path           string
	Name           string
	CurrentVersion string
	TargetVersion  string
	Applied        bool
	Clean          bool
	Changes        []Change
}

const (
	githubAPI   = "https://api.github.com"
	githubRaw   = "https://raw.githubusercontent.com"
	httpTimeout = 60 * time.Second
)

var httpClient = &http.Client{Timeout: httpTimeout}

// Run checks or applies a benchmark lock.
func Run(ctx context.Context, opts Options) (*Report, error) {
	if opts.Apply && opts.Offline {
		return nil, fmt.Errorf("--apply requires network access; remove --offline")
	}
	bench, err := config.LoadBenchmarkFile(opts.Path)
	if err != nil {
		return nil, err
	}
	r := &Report{
		Path:           bench.SourcePath,
		Name:           bench.Metadata.Name,
		CurrentVersion: bench.Metadata.Version,
		TargetVersion:  opts.Version,
	}
	if r.CurrentVersion != "" && !benchref.IsValidVersion(r.CurrentVersion) {
		return nil, fmt.Errorf("current metadata.version %q is not semver; set it to MAJOR.MINOR.PATCH before sync", r.CurrentVersion)
	}
	if opts.Apply {
		if opts.Version == "" {
			return nil, fmt.Errorf("--apply requires a target version, for example ./benchmarks/apex@1.1.0")
		}
		if r.CurrentVersion != "" && benchref.Compare(r.CurrentVersion, opts.Version) >= 0 {
			return nil, fmt.Errorf("benchmark is already at %s; target must be greater", r.CurrentVersion)
		}
		return apply(ctx, bench, r)
	}
	if opts.Version != "" && r.CurrentVersion != "" && benchref.Compare(r.CurrentVersion, opts.Version) >= 0 {
		return nil, fmt.Errorf("target version %s must be greater than current %s", opts.Version, r.CurrentVersion)
	}
	return check(ctx, bench, r, opts.Offline)
}

func check(ctx context.Context, bench *config.Benchmark, r *Report, offline bool) (*Report, error) {
	if bench.Lock == nil {
		r.Changes = append(r.Changes, Change{Channel: "lock", Item: displayName(bench), Detail: "benchmark.lock.json is missing"})
		r.Clean = false
		return r, nil
	}
	checkLocal(bench, r)
	if !offline {
		if err := checkData(ctx, bench, r); err != nil {
			return nil, err
		}
		if err := checkUpstream(ctx, bench, r); err != nil {
			return nil, err
		}
	}
	sort.Slice(r.Changes, func(i, j int) bool {
		if r.Changes[i].Channel != r.Changes[j].Channel {
			return r.Changes[i].Channel < r.Changes[j].Channel
		}
		return r.Changes[i].Item < r.Changes[j].Item
	})
	r.Clean = len(r.Changes) == 0
	return r, nil
}

func displayName(b *config.Benchmark) string {
	if b.Metadata.Name != "" {
		return b.Metadata.Name
	}
	return b.SourcePath
}

func checkLocal(bench *config.Benchmark, r *Report) {
	got, err := benchlock.ScanLocal(bench.SourceDir)
	if err != nil {
		r.Changes = append(r.Changes, Change{Channel: "local", Item: "scan", Detail: err.Error()})
		return
	}
	changed, missing := benchlock.Compare(bench.Lock.Local, got)
	for _, k := range changed {
		r.Changes = append(r.Changes, Change{Channel: "local", Item: k, Detail: "modified since lock"})
	}
	for _, k := range missing {
		r.Changes = append(r.Changes, Change{Channel: "local", Item: k, Detail: "missing"})
	}
	for k := range got {
		if _, ok := bench.Lock.Local[k]; !ok {
			r.Changes = append(r.Changes, Change{Channel: "local", Item: k, Detail: "not recorded in lock"})
		}
	}
}

func checkData(ctx context.Context, bench *config.Benchmark, r *Report) error {
	lock := bench.Lock.Data
	if lock == nil {
		if bench.Data != nil && bench.Data.Source == "huggingface" {
			r.Changes = append(r.Changes, Change{Channel: "data", Item: bench.Data.Repo, Detail: "not pinned in lock"})
		}
		return nil
	}
	if lock.Repo == "" {
		r.Changes = append(r.Changes, Change{Channel: "data", Item: "lock.data.repo", Detail: "missing"})
		return nil
	}
	latest, err := dataset.LatestRevision(ctx, lock.Repo)
	if err != nil {
		return err
	}
	if lock.Revision != latest {
		r.Changes = append(r.Changes, Change{
			Channel: "data",
			Item:    lock.Repo,
			Detail:  fmt.Sprintf("revision %s -> %s", short(lock.Revision), short(latest)),
		})
	}
	if lock.Rows == 0 || lock.SHA256 == "" {
		r.Changes = append(r.Changes, Change{Channel: "data", Item: lock.Repo, Detail: "row count/hash not recorded"})
	}
	return nil
}

func checkUpstream(ctx context.Context, bench *config.Benchmark, r *Report) error {
	for _, up := range bench.Lock.Upstream {
		owner, repo, ok := parseGitHub(up.Repo)
		if !ok {
			r.Changes = append(r.Changes, Change{Channel: "upstream", Item: up.Repo, Detail: "unsupported host (only GitHub)"})
			continue
		}
		latest, err := githubLatest(ctx, owner, repo)
		if err != nil {
			return err
		}
		if up.Ref != "" && !sameRef(up.Ref, latest) {
			r.Changes = append(r.Changes, Change{
				Channel: "upstream",
				Item:    up.Repo,
				Detail:  fmt.Sprintf("ref %s -> %s", short(up.Ref), short(latest)),
			})
		}
		ref := latest
		for path, want := range up.Files {
			content, err := githubFile(ctx, owner, repo, ref, path)
			if err != nil {
				return err
			}
			got := hashBytes(content)
			if !strings.EqualFold(got, want) {
				r.Changes = append(r.Changes, Change{Channel: "upstream", Item: path, Detail: "content changed"})
			}
		}
	}
	return nil
}

func apply(ctx context.Context, bench *config.Benchmark, r *Report) (*Report, error) {
	oldBench, err := os.ReadFile(bench.SourcePath)
	if err != nil {
		return nil, err
	}
	var oldLock []byte
	if bench.LockPath != "" {
		oldLock, _ = os.ReadFile(bench.LockPath)
	}
	lock := bench.Lock
	if lock == nil {
		lock = &benchlock.File{Schema: benchlock.Schema}
	}
	if lock.Schema == "" {
		lock.Schema = benchlock.Schema
	}
	if err := applyData(ctx, bench, lock, r); err != nil {
		return nil, err
	}
	if err := applyUpstream(ctx, lock, r); err != nil {
		return nil, err
	}
	if err := setVersion(bench.SourcePath, r.TargetVersion); err != nil {
		return nil, err
	}
	local, err := benchlock.ScanLocal(bench.SourceDir)
	if err != nil {
		restore(bench.SourcePath, oldBench)
		return nil, err
	}
	lock.Local = local
	if err := benchlock.Save(bench.LockPath, lock); err != nil {
		restore(bench.SourcePath, oldBench)
		return nil, err
	}
	if _, err := config.LoadBenchmarkFile(bench.SourcePath); err != nil {
		restore(bench.SourcePath, oldBench)
		restore(bench.LockPath, oldLock)
		return nil, fmt.Errorf("updated benchmark is invalid: %w", err)
	}
	r.Applied = true
	r.Clean = true
	return r, nil
}

func applyData(ctx context.Context, bench *config.Benchmark, lock *benchlock.File, r *Report) error {
	if bench.Data == nil || bench.Data.Source != "huggingface" {
		return nil
	}
	if bench.Data.Limit > 0 {
		return fmt.Errorf("data.limit cannot be combined with benchmark.lock.json; remove limit before sealing the lock")
	}
	if lock.Data == nil {
		lock.Data = &benchlock.Data{Repo: bench.Data.Repo}
	}
	lock.Data.Repo = bench.Data.Repo
	revision := lock.Data.Revision
	if revision == "" {
		latest, err := dataset.LatestRevision(ctx, lock.Data.Repo)
		if err != nil {
			return err
		}
		revision = latest
	}
	src := dataset.Source{
		Source:   "huggingface",
		Repo:     lock.Data.Repo,
		Config:   firstNonEmpty(bench.Data.Config, lock.Data.Config),
		Split:    firstNonEmpty(bench.Data.Split, lock.Data.Split),
		Limit:    bench.Data.Limit,
		Revision: revision,
		Refresh:  true,
	}
	cfg, split, err := dataset.ResolveSplit(ctx, src)
	if err != nil {
		return err
	}
	src.Config, src.Split = cfg, split
	if lock.Data.Rows > 0 && lock.Data.SHA256 != "" {
		src.ExpectedRows = lock.Data.Rows
		src.ExpectedSHA256 = lock.Data.SHA256
	}
	rows, err := dataset.Fetch(ctx, src)
	if err != nil {
		return fmt.Errorf("data at pinned revision may have changed; update benchmark.lock.json revision first: %w", err)
	}
	h, err := dataset.HashRows(rows)
	if err != nil {
		return err
	}
	if lock.Data.Revision != "" && lock.Data.Revision != revision {
		r.Changes = append(r.Changes, Change{Channel: "data", Item: lock.Data.Repo, Detail: "revision resealed"})
	}
	lock.Data.Revision = revision
	lock.Data.Config = cfg
	lock.Data.Split = split
	lock.Data.Rows = len(rows)
	lock.Data.SHA256 = h
	return nil
}

func applyUpstream(ctx context.Context, lock *benchlock.File, r *Report) error {
	for i := range lock.Upstream {
		up := &lock.Upstream[i]
		owner, repo, ok := parseGitHub(up.Repo)
		if !ok {
			return fmt.Errorf("upstream %s: only GitHub repositories are supported", up.Repo)
		}
		ref := up.Ref
		if ref == "" {
			latest, err := githubLatest(ctx, owner, repo)
			if err != nil {
				return err
			}
			ref = latest
			up.Ref = ref
		}
		if up.Files == nil {
			up.Files = map[string]string{}
		}
		for path := range up.Files {
			content, err := githubFile(ctx, owner, repo, ref, path)
			if err != nil {
				return err
			}
			up.Files[path] = hashBytes(content)
		}
	}
	return nil
}

func setVersion(path, version string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	metaIdx, metaIndent := -1, 0
	for i, line := range lines {
		if strings.TrimSpace(line) != "metadata:" {
			continue
		}
		metaIdx = i
		metaIndent = len(line) - len(strings.TrimLeft(line, " \t"))
		break
	}
	if metaIdx < 0 {
		out, err := setVersionYAML(b, version)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		return writeAtomic(path, out)
	}
	for i := metaIdx + 1; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent <= metaIndent {
			break
		}
		if strings.HasPrefix(trimmed, "version:") {
			lines[i] = strings.Repeat(" ", indent) + "version: " + fmt.Sprintf("%q", version)
			return writeAtomic(path, []byte(strings.Join(lines, "\n")))
		}
	}
	indent := strings.Repeat(" ", metaIndent+2)
	insert := indent + "version: " + fmt.Sprintf("%q", version)
	lines = append(lines[:metaIdx+1], append([]string{insert}, lines[metaIdx+1:]...)...)
	return writeAtomic(path, []byte(strings.Join(lines, "\n")))
}

func setVersionYAML(b []byte, version string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected a YAML mapping")
	}
	root := doc.Content[0]
	meta := mappingValue(root, "metadata")
	if meta == nil || meta.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("metadata mapping is required")
	}
	if v := mappingValue(meta, "version"); v != nil {
		v.Kind = yaml.ScalarNode
		v.Tag = "!!str"
		v.Value = version
	} else {
		meta.Content = append(meta.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "version"},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: version},
		)
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	_ = enc.Close()
	return buf.Bytes(), nil
}

func sameRef(a, b string) bool {
	return a == b || strings.HasPrefix(b, a) || strings.HasPrefix(a, b)
}

func mappingValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func restore(path string, b []byte) {
	if len(b) == 0 {
		_ = os.Remove(path)
		return
	}
	_ = writeAtomic(path, b)
}

func parseGitHub(repo string) (owner, name string, ok bool) {
	s := strings.TrimSpace(repo)
	s = strings.TrimSuffix(s, ".git")
	s = strings.TrimPrefix(s, "git@github.com:")
	for _, prefix := range []string{"https://github.com/", "http://github.com/", "github.com/"} {
		if strings.HasPrefix(s, prefix) {
			s = strings.TrimPrefix(s, prefix)
			break
		}
	}
	parts := strings.Split(s, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func githubLatest(ctx context.Context, owner, repo string) (string, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/%s/commits?per_page=1", githubAPI, url.PathEscape(owner), url.PathEscape(repo))
	var out []struct {
		SHA string `json:"sha"`
	}
	if err := getJSON(ctx, endpoint, &out); err != nil {
		return "", err
	}
	if len(out) == 0 || out[0].SHA == "" {
		return "", fmt.Errorf("%s/%s returned no commits", owner, repo)
	}
	return out[0].SHA, nil
}

func githubFile(ctx context.Context, owner, repo, ref, path string) ([]byte, error) {
	segments := strings.Split(path, "/")
	for i := range segments {
		segments[i] = url.PathEscape(segments[i])
	}
	endpoint := fmt.Sprintf("%s/%s/%s/%s/%s", githubRaw, url.PathEscape(owner), url.PathEscape(repo), url.PathEscape(ref), strings.Join(segments, "/"))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "agore-eval")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned %d", endpoint, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

func getJSON(ctx context.Context, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "agore-eval")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("%s returned %d: %s", endpoint, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func hashBytes(b []byte) string {
	return benchlock.HashBytes(b)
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
