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
check: {name: quality}
rules:
  - metric: errors
    op: "=="
    value: 0
  - metric: pass_rate
    op: ">="
    value: 0.9
  - metric: mean_score
    op: ">="
    value: "85%"
`)
	p, err := LoadPolicy(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Check.Name != "quality" || len(p.Rules) != 3 || *p.Rules[2].Value != 0.85 {
		t.Fatalf("policy = %+v", p)
	}
	result, err := Evaluate(p, report.Totals{Results: 10, Passed: 9, Errors: 1, PassRate: 0.9, MeanScore: 0.8})
	if err != nil || result.Passed || result.Conclusion != "failure" || len(result.Violations) != 2 {
		t.Fatalf("result = %+v err=%v", result, err)
	}
}

func TestPolicyValidationAndUnits(t *testing.T) {
	cases := []string{
		"version: 2\nrules: []\n",
		"version: 1\nrules: []\n",
		"version: 1\nrules:\n  - metric: pass_rate\n    op: nope\n    value: 1\n",
		"version: 1\nrules:\n  - metric: pass_rate\n    op: \">=\"\n",
		"version: 1\nrules:\n  - metric: pass_rate\n    op: \">=\"\n    value: 1\n    level: info\n",
		"version: 1\nrules:\n  - metric: pass_rate\n    op: \">=\"\n    value: 90\n",
		"version: 1\nrules:\n  - metric: pass_rate\n    op: \">=\"\n    value: 0.9\n    bogus: true\n",
	}
	for _, body := range cases {
		if _, err := LoadPolicy(writePolicy(t, body)); err == nil {
			t.Fatalf("policy unexpectedly valid: %q", body)
		}
	}
	// Ratio units are uniform: pass_rate and mean_score both use [0,1].
	for _, metric := range []string{"pass_rate", "mean_score", "error_rate", "scorer.unit_test"} {
		p, err := LoadPolicy(writePolicy(t, "version: 1\nrules:\n  - metric: "+metric+"\n    op: \">=\"\n    value: 0.5\n"))
		if err != nil {
			t.Fatalf("%s: %v", metric, err)
		}
		got, _ := EvaluateSummary(p, summaryFixture())
		if !got.Passed {
			t.Fatalf("%s should pass with 0.5 threshold: %+v", metric, got)
		}
	}
}

func summaryFixture() *report.Summary {
	return &report.Summary{
		Total: report.Totals{
			PassRate: 0.7, PassAtK: 0.8, PassHatK: 0.6, MeanScore: 0.7, ErrorRate: 0.6,
			Scorers: map[string]report.ScorerSummary{"unit_test": {Count: 4, Mean: 0.7}},
		},
		Cells: []report.CellSummary{
			{CellLabel: "agent=a model=m", Totals: report.Totals{PassRate: 0.5, MeanScore: 0.8}, Scorers: map[string]report.ScorerSummary{"unit_test": {Count: 2, Mean: 0.8}}},
			{CellLabel: "agent=b model=m", Totals: report.Totals{PassRate: 0.9, MeanScore: 0.6}, Scorers: map[string]report.ScorerSummary{"unit_test": {Count: 2, Mean: 0.6}}},
		},
	}
}

func TestEvaluateSummaryCellAndScorerMetrics(t *testing.T) {
	p, err := LoadPolicy(writePolicy(t, `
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
  - metric: scorer.unit_test
    op: ">="
    value: 0.65
`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := EvaluateSummary(p, summaryFixture())
	if err != nil || result.Passed || len(result.Violations) != 1 || result.Violations[0].Rule.Cell != "agent=a" {
		t.Fatalf("result = %+v err=%v", result, err)
	}
	value := 0.5
	missing := &Policy{Rules: []Rule{{Metric: "pass_rate", Cell: "missing", Op: ">=", Value: &value, Level: "error"}}}
	if _, err := EvaluateSummary(missing, summaryFixture()); err == nil {
		t.Fatal("missing cell did not fail")
	}
	missingMetric := &Policy{Rules: []Rule{{Metric: "metrics.missing", Op: ">=", Value: &value, Level: "error"}}}
	if _, err := EvaluateSummary(missingMetric, summaryFixture()); err == nil {
		t.Fatal("missing metric did not fail")
	}
}

func TestEvaluateSummaryScorerWeightedTotal(t *testing.T) {
	cellA := core.Cell{Agent: "a", Benchmark: "b"}
	cellB := core.Cell{Agent: "b", Benchmark: "b"}
	run := &core.Run{ID: "r", Cells: []core.Cell{cellA, cellB}, Trials: 1, Metrics: []string{"scorer.quality"}}
	results := []core.Result{
		{ID: "a1", CaseID: "a1", Cell: cellA, Trial: 1, Status: core.StatusPassed, Scores: []core.Score{{GraderID: "quality", Value: 0.5, Status: "scored"}}},
		{ID: "a2", CaseID: "a2", Cell: cellA, Trial: 1, Status: core.StatusPassed, Scores: []core.Score{{GraderID: "quality", Value: 1.0, Status: "scored"}}},
		{ID: "b1", CaseID: "b1", Cell: cellB, Trial: 1, Status: core.StatusPassed, Scores: []core.Score{{GraderID: "quality", Value: 1.0, Status: "scored"}}},
	}
	summary := report.Build(run, results)
	for _, tc := range []struct {
		value float64
		pass  bool
	}{{0.84, false}, {0.83, true}, {14, false}} {
		value := tc.value
		p := &Policy{Rules: []Rule{{Metric: "scorer.quality", Op: ">=", Value: &value, Level: "error"}}}
		result, err := EvaluateSummary(p, summary)
		if err != nil || result.Passed != tc.pass {
			t.Fatalf("threshold %v result=%+v err=%v", value, result, err)
		}
	}
}

func TestPolicyWarningsAndPassAtK(t *testing.T) {
	p, err := LoadPolicy(writePolicy(t, "version: 1\nrules:\n  - metric: pass_rate\n    op: \">=\"\n    value: 0.95\n    level: warning\n"))
	if err != nil {
		t.Fatal(err)
	}
	result, _ := Evaluate(p, report.Totals{PassRate: 0.9})
	if result.Conclusion != "neutral" || result.Passed {
		t.Fatalf("result = %+v", result)
	}
	value := 0.8
	passAtK := &Policy{Rules: []Rule{
		{Metric: "pass@k", Op: ">=", Value: &value, Level: "error"},
		{Metric: "pass_hat_k", Op: ">=", Value: &value, Level: "error"},
	}}
	result, _ = EvaluateSummary(passAtK, summaryFixture())
	if result.Passed || len(result.Violations) != 1 || result.Violations[0].Rule.Metric != "pass_hat_k" {
		t.Fatalf("result = %+v", result)
	}
}

func comparisonSummary() *report.Summary {
	return &report.Summary{Comparisons: []report.Comparison{
		{Skill: "pdf", Candidate: "agent=a model=m skill=pdf", Baseline: "agent=a model=m", DeltaPassRate: 0.25, DeltaMeanScore: 0.18, DeltaCostUSD: 0.02, DeltaLatencyMS: 30},
		{Skill: "doc", Candidate: "agent=a model=m skill=doc", Baseline: "agent=a model=m", DeltaPassRate: -0.1, DeltaMeanScore: -0.05, DeltaCostUSD: 0.01, DeltaLatencyMS: 10},
	}}
}

func TestComparisonPolicyRelativeGate(t *testing.T) {
	p, err := LoadPolicy(writePolicy(t, `
version: 1
comparisons:
  skill: pdf
  min_delta_pass_rate: 0.2
  min_delta_mean_score: "15%"
  max_delta_cost_usd: 0.05
  max_delta_latency_ms: 50
rules:
  - metric: errors
    op: "=="
    value: 0
`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Comparisons == nil || *p.Comparisons.MinDeltaPassRate != 0.2 || *p.Comparisons.MinDeltaMeanScore != 0.15 {
		t.Fatalf("comparisons policy = %+v", p.Comparisons)
	}
	result, err := EvaluateSummary(p, comparisonSummary())
	if err != nil || !result.Passed || result.Conclusion != "success" {
		t.Fatalf("result = %+v err=%v", result, err)
	}

	fail, err := LoadPolicy(writePolicy(t, `
version: 1
comparisons:
  skill: doc
  min_delta_pass_rate: 0.05
`))
	if err != nil {
		t.Fatal(err)
	}
	result, err = EvaluateSummary(fail, comparisonSummary())
	if err != nil || result.Passed || len(result.Violations) != 1 {
		t.Fatalf("result = %+v err=%v", result, err)
	}
	v := result.Violations[0]
	if v.Rule.Metric != "delta_pass_rate" || v.Actual != -0.1 {
		t.Fatalf("violation = %+v", v)
	}
	if msg := v.Message(); !strings.Contains(msg, "-10.0%") || !strings.Contains(msg, "+5.0%") {
		t.Fatalf("message = %q", msg)
	}
}

func TestComparisonOnlyPolicyAndDeltaMetricRules(t *testing.T) {
	comparisonsOnly, err := LoadPolicy(writePolicy(t, `
version: 1
comparisons:
  min_delta_pass_rate: "5%"
`))
	if err != nil {
		t.Fatal(err)
	}
	if result, err := EvaluateSummary(comparisonsOnly, comparisonSummary()); err != nil || result.Passed {
		t.Fatalf("worst comparison should enforce the gate conservatively: result=%+v err=%v", result, err)
	}
	withPDF := comparisonSummary()
	withPDF.Comparisons = withPDF.Comparisons[:1]
	if result, err := EvaluateSummary(comparisonsOnly, withPDF); err != nil || !result.Passed {
		t.Fatalf("result=%+v err=%v", result, err)
	}

	rules, err := LoadPolicy(writePolicy(t, `
version: 1
rules:
  - metric: delta_pass_rate
    skill: pdf
    op: ">="
    value: 0.05
  - metric: delta_cost_usd
    op: "<="
    value: 0.05
  - metric: delta_latency_ms
    op: "<="
    value: 25
`))
	if err != nil {
		t.Fatal(err)
	}
	result, err := EvaluateSummary(rules, comparisonSummary())
	if err != nil || result.Passed || len(result.Violations) != 1 || result.Violations[0].Rule.Metric != "delta_latency_ms" || result.Violations[0].Actual != 30 {
		t.Fatalf("result = %+v err=%v", result, err)
	}
	missingSkill := comparisonSummary()
	missingSkill.Comparisons[0].Skill = "other"
	if _, err := EvaluateSummary(rules, missingSkill); err == nil {
		t.Fatal("expected missing comparison to fail resolution")
	}
}

func TestComparisonPolicyValidation(t *testing.T) {
	cases := []string{
		"version: 1\ncomparisons:\n  bogus: 1\nrules:\n  - metric: errors\n    op: \"==\"\n    value: 0\n",
		"version: 1\ncomparisons:\n  min_delta_pass_rate: 2\nrules:\n  - metric: errors\n    op: \"==\"\n    value: 0\n",
		"version: 1\ncomparisons:\n  skill: pdf\n",
		"version: 1\nrules:\n  - metric: delta_pass_rate\n    op: \">=\"\n    value: 1.5\n",
		"version: 1\nrules:\n  - metric: delta_pass_rate\n    op: \"nope\"\n    value: 0.1\n",
	}
	for _, body := range cases {
		if _, err := LoadPolicy(writePolicy(t, body)); err == nil {
			t.Fatalf("policy unexpectedly valid: %q", body)
		}
	}
}
