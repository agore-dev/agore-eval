package core

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/session"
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

// GraderKind classifies how a score is produced.
type GraderKind string

const (
	GraderProgrammatic GraderKind = "programmatic"
	GraderLLM          GraderKind = "llm"
)

// Metadata identifies a definition or run artifact.
type Metadata struct {
	Name        string `json:"name" yaml:"name"`
	Version     string `json:"version,omitempty" yaml:"version,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}

// Cell is one resolved point of the evaluation matrix.
type Cell struct {
	Agent     string `json:"agent,omitempty" yaml:"agent,omitempty"`
	Model     string `json:"model,omitempty" yaml:"model,omitempty"`
	Skill     string `json:"skill,omitempty" yaml:"skill,omitempty"`
	Benchmark string `json:"benchmark" yaml:"benchmark"`
}

// Label is a compact human-readable form of the cell.
func (c Cell) Label() string {
	parts := make([]string, 0, 3)
	if c.Agent != "" {
		parts = append(parts, "agent="+c.Agent)
	}
	if c.Model != "" {
		parts = append(parts, "model="+c.Model)
	}
	if c.Skill != "" && c.Skill != "none" {
		parts = append(parts, "skill="+c.Skill)
	}
	if len(parts) == 0 {
		return c.Benchmark
	}
	return strings.Join(parts, " ")
}

// Run is the persisted metadata of one Evaluation execution.
type Run struct {
	ID          string       `json:"id"`
	Evaluation  string       `json:"evaluation"`
	Version     string       `json:"version,omitempty"`
	Description string       `json:"description,omitempty"`
	ConfigHash  string       `json:"config_hash"`
	Source      string       `json:"source,omitempty"`
	Metrics     []MetricSpec `json:"metrics,omitempty"`
	StartedAt   time.Time    `json:"started_at"`
	FinishedAt  *time.Time   `json:"finished_at,omitempty"`
	Cells       []Cell       `json:"cells"`
	Trials      int          `json:"trials"`
	ResultsFile string       `json:"results_file"`
}

type CaseSpec struct {
	ID         string             `json:"id" yaml:"id"`
	Turns      []TurnSpec         `json:"turns" yaml:"turns"`
	Workspace  string             `json:"workspace,omitempty" yaml:"workspace,omitempty"`
	Expected   map[string]any     `json:"expected,omitempty" yaml:"expected,omitempty"`
	Trajectory []ExpectedToolCall `json:"trajectory,omitempty" yaml:"trajectory,omitempty"`
	Tags       []string           `json:"tags,omitempty" yaml:"tags,omitempty"`
	Metadata   map[string]any     `json:"metadata,omitempty" yaml:"metadata,omitempty"`
}

// TurnSpec is one user turn. Every case has at least one turn; a single-turn
// case is simply a case with one turn.
type TurnSpec struct {
	Input      string             `json:"input" yaml:"input"`
	Expected   map[string]any     `json:"expected,omitempty" yaml:"expected,omitempty"`
	Trajectory []ExpectedToolCall `json:"trajectory,omitempty" yaml:"trajectory,omitempty"`
}

// CaseTurns returns the case turns.
func (c CaseSpec) CaseTurns() []TurnSpec { return c.Turns }

// Input is the first turn input. It exists for templates and convenience; the
// canonical configuration field is turns.
func (c CaseSpec) Input() string {
	if len(c.Turns) == 0 {
		return ""
	}
	return c.Turns[0].Input
}

// FirstInput is the same as Input, for Go callers.
func (c CaseSpec) FirstInput() string { return c.Input() }

type GraderSpec struct {
	Ref  string         `json:"ref" yaml:"ref"`
	Args map[string]any `json:"args,omitempty" yaml:"args,omitempty"`
}

// Result is one Case × Cell × Trial execution.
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
	Final       string     `json:"final,omitempty"`
	Answer      string     `json:"answer,omitempty"`
	Error       string     `json:"error,omitempty"`
	SessionID   string     `json:"session_id,omitempty"`
	SessionPath string     `json:"session_path,omitempty"`
	Usage       Usage      `json:"usage"`
	Scores      []Score    `json:"scores,omitempty"`
	Artifacts   []Artifact `json:"artifacts,omitempty"`
}

type Usage struct {
	InputTokens  int     `json:"input_tokens,omitempty"`
	OutputTokens int     `json:"output_tokens,omitempty"`
	CostUSD      float64 `json:"cost_usd,omitempty"`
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
	Case       CaseSpec
	Result     *Result
	Final      string
	Trajectory Trajectory
	Records    []session.Record
	Workspace  string
	BaseDir    string
	CacheDir   string
	Artifacts  []Artifact
	Usage      Usage
	Pricing    CostTable
}

type CostTable interface {
	Cost(model string, inputTokens, outputTokens int) float64
}

// SortResults orders results deterministically by cell label, case and trial.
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

// NewID returns a time-sortable, human-readable identifier.
func NewID(prefix string) string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return fmt.Sprintf("%s_%s%s", prefix, time.Now().UTC().Format("20060102T150405"), hex.EncodeToString(b)[:8])
}
