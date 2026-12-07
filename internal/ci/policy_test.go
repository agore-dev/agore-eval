package ci

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
)

func writePolicy(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gate.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPolicyEvaluate(t *testing.T) {
	path := writePolicy(t, `
version: 1
check:
  name: quality
rules:
  - metric: errors
    op: "=="
    value: 0
  - metric: pass_rate
    op: ">="
    value: 0.9
  - metric: mean_score
    op: ">="
    value: 0.85
`)
	p, err := LoadPolicy(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Check.Name != "quality" || len(p.Rules) != 3 {
		t.Fatalf("policy = %+v", p)
	}
	if p.Rules[0].Line == 0 {
		t.Fatalf("rule line was not recorded: %+v", p.Rules[0])
	}
	totals := report.Totals{
		Results: 10, Passed: 9, Errors: 1, PassRate: 0.9, MeanScore: 0.8,
	}
	result, err := Evaluate(p, totals)
	if err != nil {
		t.Fatal(err)
	}
	if result.Passed || result.Conclusion != "failure" || len(result.Violations) != 2 {
		t.Fatalf("result = %+v", result)
	}
	if !strings.Contains(result.Violations[1].Message(), "mean_score") {
		t.Fatalf("message = %q", result.Violations[1].Message())
	}
}

func TestPolicyWarningsAndMissingMetric(t *testing.T) {
	path := writePolicy(t, `
version: 1
rules:
  - metric: pass_rate
    op: ">="
    value: 0.95
    level: warning
`)
	p, err := LoadPolicy(path)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Evaluate(p, report.Totals{PassRate: 0.9})
	if err != nil {
		t.Fatal(err)
	}
	if result.Conclusion != "neutral" || result.Passed {
		t.Fatalf("result = %+v", result)
	}

	path = writePolicy(t, `
version: 1
rules:
  - metric: metrics.missing
    op: ">="
    value: 1
`)
	p, err = LoadPolicy(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Evaluate(p, report.Totals{}); err == nil {
		t.Fatal("missing metric did not fail")
	}
}

func TestPolicyValidation(t *testing.T) {
	cases := []string{
		"version: 2\nrules: []\n",
		"version: 1\nrules: []\n",
		"version: 1\nrules:\n  - metric: pass_rate\n    op: nope\n    value: 1\n",
		"version: 1\nrules:\n  - metric: pass_rate\n    op: \">=\"\n",
		"version: 1\nrules:\n  - metric: pass_rate\n    op: \">=\"\n    value: 1\n    level: info\n",
	}
	for _, body := range cases {
		if _, err := LoadPolicy(writePolicy(t, body)); err == nil {
			t.Fatalf("policy unexpectedly valid: %q", body)
		}
	}
}

func summaryFixture() *report.Summary {
	return &report.Summary{
		Total: report.Totals{
			PassRate: 0.7, PassAtK: 0.8, PassHatK: 0.6, MeanScore: 0.7,
			Scorers: map[string]report.ScorerSummary{"unit_test": {Count: 4, Mean: 0.7}},
		},
		Cells: []report.CellSummary{
			{
				CellLabel: "agent=a model=m",
				Totals:    report.Totals{PassRate: 0.5, MeanScore: 0.8},
				Scorers:   map[string]report.ScorerSummary{"unit_test": {Count: 2, Mean: 0.8}},
			},
			{
				CellLabel: "agent=b model=m",
				Totals:    report.Totals{PassRate: 0.9, MeanScore: 0.6},
				Scorers:   map[string]report.ScorerSummary{"unit_test": {Count: 2, Mean: 0.6}},
			},
		},
	}
}

func TestEvaluateSummaryCellFilter(t *testing.T) {
	path := writePolicy(t, `
version: 1
rules:
  - metric: pass_rate
    cell: agent=b
    op: ">="
    value: 0.85
  - metric: pass_rate
    cell: agent=a
    op: ">="
    value: 0.85
`)
	p, err := LoadPolicy(path)
	if err != nil {
		t.Fatal(err)
	}
	result, err := EvaluateSummary(p, summaryFixture())
	if err != nil {
		t.Fatal(err)
	}
	if result.Passed || len(result.Violations) != 1 || result.Violations[0].Rule.Cell != "agent=a" {
		t.Fatalf("result = %+v", result)
	}
	if result.Violations[0].Actual != 0.5 {
		t.Fatalf("actual = %v", result.Violations[0].Actual)
	}
}

func TestEvaluateSummaryScorerMetric(t *testing.T) {
	path := writePolicy(t, `
version: 1
rules:
  - metric: scorer.unit_test
    op: ">="
    value: 0.65
`)
	p, err := LoadPolicy(path)
	if err != nil {
		t.Fatal(err)
	}
	result, err := EvaluateSummary(p, summaryFixture())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Passed {
		t.Fatalf("average scorer metric should pass: %+v", result)
	}

	path = writePolicy(t, `
version: 1
rules:
  - metric: scorer.unit_test
    cell: agent=a
    op: ">="
    value: 0.75
`)
	p, err = LoadPolicy(path)
	if err != nil {
		t.Fatal(err)
	}
	result, err = EvaluateSummary(p, summaryFixture())
	if err != nil {
		t.Fatal(err)
	}
	if !result.Passed {
		t.Fatalf("cell scorer metric should pass: %+v", result)
	}
}

func TestEvaluateSummaryScorerMetricWeightedTotal(t *testing.T) {
	cellA := core.Cell{Agent: "a", Benchmark: "b"}
	cellB := core.Cell{Agent: "b", Benchmark: "b"}
	run := &core.Run{
		ID:      "run_gate",
		Cells:   []core.Cell{cellA, cellB},
		Trials:  1,
		Metrics: []string{"scorer.quality"},
	}
	results := []core.Result{
		{ID: "a1", CaseID: "a1", Cell: cellA, Trial: 1, Status: core.StatusPassed,
			Scores: []core.Score{{GraderID: "quality", Value: 0.5, Status: "scored"}}},
		{ID: "a2", CaseID: "a2", Cell: cellA, Trial: 1, Status: core.StatusPassed,
			Scores: []core.Score{{GraderID: "quality", Value: 1.0, Status: "scored"}}},
		{ID: "b1", CaseID: "b1", Cell: cellB, Trial: 1, Status: core.StatusPassed,
			Scores: []core.Score{{GraderID: "quality", Value: 1.0, Status: "scored"}}},
	}
	summary := report.Build(run, results)

	// The weighted mean is 0.8333; the old unweighted cell average was 0.875.
	for _, tc := range []struct {
		value float64
		pass  bool
	}{
		{0.84, false},
		{0.83, true},
		{84.0, false},
		{83.0, true},
	} {
		value := tc.value
		p := &Policy{Rules: []Rule{{Metric: "scorer.quality", Op: ">=", Value: &value, Level: "error"}}}
		result, err := EvaluateSummary(p, summary)
		if err != nil {
			t.Fatalf("threshold %v: %v", tc.value, err)
		}
		if result.Passed != tc.pass {
			t.Fatalf("threshold %v passed=%v, want %v (%+v)", tc.value, result.Passed, tc.pass, result)
		}
	}
}

func TestEvaluateSummaryThresholdScales(t *testing.T) {
	cases := []struct {
		metric string
		value  float64
		pass   bool
	}{
		{"mean_score", 0.65, true},
		{"mean_score", 65.0, true},
		{"mean_score", 75.0, false},
		{"scorer.unit_test", 0.65, true},
		{"scorer.unit_test", 65.0, true},
		{"scorer.unit_test", 75.0, false},
	}
	for _, tc := range cases {
		value := tc.value
		p := &Policy{Rules: []Rule{{Metric: tc.metric, Op: ">=", Value: &value, Level: "error"}}}
		result, err := EvaluateSummary(p, summaryFixture())
		if err != nil {
			t.Fatalf("%s %v: %v", tc.metric, tc.value, err)
		}
		if result.Passed != tc.pass {
			t.Fatalf("%s threshold %v passed=%v, want %v (%+v)", tc.metric, tc.value, result.Passed, tc.pass, result)
		}
	}
}

func TestEvaluateSummaryPassAtK(t *testing.T) {
	value := 0.8
	p := &Policy{Rules: []Rule{
		{Metric: "pass@k", Op: ">=", Value: &value, Level: "error"},
		{Metric: "pass_hat_k", Op: ">=", Value: &value, Level: "error"},
	}}
	result, err := EvaluateSummary(p, summaryFixture())
	if err != nil {
		t.Fatal(err)
	}
	if result.Passed || len(result.Violations) != 1 || result.Violations[0].Rule.Metric != "pass_hat_k" {
		t.Fatalf("result = %+v", result)
	}
}

func TestEvaluateSummaryMissingCell(t *testing.T) {
	value := 0.5
	p := &Policy{Rules: []Rule{{Metric: "pass_rate", Cell: "missing", Op: ">=", Value: &value, Level: "error"}}}
	if _, err := EvaluateSummary(p, summaryFixture()); err == nil {
		t.Fatal("missing cell did not fail")
	}
}
