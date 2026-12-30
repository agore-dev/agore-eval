package ci

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/report"
)

const CheckFieldByteLimit = 65535

const checkTruncationSuffix = "\n\n… (truncated)\n"

func TruncateCheckField(s string, limit int) string {
	if limit <= 0 {
		limit = CheckFieldByteLimit
	}
	if len(s) <= limit {
		return s
	}
	cut := limit - len(checkTruncationSuffix)
	if cut < 0 {
		cut = 0
	}
	for cut > 0 && cut < len(s) && (s[cut]&0xc0) == 0x80 {
		cut--
	}
	return s[:cut] + checkTruncationSuffix
}

func LoadSummary(path string) (*report.Summary, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read summary: %w", err)
	}
	var summary report.Summary
	if err := json.Unmarshal(b, &summary); err != nil {
		return nil, fmt.Errorf("parse summary: %w", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err == nil {
		if resultsRaw, ok := raw["results"]; ok && len(summary.Results) == 0 {
			var results []core.Result
			if err := json.Unmarshal(resultsRaw, &results); err == nil {
				summary.Results = results
			}
		}
	}
	dir := filepath.Dir(path)
	if len(summary.Results) == 0 {
		if results, err := loadSiblingResults(filepath.Join(dir, "results.jsonl")); err == nil && len(results) > 0 {
			summary.Results = results
		}
	}
	if len(summary.Results) > 0 {
		summary.Sessions = report.LoadSessions(dir, summary.Results)
	}
	if len(summary.Cells) > 0 && (len(summary.Comparisons) == 0 || len(summary.Results) > 0) {
		summary.RefreshComparisons()
	}
	return &summary, nil
}

func loadSiblingResults(path string) ([]core.Result, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []core.Result
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 64*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r core.Result
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, sc.Err()
}

func CheckTitle(s *report.Summary) string {
	if s == nil {
		return "Agore Eval"
	}
	title := fmt.Sprintf("Pass %.1f%%", s.Total.PassRate*100)
	if len(s.Comparisons) > 0 {
		title += fmt.Sprintf(" (%+.1f%%)", s.Comparisons[0].DeltaPassRate*100)
	}
	title += fmt.Sprintf(" · Mean %.1f", s.Total.MeanScore*100)
	if len(s.Comparisons) > 0 {
		title += fmt.Sprintf(" (%+.1f)", s.Comparisons[0].DeltaMeanScore*100)
	}
	title += fmt.Sprintf(" · $%.4f", s.Total.CostUSD)
	if s.Total.Cache.RolloutsHit > 0 {
		title += fmt.Sprintf(" · Cache %d/%d", s.Total.Cache.RolloutsHit, s.Total.Cache.RolloutsTotal)
	}
	return title
}

func RenderSummaryCheckOutput(s *report.Summary, title string) *CheckOutput {
	if title == "" {
		title = CheckTitle(s)
	}
	title = redact.Redact(title)
	rendered := redact.Redact(string(report.MarkdownSummary(s)))
	return &CheckOutput{
		Title:   title,
		Summary: TruncateCheckField(rendered, CheckFieldByteLimit),
		Text:    TruncateCheckField(rendered, CheckFieldByteLimit),
	}
}

func RenderFallbackCheckOutput(title, message, conclusion string) *CheckOutput {
	if strings.TrimSpace(title) == "" {
		title = "Agore Eval"
	}
	if strings.TrimSpace(message) == "" {
		if conclusion != "" {
			message = fmt.Sprintf("Check completed with conclusion %s.", conclusion)
		} else {
			message = "No evaluation summary was provided."
		}
	}
	title = redact.Redact(strings.TrimSpace(title))
	message = redact.Redact(message)
	return &CheckOutput{
		Title:   title,
		Summary: TruncateCheckField(message, CheckFieldByteLimit),
		Text:    TruncateCheckField(message, CheckFieldByteLimit),
	}
}

func ResolveCheckConclusion(status, requested string, summary *report.Summary, policy *Policy) (string, *GateResult, error) {
	switch status {
	case "queued", "in_progress", "completed":
	default:
		return "", nil, fmt.Errorf("unsupported status %q (use queued, in_progress, or completed)", status)
	}
	switch requested {
	case "", "auto", "success", "failure", "neutral", "cancelled", "skipped":
	default:
		return "", nil, fmt.Errorf("unsupported conclusion %q (use auto, success, failure, neutral, cancelled, or skipped)", requested)
	}
	if status != "completed" {
		if requested != "" && requested != "auto" {
			return "", nil, fmt.Errorf("conclusion %q requires status completed", requested)
		}
		return "", nil, nil
	}
	if requested != "" && requested != "auto" {
		return requested, nil, nil
	}
	if policy != nil {
		if summary == nil {
			return "", nil, fmt.Errorf("policy evaluation requires --summary")
		}
		result, err := EvaluateSummary(policy, summary)
		if err != nil {
			return "", nil, err
		}
		if result.Conclusion == "failure" {
			return "failure", result, nil
		}
		return "success", result, nil
	}
	if summary == nil {
		return "", nil, fmt.Errorf("auto conclusion requires --summary or --policy; pass an explicit --conclusion")
	}
	if summary.Total.Errors > 0 {
		return "failure", nil, nil
	}
	return "success", nil, nil
}
