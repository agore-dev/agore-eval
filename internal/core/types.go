package core

import (
	"context"
	"errors"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/util"
	"sort"
	"strings"
	"time"
)

type Status string

const (
	StatusPending Status = "pending"
	StatusRunning Status = "running"
	StatusPassed  Status = "passed"
	StatusFailed  Status = "failed"
	StatusError   Status = "error"
	StatusSkipped Status = "skipped"
)

type GraderKind string

const (
	GraderProgrammatic GraderKind = "programmatic"
	GraderLLM          GraderKind = "llm"
)

type Metadata struct {
	Name        string `json:"name" yaml:"name"`
	Version     string `json:"version,omitempty" yaml:"version,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}
type Cell struct {
	Agent     string `json:"agent,omitempty" yaml:"agent,omitempty"`
	Model     string `json:"model,omitempty" yaml:"model,omitempty"`
	Skill     string `json:"skill,omitempty" yaml:"skill,omitempty"`
	MCP       string `json:"mcp,omitempty" yaml:"mcp,omitempty"`
	Benchmark string `json:"benchmark" yaml:"benchmark"`
}

func (c Cell) Label() string {
	parts := make([]string, 0, 4)
	if c.Agent != "" {
		parts = append(parts, "agent="+c.Agent)
	}
	if c.Model != "" {
		parts = append(parts, "model="+c.Model)
	}
	if c.Skill != "" && c.Skill != "none" {
		parts = append(parts, "skill="+c.Skill)
	}
	if c.MCP != "" && c.MCP != "none" {
		parts = append(parts, "mcp="+c.MCP)
	}
	if len(parts) == 0 {
		return c.Benchmark
	}
	return strings.Join(parts, " ")
}

type Run struct {
	ID          string     `json:"id"`
	Evaluation  string     `json:"evaluation"`
	Version     string     `json:"version,omitempty"`
	Description string     `json:"description,omitempty"`
	ConfigHash  string     `json:"config_hash"`
	Source      string     `json:"source,omitempty"`
	Metrics     []string   `json:"metrics,omitempty"`
	StartedAt   time.Time  `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	Cells       []Cell     `json:"cells"`
	Trials      int        `json:"trials"`
	ResultsFile string     `json:"results_file"`
}
type CaseSpec struct {
	ID         string             `json:"id" yaml:"id"`
	Input      string             `json:"input,omitempty" yaml:"input,omitempty"`
	System     string             `json:"system,omitempty" yaml:"system,omitempty"`
	Turns      []TurnSpec         `json:"turns,omitempty" yaml:"turns,omitempty"`
	Workspace  string             `json:"workspace,omitempty" yaml:"workspace,omitempty"`
	Setup      []string           `json:"setup,omitempty" yaml:"setup,omitempty"`
	Expected   map[string]any     `json:"expected,omitempty" yaml:"expected,omitempty"`
	Trajectory []ExpectedToolCall `json:"trajectory,omitempty" yaml:"trajectory,omitempty"`
	Tags       []string           `json:"tags,omitempty" yaml:"tags,omitempty"`
	Metadata   map[string]any     `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}
type TurnSpec struct {
	Input      string             `json:"input" yaml:"input"`
	Expected   map[string]any     `json:"expected,omitempty" yaml:"expected,omitempty"`
	Trajectory []ExpectedToolCall `json:"trajectory,omitempty" yaml:"trajectory,omitempty"`
}

func (c CaseSpec) CaseTurns() []TurnSpec {
	if len(c.Turns) > 0 {
		return c.Turns
	}
	return []TurnSpec{{Input: c.Input, Expected: c.Expected, Trajectory: c.Trajectory}}
}

type GraderSpec struct {
	ID   string         `json:"id,omitempty" yaml:"id,omitempty"`
	Ref  string         `json:"ref" yaml:"ref"`
	Args map[string]any `json:"args,omitempty" yaml:"args,omitempty"`
}

func (g GraderSpec) SpecID() string {
	if g.ID != "" {
		return g.ID
	}
	return g.Ref
}

type Result struct {
	ID          string     `json:"id"`
	RunID       string     `json:"run_id"`
	CaseID      string     `json:"case_id"`
	Cell        Cell       `json:"cell"`
	Trial       int        `json:"trial"`
	Status      Status     `json:"status"`
	StartedAt   time.Time  `json:"started_at"`
	FinishedAt  time.Time  `json:"finished_at,omitempty"`
	Input       string     `json:"input,omitempty"`
	Tags        []string   `json:"tags,omitempty"`
	Final       string     `json:"final,omitempty"`
	Answer      string     `json:"answer,omitempty"`
	Error       string     `json:"error,omitempty"`
	SessionID   string     `json:"session_id,omitempty"`
	SessionPath string     `json:"session_path,omitempty"`
	Usage       Usage      `json:"usage"`
	Scores      []Score    `json:"scores,omitempty"`
	Artifacts   []Artifact `json:"artifacts,omitempty"`
	Cache       *CacheInfo `json:"cache,omitempty"`
}
type CacheInfo struct {
	RolloutHit     bool    `json:"rollout_hit,omitempty"`
	RolloutKey     string  `json:"rollout_key,omitempty"`
	ScoredCached   bool    `json:"scored_cached,omitempty"`
	SavedCostUSD   float64 `json:"saved_cost_usd,omitempty"`
	SavedLatencyMS int64   `json:"saved_latency_ms,omitempty"`
}
type Usage struct {
	InputTokens  int     `json:"input_tokens,omitempty"`
	OutputTokens int     `json:"output_tokens,omitempty"`
	CostUSD      float64 `json:"cost_usd,omitempty"`
	JudgeCostUSD float64 `json:"judge_cost_usd,omitempty"`
	Steps        int     `json:"steps,omitempty"`
	LatencyMS    int64   `json:"latency_ms,omitempty"`
}
type Artifact struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
}
type Score struct {
	GraderID   string   `json:"grader_id"`
	Turn       int      `json:"turn,omitempty"`
	Kind       string   `json:"kind"`
	Dimension  string   `json:"dimension,omitempty"`
	Value      float64  `json:"value"`
	Label      string   `json:"label,omitempty"`
	Rationale  string   `json:"rationale,omitempty"`
	Evidence   []string `json:"evidence,omitempty"`
	Confidence float64  `json:"confidence,omitempty"`
	CostUSD    float64  `json:"cost_usd,omitempty"`
	Status     string   `json:"status,omitempty"`
}
type Outcome struct {
	Final     string
	Usage     Usage
	Artifacts []Artifact
	Error     string
	SessionID string
}
type GradeContext struct {
	Case        CaseSpec
	Result      *Result
	Final       string
	Trajectory  Trajectory
	Records     []session.Record
	Workspace   string
	BaseDir     string
	Artifacts   []Artifact
	Usage       Usage
	Pricing     CostTable
	Judge       JudgeClient
	JudgePrompt string
	Session     *session.Session
}
type CostTable interface {
	Cost(model string, inputTokens, outputTokens int) float64
}
type JudgeRequest struct {
	Model  string
	System string
	User   string
	JSON   bool
}
type JudgeResponse struct {
	Text  string
	Usage Usage
}
type JudgeClient interface {
	Judge(ctx context.Context, req JudgeRequest) (JudgeResponse, error)
}

var ErrJudgeUnconfigured = errors.New("llm judge is not configured")

func SortResults(results []Result) {
	sort.SliceStable(results, func(i, j int) bool {
		li, lj := results[i].Cell.Label(), results[j].Cell.Label()
		if li != lj {
			return li < lj
		}
		if results[i].CaseID != results[j].CaseID {
			return results[i].CaseID < results[j].CaseID
		}
		return results[i].Trial < results[j].Trial
	})
}
func NewID(prefix string) string { return util.NewID(prefix) }
