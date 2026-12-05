// Package report turns run results into summaries and human-readable
// artifacts.
package report

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html/template"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/trajectory"
)

type Summary struct {
	Run         core.Run                    `json:"run"`
	GeneratedAt time.Time                   `json:"generated_at"`
	Metrics     []string                    `json:"metrics"`
	Total       Totals                      `json:"total"`
	Cells       []CellSummary               `json:"cells"`
	Results     []core.Result               `json:"-"`
	Sessions    map[string]*session.Session `json:"-"`
}

type Totals struct {
	Results   int     `json:"results"`
	Passed    int     `json:"passed"`
	Failed    int     `json:"failed"`
	Errors    int     `json:"errors"`
	Skipped   int     `json:"skipped"`
	PassRate  float64 `json:"pass_rate"`
	PassAtK   float64 `json:"pass_at_k"`
	PassHatK  float64 `json:"pass_hat_k"`
	ErrorRate float64 `json:"error_rate"`
	MeanScore float64 `json:"mean_score"`
	CostUSD   float64 `json:"cost_usd"`
	LatencyMS int64   `json:"latency_ms"`
}

type CellSummary struct {
	Cell      core.Cell                `json:"cell"`
	Totals    Totals                   `json:"totals"`
	Scorers   map[string]ScorerSummary `json:"scorers,omitempty"`
	CellLabel string                   `json:"label"`
}

type ScorerSummary struct {
	Count    int     `json:"count"`
	Errors   int     `json:"errors"`
	Passed   int     `json:"passed"`
	Mean     float64 `json:"mean"`
	PassRate float64 `json:"pass_rate"`
}

// Build aggregates results by matrix cell.
func Build(run *core.Run, results []core.Result) *Summary {
	metrics := run.Metrics
	if len(metrics) == 0 {
		metrics = []string{"pass_rate", "mean_score", "cost_usd", "latency_ms"}
	}
	s := &Summary{
		Run:         *run,
		GeneratedAt: time.Now().UTC(),
		Metrics:     append([]string(nil), metrics...),
		Results:     append([]core.Result(nil), results...),
		Sessions:    map[string]*session.Session{},
	}
	core.SortResults(s.Results)
	groups := map[string][]core.Result{}
	order := []string{}
	for _, r := range results {
		label := r.Cell.Label()
		if _, ok := groups[label]; !ok {
			order = append(order, label)
		}
		groups[label] = append(groups[label], r)
	}
	sort.Strings(order)
	for _, label := range order {
		group := groups[label]
		cs := CellSummary{Cell: group[0].Cell, CellLabel: label, Scorers: map[string]ScorerSummary{}}
		cs.Totals = aggregate(group, cs.Scorers)
		s.Cells = append(s.Cells, cs)
	}
	var allScorers map[string]ScorerSummary
	s.Total = aggregate(results, allScorers)
	return s
}

func aggregate(results []core.Result, scorers map[string]ScorerSummary) Totals {
	var t Totals
	var scoreSum float64
	var scoreCount int
	var latencySum int64
	type caseTrials struct {
		total  int
		passed int
	}
	trialsByCase := map[string]*caseTrials{}
	maxTrials := 0
	maxTrial := 0
	for _, r := range results {
		t.Results++
		if r.Trial > maxTrial {
			maxTrial = r.Trial
		}
		switch r.Status {
		case core.StatusPassed:
			t.Passed++
		case core.StatusFailed:
			t.Failed++
		case core.StatusError:
			t.Errors++
		case core.StatusSkipped:
			t.Skipped++
		}
		if r.Status != core.StatusSkipped {
			ct := trialsByCase[r.CaseID]
			if ct == nil {
				ct = &caseTrials{}
				trialsByCase[r.CaseID] = ct
			}
			ct.total++
			if r.Status == core.StatusPassed {
				ct.passed++
			}
			if ct.total > maxTrials {
				maxTrials = ct.total
			}
		}
		t.CostUSD += r.Usage.CostUSD
		latencySum += r.Usage.LatencyMS
		for _, s := range r.Scores {
			if s.Status == "skipped" || s.Status == "pending" {
				continue
			}
			scoreSum += s.Value
			scoreCount++
			if scorers != nil {
				ss := scorers[s.GraderID]
				ss.Count++
				ss.Mean += s.Value
				if s.Status == "error" {
					ss.Errors++
				}
				if s.Label == "pass" || (s.Label == "" && s.Value >= 0.5) {
					ss.Passed++
				}
				scorers[s.GraderID] = ss
			}
		}
	}
	scored := t.Results - t.Skipped
	if scored > 0 {
		t.PassRate = float64(t.Passed) / float64(scored)
	}
	if len(trialsByCase) > 0 {
		k := maxTrial
		if k < 1 {
			k = maxTrials
		}
		if k < 1 {
			k = 1
		}
		var passAtK, passHatK float64
		for _, ct := range trialsByCase {
			if ct.passed >= 1 {
				passAtK++
			}
			hat := float64(ct.passed) / float64(ct.total)
			passHatK += math.Pow(hat, float64(k))
		}
		cases := float64(len(trialsByCase))
		t.PassAtK = passAtK / cases
		t.PassHatK = passHatK / cases
	}
	if t.Results > 0 {
		t.ErrorRate = float64(t.Errors) / float64(t.Results)
		t.LatencyMS = latencySum / int64(t.Results)
	}
	if scoreCount > 0 {
		t.MeanScore = scoreSum / float64(scoreCount)
	}
	if scorers != nil {
		for name, ss := range scorers {
			if ss.Count > 0 {
				ss.Mean /= float64(ss.Count)
				ss.PassRate = float64(ss.Passed) / float64(ss.Count)
			}
			scorers[name] = ss
		}
	}
	return t
}

// MetricValue formats one metric for tables. The underlying totals stay in
// [0, 1]; human-facing scores are scaled to the 0-100 display convention.
// When value is a CellSummary or a Summary, scorer.<id> metrics resolve to the
// corresponding scorer mean instead of staying empty.
func MetricValue(metric string, value any) string {
	t, scorers := metricTotals(value)
	switch metric {
	case "pass_rate":
		return fmt.Sprintf("%.1f%%", t.PassRate*100)
	case "pass@k", "pass_at_k":
		return fmt.Sprintf("%.1f%%", t.PassAtK*100)
	case "pass^k", "pass_hat_k":
		return fmt.Sprintf("%.1f%%", t.PassHatK*100)
	case "mean_score":
		return fmt.Sprintf("%.1f", t.MeanScore*100)
	case "cost_usd":
		return fmt.Sprintf("$%.4f", t.CostUSD)
	case "latency_ms":
		return fmt.Sprintf("%d ms", t.LatencyMS)
	case "error_rate":
		return fmt.Sprintf("%.1f%%", t.ErrorRate*100)
	case "total":
		return fmt.Sprintf("%d", t.Results)
	case "passed":
		return fmt.Sprintf("%d", t.Passed)
	case "failed":
		return fmt.Sprintf("%d", t.Failed)
	case "errors":
		return fmt.Sprintf("%d", t.Errors)
	case "skipped":
		return fmt.Sprintf("%d", t.Skipped)
	}
	if id, ok := strings.CutPrefix(metric, "scorer."); ok {
		if ss, ok := scorers[id]; ok && ss.Count > 0 {
			return fmt.Sprintf("%.1f", ss.Mean*100)
		}
		return "-"
	}
	return ""
}

// CellMetricValue formats one metric for a single cell so scorer.<id> metrics
// can read the per-cell scorer mean.
func CellMetricValue(metric string, cs CellSummary) string { return MetricValue(metric, cs) }

func metricTotals(value any) (Totals, map[string]ScorerSummary) {
	switch v := value.(type) {
	case Totals:
		return v, nil
	case *Totals:
		if v != nil {
			return *v, nil
		}
	case CellSummary:
		return v.Totals, v.Scorers
	case *CellSummary:
		if v != nil {
			return v.Totals, v.Scorers
		}
	case Summary:
		return v.Total, averageScorerMeans(v.Cells)
	case *Summary:
		if v != nil {
			return v.Total, averageScorerMeans(v.Cells)
		}
	}
	return Totals{}, nil
}

func averageScorerMeans(cells []CellSummary) map[string]ScorerSummary {
	means := map[string]ScorerSummary{}
	sums := map[string]float64{}
	counts := map[string]int{}
	for _, c := range cells {
		for id, ss := range c.Scorers {
			if ss.Count == 0 {
				continue
			}
			sums[id] += ss.Mean
			counts[id]++
		}
	}
	for id, n := range counts {
		means[id] = ScorerSummary{Count: n, Mean: sums[id] / float64(n)}
	}
	return means
}

func Markdown(s *Summary) []byte { return markdown(s, true) }

// MarkdownSummary is the terminal-friendly report: overview, matrix, scorer
// summary and the per-result table, without the potentially large Details
// section. The CLI uses it by default so a 100-case run does not flood the
// terminal with every input, final answer and event.
func MarkdownSummary(s *Summary) []byte { return markdown(s, false) }

func markdown(s *Summary, details bool) []byte {
	var b strings.Builder
	title := s.Run.Evaluation
	if title == "" {
		title = "Evaluation report"
	}
	fmt.Fprintf(&b, "# %s\n\n", title)
	if s.Run.Description != "" {
		fmt.Fprintf(&b, "%s\n\n", s.Run.Description)
	}
	writeOverview(&b, s)
	writeSummary(&b, s)
	writeScorers(&b, s)
	writeCaseMatrix(&b, s)
	writeFailures(&b, s)
	if details {
		writeDetails(&b, s)
	}
	return []byte(b.String())
}

func writeOverview(b *strings.Builder, s *Summary) {
	b.WriteString("## Overview\n\n")
	fmt.Fprintf(b, "- **Run:** `%s`\n", s.Run.ID)
	if len(s.Run.Cells) > 0 && s.Run.Cells[0].Benchmark != "" {
		fmt.Fprintf(b, "- **Benchmark:** %s\n", s.Run.Cells[0].Benchmark)
	}
	fmt.Fprintf(b, "- **Started:** %s\n", s.Run.StartedAt.Format(time.RFC3339))
	if s.Run.FinishedAt != nil {
		fmt.Fprintf(b, "- **Finished:** %s\n", s.Run.FinishedAt.Format(time.RFC3339))
	}
	fmt.Fprintf(b, "- **Duration:** %s\n", durationText(s.Run))
	if s.Run.Version != "" {
		fmt.Fprintf(b, "- **Version:** %s\n", s.Run.Version)
	}
	if s.Run.Source != "" {
		fmt.Fprintf(b, "- **Definition:** `%s`\n", s.Run.Source)
	}
	fmt.Fprintf(b, "- **Evaluations:** %d\n", len(s.Cells))
	fmt.Fprintf(b, "- **Trials:** %d\n", s.Run.Trials)
	fmt.Fprintf(b, "- **Results:** %d\n", s.Total.Results)
	fmt.Fprintf(b, "- **Config hash:** `%s`\n", s.Run.ConfigHash)
	fmt.Fprintf(b, "- **Generated:** %s\n\n", s.GeneratedAt.Format(time.RFC3339))
}

func cellHeader(c core.Cell) string {
	if c.Model != "" {
		return c.Model
	}
	if c.Agent != "" {
		return c.Agent
	}
	if c.Benchmark != "" {
		return c.Benchmark
	}
	return "score"
}

func writeSummary(b *strings.Builder, s *Summary) {
	b.WriteString("## Summary\n\n")
	b.WriteString("| Metric |")
	for _, c := range s.Cells {
		fmt.Fprintf(b, " %s |", mdCell(cellHeader(c.Cell)))
	}
	b.WriteString(" Total |\n|---|")
	for range s.Cells {
		b.WriteString("---|")
	}
	b.WriteString("---|\n")

	writeRow := func(label string, value func(Totals) string) {
		fmt.Fprintf(b, "| %s |", label)
		for _, c := range s.Cells {
			fmt.Fprintf(b, " %s |", value(c.Totals))
		}
		fmt.Fprintf(b, " %s |\n", value(s.Total))
	}
	writeRow("Results", func(t Totals) string { return fmt.Sprint(t.Results) })
	writeRow("Passed", func(t Totals) string { return fmt.Sprint(t.Passed) })
	writeRow("Failed", func(t Totals) string { return fmt.Sprint(t.Failed) })
	writeRow("Errors", func(t Totals) string { return fmt.Sprint(t.Errors) })
	writeRow("Skipped", func(t Totals) string { return fmt.Sprint(t.Skipped) })
	for _, m := range s.Metrics {
		metric := m
		fmt.Fprintf(b, "| %s |", metric)
		for _, c := range s.Cells {
			fmt.Fprintf(b, " %s |", CellMetricValue(metric, c))
		}
		fmt.Fprintf(b, " %s |\n", MetricValue(metric, s))
	}
	b.WriteString("\n")
}

func writeScorers(b *strings.Builder, s *Summary) {
	if !hasScorers(s) {
		return
	}
	b.WriteString("## Scorers\n\n")
	b.WriteString("| Evaluation | Scorer | Count | Mean | Pass rate | Errors |\n|---|---|---|---|---|---|\n")
	for _, c := range s.Cells {
		names := make([]string, 0, len(c.Scorers))
		for name := range c.Scorers {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			ss := c.Scorers[name]
			fmt.Fprintf(b, "| %s | %s | %d | %.1f | %.1f%% | %d |\n",
				mdCell(c.CellLabel), mdCell(name), ss.Count, ss.Mean*100, ss.PassRate*100, ss.Errors)
		}
	}
	b.WriteString("\n")
}

type caseCellStat struct {
	trials int
	passed int
	failed int
	errors int
	score  float64
	scored int
}

func (c *caseCellStat) add(r core.Result) {
	c.trials++
	switch r.Status {
	case core.StatusPassed:
		c.passed++
	case core.StatusFailed:
		c.failed++
	case core.StatusError:
		c.errors++
	}
	if v, ok := resultScore(r); ok {
		c.score += v
		c.scored++
	}
}

func (c caseCellStat) mean() (float64, bool) {
	if c.scored == 0 {
		return 0, false
	}
	return c.score / float64(c.scored), true
}

func (c caseCellStat) display() string {
	if c.errors > 0 && c.passed == 0 && c.scored == 0 {
		return "error"
	}
	mean, ok := c.mean()
	if !ok {
		return "-"
	}
	if c.trials <= 1 {
		if c.errors > 0 {
			return "error"
		}
		return fmt.Sprintf("%.1f", mean*100)
	}
	suffix := fmt.Sprintf("%d/%d", c.passed, c.trials)
	if c.errors > 0 {
		suffix += fmt.Sprintf(", %d err", c.errors)
	}
	return fmt.Sprintf("%.1f (%s)", mean*100, suffix)
}

func writeCaseMatrix(b *strings.Builder, s *Summary) {
	b.WriteString("## Case Matrix\n\n")
	if len(s.Results) == 0 {
		b.WriteString("_No results._\n\n")
		return
	}
	type matrixCol struct {
		header string
		key    string
	}
	cells := make([]matrixCol, 0, len(s.Cells))
	for _, c := range s.Cells {
		cells = append(cells, matrixCol{header: cellHeader(c.Cell), key: c.CellLabel})
	}
	if len(cells) == 0 {
		cells = []matrixCol{{header: "score", key: "score"}}
	}
	matrix := map[string]map[string]*caseCellStat{}
	caseSet := map[string]bool{}
	for _, r := range s.Results {
		caseSet[r.CaseID] = true
		label := r.Cell.Label()
		if matrix[r.CaseID] == nil {
			matrix[r.CaseID] = map[string]*caseCellStat{}
		}
		if matrix[r.CaseID][label] == nil {
			matrix[r.CaseID][label] = &caseCellStat{}
		}
		matrix[r.CaseID][label].add(r)
	}
	cases := make([]string, 0, len(caseSet))
	for c := range caseSet {
		cases = append(cases, c)
	}
	sort.Strings(cases)
	b.WriteString("| Case |")
	for _, cell := range cells {
		fmt.Fprintf(b, " %s |", mdCell(cell.header))
	}
	b.WriteString("\n|---|")
	for range cells {
		b.WriteString("---|")
	}
	b.WriteString("\n")
	for _, caseID := range cases {
		fmt.Fprintf(b, "| %s |", mdCell(caseID))
		for _, cell := range cells {
			value := "-"
			if stat := matrix[caseID][cell.key]; stat != nil {
				value = stat.display()
			}
			fmt.Fprintf(b, " %s |", mdCell(value))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

func writeFailures(b *strings.Builder, s *Summary) {
	var failed []core.Result
	for _, r := range s.Results {
		if r.Status == core.StatusFailed || r.Status == core.StatusError {
			failed = append(failed, r)
		}
	}
	if len(failed) == 0 {
		return
	}
	b.WriteString("## Failures\n\n")
	b.WriteString("| Case | Evaluation | Trial | Status | Detail |\n|---|---|---|---|---|\n")
	for _, r := range failed {
		detail := r.Error
		if detail == "" {
			for _, score := range r.Scores {
				if score.Rationale != "" {
					detail = score.Rationale
					break
				}
			}
		}
		detail = strings.ReplaceAll(firstLine(detail), "|", "\\|")
		if len(detail) > 180 {
			detail = detail[:180] + "…"
		}
		fmt.Fprintf(b, "| %s | %s | %d | %s | %s |\n",
			mdCell(r.CaseID), mdCell(r.Cell.Label()), r.Trial, r.Status, detail)
	}
	b.WriteString("\n")
}

func writeDetails(b *strings.Builder, s *Summary) {
	if len(s.Results) == 0 {
		return
	}
	b.WriteString("## Details\n\n")
	for _, r := range s.Results {
		fmt.Fprintf(b, "### %s · trial %d\n\n", mdCell(r.CaseID), r.Trial)
		fmt.Fprintf(b, "- **Evaluation:** `%s`\n", mdCell(r.Cell.Label()))
		fmt.Fprintf(b, "- **Status:** `%s`\n", r.Status)
		if v, ok := resultScore(r); ok {
			fmt.Fprintf(b, "- **Score:** %.1f\n", v*100)
		}
		fmt.Fprintf(b, "- **Usage:** %s\n\n", usageText(r.Usage))
		if r.Error != "" {
			writeCodeBlock(b, "Error", r.Error)
		}
		writeCodeBlock(b, "Input", r.Input)
		writeCodeBlock(b, "Final", r.Final)
		if r.Answer != "" && r.Answer != r.Final {
			writeCodeBlock(b, "Answer", r.Answer)
		}
		if len(r.Scores) > 0 {
			b.WriteString("**Scores**\n\n")
			b.WriteString("| Scorer | Kind | Dimension | Value | Label | Status |\n")
			b.WriteString("|---|---|---|---|---|---|\n")
			for _, score := range r.Scores {
				fmt.Fprintf(b, "| %s | %s | %s | %.1f | %s | %s |\n",
					mdCell(score.GraderID), mdCell(score.Kind), mdCell(score.Dimension),
					score.Value*100, mdCell(score.Label), mdCell(score.Status))
			}
			b.WriteString("\n")
			var rationales []string
			for _, score := range r.Scores {
				if score.Rationale != "" {
					rationales = append(rationales, fmt.Sprintf("- **%s**: %s", mdCell(score.GraderID), strings.ReplaceAll(score.Rationale, "\n", " ")))
				}
			}
			if len(rationales) > 0 {
				b.WriteString("**Rationales**\n\n")
				for _, line := range rationales {
					b.WriteString(line + "\n")
				}
				b.WriteString("\n")
			}
		}
		if r.SessionPath != "" {
			fmt.Fprintf(b, "- **Session:** `%s`\n\n", mdCell(r.SessionPath))
		}
		sess := s.Sessions[r.SessionID]
		var records []session.Record
		if sess != nil {
			records, _ = sess.Records()
		}
		turns := TurnsFromRecords(records, sess)
		if len(turns) > 1 {
			b.WriteString("**Turns**\n\n")
			b.WriteString("| # | Input | Final |\n|---|---|---|\n")
			for _, turn := range turns {
				fmt.Fprintf(b, "| %d | %s | %s |\n", turn.Index, mdCell(firstLine(turn.Input)), mdCell(firstLine(turn.Final)))
			}
			b.WriteString("\n")
		}
		calls := trajectory.ToolCalls(trajectory.Build(records))
		if len(calls) > 0 {
			b.WriteString("**Trajectory**\n\n")
			b.WriteString("| # | Turn | Tool | Status | Args |\n|---|---|---|---|---|\n")
			for i, call := range calls {
				fmt.Fprintf(b, "| %d | %d | %s | %s | %s |\n",
					i+1, call.Turn, mdCell(call.Name), mdCell(call.Status), mdCell(compactArgs(call.Args)))
			}
			b.WriteString("\n")
		}
		if len(r.Artifacts) > 0 {
			b.WriteString("**Artifacts**\n\n")
			for _, a := range r.Artifacts {
				fmt.Fprintf(b, "- `%s` · %s\n", mdCell(a.Path), mdCell(a.Kind))
			}
			b.WriteString("\n")
		}
	}
}

type reportTurn = Turn

// Turn is one user/assistant exchange of a session, reconstructed from records.
type Turn struct {
	Index int
	Input string
	Final string
}

// TurnsFromRecords rebuilds the turn list of a session from its records.
func TurnsFromRecords(records []session.Record, sess *session.Session) []Turn {
	var out []reportTurn
	var byTurn = map[int]int{}
	for _, rec := range records {
		if rec.Type != session.TypeMessage {
			continue
		}
		role := fmt.Sprint(rec.Attrs[session.AttrMessageRole])
		if role == "user" {
			byTurn[rec.Turn] = len(out)
			out = append(out, reportTurn{Index: rec.Turn})
		}
		idx, ok := byTurn[rec.Turn]
		if !ok {
			continue
		}
		text := ""
		if rec.Payload != "" && sess != nil {
			if b, err := sess.Payloads.Get(rec.Payload); err == nil {
				text = string(b)
			}
		}
		if role == "assistant" {
			out[idx].Final = text
		} else if role == "user" {
			out[idx].Input = text
		}
	}
	return out
}

func resultScore(r core.Result) (float64, bool) {
	var sum float64
	var count int
	for _, score := range r.Scores {
		if score.Status == "skipped" || score.Status == "pending" {
			continue
		}
		sum += score.Value
		count++
	}
	if count == 0 {
		return 0, false
	}
	return sum / float64(count), true
}

func usageText(u core.Usage) string {
	var parts []string
	if u.InputTokens > 0 || u.OutputTokens > 0 {
		parts = append(parts, fmt.Sprintf("%d input tokens, %d output tokens", u.InputTokens, u.OutputTokens))
	}
	if u.CostUSD > 0 {
		parts = append(parts, fmt.Sprintf("$%.4f", u.CostUSD))
	}
	if u.Steps > 0 {
		parts = append(parts, fmt.Sprintf("%d steps", u.Steps))
	}
	if u.LatencyMS > 0 {
		parts = append(parts, fmt.Sprintf("%d ms", u.LatencyMS))
	}
	if len(parts) == 0 {
		return "n/a"
	}
	return strings.Join(parts, " · ")
}

func durationText(r core.Run) string {
	if r.FinishedAt == nil {
		return "running"
	}
	d := r.FinishedAt.Sub(r.StartedAt)
	if d < 0 {
		return "unknown"
	}
	return d.Round(time.Millisecond).String()
}

func writeCodeBlock(b *strings.Builder, label, text string) {
	if text == "" {
		fmt.Fprintf(b, "- **%s:** _(empty)_\n\n", label)
		return
	}
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	fmt.Fprintf(b, "**%s**\n\n%stext\n%s\n%s\n\n", label, fence, text, fence)
}

func mdCell(value string) string {
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "|", "\\|")
	return value
}

func attrText(attrs map[string]any) string {
	if len(attrs) == 0 {
		return ""
	}
	keys := make([]string, 0, len(attrs))
	for key := range attrs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", key, attrs[key]))
	}
	text := strings.Join(parts, ", ")
	if len(text) > 240 {
		text = text[:240] + "…"
	}
	return text
}

func hasScorers(s *Summary) bool {
	for _, c := range s.Cells {
		if len(c.Scorers) > 0 {
			return true
		}
	}
	return false
}

func errorResults(results []core.Result) []core.Result {
	var out []core.Result
	for _, r := range results {
		if r.Status == core.StatusError {
			out = append(out, r)
		}
	}
	return out
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

var htmlTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"metric": MetricValue,
	"pct":    pct,
}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{ .Run.Evaluation }} — {{ .Run.ID }}</title>
<style>
:root{color-scheme:light dark;--fg:#111;--muted:#666;--line:#d8d8d8;--bg:#fff;--panel:#f6f6f6;--accent:#2563eb;--bad:#b91c1c}
@media (prefers-color-scheme:dark){:root{--fg:#e8e8e8;--muted:#9a9a9a;--line:#333;--bg:#111;--panel:#1a1a1a;--accent:#7aa2ff;--bad:#ff7a7a}}
*{box-sizing:border-box}
body{margin:0;padding:2rem;font:15px/1.55 system-ui,-apple-system,"Segoe UI",sans-serif;color:var(--fg);background:var(--bg)}
main{max-width:1100px;margin:0 auto}
h1{font-size:1.6rem;margin:0 0 .25rem}
h2{font-size:1.1rem;margin:2rem 0 .75rem}
.muted{color:var(--muted)}
.meta{display:flex;flex-wrap:wrap;gap:.5rem 1.5rem;margin:1rem 0 2rem;color:var(--muted);font-size:.9rem}
.meta b{color:var(--fg);font-weight:600}
.wrap{overflow-x:auto;border:1px solid var(--line);border-radius:10px}
table{border-collapse:collapse;width:100%;font-size:.92rem}
th,td{padding:.55rem .7rem;border-bottom:1px solid var(--line);text-align:right;white-space:nowrap}
th:first-child,td:first-child{text-align:left}
thead th{background:var(--panel);font-weight:600}
tbody tr:last-child td{border-bottom:0}
tfoot td{font-weight:600;border-top:1px solid var(--line)}
tfoot tr:last-child td{border-bottom:0}
.bad{color:var(--bad)}
ul.errors{padding-left:1.2rem}
code{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:.86em}
</style>
</head>
<body>
<main>
<h1>{{ .Run.Evaluation }}</h1>
<div class="muted">Run <code>{{ .Run.ID }}</code></div>
<div class="meta">
<span>Started <b>{{ .Run.StartedAt.Format "2006-01-02 15:04:05" }}</b></span>
{{ if .Run.FinishedAt }}<span>Finished <b>{{ .Run.FinishedAt.Format "2006-01-02 15:04:05" }}</b></span>{{ end }}
<span>Evaluations <b>{{ len .Cells }}</b></span>
<span>Trials <b>{{ .Run.Trials }}</b></span>
<span>Results <b>{{ .Total.Results }}</b></span>
</div>

<h2>Matrix</h2>
<div class="wrap"><table>
<thead><tr><th>Evaluation</th><th>Results</th>{{ range .Metrics }}<th>{{ . }}</th>{{ end }}</tr></thead>
<tbody>
{{ range .Cells }}{{ $c := . }}<tr><td>{{ .CellLabel }}</td><td>{{ .Totals.Results }}</td>{{ range $.Metrics }}<td>{{ metric . $c }}</td>{{ end }}</tr>{{ end }}
</tbody>
<tfoot><tr><td>total</td><td>{{ .Total.Results }}</td>{{ range .Metrics }}<td>{{ metric . $.Total }}</td>{{ end }}</tr></tfoot>
</table></div>

{{ if .Cells }}
<h2>Scorers</h2>
<div class="wrap"><table>
<thead><tr><th>Evaluation</th><th>Scorer</th><th>Mean</th><th>Pass rate</th><th>Errors</th></tr></thead>
<tbody>
{{ range .Cells }}{{ $label := .CellLabel }}{{ range $name, $ss := .Scorers }}<tr><td>{{ $label }}</td><td>{{ $name }}</td><td>{{ printf "%.1f" (pct $ss.Mean) }}</td><td>{{ printf "%.1f%%" (pct $ss.PassRate) }}</td><td>{{ $ss.Errors }}</td></tr>{{ end }}{{ end }}
</tbody>
</table></div>
{{ end }}

{{ if .ErrorList }}
<h2>Errors</h2>
<ul class="errors">
{{ range .ErrorList }}<li><code>{{ .CaseID }}</code> trial {{ .Trial }} ({{ .Cell.Label }}): <span class="bad">{{ .Error }}</span></li>{{ end }}
</ul>
{{ end }}
</main>
</body>
</html>
`))

func pct(v float64) float64 { return v * 100 }

func HTML(s *Summary) []byte {
	view := struct {
		*Summary
		ErrorList []core.Result
	}{
		Summary:   s,
		ErrorList: errorResults(s.Results),
	}
	var b bytes.Buffer
	if err := htmlTemplate.Execute(&b, view); err != nil {
		return []byte("<!doctype html><p>report error: " + fmt.Sprint(err) + "</p>")
	}
	return b.Bytes()
}

type junitTestsuites struct {
	XMLName  xml.Name         `xml:"testsuites"`
	Name     string           `xml:"name,attr"`
	Tests    int              `xml:"tests,attr"`
	Failures int              `xml:"failures,attr"`
	Errors   int              `xml:"errors,attr"`
	Skipped  int              `xml:"skipped,attr"`
	Time     string           `xml:"time,attr"`
	Suites   []junitTestsuite `xml:"testsuite"`
}

type junitTestsuite struct {
	Name      string          `xml:"name,attr"`
	Tests     int             `xml:"tests,attr"`
	Failures  int             `xml:"failures,attr"`
	Errors    int             `xml:"errors,attr"`
	Skipped   int             `xml:"skipped,attr"`
	Time      string          `xml:"time,attr"`
	TestCases []junitTestCase `xml:"testcase"`
}

type junitTestCase struct {
	Name      string        `xml:"name,attr"`
	Classname string        `xml:"classname,attr"`
	Time      string        `xml:"time,attr"`
	Failure   *junitFailure `xml:"failure,omitempty"`
	Error     *junitFailure `xml:"error,omitempty"`
	Skipped   *struct{}     `xml:"skipped,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

func JUnit(run *core.Run, results []core.Result) []byte {
	root := junitTestsuites{Name: run.Evaluation}
	byCell := map[string][]core.Result{}
	var order []string
	for _, r := range results {
		label := r.Cell.Label()
		if _, ok := byCell[label]; !ok {
			order = append(order, label)
		}
		byCell[label] = append(byCell[label], r)
	}
	sort.Strings(order)
	for _, label := range order {
		suite := junitTestsuite{Name: label}
		for _, r := range byCell[label] {
			tc := junitTestCase{
				Name:      fmt.Sprintf("%s[trial %d]", r.CaseID, r.Trial),
				Classname: "agore-eval",
				Time:      fmt.Sprintf("%.3f", float64(r.Usage.LatencyMS)/1000),
			}
			switch r.Status {
			case core.StatusFailed:
				suite.Failures++
				tc.Failure = &junitFailure{Message: firstLine(r.Error), Body: scoreDetails(r)}
			case core.StatusError:
				suite.Errors++
				tc.Error = &junitFailure{Message: firstLine(r.Error), Body: scoreDetails(r)}
			case core.StatusSkipped:
				suite.Skipped++
				tc.Skipped = &struct{}{}
			}
			suite.Tests++
			suite.TestCases = append(suite.TestCases, tc)
		}
		root.Tests += suite.Tests
		root.Failures += suite.Failures
		root.Errors += suite.Errors
		root.Skipped += suite.Skipped
		root.Suites = append(root.Suites, suite)
	}
	b, err := xml.MarshalIndent(root, "", "  ")
	if err != nil {
		return []byte(`<testsuites/>`)
	}
	return append([]byte(xml.Header), b...)
}

func scoreDetails(r core.Result) string {
	var parts []string
	for _, s := range r.Scores {
		parts = append(parts, fmt.Sprintf("%s=%s (%.1f) %s", s.GraderID, s.Label, s.Value*100, s.Rationale))
	}
	if r.Error != "" {
		parts = append([]string{r.Error}, parts...)
	}
	return strings.Join(parts, "\n")
}

func JSON(s *Summary) ([]byte, error) {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func toolNames(calls []core.ExpectedToolCall) string {
	names := make([]string, 0, len(calls))
	for _, call := range calls {
		names = append(names, call.Tool)
	}
	return strings.Join(names, " → ")
}

func compactArgs(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	b, err := json.Marshal(args)
	if err != nil {
		return fmt.Sprint(args)
	}
	text := string(b)
	if len(text) > 180 {
		text = text[:180] + "…"
	}
	return text
}
