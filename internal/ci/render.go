package ci

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
	"strings"
)

func GateText(p *Policy, r *GateResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "gate %s\n", r.Conclusion)
	if len(r.Violations) == 0 {
		b.WriteString("✓ all rules passed\n")
		return b.String()
	}
	for _, v := range r.Violations {
		mark := "✗"
		if v.Rule.Level == "warning" { mark = "!" }
		fmt.Fprintf(&b, "%s %s: %s\n", mark, v.Rule.Metric, v.Message())
	}
	return b.String()
}
func GateJSON(provider string, r *GateResult, checkID int64, checkURL string) ([]byte, error) {
	type vj struct {
		Metric  string  `json:"metric"`
		Op      string  `json:"op"`
		Want    float64 `json:"want"`
		Got     float64 `json:"got"`
		Level   string  `json:"level"`
		Message string  `json:"message"`
	}
	payload := struct {
		Provider   string `json:"provider"`
		Passed     bool   `json:"passed"`
		Conclusion string `json:"conclusion"`
		Violations []vj   `json:"violations"`
		CheckRunID int64  `json:"check_run_id,omitempty"`
		CheckURL   string `json:"check_url,omitempty"`
	}{Provider: provider, Passed: r.Passed, Conclusion: r.Conclusion, Violations: []vj{}, CheckRunID: checkID, CheckURL: checkURL}
	for _, v := range r.Violations {
		w := 0.0
		if v.Rule.Value != nil { w = *v.Rule.Value }
		payload.Violations = append(payload.Violations, vj{v.Rule.Metric, v.Rule.Op, w, v.Actual, v.Rule.Level, v.Message()})
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil { return nil, err }
	return buf.Bytes(), nil
}
func CheckOutputFor(p *Policy, r *GateResult, policyPath string) *CheckOutput {
	errs, warns := 0, 0
	for _, v := range r.Violations {
		if v.Rule.Level == "warning" {
			warns++
		} else { errs++ }
	}
	summary := fmt.Sprintf("%d error, %d warning", errs, warns)
	if len(r.Violations) == 0 { summary = "all rules passed" }
	return &CheckOutput{Title: fmt.Sprintf("%s: %s", p.Check.Name, r.Conclusion), Summary: summary, Text: GateText(p, r)}
}

type CommentOptions struct {
	Marker, RunURL, ReportURL string
	MaxFailures               int
}

func RenderComment(run *core.Run, summary *report.Summary, results []core.Result, opts CommentOptions) string {
	if opts.Marker == "" { opts.Marker = "<!-- agore-eval-report:v1 -->" }
	var b strings.Builder
	b.WriteString(opts.Marker + "\n## Agore Eval\n\n")
	b.Write(report.MarkdownSummary(summary))
	var links []string
	if opts.RunURL != "" { links = append(links, "[Run details]("+opts.RunURL+")") }
	if opts.ReportURL != "" { links = append(links, "[Full report]("+opts.ReportURL+")") }
	if len(links) > 0 { b.WriteString("\n" + strings.Join(links, " · ") + "\n") }
	body := strings.TrimRight(b.String(), "\n") + "\n"
	if len(body) > 60000 { body = body[:60000] + "\n\n… (truncated)\n" }
	return body
}
func UpsertComment(ctx context.Context, gh *GitHub, pr int, marker, body string) (*IssueComment, bool, error) {
	comments, err := gh.ListComments(ctx, pr)
	if err != nil { return nil, false, err }
	for _, c := range comments {
		if strings.Contains(c.Body, marker) {
			u, err := gh.UpdateComment(ctx, c.ID, body)
			return u, true, err
		}
	}
	c, err := gh.CreateComment(ctx, pr, body)
	return c, false, err
}
