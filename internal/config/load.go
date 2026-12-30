package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/benchlock"
	"github.com/agore-dev/agore-eval/internal/cache"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/dataset"
	"github.com/agore-dev/agore-eval/internal/graders"
	"github.com/agore-dev/agore-eval/internal/planes/sandbox"
	"github.com/agore-dev/agore-eval/internal/util"
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func Load(path string) (*Loaded, error) {
	ld, issues := LoadDetailed(path)
	if len(issues) > 0 {
		return ld, fmt.Errorf("%s", issues[0].Message)
	}
	return ld, nil
}
func LoadDetailed(path string) (*Loaded, []Issue) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, []Issue{{Stage: "config.read", Message: "read evaluation: " + err.Error()}}
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, []Issue{{Stage: "config.parse", Message: "parse evaluation: " + err.Error(), Loc: parseErrLoc(path, err)}}
	}
	var ev Evaluation
	if err := decodeStrict(b, &ev); err != nil {
		return nil, []Issue{{Stage: "config.parse", Message: "parse evaluation: " + err.Error(), Loc: parseErrLoc(path, err)}}
	}
	ev.SourcePath, ev.SourceDir = path, filepath.Dir(path)
	if ev.Trials == 0 {
		ev.Trials = 1
	}
	ev.Locations = map[string]SourceLoc{}
	indexNode(ev.Locations, path, &doc, "")
	ld := &Loaded{Evaluation: &ev, Agents: map[string]*Agent{}, Models: map[string]*Model{}, Skills: map[string]*Skill{}, MCPs: map[string]*MCP{}, Locations: ev.Locations}
	fail := func(key string, issue *Issue) (*Loaded, []Issue) {
		if issue != nil {
			if issue.Loc == nil {
				issue.Loc = locOf(ev.Locations, key, path)
			}
			return nil, []Issue{*issue}
		}
		return nil, nil
	}
	for name, ref := range ev.Agents {
		a, is := loadAgent(ev.SourceDir, name, ref, ev.Locations, path)
		if is != nil {
			return fail("agents."+name, is)
		}
		ld.Agents[name] = a
	}
	for name, ref := range ev.Models {
		m, is := loadModel(ev.SourceDir, name, ref, ev.Locations, path)
		if is != nil {
			return fail("models."+name, is)
		}
		ld.Models[name] = m
	}
	for name, ref := range ev.Skills {
		p := resolvePath(ev.SourceDir, ref)
		ld.Skills[name] = &Skill{Name: name, Path: p, SourcePath: p}
	}
	for name, ref := range ev.MCPs {
		m, is := loadMCP(ev.SourceDir, name, ref, ev.Locations, path)
		if is != nil {
			return fail("mcps."+name, is)
		}
		ld.MCPs[name] = m
	}
	if bench, is := loadBenchmark(ev.SourceDir, ev.Name, ev.Benchmark, ev.Locations, path); is != nil {
		return fail("benchmark", is)
	} else {
		ld.Benchmark = bench
	}
	if ld.Benchmark.Name == "" {
		ld.Benchmark.Name = ev.Name
	}
	for _, name := range ld.axisValues(ev.Base.Model, ev.Matrix.Model) {
		if _, ok := ld.Models[name]; ok || name == "" {
			continue
		}
		if ref, ok := implicitModelRef(name); ok {
			ld.Models[name] = normalizeModel(&Model{Name: name, Ref: ref})
		}
	}
	if is := ld.validate(); is != nil {
		if is.Loc == nil {
			is.Loc = locOf(ev.Locations, is.Key, path)
		}
		return nil, []Issue{*is}
	}
	if b := ld.Benchmark; b.Lock != nil && len(b.Lock.Local) > 0 {
		if err := verifyLocalLock(b); err != nil {
			return nil, []Issue{{Stage: "config.load", Key: "benchmark", Message: err.Error(), Loc: locOf(ev.Locations, "benchmark", path)}}
		}
	}
	hash, err := ld.computeHash()
	if err != nil {
		return nil, []Issue{{Stage: "config.hash", Message: "compute config hash: " + err.Error()}}
	}
	ld.Hash = hash
	return ld, nil
}
func decodeStrict(b []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	return dec.Decode(out)
}

var lineRE = regexp.MustCompile(`line (\d+)`)

func decodeNodeStrict(n *yaml.Node, out any) error {
	b, err := yaml.Marshal(n)
	if err != nil {
		return err
	}
	err = decodeStrict(b, out)
	if err != nil {
		if m := lineRE.FindStringSubmatch(err.Error()); len(m) == 2 {
			if rel, e := strconv.Atoi(m[1]); e == nil && rel > 0 {
				return fmt.Errorf("line %d: %s", n.Line+rel-1, err.Error())
			}
		}
	}
	return err
}
func parseErrLoc(path string, err error) *SourceLoc {
	line := 1
	if m := lineRE.FindStringSubmatch(err.Error()); len(m) == 2 {
		if n, e := strconv.Atoi(m[1]); e == nil && n > 0 {
			line = n
		}
	}
	return &SourceLoc{File: path, Line: line, Column: 1}
}
func indexNode(locs map[string]SourceLoc, file string, n *yaml.Node, path string) {
	if n == nil {
		return
	}
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			indexNode(locs, file, c, path)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			child := n.Content[i].Value
			if path != "" {
				child = path + "." + child
			}
			v := n.Content[i+1]
			locs[child] = SourceLoc{File: file, Line: v.Line, Column: v.Column}
			indexNode(locs, file, v, child)
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			child := fmt.Sprintf("%s[%d]", path, i)
			locs[child] = SourceLoc{File: file, Line: c.Line, Column: c.Column}
			indexNode(locs, file, c, child)
		}
	}
}
func resolvePath(dir, ref string) string {
	if filepath.IsAbs(ref) {
		return ref
	}
	return filepath.Join(dir, ref)
}
func locOf(locs map[string]SourceLoc, key, fallback string) *SourceLoc {
	if l, ok := locs[key]; ok {
		return &l
	}
	return &SourceLoc{File: fallback, Line: 1, Column: 1}
}
func readRef(dir, key string, scalar bool, ref string, locs map[string]SourceLoc, evalPath string, out any) *Issue {
	path := resolvePath(dir, ref)
	b, err := os.ReadFile(path)
	if err != nil {
		return &Issue{Key: key, Message: fmt.Sprintf("%s: load %s: %v", key, ref, err), Loc: &SourceLoc{File: path, Line: 1}}
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return &Issue{Key: key, Message: fmt.Sprintf("%s: %v", key, err), Loc: parseErrLoc(path, err)}
	}
	indexNode(locs, path, &doc, key)
	locs[key] = SourceLoc{File: path, Line: 1, Column: 1}
	if err := decodeStrict(b, out); err != nil {
		return &Issue{Key: key, Message: fmt.Sprintf("%s: %v", key, err), Loc: parseErrLoc(path, err)}
	}
	return nil
}
func loadAgent(dir, name string, ref AgentRef, locs map[string]SourceLoc, evalPath string) (*Agent, *Issue) {
	if ref.Def != nil {
		a := *ref.Def
		a.Name, a.SourcePath = name, evalPath
		return normalizeAgent(&a), nil
	}
	var a Agent
	if is := readRef(dir, "agents."+name, true, ref.Ref, locs, evalPath, &a); is != nil {
		return nil, is
	}
	a.Name, a.SourcePath = name, resolvePath(dir, ref.Ref)
	return normalizeAgent(&a), nil
}
func normalizeAgent(a *Agent) *Agent {
	if a.Limits.TimeoutS == 0 {
		a.Limits.TimeoutS = 300
	}
	if strings.EqualFold(strings.TrimSpace(a.Driver), "builtin") {
		if a.Limits.MaxSteps == 0 {
			a.Limits.MaxSteps = DefaultBuiltinMaxSteps
		}
		if a.WorkspaceTree.MaxEntries == 0 {
			a.WorkspaceTree.MaxEntries = DefaultWorkspaceTreeMaxEntries
		}
	}
	return a
}
func normalizeModel(m *Model) *Model {
	if m.Transport.TimeoutS == 0 {
		m.Transport.TimeoutS = DefaultModelTimeoutS
	}
	return m
}
func loadModel(dir, name string, ref ModelRef, locs map[string]SourceLoc, evalPath string) (*Model, *Issue) {
	if ref.Def != nil {
		m := *ref.Def
		m.Name, m.SourcePath = name, evalPath
		return normalizeModel(&m), nil
	}
	r := strings.TrimSpace(ref.Ref)
	if strings.HasPrefix(r, "models.dev:") {
		if !validModelRef(strings.TrimPrefix(r, "models.dev:")) {
			return nil, &Issue{Key: "models." + name, Message: fmt.Sprintf("model %q: invalid ref %q", name, r), Loc: locOf(locs, "models."+name, evalPath)}
		}
		return normalizeModel(&Model{Name: name, Ref: r}), nil
	}
	path := resolvePath(dir, r)
	if _, err := os.Stat(path); err != nil {
		if validModelRef(r) {
			return normalizeModel(&Model{Name: name, Ref: "models.dev:" + r, SourcePath: evalPath}), nil
		}
		if strings.Contains(r, "/") {
			return nil, &Issue{Key: "models." + name, Message: fmt.Sprintf("model %q: %q is neither an existing model file nor a models.dev provider/model reference (use models.dev:provider/model)", name, r), Loc: locOf(locs, "models."+name, evalPath)}
		}
	}
	var m Model
	if is := readRef(dir, "models."+name, true, r, locs, evalPath, &m); is != nil {
		return nil, is
	}
	m.Name, m.SourcePath = name, path
	return normalizeModel(&m), nil
}
func loadMCP(dir, name string, ref MCPRef, locs map[string]SourceLoc, evalPath string) (*MCP, *Issue) {
	if ref.Def != nil {
		m := *ref.Def
		m.Name, m.SourcePath = name, evalPath
		return &m, nil
	}
	var m MCP
	if is := readRef(dir, "mcps."+name, true, ref.Ref, locs, evalPath, &m); is != nil {
		return nil, is
	}
	m.Name, m.SourcePath = name, resolvePath(dir, ref.Ref)
	return &m, nil
}
func loadBenchmark(dir, evalName string, ref BenchmarkRef, locs map[string]SourceLoc, evalPath string) (*Benchmark, *Issue) {
	var b Benchmark
	if ref.Def != nil {
		b = *ref.Def
		b.SourcePath, b.SourceDir = evalPath, dir
	} else {
		path := resolvePath(dir, ref.Ref)
		if is := readRef(dir, "benchmark", false, ref.Ref, locs, evalPath, &b); is != nil {
			return nil, is
		}
		b.SourcePath, b.SourceDir, b.LockPath = path, filepath.Dir(path), benchlock.Path(path)
		lk, err := benchlock.Load(b.LockPath)
		if err != nil {
			return nil, &Issue{Key: "benchmark", Message: "benchmark: " + err.Error(), Loc: &SourceLoc{File: b.LockPath, Line: 1}}
		}
		b.Lock = lk
	}
	if len(b.Metrics) == 0 {
		b.Metrics = []string{"pass_rate", "mean_score", "cost_usd", "latency_ms"}
	}
	if b.Data != nil && b.Data.Path != "" && !filepath.IsAbs(b.Data.Path) {
		resolved := filepath.Join(b.SourceDir, b.Data.Path)
		if abs, err := filepath.Abs(resolved); err == nil {
			resolved = abs
		}
		b.Data.Path = resolved
	}
	if b.Name == "" {
		b.Name = evalName
	}
	return &b, nil
}
func LoadBenchmarkFile(path string) (*Benchmark, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	var bench Benchmark
	if err := decodeStrict(b, &bench); err != nil {
		return nil, err
	}
	bench.SourcePath, bench.SourceDir, bench.LockPath = abs, filepath.Dir(abs), benchlock.Path(abs)
	if bench.Lock, err = benchlock.Load(bench.LockPath); err != nil {
		return nil, err
	}
	if len(bench.Metrics) == 0 {
		bench.Metrics = []string{"pass_rate", "mean_score", "cost_usd", "latency_ms"}
	}
	if bench.Data != nil && bench.Data.Path != "" && !filepath.IsAbs(bench.Data.Path) {
		resolved := filepath.Join(bench.SourceDir, bench.Data.Path)
		if abs, err := filepath.Abs(resolved); err == nil {
			resolved = abs
		}
		bench.Data.Path = resolved
	}
	if _, msg := validateBenchmark(&bench, nil, abs); msg != "" {
		return nil, fmt.Errorf("%s", msg)
	}
	return &bench, nil
}
func verifyLocalLock(b *Benchmark) error {
	var extras []string
	if b.Data != nil && b.Data.Path != "" {
		extras = append(extras, b.Data.Path)
	}
	got, err := benchlock.ScanLocal(b.SourceDir, extras...)
	if err != nil {
		return err
	}
	changed, missing := benchlock.Compare(b.Lock.Local, got)
	extra := benchlock.Extra(b.Lock.Local, got)
	var p []string
	if len(changed) > 0 {
		p = append(p, "modified: "+strings.Join(changed, ", "))
	}
	if len(missing) > 0 {
		p = append(p, "missing: "+strings.Join(missing, ", "))
	}
	if len(extra) > 0 {
		p = append(p, "extra: "+strings.Join(extra, ", "))
	}
	if len(p) > 0 {
		return fmt.Errorf("local files differ from benchmark.lock.json (%s); run benchmark sync", strings.Join(p, "; "))
	}
	return nil
}
func implicitModelRef(name string) (string, bool) {
	if strings.HasPrefix(name, "models.dev:") {
		if validModelRef(strings.TrimPrefix(name, "models.dev:")) {
			return name, true
		}
		return "", false
	}
	if validModelRef(name) {
		return "models.dev:" + name, true
	}
	return "", false
}
func validModelRef(ref string) bool {
	p, m, ok := strings.Cut(ref, "/")
	return ok && strings.TrimSpace(p) != "" && strings.TrimSpace(m) != "" && !strings.ContainsAny(p+m, " \t\n")
}
func (l *Loaded) validate() *Issue {
	ev := l.Evaluation
	bad := func(key, format string, args ...any) *Issue {
		return &Issue{Stage: "eval.schema", Key: key, Message: fmt.Sprintf(format, args...)}
	}
	if strings.TrimSpace(ev.Name) == "" {
		return bad("name", "name is required")
	}
	if ev.Concurrency < 0 {
		return bad("concurrency", "concurrency must be non-negative")
	}
	if strings.TrimSpace(ev.Cache.TTL) != "" {
		if d, err := cache.ParseDuration(ev.Cache.TTL); err != nil || d < 0 {
			return bad("cache.ttl", "cache.ttl must be a non-negative duration (e.g. 168h or 14d)")
		}
	}
	if l.Benchmark == nil {
		return bad("benchmark", "benchmark is required")
	}
	axes := []struct {
		name   string
		base   string
		matrix []string
	}{{"agent", ev.Base.Agent, ev.Matrix.Agent}, {"model", ev.Base.Model, ev.Matrix.Model}, {"skill", ev.Base.Skill, ev.Matrix.Skill}, {"mcp", ev.Base.MCP, ev.Matrix.MCP}}
	for _, a := range axes {
		if a.base != "" && len(a.matrix) > 0 {
			return bad("matrix."+a.name, "axis %q cannot be both base and matrix", a.name)
		}
		for _, v := range a.matrix {
			if strings.TrimSpace(v) == "" {
				return bad("matrix."+a.name, "axis %q has an empty matrix value", a.name)
			}
		}
	}
	if ev.Trials < 1 {
		return bad("trials", "trials must be >= 1")
	}
	agents := l.axisValues(ev.Base.Agent, ev.Matrix.Agent)
	models := l.axisValues(ev.Base.Model, ev.Matrix.Model)
	skills := l.axisValues(ev.Base.Skill, ev.Matrix.Skill)
	mcps := l.axisValues(ev.Base.MCP, ev.Matrix.MCP)
	if len(agents) == 0 && len(models) == 0 {
		return bad("matrix", "evaluation needs an agent or model axis")
	}
	for _, x := range []struct {
		name   string
		values []string
		exists func(string) bool
	}{
		{"agent", agents, func(s string) bool { return l.Agents[s] != nil }},
		{"model", models, func(s string) bool { return l.Models[s] != nil }},
	} {
		if err := checkNames(x.name, x.values, x.exists); err != nil {
			return bad(axisKey(ev, x.name), "%v", err)
		}
	}
	for _, x := range []struct {
		name    string
		values  []string
		exists  func(string) bool
		none    string
		require string
	}{
		{"skill", skills, func(s string) bool { return l.Skills[s] != nil }, SkillNone, "agent"},
		{"mcp", mcps, func(s string) bool { return l.MCPs[s] != nil }, MCPNone, "agent"},
	} {
		seen := map[string]bool{}
		for _, v := range x.values {
			if v == "" {
				continue
			}
			if seen[v] {
				return bad(axisKey(ev, x.name), "axis %q has duplicate value %q", x.name, v)
			}
			seen[v] = true
			if v != x.none && !x.exists(v) {
				return bad(axisKey(ev, x.name), "axis %q references undefined %q", x.name, v)
			}
		}
		if len(agents) == 0 && len(models) > 0 && len(x.values) > 0 {
			for _, v := range x.values {
				if v != "" && v != x.none {
					return bad(axisKey(ev, x.name), "%s requires an agent axis", x.name)
				}
			}
		}
	}
	for name, a := range l.Agents {
		if msg := validateAgent(a); msg != "" {
			return bad("agents."+name, "%s", msg)
		}
		if strings.EqualFold(a.Driver, "builtin") && len(models) == 0 {
			return bad("agents."+name, "agent %q: builtin driver requires a model axis", name)
		}
	}
	for name, m := range l.Models {
		if msg := validateModel(m); msg != "" {
			return bad("models."+name, "%s", msg)
		}
	}
	for name, s := range l.Skills {
		if msg := validateSkill(name, s); msg != "" {
			return bad("skills."+name, "%s", msg)
		}
	}
	for name, m := range l.MCPs {
		if msg := validateMCP(name, m); msg != "" {
			return bad("mcps."+name, "%s", msg)
		}
	}
	if k, msg := validateBenchmark(l.Benchmark, l.Locations, ev.SourcePath); msg != "" {
		return bad(k, "%s", msg)
	}
	if benchmarkHasMultiTurn(l.Benchmark) && len(agents) == 0 {
		return bad("benchmark.cases", "multi-turn benchmark %q requires an agent axis", l.Benchmark.Name)
	}
	return nil
}
func axisKey(ev *Evaluation, axis string) string {
	switch {
	case axis == "agent" && len(ev.Matrix.Agent) > 0:
		return "matrix.agent"
	case axis == "model" && len(ev.Matrix.Model) > 0:
		return "matrix.model"
	case axis == "skill" && len(ev.Matrix.Skill) > 0:
		return "matrix.skill"
	case axis == "mcp" && len(ev.Matrix.MCP) > 0:
		return "matrix.mcp"
	}
	return "base." + axis
}
func checkNames(axis string, names []string, exists func(string) bool) error {
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" {
			continue
		}
		if seen[name] {
			return fmt.Errorf("axis %q has duplicate value %q", axis, name)
		}
		seen[name] = true
		if !exists(name) {
			return fmt.Errorf("axis %q references undefined %q", axis, name)
		}
	}
	return nil
}
func (l *Loaded) axisValues(base string, matrix []string) []string {
	if len(matrix) > 0 {
		return matrix
	}
	if base == "" {
		return nil
	}
	return []string{base}
}
func (l *Loaded) Plan() ([]core.Cell, error) {
	ev := l.Evaluation
	agents := l.axisValues(ev.Base.Agent, ev.Matrix.Agent)
	if len(agents) == 0 {
		agents = []string{""}
	}
	models := l.axisValues(ev.Base.Model, ev.Matrix.Model)
	if len(models) == 0 {
		models = []string{""}
	}
	skills := l.axisValues(ev.Base.Skill, ev.Matrix.Skill)
	if len(skills) == 0 {
		skills = []string{SkillNone}
	}
	mcps := l.axisValues(ev.Base.MCP, ev.Matrix.MCP)
	if len(mcps) == 0 {
		mcps = []string{MCPNone}
	}
	for i, s := range skills {
		if s == "" {
			skills[i] = SkillNone
		}
		if s != SkillNone && len(agents) == 1 && agents[0] == "" {
			return nil, fmt.Errorf("skill %q requires an agent axis", s)
		}
	}
	for i, m := range mcps {
		if m == "" {
			mcps[i] = MCPNone
		}
		if m != MCPNone && len(agents) == 1 && agents[0] == "" {
			return nil, fmt.Errorf("mcp %q requires an agent axis", m)
		}
	}
	name := l.Benchmark.Name
	if name == "" {
		name = ev.Name
	}
	var cells []core.Cell
	for _, a := range agents {
		for _, m := range models {
			for _, s := range skills {
				for _, c := range mcps {
					cells = append(cells, core.Cell{Agent: a, Model: m, Skill: s, MCP: c, Benchmark: name})
				}
			}
		}
	}
	return cells, nil
}
func (b *Benchmark) ExpandCases(ctx context.Context) ([]core.CaseSpec, error) {
	return b.ExpandCasesWithOptions(ctx, false)
}
func (b *Benchmark) ExpandCasesWithOptions(ctx context.Context, offline bool) ([]core.CaseSpec, error) {
	if b.Data == nil {
		var out []core.CaseSpec
		seen := map[string]bool{}
		for i, c := range b.Cases {
			if c.ID == "" {
				c.ID = fmt.Sprintf("case-%d", i)
			}
			c.ID = uniqueID(c.ID, seen)
			if c.Workspace != "" && !filepath.IsAbs(c.Workspace) {
				c.Workspace = filepath.Join(b.SourceDir, c.Workspace)
			}
			out = append(out, c)
		}
		return out, nil
	}
	if b.Data.Map == nil {
		return nil, fmt.Errorf("benchmark %q: data.map is required", b.Name)
	}
	src := dataset.Source{Source: b.Data.SourceKind(), Limit: b.Data.Limit(), Path: b.Data.Path, Offline: offline}
	if b.Data.HF != nil {
		src.Repo, src.Config, src.Split = b.Data.HF.Repo, b.Data.HF.Config, b.Data.HF.Split
	}
	if b.Lock != nil && b.Lock.Data != nil {
		d := b.Lock.Data
		if src.Config == "" {
			src.Config = d.Config
		}
		if src.Split == "" {
			src.Split = d.Split
		}
		src.Revision = d.Revision
		if src.Limit <= 0 {
			src.ExpectedRows, src.ExpectedSHA256 = d.Rows, d.SHA256
		} else if d.SHA256 != "" {
			return nil, fmt.Errorf("benchmark %q: data.select.limit cannot be combined with a locked row hash", b.Name)
		}
	}
	rows, err := dataset.Fetch(ctx, src)
	if err != nil {
		return nil, fmt.Errorf("benchmark %q data: %w", b.Name, err)
	}
	var out []core.CaseSpec
	seen := map[string]bool{}
	for i, row := range rows {
		c, err := expandCase(*b.Data.Map, rowContext(row, i))
		if err != nil {
			return nil, fmt.Errorf("benchmark %q row %d: %w", b.Name, i, err)
		}
		if c.ID == "" {
			c.ID = fmt.Sprintf("row-%d", i)
		}
		c.ID = uniqueID(c.ID, seen)
		if c.Workspace != "" && !filepath.IsAbs(c.Workspace) {
			c.Workspace = filepath.Join(b.SourceDir, c.Workspace)
		}
		out = append(out, c)
	}
	return out, nil
}
func uniqueID(id string, seen map[string]bool) string {
	c := id
	for n := 2; seen[c]; n++ {
		c = fmt.Sprintf("%s#%d", id, n)
	}
	seen[c] = true
	return c
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var supportedMetrics = map[string]bool{"pass_rate": true, "pass@k": true, "pass^k": true, "mean_score": true, "cost_usd": true, "latency_ms": true, "error_rate": true}

func ValidateMetric(metric string) bool {
	id, ok := strings.CutPrefix(metric, "scorer.")
	return supportedMetrics[metric] || (ok && id != "")
}
func validateAgent(a *Agent) string {
	kind := strings.TrimSpace(a.Driver)
	if kind == "" {
		return fmt.Sprintf("agent %q: driver is required", a.Name)
	}
	if kind != "builtin" && kind != "cli" {
		return fmt.Sprintf("agent %q: unsupported driver %q (available: builtin, cli)", a.Name, kind)
	}
	if kind == "cli" && len(a.Command) == 0 {
		return fmt.Sprintf("agent %q: command is required for cli", a.Name)
	}
	if a.WorkspaceTree.MaxEntries < 0 {
		return fmt.Sprintf("agent %q: workspace_tree.max_entries must be non-negative", a.Name)
	}
	if kind == "builtin" {
		none := false
		for _, t := range a.Tools {
			switch t {
			case "none":
				none = true
			case "read_file", "write_file", "list_dir", "shell":
			default:
				return fmt.Sprintf("agent %q: unsupported builtin tool %q", a.Name, t)
			}
		}
		if none && len(a.Tools) > 1 {
			return fmt.Sprintf("agent %q: builtin tool \"none\" cannot be combined with other tools", a.Name)
		}
	}
	if a.Limits.TimeoutS < 0 || a.Limits.MaxSteps < 0 || a.Limits.MaxUSD < 0 {
		return fmt.Sprintf("agent %q: limits must be non-negative", a.Name)
	}
	if a.Skills != nil {
		if a.Skills.Env != "" && !envName.MatchString(a.Skills.Env) {
			return fmt.Sprintf("agent %q: skills.env %q is not a valid environment variable name", a.Name, a.Skills.Env)
		}
		if a.Skills.Install != "" && !relPathOK(a.Skills.Install) {
			return fmt.Sprintf("agent %q: skills.install %q must be relative to the workspace", a.Name, a.Skills.Install)
		}
	}
	if a.MCP != nil {
		if a.MCP.Env != "" && !envName.MatchString(a.MCP.Env) {
			return fmt.Sprintf("agent %q: mcp.env %q is not a valid environment variable name", a.Name, a.MCP.Env)
		}
		if a.MCP.Config != "" && !relPathOK(a.MCP.Config) {
			return fmt.Sprintf("agent %q: mcp.config %q must be relative to the workspace", a.Name, a.MCP.Config)
		}
	}
	return ""
}
func relPathOK(p string) bool {
	c := filepath.Clean(p)
	return !filepath.IsAbs(c) && c != ".." && !strings.HasPrefix(c, ".."+string(filepath.Separator))
}
func validateModel(m *Model) string {
	if m.Params.Temperature != nil && (*m.Params.Temperature < 0 || *m.Params.Temperature > 2) {
		return fmt.Sprintf("model %q: params.temperature must be between 0 and 2", m.Name)
	}
	if m.Params.MaxTokens < 0 || m.Limits.Context < 0 || m.Limits.Output < 0 || m.Cost.Input < 0 || m.Cost.Output < 0 {
		return fmt.Sprintf("model %q: params, limits, and cost must be non-negative", m.Name)
	}
	if m.Transport.RateLimit.Concurrency < 0 || m.Transport.RateLimit.RPM < 0 || m.Transport.RateLimit.MinIntervalMS < 0 {
		return fmt.Sprintf("model %q: transport.rate_limit must be non-negative", m.Name)
	}
	if m.Transport.Retry.MaxAttempts < 0 || m.Transport.Retry.BaseDelayMS < 0 || m.Transport.Retry.MaxDelayMS < 0 {
		return fmt.Sprintf("model %q: transport.retry must be non-negative", m.Name)
	}
	if m.Transport.TimeoutS < 0 {
		return fmt.Sprintf("model %q: transport.timeout_s must be non-negative", m.Name)
	}
	if m.Ref != "" {
		if !strings.HasPrefix(m.Ref, "models.dev:") || !validModelRef(strings.TrimPrefix(m.Ref, "models.dev:")) {
			return fmt.Sprintf("model %q: invalid ref %q", m.Name, m.Ref)
		}
		return ""
	}
	if strings.EqualFold(m.Protocol, "mock") {
		if len(m.Script) == 0 {
			return fmt.Sprintf("model %q: protocol mock requires at least one script step", m.Name)
		}
		for i, s := range m.Script {
			if (s.Tool == "") == (strings.TrimSpace(s.Text) == "") {
				return fmt.Sprintf("model %q: script step %d must set exactly one of tool or text", m.Name, i)
			}
		}
		return ""
	}
	if m.ID == "" {
		return fmt.Sprintf("model %q: id is required", m.Name)
	}
	if m.Provider == "" && (strings.TrimSpace(m.Protocol) == "" || strings.TrimSpace(m.BaseURL) == "") {
		return fmt.Sprintf("model %q: provider is required unless protocol and base_url are set", m.Name)
	}
	if !validProtocol(m.Protocol) {
		return fmt.Sprintf("model %q: unsupported protocol %q", m.Name, m.Protocol)
	}
	return ""
}
func validProtocol(p string) bool {
	switch strings.ToLower(p) {
	case "", "openai", "openai-compatible", "openai_compatible", "anthropic", "claude", "google", "gemini", "google-generative-ai":
		return true
	}
	return false
}
func validateSkill(name string, s *Skill) string {
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return fmt.Sprintf("skill name %q is not a valid directory name", name)
	}
	info, err := os.Stat(s.Path)
	if err != nil {
		return fmt.Sprintf("skill %q: %v", name, err)
	}
	if !info.IsDir() {
		return fmt.Sprintf("skill %q: path %s is not a directory", name, s.Path)
	}
	for _, f := range []string{"SKILL.md", "skill.md"} {
		b, err := os.ReadFile(filepath.Join(s.Path, f))
		if err != nil {
			continue
		}
		text := strings.TrimSpace(string(b))
		if !strings.HasPrefix(text, "---") {
			return fmt.Sprintf("skill %q: SKILL.md is missing YAML frontmatter", name)
		}
		parts := strings.SplitN(text, "---", 3)
		if len(parts) < 3 {
			return fmt.Sprintf("skill %q: SKILL.md has unterminated frontmatter", name)
		}
		var fm struct {
			Name string `yaml:"name"`
		}
		if err := yaml.Unmarshal([]byte(parts[1]), &fm); err != nil {
			return fmt.Sprintf("skill %q: parse SKILL.md frontmatter: %v", name, err)
		}
		if fm.Name != "" && fm.Name != name {
			return fmt.Sprintf("skill %q: SKILL.md name %q must match the definition name", name, fm.Name)
		}
		break
	}
	return ""
}
func validateMCP(name string, m *MCP) string {
	switch strings.ToLower(strings.TrimSpace(m.Lifecycle)) {
	case "", "session", "run":
	default:
		return fmt.Sprintf("mcp %q: lifecycle %q must be session or run", name, m.Lifecycle)
	}
	cmd, url := len(m.Command) > 0, strings.TrimSpace(m.URL) != ""
	if cmd && url {
		return fmt.Sprintf("mcp %q: command and url are mutually exclusive", name)
	}
	if cmd && len(m.Headers) > 0 {
		return fmt.Sprintf("mcp %q: headers are only valid with url", name)
	}
	if url && len(m.Env) > 0 {
		return fmt.Sprintf("mcp %q: env is only valid with command", name)
	}
	if !cmd && !url {
		return fmt.Sprintf("mcp %q: command or url is required", name)
	}
	if cmd && strings.TrimSpace(m.Command[0]) == "" {
		return fmt.Sprintf("mcp %q: command[0] is empty", name)
	}
	if url && !strings.HasPrefix(m.URL, "http://") && !strings.HasPrefix(m.URL, "https://") {
		return fmt.Sprintf("mcp %q: url must start with http:// or https://", name)
	}
	return ""
}
func validateCalls(calls []core.ExpectedToolCall) error {
	for i, c := range calls {
		if strings.TrimSpace(c.Tool) == "" {
			return fmt.Errorf("trajectory step %d: tool is required", i+1)
		}
	}
	return nil
}
func benchmarkHasMultiTurn(b *Benchmark) bool {
	for _, c := range b.Cases {
		if len(c.Turns) > 1 {
			return true
		}
	}
	return b.Data != nil && b.Data.Map != nil && len(b.Data.Map.Turns) > 1
}
func validateCaseSpec(c core.CaseSpec, sourceDir string) string {
	if c.Input == "" && len(c.Turns) == 0 {
		return "input or turns is required"
	}
	if c.Input != "" && len(c.Turns) > 0 {
		return "input and turns cannot both be set"
	}
	for j, t := range c.Turns {
		if t.Input == "" {
			return fmt.Sprintf("turn %d: input is required", j+1)
		}
		if err := validateCalls(t.Trajectory); err != nil {
			return fmt.Sprintf("turn %d: %v", j+1, err)
		}
	}
	if err := validateCalls(c.Trajectory); err != nil {
		return err.Error()
	}
	if c.Workspace != "" && !strings.Contains(c.Workspace, "{{") {
		ws := c.Workspace
		if !filepath.IsAbs(ws) {
			ws = filepath.Join(sourceDir, ws)
		}
		info, err := os.Stat(ws)
		if err != nil {
			return fmt.Sprintf("workspace: %v", err)
		}
		if !info.IsDir() {
			return fmt.Sprintf("workspace %s is not a directory", ws)
		}
	}
	return ""
}
func validateBenchmark(b *Benchmark, locs map[string]SourceLoc, evalPath string) (string, string) {
	key := func(k string) string {
		if locs != nil {
			if _, ok := locs[k]; ok {
				return k
			}
		}
		return "benchmark"
	}
	if len(b.Scorers) == 0 {
		return key("benchmark.scorers"), "scorers are required"
	}
	if b.Data == nil && len(b.Cases) == 0 {
		return key("benchmark.cases"), "data or cases is required"
	}
	if b.Data != nil && len(b.Cases) > 0 {
		return key("benchmark.data"), "data and cases cannot be combined; move row templates under data.map"
	}
	if b.Data != nil {
		hasHF, hasPath := b.Data.HF != nil, strings.TrimSpace(b.Data.Path) != ""
		if hasHF && hasPath {
			return key("benchmark.data"), "data.hf and data.path are mutually exclusive"
		}
		if !hasHF && !hasPath {
			return key("benchmark.data"), "data.hf or data.path is required"
		}
		if hasHF {
			if strings.TrimSpace(b.Data.HF.Repo) == "" {
				return key("benchmark.data.hf.repo"), "data.hf.repo is required"
			}
			if strings.TrimSpace(b.Data.HF.Split) == "" {
				return key("benchmark.data.hf.split"), "data.hf.split is required"
			}
		}
		if hasPath {
			info, err := os.Stat(b.Data.Path)
			if err != nil {
				return key("benchmark.data.path"), fmt.Sprintf("data.path: %v", err)
			}
			if info.IsDir() {
				return key("benchmark.data.path"), fmt.Sprintf("data.path %s is a directory", b.Data.Path)
			}
		}
		if b.Data.Select != nil && b.Data.Select.Limit < 0 {
			return key("benchmark.data.select.limit"), "data.select.limit must be non-negative"
		}
		if b.Data.Map == nil {
			return key("benchmark.data.map"), "data.map is required when data is set"
		}
		if msg := validateCaseSpec(*b.Data.Map, b.SourceDir); msg != "" {
			return key("benchmark.data.map"), "data.map: " + msg
		}
		if d := b.Lock; d != nil && d.Data != nil && b.Data.HF != nil {
			if d.Data.Repo != "" && d.Data.Repo != b.Data.HF.Repo {
				return key("benchmark.data.hf.repo"), fmt.Sprintf("data.hf.repo %q does not match benchmark.lock.json repo %q", b.Data.HF.Repo, d.Data.Repo)
			}
			if b.Data.HF.Config != "" && d.Data.Config != "" && b.Data.HF.Config != d.Data.Config {
				return key("benchmark.data.hf.config"), fmt.Sprintf("data.hf.config %q does not match benchmark.lock.json config %q", b.Data.HF.Config, d.Data.Config)
			}
			if b.Data.HF.Split != "" && d.Data.Split != "" && b.Data.HF.Split != d.Data.Split {
				return key("benchmark.data.hf.split"), fmt.Sprintf("data.hf.split %q does not match benchmark.lock.json split %q", b.Data.HF.Split, d.Data.Split)
			}
		}
	}
	for i, c := range b.Cases {
		k := fmt.Sprintf("benchmark.cases[%d]", i)
		if locs == nil {
			k = "benchmark"
		} else if _, ok := locs[k]; !ok {
			k = "benchmark"
		}
		if msg := validateCaseSpec(c, b.SourceDir); msg != "" {
			return k, fmt.Sprintf("case %d: %s", i, msg)
		}
	}
	if b.Answer != nil {
		ext := strings.ToLower(strings.TrimSpace(b.Answer.Extract))
		switch ext {
		case "boxed", "answer_line", "last_integer", "choice":
		case "regex":
			if strings.TrimSpace(b.Answer.Pattern) == "" {
				return key("benchmark.answer.pattern"), "answer.pattern is required when answer.extract is regex"
			}
			if _, err := regexp.Compile(b.Answer.Pattern); err != nil {
				return key("benchmark.answer.pattern"), fmt.Sprintf("answer.pattern %q is not a valid regular expression: %v", b.Answer.Pattern, err)
			}
		case "":
			return key("benchmark.answer"), "answer.extract is required when answer is set"
		default:
			return key("benchmark.answer.extract"), fmt.Sprintf("unknown answer.extract %q (use boxed, answer_line, last_integer, choice, or regex)", b.Answer.Extract)
		}
		switch strings.ToLower(strings.TrimSpace(b.Answer.Fallback)) {
		case "", "boxed", "answer_line", "last_integer", "choice", "regex":
		default:
			return key("benchmark.answer.fallback"), fmt.Sprintf("unknown answer.fallback %q", b.Answer.Fallback)
		}
	}
	ids := map[string]core.GraderSpec{}
	for i, spec := range b.Scorers {
		if err := graders.ValidateSpec(spec); err != nil {
			return key(fmt.Sprintf("benchmark.scorers[%d]", i)), err.Error()
		}
		id := spec.SpecID()
		if prev, ok := ids[id]; ok {
			return key(fmt.Sprintf("benchmark.scorers[%d]", i)), fmt.Sprintf("duplicate scorer id %q (set an explicit id to distinguish ref %q from ref %q)", id, prev.Ref, spec.Ref)
		}
		ids[id] = spec
	}
	seen := map[string]bool{}
	for _, metric := range b.Metrics {
		if !ValidateMetric(metric) {
			return key("benchmark.metrics"), fmt.Sprintf("unknown metric %q", metric)
		}
		if id, ok := strings.CutPrefix(metric, "scorer."); ok && ids[id].Ref == "" {
			return key("benchmark.metrics"), fmt.Sprintf("metric %q references unknown scorer %q", metric, id)
		}
		if seen[metric] {
			return key("benchmark.metrics"), fmt.Sprintf("duplicate metric %q", metric)
		}
		seen[metric] = true
	}
	return "", ""
}
func (l *Loaded) computeHash() (string, error) {
	type src struct{ name, path, ref string }
	var sources []src
	add := func(name, path, ref string) { sources = append(sources, src{name, path, ref}) }
	file := func(p string) string {
		if p == "" || p == l.Evaluation.SourcePath {
			return ""
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return ""
		}
		return p
	}
	add("evaluation", l.Evaluation.SourcePath, "")
	for n, a := range l.Agents {
		add("agent/"+n, file(a.SourcePath), "")
	}
	for n, m := range l.Models {
		add("model/"+n, file(m.SourcePath), m.Ref)
	}
	for n, m := range l.MCPs {
		add("mcp/"+n, file(m.SourcePath), "")
	}
	if b := l.Benchmark; b != nil {
		add("benchmark", file(b.SourcePath), "")
		if b.LockPath != "" {
			if _, err := os.Stat(b.LockPath); err == nil {
				add("benchmark/lock", b.LockPath, "")
			}
		}
		if b.Data != nil && b.Data.Path != "" {
			add("benchmark/data", b.Data.Path, "")
		}
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].name < sources[j].name })
	h := sha256.New()
	for _, s := range sources {
		h.Write([]byte(s.name))
		h.Write([]byte{0})
		if s.path != "" {
			b, err := os.ReadFile(s.path)
			if err != nil {
				return "", err
			}
			h.Write(b)
		} else {
			h.Write([]byte(s.ref))
		}
		h.Write([]byte{0})
	}
	names := make([]string, 0, len(l.Skills))
	for n := range l.Skills {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		h.Write([]byte("skill-tree/" + n))
		h.Write([]byte{0})
		treeHash, err := util.TreeHash(l.Skills[n].Path, sandbox.SkipSkillEntry)
		if err != nil {
			return "", err
		}
		h.Write([]byte(treeHash))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
