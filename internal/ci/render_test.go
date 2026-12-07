package ci

import (
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
)

func TestRenderComment(t *testing.T) {
	now := time.Now().UTC()
	run := &core.Run{
		ID: "run_1", Evaluation: "demo", StartedAt: now, FinishedAt: &now,
		Trials: 1, Cells: []core.Cell{{Agent: "a", Benchmark: "b"}},
	}
	results := []core.Result{
		{ID: "1", RunID: run.ID, CaseID: "case|1", Cell: run.Cells[0], Trial: 1, Status: core.StatusPassed,
			Usage: core.Usage{CostUSD: 0.01, LatencyMS: 10}, Scores: []core.Score{{GraderID: "exact", Value: 1, Label: "pass", Status: "scored"}}},
		{ID: "2", RunID: run.ID, CaseID: "case-2", Cell: run.Cells[0], Trial: 1, Status: core.StatusFailed,
			Usage: core.Usage{CostUSD: 0.02, LatencyMS: 20}, Scores: []core.Score{{GraderID: "exact", Value: 0, Label: "fail", Status: "scored", Rationale: "answer mismatch"}}},
	}
	summary := report.Build(run, results)
	body := RenderComment(run, summary, results, CommentOptions{
		RunURL: "https://example/run", ReportURL: "https://example/report",
	})
	for _, want := range []string{
		"<!-- agore-eval-report:v1 -->",
		"## Agore Eval",
		"pass_rate",
		"50.0",
		"case-2",
		"answer mismatch",
		"[Run details](https://example/run)",
		"[Full report](https://example/report)",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "case|1") {
		t.Fatalf("pipe in case id was not escaped:\n%s", body)
	}
}

func TestRenderCommentCustomScorerMetric(t *testing.T) {
	now := time.Now().UTC()
	run := &core.Run{
		ID: "run_1", Evaluation: "demo", StartedAt: now, FinishedAt: &now,
		Trials: 1, Cells: []core.Cell{{Agent: "a", Benchmark: "b"}},
		Metrics: []string{"scorer.unit_test"},
	}
	results := []core.Result{
		{ID: "1", RunID: run.ID, CaseID: "case-1", Cell: run.Cells[0], Trial: 1, Status: core.StatusPassed,
			Scores: []core.Score{{GraderID: "unit_test", Value: 0.75, Label: "pass", Status: "scored"}}},
	}
	body := RenderComment(run, report.Build(run, results), results, CommentOptions{})
	if !strings.Contains(body, "scorer.unit_test 75.0") {
		t.Fatalf("comment missing custom scorer metric:\n%s", body)
	}
}

func TestGateRendering(t *testing.T) {
	p := &Policy{Check: CheckConfig{Name: "gate"}, Rules: []Rule{{
		Metric: "pass_rate", Op: ">=", Value: floatPtr(0.9), Level: "error", Line: 4,
	}}}
	r := &GateResult{Passed: false, Conclusion: "failure", Violations: []Violation{{
		Rule: p.Rules[0], Actual: 0.8,
	}}}
	text := GateText(p, r)
	if !strings.Contains(text, "pass_rate") || !strings.Contains(text, "80.0%") {
		t.Fatalf("text = %q", text)
	}
	out := CheckOutputFor(p, r, "gate.yaml")
	if len(out.Annotations) != 1 || out.Annotations[0].StartLine != 4 || out.Annotations[0].Level != "failure" {
		t.Fatalf("output = %+v", out)
	}
	b, err := GateJSON(ProviderGitHub, r, 11, "https://example/check")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"provider": "github"`) || !strings.Contains(string(b), `"check_run_id": 11`) || !strings.Contains(string(b), `"metric": "pass_rate"`) {
		t.Fatalf("json = %s", b)
	}
}

func floatPtr(v float64) *float64 { return &v }
