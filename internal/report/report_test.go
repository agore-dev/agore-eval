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
		Metrics: append(core.DefaultMetrics(), core.MetricSpec{
			Name: "error_rate", Type: "rate",
			Numerator: &core.MetricFilter{Status: "error"}, Denominator: &core.MetricFilter{Status: "all"}, Format: "percent",
		}),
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
	for _, want := range []string{"| Case | a | b |", "| c1 | 1.000 | 1.000 |"} {
		if !strings.Contains(md, want) {
			t.Fatalf("case matrix missing %q:\n%s", want, md)
		}
	}
}

func TestCustomMetrics(t *testing.T) {
	run, results := sample()
	run.Metrics = []core.MetricSpec{
		{Name: "total", Type: "count", Format: "integer"},
		{Name: "exact_pass_rate", Type: "rate",
			Numerator:   &core.MetricFilter{Scorer: "exact", ScorerStatus: "pass"},
			Denominator: &core.MetricFilter{Scorer: "exact"},
			Format:      "percent"},
		{Name: "p95_latency", Type: "percentile", Source: "usage.latency_ms", Percentile: 95, Format: "ms"},
		{Name: "mean_cost", Type: "mean", Source: "usage.cost_usd", Format: "usd"},
		{Name: "error_rate", Type: "rate",
			Numerator:   &core.MetricFilter{Status: "error"},
			Denominator: &core.MetricFilter{Status: "all"},
			Format:      "percent"},
	}
	s := Build(run, results)
	cases := []struct {
		name string
		got  float64
		want float64
	}{
		{"total", s.Total.Values["total"], 4},
		{"exact_pass_rate", s.Total.Values["exact_pass_rate"], 0.5},
		{"p95_latency", s.Total.Values["p95_latency"], 285},
		{"mean_cost", s.Total.Values["mean_cost"], 0.075},
		{"error_rate", s.Total.Values["error_rate"], 0.25},
	}
	for _, tc := range cases {
		if diff := tc.got - tc.want; diff > 1e-9 || diff < -1e-9 {
			t.Errorf("%s = %v, want %v", tc.name, tc.got, tc.want)
		}
	}
	if got := MetricValue(run.Metrics[1], s.Total); got != "50.0%" {
		t.Errorf("formatted exact pass rate = %q", got)
	}
}
