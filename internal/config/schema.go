package config

import (
	"context"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/benchlock"
	"github.com/agore-dev/agore-eval/internal/core"
	"gopkg.in/yaml.v3"
	"strings"
)

const (
	SkillNone = "none"
	MCPNone   = "none"

	DefaultBuiltinMaxSteps         = 20
	DefaultWorkspaceTreeMaxEntries = 200
)

type SourceLoc struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column,omitempty"`
}
type Issue struct {
	Stage, Key, Message string
	Loc                 *SourceLoc
}

func (i Issue) Error() string { return i.Message }

type Evaluation struct {
	Name        string               `yaml:"name"`
	Version     string               `yaml:"version,omitempty"`
	Description string               `yaml:"description,omitempty"`
	Concurrency int                  `yaml:"concurrency,omitempty"`
	Trials      int                  `yaml:"trials,omitempty"`
	Agents      map[string]AgentRef  `yaml:"agents,omitempty"`
	Models      map[string]ModelRef  `yaml:"models,omitempty"`
	Skills      map[string]string    `yaml:"skills,omitempty"`
	MCPs        map[string]MCPRef    `yaml:"mcps,omitempty"`
	Benchmark   BenchmarkRef         `yaml:"benchmark"`
	Base        Base                 `yaml:"base,omitempty"`
	Matrix      Matrix               `yaml:"matrix,omitempty"`
	Cache       CacheConfig          `yaml:"cache,omitempty"`
	SourcePath  string               `yaml:"-"`
	SourceDir   string               `yaml:"-"`
	Locations   map[string]SourceLoc `yaml:"-"`
}
type CacheConfig struct {
	TTL  string `yaml:"ttl,omitempty"`
	Salt string `yaml:"salt,omitempty"`
}
type Base struct {
	Agent string `yaml:"agent,omitempty"`
	Model string `yaml:"model,omitempty"`
	Skill string `yaml:"skill,omitempty"`
	MCP   string `yaml:"mcp,omitempty"`
}
type Matrix struct {
	Agent []string `yaml:"agent,omitempty"`
	Model []string `yaml:"model,omitempty"`
	Skill []string `yaml:"skill,omitempty"`
	MCP   []string `yaml:"mcp,omitempty"`
}
type Agent struct {
	Driver                  string            `yaml:"driver"`
	Command                 []string          `yaml:"command,omitempty"`
	Env                     map[string]string `yaml:"env,omitempty"`
	Instruction             string            `yaml:"instruction,omitempty"`
	Tools                   []string          `yaml:"tools,omitempty"`
	IncludeWorkspaceTree    *bool             `yaml:"include_workspace_tree,omitempty"`
	WorkspaceTreeMaxEntries int               `yaml:"workspace_tree_max_entries,omitempty"`
	Skills                  *SkillInstall     `yaml:"skills,omitempty"`
	MCP                     *MCPInstall       `yaml:"mcp,omitempty"`
	Limits                  Limits            `yaml:"limits,omitempty"`
	Name                    string            `yaml:"-"`
	SourcePath              string            `yaml:"-"`
}

func (a *Agent) WorkspaceTreeEnabled() bool {
	if a == nil || a.IncludeWorkspaceTree == nil {
		return true
	}
	return *a.IncludeWorkspaceTree
}
func (a *Agent) WorkspaceTreeLimit() int {
	if a == nil || a.WorkspaceTreeMaxEntries <= 0 {
		return DefaultWorkspaceTreeMaxEntries
	}
	return a.WorkspaceTreeMaxEntries
}

type SkillInstall struct {
	Install string `yaml:"install,omitempty"`
	Env     string `yaml:"env,omitempty"`
}
type MCPInstall struct {
	Config string `yaml:"config,omitempty"`
	Env    string `yaml:"env,omitempty"`
}
type Limits struct {
	TimeoutS int     `yaml:"timeout_s,omitempty"`
	MaxSteps int     `yaml:"max_steps,omitempty"`
	MaxUSD   float64 `yaml:"max_usd,omitempty"`
}
type Model struct {
	Provider        string            `yaml:"provider,omitempty"`
	ID              string            `yaml:"id,omitempty"`
	BaseURL         string            `yaml:"base_url,omitempty"`
	Protocol        string            `yaml:"protocol,omitempty"`
	APIKeyEnv       string            `yaml:"api_key_env,omitempty"`
	Headers         map[string]string `yaml:"headers,omitempty"`
	Params          ModelParams       `yaml:"params,omitempty"`
	Limits          ModelLimits       `yaml:"limits,omitempty"`
	Cost            ModelCost         `yaml:"cost,omitempty"`
	RateLimit       ModelRateLimit    `yaml:"rate_limit,omitempty"`
	Retry           RetryConfig       `yaml:"retry,omitempty"`
	RequestTimeoutS int               `yaml:"request_timeout_s,omitempty"`
	Script          []MockStep        `yaml:"script,omitempty"`
	Ref             string            `yaml:"-"`
	Name            string            `yaml:"-"`
	SourcePath      string            `yaml:"-"`
}
type ModelParams struct {
	Temperature *float64       `yaml:"temperature,omitempty"`
	MaxTokens   int            `yaml:"max_tokens,omitempty"`
	Extra       map[string]any `yaml:"extra,omitempty"`
}
type ModelRateLimit struct {
	Concurrency   int `yaml:"concurrency,omitempty"`
	RPM           int `yaml:"rpm,omitempty"`
	MinIntervalMS int `yaml:"min_interval_ms,omitempty"`
}

type RetryConfig struct {
	MaxAttempts int `yaml:"max_attempts,omitempty"`
	BaseDelayMS int `yaml:"base_delay_ms,omitempty"`
	MaxDelayMS  int `yaml:"max_delay_ms,omitempty"`
}
type MockStep struct {
	Tool string         `yaml:"tool,omitempty"`
	Args map[string]any `yaml:"args,omitempty"`
	Text string         `yaml:"text,omitempty"`
}

// ModelLimits records model capability metadata. It never sets upstream
// request limits; params.max_tokens is the sole request-side output cap.
type ModelLimits struct {
	Context int `yaml:"context,omitempty"`
	Output  int `yaml:"output,omitempty"`
}
type ModelCost struct {
	Input  float64 `yaml:"input,omitempty"`
	Output float64 `yaml:"output,omitempty"`
}
type MCP struct {
	Command    []string          `yaml:"command,omitempty"`
	Env        map[string]string `yaml:"env,omitempty"`
	URL        string            `yaml:"url,omitempty"`
	Headers    map[string]string `yaml:"headers,omitempty"`
	Lifecycle  string            `yaml:"lifecycle,omitempty"`
	Name       string            `yaml:"-"`
	SourcePath string            `yaml:"-"`
}
type Skill struct{ Name, Path, SourcePath string }
type Benchmark struct {
	Name        string            `yaml:"name,omitempty"`
	Version     string            `yaml:"version,omitempty"`
	Description string            `yaml:"description,omitempty"`
	Data        *DataSpec         `yaml:"data,omitempty"`
	Prompt      string            `yaml:"prompt,omitempty"`
	Answer      *AnswerSpec       `yaml:"answer,omitempty"`
	Cases       []core.CaseSpec   `yaml:"cases,omitempty"`
	Scorers     []core.GraderSpec `yaml:"scorers"`
	Metrics     []string          `yaml:"metrics,omitempty"`
	SourcePath  string            `yaml:"-"`
	SourceDir   string            `yaml:"-"`
	LockPath    string            `yaml:"-"`
	Lock        *benchlock.File   `yaml:"-"`
}
type AnswerSpec struct {
	Extract  string `yaml:"extract"`
	Pattern  string `yaml:"pattern,omitempty"`
	Fallback string `yaml:"fallback,omitempty"`
}
type DataSpec struct {
	Repo   string `yaml:"repo,omitempty"`
	Config string `yaml:"config,omitempty"`
	Split  string `yaml:"split,omitempty"`
	Path   string `yaml:"path,omitempty"`
	Limit  int    `yaml:"limit,omitempty"`
}

// SourceKind derives the dataset source from whichever of path or repo is set.
func (d *DataSpec) SourceKind() string {
	if d == nil {
		return ""
	}
	if strings.TrimSpace(d.Path) != "" {
		return "file"
	}
	if strings.TrimSpace(d.Repo) != "" {
		return "huggingface"
	}
	return ""
}

type AgentRef struct {
	Ref string
	Def *Agent
}

func (r *AgentRef) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		r.Ref = n.Value
		return nil
	}
	var a Agent
	if err := decodeNodeStrict(n, &a); err != nil {
		return err
	}
	r.Def = &a
	return nil
}

type ModelRef struct {
	Ref string
	Def *Model
}

func (r *ModelRef) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		r.Ref = n.Value
		return nil
	}
	var m Model
	if err := decodeNodeStrict(n, &m); err != nil {
		return err
	}
	r.Def = &m
	return nil
}

type MCPRef struct {
	Ref string
	Def *MCP
}

func (r *MCPRef) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		r.Ref = n.Value
		return nil
	}
	var m MCP
	if err := decodeNodeStrict(n, &m); err != nil {
		return err
	}
	r.Def = &m
	return nil
}

type BenchmarkRef struct {
	Ref string
	Def *Benchmark
}

func (r *BenchmarkRef) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		r.Ref = n.Value
		return nil
	}
	var b Benchmark
	if err := decodeNodeStrict(n, &b); err != nil {
		return err
	}
	r.Def = &b
	return nil
}

type Loaded struct {
	Evaluation *Evaluation
	Agents     map[string]*Agent
	Models     map[string]*Model
	Skills     map[string]*Skill
	MCPs       map[string]*MCP
	Benchmark  *Benchmark
	Hash       string
	Locations  map[string]SourceLoc
}

func (l *Loaded) Location(key string) (SourceLoc, bool) {
	if l == nil {
		return SourceLoc{}, false
	}
	loc, ok := l.Locations[key]
	return loc, ok
}
func (l *Loaded) BenchmarkCasesWithOptions(ctx context.Context, offline bool) ([]core.CaseSpec, error) {
	if l.Benchmark == nil {
		return nil, fmt.Errorf("benchmark is not defined")
	}
	return l.Benchmark.ExpandCasesWithOptions(ctx, offline)
}
func (l *Loaded) BenchmarkCases(ctx context.Context) ([]core.CaseSpec, error) {
	return l.BenchmarkCasesWithOptions(ctx, false)
}
