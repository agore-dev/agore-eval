// Package inspect builds a read-only report about an Evaluation: the current
// environment, and the validation checks that ran against it.
package inspect

import (
	"time"
)

const SchemaVersion = "inspect/v1"

type Status string

const (
	StatusPassed  Status = "passed"
	StatusWarning Status = "warning"
	StatusFailed  Status = "failed"
	StatusSkipped Status = "skipped"
)

type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
	SeverityNote    Severity = "note"
)

type Report struct {
	SchemaVersion string      `json:"schemaVersion"`
	GeneratedAt   time.Time   `json:"generatedAt"`
	Command       Command     `json:"command"`
	Environment   Environment `json:"environment"`
	Validation    Validation  `json:"validation"`
}

type Command struct {
	Path       string    `json:"path"`
	Version    string    `json:"version"`
	Commit     string    `json:"commit"`
	Args       []string  `json:"args"`
	WorkingDir string    `json:"workingDir"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
}

type Environment struct {
	Runtime   RuntimeInfo    `json:"runtime"`
	Config    *ConfigInfo    `json:"config,omitempty"`
	Benchmark *BenchmarkInfo `json:"benchmark,omitempty"`
	Paths     Paths          `json:"paths"`
}

type RuntimeInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Go      string `json:"go"`
	OS      string `json:"os"`
	Arch    string `json:"arch"`
}

type ConfigInfo struct {
	Path       string   `json:"path"`
	APIVersion string   `json:"apiVersion"`
	Kind       string   `json:"kind"`
	Name       string   `json:"name"`
	Version    string   `json:"version,omitempty"`
	Hash       string   `json:"hash,omitempty"`
	Trials     int      `json:"trials"`
	Cells      int      `json:"cells"`
	Agents     []string `json:"agents,omitempty"`
	Models     []string `json:"models,omitempty"`
	Skills     []string `json:"skills,omitempty"`
	MCPs       []string `json:"mcps,omitempty"`
}

type BenchmarkInfo struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Path    string `json:"path"`
	Cases   int    `json:"cases"`
	Data    string `json:"data,omitempty"`
	Lock    string `json:"lock,omitempty"`
}

type Paths struct {
	Workspace string `json:"workspace"`
	Config    string `json:"config"`
	Benchmark string `json:"benchmark,omitempty"`
	Lock      string `json:"lock,omitempty"`
}

type Validation struct {
	Valid    bool    `json:"valid"`
	ExitCode int     `json:"exitCode"`
	Summary  Summary `json:"summary"`
	Checks   []Check `json:"checks"`
}

type Summary struct {
	Total    int `json:"total"`
	Passed   int `json:"passed"`
	Warnings int `json:"warnings"`
	Failed   int `json:"failed"`
	Skipped  int `json:"skipped"`
}

type Check struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Status     Status            `json:"status"`
	Severity   Severity          `json:"severity"`
	Message    string            `json:"message,omitempty"`
	Location   *Location         `json:"location,omitempty"`
	DurationMS int64             `json:"durationMs,omitempty"`
	Properties map[string]string `json:"properties,omitempty"`
}

type Location struct {
	Path        string `json:"path"`
	StartLine   int    `json:"startLine,omitempty"`
	StartColumn int    `json:"startColumn,omitempty"`
	EndLine     int    `json:"endLine,omitempty"`
	EndColumn   int    `json:"endColumn,omitempty"`
}

// NewReport initializes the stable parts of a report before checks run.
func NewReport(binary, version, commit string, args []string, cwd string, started time.Time) *Report {
	return &Report{
		SchemaVersion: SchemaVersion,
		Command: Command{
			Path:       binary,
			Version:    version,
			Commit:     commit,
			Args:       append([]string(nil), args...),
			WorkingDir: cwd,
			StartedAt:  started,
		},
		Environment: Environment{
			Runtime: RuntimeInfo{Version: version, Commit: commit},
			Paths:   Paths{Workspace: cwd},
		},
	}
}

// AddCheck appends a check result and keeps summary counts in sync.
func (r *Report) AddCheck(c Check) {
	r.Validation.Checks = append(r.Validation.Checks, c)
	switch c.Status {
	case StatusPassed:
		r.Validation.Summary.Passed++
	case StatusWarning:
		r.Validation.Summary.Warnings++
	case StatusFailed:
		r.Validation.Summary.Failed++
	case StatusSkipped:
		r.Validation.Summary.Skipped++
	}
	r.Validation.Summary.Total++
}

// Finalize computes validity, exit code, and timestamps. Warnings only make
// the command fail when strict is set.
func (r *Report) Finalize(strict bool) {
	now := time.Now().UTC()
	r.GeneratedAt = now
	r.Command.FinishedAt = now
	r.Validation.Valid = true
	for _, c := range r.Validation.Checks {
		if c.Status == StatusFailed && c.Severity == SeverityError {
			r.Validation.Valid = false
			break
		}
	}
	r.Validation.ExitCode = 0
	if !r.Validation.Valid {
		r.Validation.ExitCode = 1
	} else if strict && r.Validation.Summary.Warnings > 0 {
		r.Validation.ExitCode = 1
	}
}
