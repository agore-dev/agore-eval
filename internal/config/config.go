package config

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"text/template"

	"github.com/agore-dev/agore-eval/internal/benchlock"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/dataset"
	"github.com/agore-dev/agore-eval/internal/graders"
	"gopkg.in/yaml.v3"
)

const (
	APIVersion = "agore-eval/v2"
	Kind       = "Evaluation"

	SkillNone = "none"
	MCPNone   = "none"
)

// Load stages let callers distinguish read, parse, definition loading, schema
// validation, and hashing without parsing error strings.
const (
	StageRead     = "config.read"
	StageParse    = "config.parse"
	StageLoad     = "config.load"
	StageValidate = "eval.schema"
	StageHash     = "config.hash"
)

// StageError adds the failing load stage while preserving the original error
// text used by eval and the CLI.
type StageError struct {
	Stage string
	Err   error
}

func (e *StageError) Error() string { return e.Err.Error() }
func (e *StageError) Unwrap() error { return e.Err }

// StageOf returns the load stage carried by err, or an empty string.
func StageOf(err error) string {
	var se *StageError
	if errors.As(err, &se) {
		return se.Stage
	}
	return ""
}

type Evaluation struct {
	APIVersion  string        `yaml:"apiVersion"`
	Kind        string        `yaml:"kind"`
	Metadata    core.Metadata `yaml:"metadata"`
	Definitions Definitions   `yaml:"definitions"`
	Base        Base          `yaml:"base"`
	Matrix      Matrix        `yaml:"matrix"`
	Trials      int           `yaml:"trials,omitempty"`
	SourcePath  string        `yaml:"-"`
	SourceDir   string        `yaml:"-"`
}

type Definitions struct {
	// Providers is retained for backward compatibility. Models may declare
	// protocol, base_url, and api_key_env inline instead.
	Providers  map[string]string `yaml:"providers,omitempty"`
	Agents     map[string]string `yaml:"agents,omitempty"`
	Models     map[string]string `yaml:"models,omitempty"`
	Skills     map[string]string `yaml:"skills,omitempty"`
	MCPs       map[string]string `yaml:"mcps,omitempty"`
	Benchmarks map[string]string `yaml:"benchmarks"`
}

// Base holds the axes fixed for every cell.
type Base struct {
	Benchmark string `yaml:"benchmark"`
	Agent     string `yaml:"agent,omitempty"`
	Model     string `yaml:"model,omitempty"`
	Skill     string `yaml:"skill,omitempty"`
	MCP       string `yaml:"mcp,omitempty"`
}

// Matrix holds the axes that vary. Every listed axis is expanded as a
// Cartesian product.
type Matrix struct {
	Agent []string `yaml:"agent,omitempty"`
	Model []string `yaml:"model,omitempty"`
	Skill []string `yaml:"skill,omitempty"`
	MCP   []string `yaml:"mcp,omitempty"`
}

type Provider struct {
	APIVersion string            `yaml:"apiVersion,omitempty"`
	Kind       string            `yaml:"kind"`
	Metadata   core.Metadata     `yaml:"metadata"`
	Ref        string            `yaml:"-"`
	Protocol   string            `yaml:"protocol,omitempty"`
	BaseURL    string            `yaml:"base_url,omitempty"`
	APIKeyEnv  string            `yaml:"api_key_env,omitempty"`
	Headers    map[string]string `yaml:"headers,omitempty"`
	SourcePath string            `yaml:"-"`
}

// MCP declares one Model Context Protocol server reachable over stdio
// (command + env) or remote HTTP (url + headers).
type MCP struct {
	APIVersion string            `yaml:"apiVersion,omitempty"`
	Kind       string            `yaml:"kind"`
	Metadata   core.Metadata     `yaml:"metadata"`
	Command    []string          `yaml:"command,omitempty"`
	Env        map[string]string `yaml:"env,omitempty"`
	URL        string            `yaml:"url,omitempty"`
	Headers    map[string]string `yaml:"headers,omitempty"`
	Lifecycle  string            `yaml:"lifecycle,omitempty"` // "session" (default) or "run"
	SourcePath string            `yaml:"-"`
}

type Agent struct {
	APIVersion string        `yaml:"apiVersion,omitempty"`
	Kind       string        `yaml:"kind"`
	Metadata   core.Metadata `yaml:"metadata"`
	Driver     AgentDriver   `yaml:"driver"`
	Skills     *SkillInstall `yaml:"skills,omitempty"`
	MCP        *MCPInstall   `yaml:"mcp,omitempty"`
	Limits     Limits        `yaml:"limits,omitempty"`
	SourcePath string        `yaml:"-"`
}

type AgentDriver struct {
	KindField   string            `yaml:"kind,omitempty"`
	Type        string            `yaml:"type,omitempty"`
	Protocol    string            `yaml:"protocol,omitempty"`
	Command     []string          `yaml:"command,omitempty"`
	Env         map[string]string `yaml:"env,omitempty"`
	Instruction string            `yaml:"instruction,omitempty"`
	Tools       []string          `yaml:"tools,omitempty"`
	Temperature *float64          `yaml:"temperature,omitempty"`
}

// Kind returns the agent driver kind, preferring the explicit kind field and
// accepting the legacy protocol and type fields as aliases.
func (d AgentDriver) Kind() string {
	if strings.TrimSpace(d.KindField) != "" {
		return strings.TrimSpace(d.KindField)
	}
	if strings.TrimSpace(d.Protocol) != "" {
		return strings.TrimSpace(d.Protocol)
	}
	return strings.TrimSpace(d.Type)
}

// SkillInstall tells the harness where to copy a skill inside the agent
// workspace and which optional environment variable exposes the installed
// path. AGORE_EVAL_SKILL_DIR is always injected; Env names an extra variable.
type SkillInstall struct {
	Install string `yaml:"install"`
	Env     string `yaml:"env,omitempty"`
}

// MCPInstall configures where the generated MCP client configuration lands in
// the agent workspace and which optional environment variable exposes it.
type MCPInstall struct {
	Config string `yaml:"config,omitempty"`
	Env    string `yaml:"env,omitempty"`
}

type Limits struct {
	TimeoutS   int     `yaml:"timeout_s,omitempty"`
	WallClockS int     `yaml:"wall_clock_s,omitempty"`
	MaxSteps   int     `yaml:"max_steps,omitempty"`
	MaxUSD     float64 `yaml:"max_usd,omitempty"`
}

type Model struct {
	APIVersion string            `yaml:"apiVersion,omitempty"`
	Kind       string            `yaml:"kind"`
	Metadata   core.Metadata     `yaml:"metadata"`
	Ref        string            `yaml:"-"`
	Provider   string            `yaml:"provider,omitempty"`
	ID         string            `yaml:"id,omitempty"`
	BaseURL    string            `yaml:"base_url,omitempty"`
	Protocol   string            `yaml:"protocol,omitempty"`
	APIKeyEnv  string            `yaml:"api_key_env,omitempty"`
	Headers    map[string]string `yaml:"headers,omitempty"`
	Params     ModelParams       `yaml:"params,omitempty"`
	Limits     ModelLimits       `yaml:"limits,omitempty"`
	Cost       ModelCost         `yaml:"cost,omitempty"`
	Mock       []MockStep        `yaml:"mock,omitempty"`
	SourcePath string            `yaml:"-"`
}

// ModelParams holds request-level sampling parameters shared by all drivers.
type ModelParams struct {
	Temperature *float64 `yaml:"temperature,omitempty"`
	MaxTokens   int      `yaml:"max_tokens,omitempty"`
}

// MockStep scripts one model turn for the built-in mock backend.
type MockStep struct {
	Tool  string         `yaml:"tool,omitempty"`
	Args  map[string]any `yaml:"args,omitempty"`
	Final string         `yaml:"final,omitempty"`
}

type ModelLimits struct {
	Context int `yaml:"context,omitempty"`
	Output  int `yaml:"output,omitempty"`
}

// ModelCost is USD per one million tokens.
type ModelCost struct {
	Input  float64 `yaml:"input,omitempty"`
	Output float64 `yaml:"output,omitempty"`
}

type Skill struct {
	APIVersion string        `yaml:"apiVersion,omitempty"`
	Kind       string        `yaml:"kind"`
	Metadata   core.Metadata `yaml:"metadata"`
	Path       string        `yaml:"path"`
	SourcePath string        `yaml:"-"`
}

type Benchmark struct {
	APIVersion string            `yaml:"apiVersion,omitempty"`
	Kind       string            `yaml:"kind"`
	Metadata   core.Metadata     `yaml:"metadata"`
	Data       *DataSpec         `yaml:"data,omitempty"`
	Prompt     string            `yaml:"prompt,omitempty"`
	Answer     *AnswerSpec       `yaml:"answer,omitempty"`
	Cases      []core.CaseSpec   `yaml:"cases,omitempty"`
	Scorers    []core.GraderSpec `yaml:"scorers"`
	Metrics    []string          `yaml:"metrics,omitempty"`
	SourcePath string            `yaml:"-"`
	SourceDir  string            `yaml:"-"`
	LockPath   string            `yaml:"-"`
	Lock       *benchlock.File   `yaml:"-"`
}

// AnswerSpec selects how a benchmark extracts the final answer from an agent
// response. Extract and Fallback are policy names, not templates.
type AnswerSpec struct {
	Extract  string `yaml:"extract"`
	Pattern  string `yaml:"pattern,omitempty"`
	Fallback string `yaml:"fallback,omitempty"`
}

type DataSpec struct {
	Source string `yaml:"source"`
	Repo   string `yaml:"repo,omitempty"`
	Config string `yaml:"config,omitempty"`
	Split  string `yaml:"split,omitempty"`
	Limit  int    `yaml:"limit,omitempty"`
	Path   string `yaml:"path,omitempty"`
}

// Loaded is an Evaluation with all definition files loaded. Models that name
// a models.dev reference directly are materialized as unresolved definitions.
type Loaded struct {
	Evaluation *Evaluation
	Providers  map[string]*Provider
	Agents     map[string]*Agent
	Models     map[string]*Model
	Skills     map[string]*Skill
	MCPs       map[string]*MCP
	Benchmarks map[string]*Benchmark
	Hash       string
}

func Load(path string) (*Loaded, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, &StageError{Stage: StageRead, Err: fmt.Errorf("read evaluation: %w", err)}
	}
	var ev Evaluation
	if err := strictUnmarshal(b, &ev); err != nil {
		return nil, &StageError{Stage: StageParse, Err: fmt.Errorf("parse evaluation: %w", err)}
	}
	ev.SourcePath = path
	ev.SourceDir = filepath.Dir(path)
	if ev.Trials == 0 {
		ev.Trials = 1
	}
	ld := &Loaded{
		Evaluation: &ev,
		Providers:  map[string]*Provider{},
		Agents:     map[string]*Agent{},
		Models:     map[string]*Model{},
		Skills:     map[string]*Skill{},
		MCPs:       map[string]*MCP{},
		Benchmarks: map[string]*Benchmark{},
	}
	for name, ref := range ev.Definitions.Providers {
		p, err := loadProvider(ev.SourceDir, name, ref)
		if err != nil {
			return nil, &StageError{Stage: StageLoad, Err: err}
		}
		ld.Providers[name] = p
	}
	for name, ref := range ev.Definitions.Agents {
		a, err := loadAgent(ev.SourceDir, name, ref)
		if err != nil {
			return nil, &StageError{Stage: StageLoad, Err: err}
		}
		ld.Agents[name] = a
	}
	for name, ref := range ev.Definitions.Models {
		m, err := loadModel(ev.SourceDir, name, ref)
		if err != nil {
			return nil, &StageError{Stage: StageLoad, Err: err}
		}
		ld.Models[name] = m
	}
	for name, ref := range ev.Definitions.Skills {
		s, err := loadSkill(ev.SourceDir, name, ref)
		if err != nil {
			return nil, &StageError{Stage: StageLoad, Err: err}
		}
		ld.Skills[name] = s
	}
	for name, ref := range ev.Definitions.MCPs {
		m, err := loadMCP(ev.SourceDir, name, ref)
		if err != nil {
			return nil, &StageError{Stage: StageLoad, Err: err}
		}
		ld.MCPs[name] = m
	}
	for name, ref := range ev.Definitions.Benchmarks {
		bm, err := loadBenchmark(ev.SourceDir, name, ref)
		if err != nil {
			return nil, &StageError{Stage: StageLoad, Err: err}
		}
		ld.Benchmarks[name] = bm
	}
	ld.materializeImplicitModels()
	if err := ld.Validate(); err != nil {
		return nil, &StageError{Stage: StageValidate, Err: err}
	}
	hash, err := ld.computeHash()
	if err != nil {
		return nil, &StageError{Stage: StageHash, Err: err}
	}
	ld.Hash = hash
	return ld, nil
}

func strictUnmarshal(b []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	return dec.Decode(out)
}

func loadProvider(dir, name, ref string) (*Provider, error) {
	if strings.HasPrefix(ref, "models.dev:") {
		if id := strings.TrimPrefix(ref, "models.dev:"); id == "" || strings.Contains(id, "/") {
			return nil, fmt.Errorf("provider %q: invalid models.dev ref %q (want models.dev:provider)", name, ref)
		}
		return &Provider{Kind: "Provider", Ref: ref, Metadata: core.Metadata{Name: name}}, nil
	}
	var p Provider
	if err := loadDefinition(dir, ref, &p); err != nil {
		return nil, fmt.Errorf("provider %q: %w", name, err)
	}
	if p.Kind != "Provider" {
		return nil, fmt.Errorf("provider %q: kind %q, want Provider", name, p.Kind)
	}
	p.Metadata.Name = name
	p.SourcePath = resolvePath(dir, ref)
	return &p, nil
}

func loadAgent(dir, name, ref string) (*Agent, error) {
	var a Agent
	if err := loadDefinition(dir, ref, &a); err != nil {
		return nil, fmt.Errorf("agent %q: %w", name, err)
	}
	if a.Kind != "Agent" {
		return nil, fmt.Errorf("agent %q: kind %q, want Agent", name, a.Kind)
	}
	a.Metadata.Name = name
	a.SourcePath = resolvePath(dir, ref)
	if a.Limits.TimeoutS == 0 && a.Limits.WallClockS > 0 {
		a.Limits.TimeoutS = a.Limits.WallClockS
	}
	if a.Limits.TimeoutS == 0 {
		a.Limits.TimeoutS = 300
	}
	return &a, nil
}

func loadModel(dir, name, ref string) (*Model, error) {
	if strings.HasPrefix(ref, "models.dev:") {
		rest := strings.TrimPrefix(ref, "models.dev:")
		if !validModelRef(rest) {
			return nil, fmt.Errorf("model %q: invalid models.dev ref %q (want models.dev:provider/model)", name, ref)
		}
		return &Model{Kind: "Model", Ref: ref, Metadata: core.Metadata{Name: name}}, nil
	}
	var m Model
	if err := loadDefinition(dir, ref, &m); err != nil {
		return nil, fmt.Errorf("model %q: %w", name, err)
	}
	if m.Kind != "Model" {
		return nil, fmt.Errorf("model %q: kind %q, want Model", name, m.Kind)
	}
	m.Metadata.Name = name
	m.SourcePath = resolvePath(dir, ref)
	return &m, nil
}

func loadSkill(dir, name, ref string) (*Skill, error) {
	resolved := resolvePath(dir, ref)
	if info, err := os.Stat(resolved); err == nil && info.IsDir() {
		return &Skill{
			Kind:       "Skill",
			Metadata:   core.Metadata{Name: name},
			Path:       resolved,
			SourcePath: resolved,
		}, nil
	}
	var s Skill
	if err := loadDefinition(dir, ref, &s); err != nil {
		return nil, fmt.Errorf("skill %q: %w", name, err)
	}
	if s.Kind != "Skill" {
		return nil, fmt.Errorf("skill %q: kind %q, want Skill", name, s.Kind)
	}
	s.Metadata.Name = name
	s.SourcePath = resolved
	if !filepath.IsAbs(s.Path) {
		s.Path = filepath.Join(filepath.Dir(s.SourcePath), s.Path)
	}
	return &s, nil
}

func loadMCP(dir, name, ref string) (*MCP, error) {
	var m MCP
	if err := loadDefinition(dir, ref, &m); err != nil {
		return nil, fmt.Errorf("mcp %q: %w", name, err)
	}
	if m.Kind != "MCP" {
		return nil, fmt.Errorf("mcp %q: kind %q, want MCP", name, m.Kind)
	}
	m.Metadata.Name = name
	m.SourcePath = resolvePath(dir, ref)
	return &m, nil
}

func loadBenchmark(dir, name, ref string) (*Benchmark, error) {
	var b Benchmark
	if err := loadDefinition(dir, ref, &b); err != nil {
		return nil, fmt.Errorf("benchmark %q: %w", name, err)
	}
	if b.Kind != "Benchmark" {
		return nil, fmt.Errorf("benchmark %q: kind %q, want Benchmark", name, b.Kind)
	}
	b.Metadata.Name = name
	b.SourcePath = resolvePath(dir, ref)
	if err := prepareBenchmark(&b); err != nil {
		return nil, fmt.Errorf("benchmark %q: %w", name, err)
	}
	if err := verifyLocalLock(&b); err != nil {
		return nil, fmt.Errorf("benchmark %q: %w", name, err)
	}
	return &b, nil
}

// LoadBenchmarkFile loads a benchmark bundle directly (without an Evaluation
// wrapper). It keeps the metadata.name written in the file.
func LoadBenchmarkFile(path string) (*Benchmark, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	var b Benchmark
	if err := loadDefinition(filepath.Dir(abs), filepath.Base(abs), &b); err != nil {
		return nil, err
	}
	if b.Kind != "Benchmark" {
		return nil, fmt.Errorf("kind %q, want Benchmark", b.Kind)
	}
	b.SourcePath = abs
	if err := prepareBenchmark(&b); err != nil {
		return nil, err
	}
	if err := validateBenchmark(&b); err != nil {
		return nil, err
	}
	return &b, nil
}

func prepareBenchmark(b *Benchmark) error {
	b.SourceDir = filepath.Dir(b.SourcePath)
	b.LockPath = benchlock.Path(b.SourcePath)
	lk, err := benchlock.Load(b.LockPath)
	if err != nil {
		return err
	}
	b.Lock = lk
	if len(b.Metrics) == 0 {
		b.Metrics = []string{"pass_rate", "mean_score", "cost_usd", "latency_ms"}
	}
	if b.Data != nil {
		if b.Data.Source == "" {
			switch {
			case b.Data.Path != "":
				b.Data.Source = "file"
			case b.Data.Repo != "":
				b.Data.Source = "huggingface"
			}
		}
		if b.Data.Source == "file" && b.Data.Path != "" && !filepath.IsAbs(b.Data.Path) {
			b.Data.Path = filepath.Join(b.SourceDir, b.Data.Path)
		}
	}
	return nil
}

// verifyLocalLock keeps eval and validate from silently using a grader or
// benchmark file that was modified after the lock was sealed.
func verifyLocalLock(b *Benchmark) error {
	if b.Lock == nil || len(b.Lock.Local) == 0 {
		return nil
	}
	got, err := benchlock.ScanLocal(b.SourceDir)
	if err != nil {
		return err
	}
	changed, missing := benchlock.Compare(b.Lock.Local, got)
	var problems []string
	if len(changed) > 0 {
		problems = append(problems, "modified: "+strings.Join(changed, ", "))
	}
	if len(missing) > 0 {
		problems = append(problems, "missing: "+strings.Join(missing, ", "))
	}
	if len(problems) > 0 {
		return fmt.Errorf("local files differ from benchmark.lock.json (%s); run benchmark sync --check", strings.Join(problems, "; "))
	}
	return nil
}

func loadDefinition(dir, ref string, out any) error {
	path := resolvePath(dir, ref)
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := strictUnmarshal(b, out); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func resolvePath(dir, ref string) string {
	if filepath.IsAbs(ref) {
		return ref
	}
	return filepath.Join(dir, ref)
}

func (l *Loaded) materializeImplicitModels() {
	for _, name := range l.axisValues(l.Evaluation.Base.Model, l.Evaluation.Matrix.Model) {
		if name == "" {
			continue
		}
		if _, ok := l.Models[name]; ok {
			continue
		}
		if ref, ok := implicitModelRef(name); ok {
			l.Models[name] = &Model{Kind: "Model", Ref: ref, Metadata: core.Metadata{Name: name}}
		}
	}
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
	provider, model, ok := strings.Cut(ref, "/")
	if !ok {
		return false
	}
	if strings.TrimSpace(provider) == "" || strings.TrimSpace(model) == "" {
		return false
	}
	if strings.ContainsAny(provider+model, " \t\n") {
		return false
	}
	return true
}

func (l *Loaded) Validate() error {
	ev := l.Evaluation
	if ev.APIVersion != APIVersion {
		return fmt.Errorf("unsupported apiVersion %q (want %s)", ev.APIVersion, APIVersion)
	}
	if ev.Kind != Kind {
		return fmt.Errorf("unsupported kind %q (want %s)", ev.Kind, Kind)
	}
	if ev.Metadata.Name == "" {
		return fmt.Errorf("metadata.name is required")
	}
	if ev.Base.Benchmark == "" {
		return fmt.Errorf("base.benchmark is required")
	}
	if _, ok := l.Benchmarks[ev.Base.Benchmark]; !ok {
		return fmt.Errorf("base.benchmark %q is not defined", ev.Base.Benchmark)
	}
	if err := checkAxisDisjoint("agent", ev.Base.Agent, ev.Matrix.Agent); err != nil {
		return err
	}
	if err := checkAxisDisjoint("model", ev.Base.Model, ev.Matrix.Model); err != nil {
		return err
	}
	if err := checkAxisDisjoint("skill", ev.Base.Skill, ev.Matrix.Skill); err != nil {
		return err
	}
	if err := checkAxisDisjoint("mcp", ev.Base.MCP, ev.Matrix.MCP); err != nil {
		return err
	}
	for axis, values := range map[string][]string{
		"agent": ev.Matrix.Agent,
		"model": ev.Matrix.Model,
		"skill": ev.Matrix.Skill,
		"mcp":   ev.Matrix.MCP,
	} {
		for _, value := range values {
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("axis %q has an empty matrix value", axis)
			}
		}
	}
	if err := checkNames("agent", l.axisValues(ev.Base.Agent, ev.Matrix.Agent), l.Agents); err != nil {
		return err
	}
	if err := checkNames("model", l.axisValues(ev.Base.Model, ev.Matrix.Model), l.Models); err != nil {
		return err
	}
	if err := checkSkillNames(l.axisValues(ev.Base.Skill, ev.Matrix.Skill), l.Skills); err != nil {
		return err
	}
	if err := checkMCPNames(l.axisValues(ev.Base.MCP, ev.Matrix.MCP), l.MCPs); err != nil {
		return err
	}
	if ev.Trials < 1 {
		return fmt.Errorf("trials must be >= 1")
	}
	agents := l.axisValues(ev.Base.Agent, ev.Matrix.Agent)
	models := l.axisValues(ev.Base.Model, ev.Matrix.Model)
	if len(agents) == 0 && len(models) == 0 {
		return fmt.Errorf("evaluation needs an agent or model axis")
	}
	if len(agents) > 0 && len(models) == 0 {
		for _, name := range agents {
			if a := l.Agents[name]; a != nil && a.Driver.Kind() == "builtin" {
				return fmt.Errorf("agent %q: builtin driver requires a model axis", name)
			}
		}
	}
	usesSkill := l.usesSkill()
	if usesSkill && len(agents) == 0 {
		return fmt.Errorf("skill %q requires an agent axis", l.firstSkill())
	}
	if usesSkill {
		for _, name := range agents {
			a := l.Agents[name]
			if a == nil {
				continue
			}
			if a.Skills == nil {
				return fmt.Errorf("agent %q: skills.install is required when the matrix uses a skill", a.Metadata.Name)
			}
			if err := validateSkillInstall(a); err != nil {
				return err
			}
		}
	}
	if l.usesMCP() && len(agents) == 0 {
		return fmt.Errorf("mcp %q requires an agent axis", l.firstMCP())
	}
	if err := l.validateAgents(); err != nil {
		return err
	}
	if err := l.validateProviders(); err != nil {
		return err
	}
	if err := l.validateModels(); err != nil {
		return err
	}
	if err := l.validateSkills(); err != nil {
		return err
	}
	if err := l.validateMCPs(); err != nil {
		return err
	}
	for name, b := range l.Benchmarks {
		if err := validateBenchmark(b); err != nil {
			return fmt.Errorf("benchmark %q: %w", name, err)
		}
	}
	if b := l.Benchmark(); b != nil && benchmarkHasMultiTurn(b) {
		agents := l.axisValues(ev.Base.Agent, ev.Matrix.Agent)
		if len(agents) == 0 {
			return fmt.Errorf("multi-turn benchmark %q requires an agent axis", b.Metadata.Name)
		}
		for _, name := range agents {
			a := l.Agents[name]
			if a == nil {
				continue
			}
			if kind := a.Driver.Kind(); kind != "builtin" && kind != "cli" {
				return fmt.Errorf("agent %q: multi-turn benchmark %q requires builtin or cli, got %s", name, b.Metadata.Name, kind)
			}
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
	return false
}

func (l *Loaded) validateAgents() error {
	for name, a := range l.Agents {
		kind := a.Driver.Kind()
		if kind == "" {
			return fmt.Errorf("agent %q: driver.kind is required", name)
		}
		switch kind {
		case "builtin", "cli":
		default:
			return fmt.Errorf("agent %q: unsupported driver kind %q (available: builtin, cli)", name, kind)
		}
		if kind == "cli" && len(a.Driver.Command) == 0 {
			return fmt.Errorf("agent %q: driver.command is required for %s", name, kind)
		}
		if kind == "builtin" {
			if a.Driver.Temperature != nil && (*a.Driver.Temperature < 0 || *a.Driver.Temperature > 2) {
				return fmt.Errorf("agent %q: driver.temperature must be between 0 and 2", name)
			}
			for _, tool := range a.Driver.Tools {
				switch tool {
				case "none", "read_file", "write_file", "list_dir", "shell":
				default:
					return fmt.Errorf("agent %q: unsupported builtin tool %q", name, tool)
				}
			}
			if len(a.Driver.Tools) > 1 {
				for _, tool := range a.Driver.Tools {
					if tool == "none" {
						return fmt.Errorf("agent %q: builtin tool \"none\" cannot be combined with other tools", name)
					}
				}
			}
		}
		if a.Limits.TimeoutS < 0 || a.Limits.WallClockS < 0 || a.Limits.MaxSteps < 0 || a.Limits.MaxUSD < 0 {
			return fmt.Errorf("agent %q: limits must be non-negative", name)
		}
		if a.Skills != nil {
			if err := validateSkillInstall(a); err != nil {
				return err
			}
		}
		if a.MCP != nil {
			if a.MCP.Env != "" && !envName.MatchString(a.MCP.Env) {
				return fmt.Errorf("agent %q: mcp.env %q is not a valid environment variable name", name, a.MCP.Env)
			}
			if a.MCP.Config != "" {
				clean := filepath.Clean(a.MCP.Config)
				if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
					return fmt.Errorf("agent %q: mcp.config %q must be relative to the workspace", name, a.MCP.Config)
				}
			}
		}
	}
	return nil
}

func validateSkillInstall(a *Agent) error {
	if a.Skills.Install == "" {
		return fmt.Errorf("agent %q: skills.install is required when skills is set", a.Metadata.Name)
	}
	if a.Skills.Env != "" && !envName.MatchString(a.Skills.Env) {
		return fmt.Errorf("agent %q: skills.env %q is not a valid environment variable name", a.Metadata.Name, a.Skills.Env)
	}
	clean := filepath.Clean(a.Skills.Install)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("agent %q: skills.install %q must be relative to the workspace", a.Metadata.Name, a.Skills.Install)
	}
	return nil
}

func (l *Loaded) validateProviders() error {
	for name, p := range l.Providers {
		if p.Ref != "" {
			continue
		}
		switch strings.ToLower(p.Protocol) {
		case "", "openai", "openai-compatible", "openai_compatible", "anthropic", "claude", "google", "gemini", "google-generative-ai":
		default:
			return fmt.Errorf("provider %q: unsupported protocol %q", name, p.Protocol)
		}
		if p.BaseURL == "" {
			return fmt.Errorf("provider %q: base_url is required", name)
		}
	}
	return nil
}

func (l *Loaded) validateModels() error {
	for name, m := range l.Models {
		if m.Ref != "" {
			if !strings.HasPrefix(m.Ref, "models.dev:") || !validModelRef(strings.TrimPrefix(m.Ref, "models.dev:")) {
				return fmt.Errorf("model %q: invalid ref %q", name, m.Ref)
			}
			continue
		}
		switch strings.ToLower(m.Protocol) {
		case "mock":
			if len(m.Mock) == 0 {
				return fmt.Errorf("model %q: protocol mock requires at least one mock step", name)
			}
			for i, step := range m.Mock {
				if (step.Tool == "") == (step.Final == "") {
					return fmt.Errorf("model %q: mock step %d must set exactly one of tool or final", name, i)
				}
				if step.Tool != "" && step.Final != "" {
					return fmt.Errorf("model %q: mock step %d sets both tool and final", name, i)
				}
			}
			continue
		}
		if m.ID == "" {
			return fmt.Errorf("model %q: id is required", name)
		}
		if m.Provider == "" && (strings.TrimSpace(m.Protocol) == "" || strings.TrimSpace(m.BaseURL) == "") {
			return fmt.Errorf("model %q: provider is required unless protocol and base_url are set", name)
		}
		switch strings.ToLower(m.Protocol) {
		case "", "openai", "openai-compatible", "openai_compatible", "anthropic", "claude", "google", "gemini", "google-generative-ai":
		default:
			return fmt.Errorf("model %q: unsupported protocol %q", name, m.Protocol)
		}
		if m.Params.Temperature != nil && (*m.Params.Temperature < 0 || *m.Params.Temperature > 2) {
			return fmt.Errorf("model %q: params.temperature must be between 0 and 2", name)
		}
		if m.Params.MaxTokens < 0 {
			return fmt.Errorf("model %q: params.max_tokens must be non-negative", name)
		}
		if m.Limits.Context < 0 || m.Limits.Output < 0 || m.Cost.Input < 0 || m.Cost.Output < 0 {
			return fmt.Errorf("model %q: limits and cost must be non-negative", name)
		}
	}
	return nil
}

func (l *Loaded) validateSkills() error {
	for name, s := range l.Skills {
		if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
			return fmt.Errorf("skill name %q is not a valid directory name", name)
		}
		if s.Path == "" {
			return fmt.Errorf("skill %q: path is required", name)
		}
		info, err := os.Stat(s.Path)
		if err != nil {
			return fmt.Errorf("skill %q: %w", name, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("skill %q: path %s is not a directory", name, s.Path)
		}
		if err := checkSkillFrontmatter(name, s.Path); err != nil {
			return err
		}
	}
	return nil
}

func (l *Loaded) validateMCPs() error {
	for name, m := range l.MCPs {
		switch strings.ToLower(strings.TrimSpace(m.Lifecycle)) {
		case "", "session", "run":
		default:
			return fmt.Errorf("mcp %q: lifecycle %q must be session or run", name, m.Lifecycle)
		}
		hasCommand := len(m.Command) > 0
		hasURL := strings.TrimSpace(m.URL) != ""
		if hasCommand && hasURL {
			return fmt.Errorf("mcp %q: command and url are mutually exclusive", name)
		}
		if !hasCommand && !hasURL {
			return fmt.Errorf("mcp %q: command or url is required", name)
		}
		if hasCommand {
			for i, arg := range m.Command {
				if strings.TrimSpace(arg) == "" && i == 0 {
					return fmt.Errorf("mcp %q: command[0] is empty", name)
				}
			}
		}
		if hasURL {
			if !strings.HasPrefix(m.URL, "http://") && !strings.HasPrefix(m.URL, "https://") {
				return fmt.Errorf("mcp %q: url must start with http:// or https://", name)
			}
		}
	}
	return nil
}

func checkSkillFrontmatter(name, dir string) error {
	var body []byte
	for _, file := range []string{"SKILL.md", "skill.md"} {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if err == nil {
			body = b
			break
		}
	}
	if body == nil {
		return nil
	}
	text := strings.TrimSpace(string(body))
	if !strings.HasPrefix(text, "---") {
		return fmt.Errorf("skill %q: SKILL.md is missing YAML frontmatter", name)
	}
	parts := strings.SplitN(text, "---", 3)
	if len(parts) < 3 {
		return fmt.Errorf("skill %q: SKILL.md has unterminated frontmatter", name)
	}
	var fm struct {
		Name string `yaml:"name"`
	}
	if err := yaml.Unmarshal([]byte(parts[1]), &fm); err != nil {
		return fmt.Errorf("skill %q: parse SKILL.md frontmatter: %w", name, err)
	}
	if fm.Name != "" && fm.Name != name {
		return fmt.Errorf("skill %q: SKILL.md name %q must match the definition name", name, fm.Name)
	}
	return nil
}

func validateExpectedCalls(calls []core.ExpectedToolCall) error {
	for i, call := range calls {
		if strings.TrimSpace(call.Tool) == "" {
			return fmt.Errorf("trajectory step %d: tool is required", i+1)
		}
	}
	return nil
}

func validateBenchmark(b *Benchmark) error {
	if len(b.Scorers) == 0 {
		return fmt.Errorf("scorers are required")
	}
	if b.Data == nil && len(b.Cases) == 0 {
		return fmt.Errorf("data or cases is required")
	}
	if b.Data != nil {
		switch b.Data.Source {
		case "file":
			if b.Data.Path == "" {
				return fmt.Errorf("data.path is required for file source")
			}
			info, err := os.Stat(b.Data.Path)
			if err != nil {
				return fmt.Errorf("data.path: %w", err)
			}
			if info.IsDir() {
				return fmt.Errorf("data.path %s is a directory", b.Data.Path)
			}
		case "huggingface":
			if b.Data.Repo == "" {
				return fmt.Errorf("data.repo is required for huggingface source")
			}
		default:
			return fmt.Errorf("unsupported data.source %q (use file or huggingface)", b.Data.Source)
		}
		if len(b.Cases) == 0 {
			return fmt.Errorf("data requires at least one case template")
		}
		if b.Lock != nil && b.Lock.Data != nil {
			if b.Lock.Data.Repo != "" && b.Data.Repo != "" && b.Lock.Data.Repo != b.Data.Repo {
				return fmt.Errorf("data.repo %q does not match benchmark.lock.json repo %q", b.Data.Repo, b.Lock.Data.Repo)
			}
			if b.Data.Config != "" && b.Lock.Data.Config != "" && b.Data.Config != b.Lock.Data.Config {
				return fmt.Errorf("data.config %q does not match benchmark.lock.json config %q", b.Data.Config, b.Lock.Data.Config)
			}
			if b.Data.Split != "" && b.Lock.Data.Split != "" && b.Data.Split != b.Lock.Data.Split {
				return fmt.Errorf("data.split %q does not match benchmark.lock.json split %q", b.Data.Split, b.Lock.Data.Split)
			}
		}
	}
	for i, c := range b.Cases {
		if c.Input == "" && len(c.Turns) == 0 {
			return fmt.Errorf("case %d: input or turns is required", i)
		}
		if c.Input != "" && len(c.Turns) > 0 {
			return fmt.Errorf("case %d: input and turns cannot both be set", i)
		}
		for j, turn := range c.Turns {
			if turn.Input == "" {
				return fmt.Errorf("case %d turn %d: input is required", i, j+1)
			}
			if err := validateExpectedCalls(turn.Trajectory); err != nil {
				return fmt.Errorf("case %d turn %d: %w", i, j+1, err)
			}
		}
		if err := validateExpectedCalls(c.Trajectory); err != nil {
			return fmt.Errorf("case %d: %w", i, err)
		}
		if c.Workspace != "" && !strings.Contains(c.Workspace, "{{") {
			workspace := c.Workspace
			if !filepath.IsAbs(workspace) {
				workspace = filepath.Join(b.SourceDir, workspace)
			}
			info, err := os.Stat(workspace)
			if err != nil {
				return fmt.Errorf("case %d workspace: %w", i, err)
			}
			if !info.IsDir() {
				return fmt.Errorf("case %d workspace %s is not a directory", i, workspace)
			}
		}
	}
	if b.Answer != nil {
		switch strings.ToLower(strings.TrimSpace(b.Answer.Extract)) {
		case "boxed", "answer_line", "last_integer", "choice":
		case "regex":
			if strings.TrimSpace(b.Answer.Pattern) == "" {
				return fmt.Errorf("answer.pattern is required when answer.extract is regex")
			}
			if _, err := regexp.Compile(b.Answer.Pattern); err != nil {
				return fmt.Errorf("answer.pattern %q is not a valid regular expression: %w", b.Answer.Pattern, err)
			}
		case "":
			return fmt.Errorf("answer.extract is required when answer is set")
		default:
			return fmt.Errorf("unknown answer.extract %q (use boxed, answer_line, last_integer, choice, or regex)", b.Answer.Extract)
		}
		switch strings.ToLower(strings.TrimSpace(b.Answer.Fallback)) {
		case "", "boxed", "answer_line", "last_integer", "choice", "regex":
		default:
			return fmt.Errorf("unknown answer.fallback %q", b.Answer.Fallback)
		}
	}
	scorerIDs := map[string]core.GraderSpec{}
	for _, spec := range b.Scorers {
		if err := graders.ValidateSpec(spec); err != nil {
			return err
		}
		id := spec.SpecID()
		if prev, ok := scorerIDs[id]; ok {
			return fmt.Errorf("duplicate scorer id %q (set an explicit id to distinguish ref %q from ref %q)", id, prev.Ref, spec.Ref)
		}
		scorerIDs[id] = spec
	}
	seen := map[string]bool{}
	for _, metric := range b.Metrics {
		if !ValidateMetric(metric) {
			return fmt.Errorf("unknown metric %q", metric)
		}
		if id, ok := strings.CutPrefix(metric, "scorer."); ok {
			if _, exists := scorerIDs[id]; !exists {
				return fmt.Errorf("metric %q references unknown scorer %q", metric, id)
			}
		}
		if seen[metric] {
			return fmt.Errorf("duplicate metric %q", metric)
		}
		seen[metric] = true
	}
	return nil
}

func checkAxisDisjoint(axis, base string, matrix []string) error {
	if base != "" && len(matrix) > 0 {
		return fmt.Errorf("axis %q cannot be both base and matrix", axis)
	}
	return nil
}

func checkNames[T any](axis string, names []string, defs map[string]T) error {
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" {
			continue
		}
		if seen[name] {
			return fmt.Errorf("axis %q has duplicate value %q", axis, name)
		}
		seen[name] = true
		if _, ok := defs[name]; !ok {
			return fmt.Errorf("axis %q references undefined %q", axis, name)
		}
	}
	return nil
}

func checkSkillNames(names []string, defs map[string]*Skill) error {
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" {
			continue
		}
		if seen[name] {
			return fmt.Errorf("axis skill has duplicate value %q", name)
		}
		seen[name] = true
		if name == SkillNone {
			continue
		}
		if _, ok := defs[name]; !ok {
			return fmt.Errorf("axis skill references undefined %q", name)
		}
	}
	return nil
}

func checkMCPNames(names []string, defs map[string]*MCP) error {
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" {
			continue
		}
		if seen[name] {
			return fmt.Errorf("axis mcp has duplicate value %q", name)
		}
		seen[name] = true
		if name == MCPNone {
			continue
		}
		if _, ok := defs[name]; !ok {
			return fmt.Errorf("axis mcp references undefined %q", name)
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

func (l *Loaded) usesSkill() bool {
	for _, name := range l.axisValues(l.Evaluation.Base.Skill, l.Evaluation.Matrix.Skill) {
		if name != "" && name != SkillNone {
			return true
		}
	}
	return false
}

func (l *Loaded) firstSkill() string {
	for _, name := range l.axisValues(l.Evaluation.Base.Skill, l.Evaluation.Matrix.Skill) {
		if name != "" && name != SkillNone {
			return name
		}
	}
	return ""
}

func (l *Loaded) usesMCP() bool {
	for _, name := range l.axisValues(l.Evaluation.Base.MCP, l.Evaluation.Matrix.MCP) {
		if name != "" && name != MCPNone {
			return true
		}
	}
	return false
}

func (l *Loaded) firstMCP() string {
	for _, name := range l.axisValues(l.Evaluation.Base.MCP, l.Evaluation.Matrix.MCP) {
		if name != "" && name != MCPNone {
			return name
		}
	}
	return ""
}

// Plan expands the matrix into its Cartesian product.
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
	for i, s := range skills {
		if s == "" {
			skills[i] = SkillNone
		}
		if s != "" && s != SkillNone && len(agents) == 1 && agents[0] == "" {
			return nil, fmt.Errorf("skill %q requires an agent axis", s)
		}
	}
	mcps := l.axisValues(ev.Base.MCP, ev.Matrix.MCP)
	if len(mcps) == 0 {
		mcps = []string{MCPNone}
	}
	for i, name := range mcps {
		if name == "" {
			mcps[i] = MCPNone
		}
		if name != "" && name != MCPNone && len(agents) == 1 && agents[0] == "" {
			return nil, fmt.Errorf("mcp %q requires an agent axis", name)
		}
	}
	cells := make([]core.Cell, 0, len(agents)*len(models)*len(skills)*len(mcps))
	for _, a := range agents {
		for _, m := range models {
			for _, s := range skills {
				for _, mcp := range mcps {
					cells = append(cells, core.Cell{Agent: a, Model: m, Skill: s, MCP: mcp, Benchmark: ev.Base.Benchmark})
				}
			}
		}
	}
	return cells, nil
}

func (l *Loaded) Benchmark() *Benchmark {
	return l.Benchmarks[l.Evaluation.Base.Benchmark]
}

func (l *Loaded) BenchmarkCases(ctx context.Context) ([]core.CaseSpec, error) {
	return l.BenchmarkCasesWithOptions(ctx, false)
}

// BenchmarkCasesWithOptions lets read-only callers such as inspect avoid
// network access while still validating cached data and local files.
func (l *Loaded) BenchmarkCasesWithOptions(ctx context.Context, offline bool) ([]core.CaseSpec, error) {
	b := l.Benchmark()
	if b == nil {
		return nil, fmt.Errorf("benchmark %q is not defined", l.Evaluation.Base.Benchmark)
	}
	return b.ExpandCasesWithOptions(ctx, offline)
}

func (b *Benchmark) ExpandCases(ctx context.Context) ([]core.CaseSpec, error) {
	return b.ExpandCasesWithOptions(ctx, false)
}

func (b *Benchmark) ExpandCasesWithOptions(ctx context.Context, offline bool) ([]core.CaseSpec, error) {
	if b.Data == nil {
		out := make([]core.CaseSpec, 0, len(b.Cases))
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
	if len(b.Cases) == 0 {
		return nil, fmt.Errorf("benchmark %q: data requires at least one case template", b.Metadata.Name)
	}
	src := dataset.Source{
		Source:  b.Data.Source,
		Repo:    b.Data.Repo,
		Config:  b.Data.Config,
		Split:   b.Data.Split,
		Limit:   b.Data.Limit,
		Path:    b.Data.Path,
		Offline: offline,
	}
	if b.Lock != nil && b.Lock.Data != nil {
		if src.Config == "" {
			src.Config = b.Lock.Data.Config
		}
		if src.Split == "" {
			src.Split = b.Lock.Data.Split
		}
		src.Revision = b.Lock.Data.Revision
		if src.Limit <= 0 {
			src.ExpectedRows = b.Lock.Data.Rows
			src.ExpectedSHA256 = b.Lock.Data.SHA256
		} else if b.Lock.Data.SHA256 != "" {
			return nil, fmt.Errorf("benchmark %q: data.limit cannot be combined with a locked row hash", b.Metadata.Name)
		}
	}
	rows, err := dataset.Fetch(ctx, src)
	if err != nil {
		return nil, fmt.Errorf("benchmark %q data: %w", b.Metadata.Name, err)
	}
	out := make([]core.CaseSpec, 0, len(rows)*len(b.Cases))
	seen := map[string]bool{}
	for i, row := range rows {
		ctxRow := struct {
			Row      dataset.Row
			RowIndex int
		}{row, i}
		for _, tmpl := range b.Cases {
			c, err := expandCase(tmpl, ctxRow)
			if err != nil {
				return nil, fmt.Errorf("benchmark %q row %d: %w", b.Metadata.Name, i, err)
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
	}
	return out, nil
}

func uniqueID(id string, seen map[string]bool) string {
	candidate := id
	for n := 2; seen[candidate]; n++ {
		candidate = fmt.Sprintf("%s#%d", id, n)
	}
	seen[candidate] = true
	return candidate
}

func expandCase(c core.CaseSpec, data any) (core.CaseSpec, error) {
	out := core.CaseSpec{Tags: c.Tags}
	var err error
	if out.ID, err = renderDataTemplate(c.ID, data); err != nil {
		return out, err
	}
	if out.Input, err = renderDataTemplate(c.Input, data); err != nil {
		return out, err
	}
	if out.Setup, err = renderDataTemplates(c.Setup, data); err != nil {
		return out, err
	}
	if c.Workspace != "" {
		if out.Workspace, err = renderDataTemplate(c.Workspace, data); err != nil {
			return out, err
		}
	}
	if c.Expected != nil {
		if out.Expected, err = renderDataMap(c.Expected, data); err != nil {
			return out, err
		}
	}
	if out.Trajectory, err = renderExpectedCalls(c.Trajectory, data); err != nil {
		return out, err
	}
	if len(c.Turns) > 0 {
		out.Turns = make([]core.TurnSpec, 0, len(c.Turns))
		for _, turn := range c.Turns {
			rendered := core.TurnSpec{}
			if rendered.Input, err = renderDataTemplate(turn.Input, data); err != nil {
				return out, err
			}
			if turn.Expected != nil {
				if rendered.Expected, err = renderDataMap(turn.Expected, data); err != nil {
					return out, err
				}
			}
			if rendered.Trajectory, err = renderExpectedCalls(turn.Trajectory, data); err != nil {
				return out, err
			}
			out.Turns = append(out.Turns, rendered)
		}
	}
	if c.Metadata != nil {
		if out.Metadata, err = renderDataMap(c.Metadata, data); err != nil {
			return out, err
		}
	}
	return out, nil
}

func renderExpectedCalls(calls []core.ExpectedToolCall, data any) ([]core.ExpectedToolCall, error) {
	if len(calls) == 0 {
		return nil, nil
	}
	out := make([]core.ExpectedToolCall, 0, len(calls))
	for _, call := range calls {
		rendered := core.ExpectedToolCall{}
		var err error
		if rendered.Tool, err = renderDataTemplate(call.Tool, data); err != nil {
			return nil, err
		}
		if call.Args != nil {
			if rendered.Args, err = renderDataMap(call.Args, data); err != nil {
				return nil, err
			}
		}
		out = append(out, rendered)
	}
	return out, nil
}

func renderDataTemplate(text string, data any) (string, error) {
	if !strings.Contains(text, "{{") {
		return text, nil
	}
	t, err := template.New("row").Option("missingkey=error").Funcs(templateFuncs).Parse(text)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	if err := t.Execute(&sb, data); err != nil {
		return "", err
	}
	return sb.String(), nil
}

func renderDataTemplates(values []string, data any) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		rendered, err := renderDataTemplate(value, data)
		if err != nil {
			return nil, err
		}
		out = append(out, rendered)
	}
	return out, nil
}

func renderDataMap(m map[string]any, data any) (map[string]any, error) {
	out := make(map[string]any, len(m))
	for k, v := range m {
		switch t := v.(type) {
		case string:
			s, err := renderDataTemplate(t, data)
			if err != nil {
				return nil, err
			}
			out[k] = s
		case map[string]any:
			child, err := renderDataMap(t, data)
			if err != nil {
				return nil, err
			}
			out[k] = child
		default:
			out[k] = v
		}
	}
	return out, nil
}

// TemplateData is the render context for Agent command/env and scorer args.
type TemplateData struct {
	Case      core.CaseSpec
	Workspace string
	Turn      int
	SessionID string
	Input     string
	Run       struct{ ID string }
	Agent     struct{ Name string }
	Model     struct {
		Provider  string
		ID        string
		Ref       string
		Protocol  string
		BaseURL   string
		APIKey    string
		APIKeyEnv string
		Context   int
		Output    int
	}
	Skill struct {
		Name string
		Dir  string
	}
	MCP struct {
		Name       string
		URL        string
		ConfigPath string
	}
	Benchmark struct{ Name string }
	Cell      core.Cell
	Env       map[string]string
}

// Environment returns the process environment as a template map.
func Environment() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			out[kv[:i]] = kv[i+1:]
		}
	}
	return out
}

var templateFuncs = template.FuncMap{
	"letter": indexLetter,
}

// indexLetter maps a zero-based choice index (0-25) to A-Z. Non-numeric or
// out-of-range values are returned unchanged so template errors stay obvious.
func indexLetter(v any) string {
	s := strings.TrimSpace(fmt.Sprint(v))
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 25 {
		return s
	}
	return string(rune('A' + n))
}

func Render(text string, data TemplateData) (string, error) {
	if !strings.Contains(text, "{{") {
		return text, nil
	}
	t, err := template.New("value").Option("missingkey=error").Funcs(templateFuncs).Parse(text)
	if err != nil {
		return "", fmt.Errorf("template parse %q: %w", text, err)
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return "", fmt.Errorf("template execute %q: %w", text, err)
	}
	return b.String(), nil
}

func RenderSlice(values []string, data TemplateData) ([]string, error) {
	out := make([]string, 0, len(values))
	for _, v := range values {
		r, err := Render(v, data)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

// RenderValue recursively renders string values in a scorer args tree.
func RenderValue(v any, data TemplateData) (any, error) {
	switch t := v.(type) {
	case string:
		return Render(t, data)
	case []any:
		out := make([]any, 0, len(t))
		for _, item := range t {
			r, err := RenderValue(item, data)
			if err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, nil
	case []string:
		out := make([]string, 0, len(t))
		for _, item := range t {
			r, err := Render(item, data)
			if err != nil {
				return nil, err
			}
			out = append(out, r)
		}
		return out, nil
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			r, err := RenderValue(item, data)
			if err != nil {
				return nil, err
			}
			out[k] = r
		}
		return out, nil
	default:
		return v, nil
	}
}

var (
	envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

var supportedMetrics = map[string]bool{
	"pass_rate":  true,
	"pass@k":     true,
	"pass^k":     true,
	"mean_score": true,
	"cost_usd":   true,
	"latency_ms": true,
	"error_rate": true,
}

// ValidateMetric reports whether a benchmark metric is supported. Custom
// scorer metrics use the scorer.<id> form; the id itself is validated against
// the benchmark's scorer list by validateBenchmark.
func ValidateMetric(metric string) bool {
	if supportedMetrics[metric] {
		return true
	}
	id, ok := strings.CutPrefix(metric, "scorer.")
	return ok && id != ""
}

func (l *Loaded) computeHash() (string, error) {
	type source struct {
		name string
		path string
		ref  string
	}
	var sources []source
	add := func(name, path, ref string) {
		sources = append(sources, source{name: name, path: path, ref: ref})
	}
	add("evaluation", l.Evaluation.SourcePath, "")
	for name, p := range l.Providers {
		add("provider/"+name, p.SourcePath, p.Ref)
	}
	for name, a := range l.Agents {
		add("agent/"+name, a.SourcePath, "")
	}
	for name, m := range l.Models {
		add("model/"+name, m.SourcePath, m.Ref)
	}
	for name, s := range l.Skills {
		path := s.SourcePath
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			path = ""
		}
		add("skill/"+name, path, "")
	}
	for name, m := range l.MCPs {
		add("mcp/"+name, m.SourcePath, "")
	}
	for name, b := range l.Benchmarks {
		add("benchmark/"+name, b.SourcePath, "")
		if b.LockPath != "" {
			if _, err := os.Stat(b.LockPath); err == nil {
				add("benchmark/"+name+"/lock", b.LockPath, "")
			}
		}
		if b.Data != nil && b.Data.Source == "file" && b.Data.Path != "" {
			add("benchmark/"+name+"/data", b.Data.Path, "")
		}
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].name < sources[j].name })
	h := sha256.New()
	for _, s := range sources {
		h.Write([]byte(s.name))
		h.Write([]byte{0})
		if s.path != "" {
			data, err := os.ReadFile(s.path)
			if err != nil {
				return "", err
			}
			h.Write(data)
		} else {
			h.Write([]byte(s.ref))
		}
		h.Write([]byte{0})
	}
	skillNames := make([]string, 0, len(l.Skills))
	for name := range l.Skills {
		skillNames = append(skillNames, name)
	}
	sort.Strings(skillNames)
	for _, name := range skillNames {
		h.Write([]byte("skill-tree/" + name))
		h.Write([]byte{0})
		if err := hashDir(h, l.Skills[name].Path); err != nil {
			return "", err
		}
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashDir(h io.Writer, dir string) error {
	return filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if _, err := h.Write([]byte(rel)); err != nil {
			return err
		}
		if _, err := h.Write([]byte{0}); err != nil {
			return err
		}
		if _, err := h.Write(b); err != nil {
			return err
		}
		_, err = h.Write([]byte{0})
		return err
	})
}
