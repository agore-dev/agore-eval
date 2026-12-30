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
check_name: quality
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
	if p.CheckName != "quality" || len(p.Rules) != 3 || *p.Rules[2].Value != 0.85 {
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

func TestPolicyRelativeDeltaRules(t *testing.T) {
	p, err := LoadPolicy(writePolicy(t, `
version: 1
check_name: quality-gate
rules:
  - metric: errors
    op: "=="
    value: 0
  - metric: delta_pass_rate
    skill: pdf
    op: ">="
    value: "5%"
  - metric: delta_mean_score
    skill: pdf
    op: ">="
    value: "15%"
  - metric: delta_cost_usd
    op: "<="
    value: "$0.03"
  - metric: delta_latency_ms
    op: "<="
    value: 50
`))
	if err != nil {
		t.Fatal(err)
	}
	if p.CheckName != "quality-gate" || len(p.Rules) != 5 {
		t.Fatalf("policy = %+v", p)
	}
	if *p.Rules[1].Value != 0.05 || *p.Rules[2].Value != 0.15 || *p.Rules[3].Value != 0.03 {
		t.Fatalf("parsed thresholds = %+v %+v %+v", p.Rules[1].Value, p.Rules[2].Value, p.Rules[3].Value)
	}
	result, err := EvaluateSummary(p, comparisonSummary())
	if err != nil || !result.Passed || result.Conclusion != "success" {
		t.Fatalf("result = %+v err=%v", result, err)
	}

	fail, err := LoadPolicy(writePolicy(t, `
version: 1
rules:
  - metric: delta_pass_rate
    skill: doc
    op: ">="
    value: "5%"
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
	if fail.CheckName != DefaultCheckName {
		t.Fatalf("default check name = %q, want %q", fail.CheckName, DefaultCheckName)
	}
}

func TestPolicyRuleThresholdFormats(t *testing.T) {
	cases := []struct {
		raw  string
		want float64
	}{
		{"0.9", 0.9},
		{"\"90%\"", 0.9},
		{"\"-5%\"", -0.05},
		{"$0.05", 0.05},
		{"\"$0.05\"", 0.05},
		{"-$0.02", -0.02},
		{"\"-0.02\"", -0.02},
	}
	for _, tc := range cases {
		p, err := LoadPolicy(writePolicy(t, "version: 1\nrules:\n  - metric: latency_ms\n    op: \"<=\"\n    value: "+tc.raw+"\n"))
		if err != nil {
			t.Fatalf("threshold %s: %v", tc.raw, err)
		}
		if got := *p.Rules[0].Value; got != tc.want {
			t.Fatalf("threshold %s = %v, want %v", tc.raw, got, tc.want)
		}
	}
	for _, raw := range []string{`"$5%"`, `"abc"`, `""`} {
		if _, err := LoadPolicy(writePolicy(t, "version: 1\nrules:\n  - metric: latency_ms\n    op: \"<=\"\n    value: "+raw+"\n")); err == nil {
			t.Fatalf("threshold %s unexpectedly valid", raw)
		}
	}
}

func TestPolicyMetricNormalization(t *testing.T) {
	p, err := LoadPolicy(writePolicy(t, `
version: 1
rules:
  - metric: total.pass_rate
    op: ">="
    value: 0.7
  - metric: metrics.mean_score
    op: ">="
    value: 0.7
  - metric: comparison.delta_pass_rate
    skill: pdf
    op: ">="
    value: 0.25
`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Rules[0].Metric != "pass_rate" || p.Rules[1].Metric != "mean_score" || p.Rules[2].Metric != "delta_pass_rate" {
		t.Fatalf("normalized metrics = %+v", p.Rules)
	}
	if result, err := EvaluateSummary(p, func() *report.Summary {
		s := summaryFixture()
		s.Comparisons = comparisonSummary().Comparisons
		return s
	}()); err != nil || !result.Passed {
		t.Fatalf("result = %+v err=%v", result, err)
	}
}

func TestPolicyRemovedSyntaxAndValidation(t *testing.T) {
	cases := []string{
		"version: 1\ncomparisons:\n  min_delta_pass_rate: 0.05\nrules:\n  - metric: errors\n    op: \"==\"\n    value: 0\n",
		"version: 1\ncheck:\n  name: old\nrules:\n  - metric: errors\n    op: \"==\"\n    value: 0\n",
		"version: 1\nrules:\n  - metric: delta_pass_rate\n    op: \">=\"\n    value: 1.5\n",
		"version: 1\nrules:\n  - metric: delta_pass_rate\n    op: \"nope\"\n    value: 0.1\n",
		"version: 1\nrules:\n  - metric: pass_rate\n    op: \">=\"\n    value: 1.5\n",
	}
	for _, body := range cases {
		if _, err := LoadPolicy(writePolicy(t, body)); err == nil {
			t.Fatalf("policy unexpectedly valid: %q", body)
		}
	}
}
