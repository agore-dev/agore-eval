package ci

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
)

// GateText renders the human-readable gate result.
func GateText(p *Policy, r *GateResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "gate %s\n", r.Conclusion)
	if len(r.Violations) == 0 {
		b.WriteString("✓ all rules passed\n")
		return b.String()
	}
	for _, v := range r.Violations {
		mark := "✗"
		if v.Rule.Level == "warning" {
			mark = "!"
		}
		fmt.Fprintf(&b, "%s %s: %s\n", mark, v.Rule.Metric, v.Message())
	}
	return b.String()
}

// GateJSON renders a stable machine-readable gate result.
func GateJSON(provider string, r *GateResult, checkID int64, checkURL string) ([]byte, error) {
	type violationJSON struct {
		Metric  string  `json:"metric"`
		Op      string  `json:"op"`
		Want    float64 `json:"want"`
		Got     float64 `json:"got"`
		Level   string  `json:"level"`
		Message string  `json:"message"`
		Line    int     `json:"line,omitempty"`
	}
	payload := struct {
		Provider   string          `json:"provider"`
		Passed     bool            `json:"passed"`
		Conclusion string          `json:"conclusion"`
		Violations []violationJSON `json:"violations"`
		CheckRunID int64           `json:"check_run_id,omitempty"`
		CheckURL   string          `json:"check_url,omitempty"`
	}{
		Provider:   provider,
		Passed:     r.Passed,
		Conclusion: r.Conclusion,
		Violations: []violationJSON{},
		CheckRunID: checkID,
		CheckURL:   checkURL,
	}
	for _, v := range r.Violations {
		want := 0.0
		if v.Rule.Value != nil {
			want = *v.Rule.Value
		}
		payload.Violations = append(payload.Violations, violationJSON{
			Metric: v.Rule.Metric, Op: v.Rule.Op, Want: want, Got: v.Actual,
			Level: v.Rule.Level, Message: v.Message(), Line: v.Rule.Line,
		})
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// CheckOutputFor builds the Check Runs output payload.
func CheckOutputFor(p *Policy, r *GateResult, policyPath string) *CheckOutput {
	var b strings.Builder
	b.WriteString(GateText(p, r))
	var annotations []Annotation
	for _, v := range r.Violations {
		if len(annotations) >= 50 {
			break
		}
		line := v.Rule.Line
		if line <= 0 {
			line = 1
		}
		level := "failure"
		if v.Rule.Level == "warning" {
			level = "warning"
		}
		annotations = append(annotations, Annotation{
			Path:      annotationPath(policyPath),
			StartLine: line,
			EndLine:   line,
			Level:     level,
			Message:   v.Message(),
			Title:     p.Check.Name,
		})
	}
	errorCount, warningCount := 0, 0
	for _, v := range r.Violations {
		if v.Rule.Level == "warning" {
			warningCount++
		} else {
			errorCount++
		}
	}
	title := fmt.Sprintf("%s: %s", p.Check.Name, r.Conclusion)
	summary := fmt.Sprintf("%d error, %d warning", errorCount, warningCount)
	if len(r.Violations) == 0 {
		summary = "all rules passed"
	}
	return &CheckOutput{
		Title:       title,
		Summary:     summary,
		Text:        b.String(),
		Annotations: annotations,
	}
}

func annotationPath(path string) string {
	path = filepath.ToSlash(path)
	if path == "" {
		return "gate.yaml"
	}
	if filepath.IsAbs(path) {
		if rel, err := filepath.Rel(".", path); err == nil && !strings.HasPrefix(rel, "..") {
			return filepath.ToSlash(rel)
		}
		return filepath.Base(path)
	}
	return path
}

// CommentOptions controls the simple PR report.
type CommentOptions struct {
	Marker      string
	RunURL      string
	ReportURL   string
	MaxFailures int
}

// RenderComment builds the Markdown comment body.
func RenderComment(run *core.Run, summary *report.Summary, results []core.Result, opts CommentOptions) string {
	if opts.Marker == "" {
		opts.Marker = "<!-- agore-eval-report:v1 -->"
	}
	if opts.MaxFailures <= 0 {
		opts.MaxFailures = 5
	}
	var b strings.Builder
	b.WriteString(opts.Marker + "\n")
	b.WriteString("## Agore Eval\n\n")
	fmt.Fprintf(&b, "**Status:** %s passed · %d failed · %d error · %d skipped\n\n",
		percent(summary.Total.PassRate), summary.Total.Failed, summary.Total.Errors, summary.Total.Skipped)
	b.WriteString("**Metrics:** ")
	parts := make([]string, 0, len(summary.Metrics))
	for _, metric := range summary.Metrics {
		if value := report.MetricValue(metric, summary); value != "" {
			parts = append(parts, fmt.Sprintf("%s %s", metric, value))
		}
	}
	b.WriteString(strings.Join(parts, " · "))
	b.WriteString("\n\n")

	if len(summary.Cells) > 0 {
		b.WriteString("| Cell | Results | Pass rate | Mean score |\n")
		b.WriteString("|---|---:|---:|---:|\n")
		for _, cell := range summary.Cells {
			fmt.Fprintf(&b, "| %s | %d | %s | %.1f |\n",
				code(cell.CellLabel), cell.Totals.Results, percent(cell.Totals.PassRate), cell.Totals.MeanScore*100)
		}
		b.WriteString("\n")
	}

	var failures []core.Result
	for _, r := range results {
		if r.Status == core.StatusFailed || r.Status == core.StatusError {
			failures = append(failures, r)
		}
	}
	if len(failures) > 0 {
		b.WriteString("**Top failures**\n\n")
		b.WriteString("| Case | Cell | Reason |\n|---|---|---|\n")
		for i, r := range failures {
			if i >= opts.MaxFailures {
				break
			}
			fmt.Fprintf(&b, "| %s | %s | %s |\n", code(r.CaseID), code(r.Cell.Label()), reason(r))
		}
		if len(failures) > opts.MaxFailures {
			fmt.Fprintf(&b, "\n%d more failures not shown.\n", len(failures)-opts.MaxFailures)
		}
		b.WriteString("\n")
	}

	var links []string
	if opts.RunURL != "" {
		links = append(links, "[Run details]("+opts.RunURL+")")
	}
	if opts.ReportURL != "" {
		links = append(links, "[Full report]("+opts.ReportURL+")")
	}
	if len(links) > 0 {
		b.WriteString(strings.Join(links, " · ") + "\n")
	}
	body := strings.TrimRight(b.String(), "\n") + "\n"
	if len(body) > 60000 {
		body = body[:60000] + "\n\n… (truncated)\n"
	}
	return body
}

// UpsertComment updates the first comment containing marker, or creates one.
func UpsertComment(ctx context.Context, gh *GitHub, pr int, marker, body string) (*IssueComment, bool, error) {
	comments, err := gh.ListComments(ctx, pr)
	if err != nil {
		return nil, false, err
	}
	for _, c := range comments {
		if strings.Contains(c.Body, marker) {
			updated, err := gh.UpdateComment(ctx, c.ID, body)
			return updated, true, err
		}
	}
	created, err := gh.CreateComment(ctx, pr, body)
	return created, false, err
}

func reason(r core.Result) string {
	if r.Error != "" {
		return code(firstLine(r.Error))
	}
	for _, score := range r.Scores {
		if score.Label == "fail" || score.Status == "error" {
			if score.Rationale != "" {
				return code(firstLine(score.Rationale))
			}
			return code(score.GraderID)
		}
	}
	return code("failed")
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimSpace(s)
	if len(s) > 160 {
		s = s[:160] + "…"
	}
	return s
}

func code(s string) string {
	s = strings.ReplaceAll(s, "`", "'")
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", " ")
	return "`" + s + "`"
}

func percent(v float64) string { return fmt.Sprintf("%.1f%%", v*100) }
