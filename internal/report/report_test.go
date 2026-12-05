package report

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
)

func sample() (*core.Run, []core.Result) {
	now := time.Now().UTC()
	run := &core.Run{
		ID:         "run_1",
		Evaluation: "sample",
		StartedAt:  now,
		FinishedAt: &now,
		Trials:     1,
		Cells:      []core.Cell{{Agent: "a", Benchmark: "b"}},
		Metrics:    []string{"pass_rate", "mean_score", "cost_usd", "latency_ms", "error_rate"},
	}
	results := []core.Result{
		{ID: "1", RunID: run.ID, CaseID: "c1", Cell: run.Cells[0], Trial: 1, Status: core.StatusPassed,
			Usage: core.Usage{CostUSD: 0.1, LatencyMS: 100}, Scores: []core.Score{{GraderID: "exact", Value: 1, Label: "pass", Status: "scored", Rationale: "matched"}}},
		{ID: "2", RunID: run.ID, CaseID: "c2", Cell: run.Cells[0], Trial: 1, Status: core.StatusFailed,
			Usage: core.Usage{CostUSD: 0.2, LatencyMS: 300}, Scores: []core.Score{{GraderID: "exact", Value: 0, Label: "fail", Status: "scored"}}},
		{ID: "3", RunID: run.ID, CaseID: "c3", Cell: run.Cells[0], Trial: 1, Status: core.StatusError,
			Error: "boom", Usage: core.Usage{LatencyMS: 200}},
		{ID: "4", RunID: run.ID, CaseID: "c4", Cell: run.Cells[0], Trial: 1, Status: core.StatusSkipped,
			Usage: core.Usage{LatencyMS: 100}},
	}
	return run, results
}

func TestBuild(t *testing.T) {
	run, results := sample()
	s := Build(run, results)
	if s.Total.Results != 4 || s.Total.Passed != 1 || s.Total.Failed != 1 || s.Total.Errors != 1 || s.Total.Skipped != 1 {
		t.Fatalf("totals = %+v", s.Total)
	}
	if s.Total.PassRate != 1.0/3.0 {
		t.Fatalf("pass rate = %v", s.Total.PassRate)
	}
	if s.Total.PassAtK != 1.0/3.0 || s.Total.PassHatK != 1.0/3.0 {
		t.Fatalf("pass@k/pass^k = %v/%v", s.Total.PassAtK, s.Total.PassHatK)
	}
	if s.Total.MeanScore != 0.5 {
		t.Fatalf("mean = %v", s.Total.MeanScore)
	}
	if diff := s.Total.CostUSD - 0.3; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("cost = %v", s.Total.CostUSD)
	}
	if s.Total.LatencyMS != 175 {
		t.Fatalf("latency = %v", s.Total.LatencyMS)
	}
	if len(s.Cells) != 1 || s.Cells[0].Scorers["exact"].Count != 2 {
		t.Fatalf("cells = %+v", s.Cells)
	}
}

func TestRenderers(t *testing.T) {
	run, results := sample()
	s := Build(run, results)
	md := string(Markdown(s))
	for _, want := range []string{"# sample", "## Overview", "## Summary", "## Case Matrix", "## Failures", "## Details", "| Metric |", "| Case |", "agent=a", "boom", "## Scorers", "**Rationales**"} {
		if !strings.Contains(md, want) {
			t.Fatalf("markdown missing %q:\n%s", want, md)
		}
	}
	html := string(HTML(s))
	for _, want := range []string{"<!doctype html>", "<table>", "agent=a", "boom"} {
		if !strings.Contains(html, want) {
			t.Fatalf("html missing %q", want)
		}
	}
	junit := string(JUnit(run, results))
	for _, want := range []string{"<testsuites", "<testsuite", "<failure", "<error", "<skipped"} {
		if !strings.Contains(junit, want) {
			t.Fatalf("junit missing %q:\n%s", want, junit)
		}
	}
	b, err := JSON(s)
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if back["total"] == nil {
		t.Fatal("json missing total")
	}
}

func TestMarkdownSummaryOmitsDetails(t *testing.T) {
	run, results := sample()
	md := string(MarkdownSummary(Build(run, results)))
	for _, want := range []string{"## Overview", "## Summary", "## Case Matrix"} {
		if !strings.Contains(md, want) {
			t.Fatalf("summary missing %q:\n%s", want, md)
		}
	}
	for _, unwanted := range []string{"## Details", "**Input**", "**Final**", "**Events**"} {
		if strings.Contains(md, unwanted) {
			t.Fatalf("summary unexpectedly contains %q:\n%s", unwanted, md)
		}
	}
}

func TestMarkdownCaseMatrixMultipleCells(t *testing.T) {
	run, results := sample()
	run.Cells = append(run.Cells, core.Cell{Agent: "b", Benchmark: "b"})
	results = append(results, core.Result{
		ID: "5", RunID: run.ID, CaseID: "c1", Cell: run.Cells[1], Trial: 1, Status: core.StatusPassed,
		Scores: []core.Score{{GraderID: "exact", Value: 1, Label: "pass", Status: "scored"}},
	})
	md := string(MarkdownSummary(Build(run, results)))
	for _, want := range []string{"| Case | a | b |", "| c1 | 100.0 | 100.0 |"} {
		if !strings.Contains(md, want) {
			t.Fatalf("case matrix missing %q:\n%s", want, md)
		}
	}
}

func TestPassAtKPassHatK(t *testing.T) {
	cell := core.Cell{Agent: "a", Benchmark: "b"}
	run := &core.Run{ID: "run_k", Evaluation: "k", Trials: 2, Cells: []core.Cell{cell}}
	var results []core.Result
	add := func(caseID string, trial int, status core.Status) {
		results = append(results, core.Result{
			ID: caseID + "-" + string(rune('0'+trial)), RunID: run.ID, CaseID: caseID,
			Cell: cell, Trial: trial, Status: status,
			Scores: []core.Score{{GraderID: "exact", Value: 1, Label: "pass", Status: "scored"}},
		})
	}
	// c1 passes twice, c2 passes once, c3 never passes.
	add("c1", 1, core.StatusPassed)
	add("c1", 2, core.StatusPassed)
	add("c2", 1, core.StatusPassed)
	add("c2", 2, core.StatusFailed)
	add("c3", 1, core.StatusFailed)
	add("c3", 2, core.StatusFailed)

	s := Build(run, results)
	if diff := s.Total.PassAtK - 2.0/3.0; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("pass@k = %v, want %v", s.Total.PassAtK, 2.0/3.0)
	}
	// (1^2 + 0.5^2 + 0^2) / 3
	wantHat := (1.0 + 0.25) / 3.0
	if diff := s.Total.PassHatK - wantHat; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("pass^k = %v, want %v", s.Total.PassHatK, wantHat)
	}
}

func TestPassAtKSingleTrialMatchesPassRate(t *testing.T) {
	run, results := sample()
	s := Build(run, results)
	if diff := s.Total.PassAtK - s.Total.PassRate; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("pass@1 = %v, pass_rate = %v", s.Total.PassAtK, s.Total.PassRate)
	}
	if diff := s.Total.PassHatK - s.Total.PassRate; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("pass^1 = %v, pass_rate = %v", s.Total.PassHatK, s.Total.PassRate)
	}
}

func TestMetricValueDisplayScale(t *testing.T) {
	totals := Totals{PassRate: 0.656, PassAtK: 0.75, PassHatK: 0.25, ErrorRate: 0.1, MeanScore: 0.656}
	cases := map[string]string{
		"pass_rate":  "65.6%",
		"pass@k":     "75.0%",
		"pass^k":     "25.0%",
		"error_rate": "10.0%",
		"mean_score": "65.6",
	}
	for metric, want := range cases {
		if got := MetricValue(metric, totals); got != want {
			t.Fatalf("MetricValue(%q) = %q, want %q", metric, got, want)
		}
	}
}

func TestCellMetricValueScorer(t *testing.T) {
	cs := CellSummary{
		Totals:  Totals{PassRate: 0.5},
		Scorers: map[string]ScorerSummary{"unit_test": {Count: 2, Mean: 0.75}},
	}
	if got := CellMetricValue("scorer.unit_test", cs); got != "75.0" {
		t.Fatalf("scorer metric = %q, want 75.0", got)
	}
	if got := CellMetricValue("scorer.missing", cs); got != "-" {
		t.Fatalf("missing scorer metric = %q, want -", got)
	}
}

func TestSummaryJSONKeepsNormalizedScores(t *testing.T) {
	run, results := sample()
	b, err := JSON(Build(run, results))
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Total map[string]any `json:"total"`
	}
	if err := json.Unmarshal(b, &payload); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"pass_rate", "pass_at_k", "pass_hat_k", "mean_score", "error_rate"} {
		v, ok := payload.Total[key].(float64)
		if !ok {
			t.Fatalf("total.%s missing from JSON: %s", key, b)
		}
		if v < 0 || v > 1 {
			t.Fatalf("total.%s = %v, want [0,1]", key, v)
		}
	}
}

func TestMarkdownCustomScorerMetric(t *testing.T) {
	run, results := sample()
	run.Metrics = []string{"scorer.unit_test"}
	results = results[:2]
	for i := range results {
		results[i].Scores = append(results[i].Scores, core.Score{GraderID: "unit_test", Value: 0.75, Label: "pass", Status: "scored"})
	}
	md := string(MarkdownSummary(Build(run, results)))
	if !strings.Contains(md, "| scorer.unit_test | 75.0 | 75.0 |") {
		t.Fatalf("custom scorer metric missing from summary:\n%s", md)
	}
}
