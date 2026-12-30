package ci

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/report"
	"net/url"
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
		if v.Rule.Level == "warning" {
			mark = "!"
		}
		fmt.Fprintf(&b, "%s %s: %s\n", mark, v.Rule.Metric, redact.Redact(v.Message()))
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
		if v.Rule.Value != nil {
			w = *v.Rule.Value
		}
		payload.Violations = append(payload.Violations, vj{v.Rule.Metric, v.Rule.Op, w, v.Actual, v.Rule.Level, redact.Redact(v.Message())})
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
func CheckOutputFor(p *Policy, r *GateResult, policyPath string) *CheckOutput {
	errs, warns := 0, 0
	for _, v := range r.Violations {
		if v.Rule.Level == "warning" {
			warns++
		} else {
			errs++
		}
	}
	summary := fmt.Sprintf("%d error, %d warning", errs, warns)
	if len(r.Violations) == 0 {
		summary = "all rules passed"
	}
	return &CheckOutput{Title: redact.Redact(fmt.Sprintf("%s: %s", p.Check.Name, r.Conclusion)), Summary: summary, Text: GateText(p, r)}
}

type CommentOptions struct {
	Marker, RunURL, ReportURL string
	MaxFailures               int
}

func safeLinkURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return raw
	}
	return ""
}
func RenderComment(run *core.Run, summary *report.Summary, results []core.Result, opts CommentOptions) string {
	if opts.Marker == "" {
		opts.Marker = "<!-- agore-eval-report:v1 -->"
	}
	var b strings.Builder
	b.WriteString(opts.Marker + "\n## Agore Eval\n\n")
	b.Write(report.MarkdownSummary(summary))
	var links []string
	if u := safeLinkURL(opts.RunURL); u != "" {
		links = append(links, "[Run details]("+u+")")
	}
	if u := safeLinkURL(opts.ReportURL); u != "" {
		links = append(links, "[Full report]("+u+")")
	}
	if len(links) > 0 {
		b.WriteString("\n" + strings.Join(links, " · ") + "\n")
	}
	body := redact.Redact(strings.TrimRight(b.String(), "\n") + "\n")
	if len(body) > 60000 {
		body = body[:60000] + "\n\n… (truncated)\n"
	}
	return body
}
func isBotComment(c IssueComment) bool {
	if c.User == nil {
		return true
	}
	if strings.EqualFold(c.User.Type, "Bot") {
		return true
	}
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(c.User.Login)), "[bot]")
}
func isForbiddenError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, " 403 ") || strings.Contains(msg, ": 403") || strings.Contains(strings.ToLower(msg), "forbidden")
}
func UpsertComment(ctx context.Context, gh *GitHub, pr int, marker, body string) (*IssueComment, bool, error) {
	comments, err := gh.ListComments(ctx, pr)
	if err != nil {
		return nil, false, err
	}
	var target *IssueComment
	for i := range comments {
		if !strings.Contains(comments[i].Body, marker) {
			continue
		}
		if !isBotComment(comments[i]) {
			continue
		}
		target = &comments[i]
		break
	}
	if target != nil {
		u, err := gh.UpdateComment(ctx, target.ID, body)
		if err == nil {
			return u, true, nil
		}
		if !isForbiddenError(err) {
			return nil, false, err
		}
	}
	c, err := gh.CreateComment(ctx, pr, body)
	return c, false, err
}
