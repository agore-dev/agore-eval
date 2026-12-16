package ci

import (
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
)

func TestRenderCommentReusesReportSummary(t *testing.T) {
	now := time.Now().UTC()
	run := &core.Run{ID: "run_1", Evaluation: "demo", StartedAt: now, FinishedAt: &now, Trials: 1, Cells: []core.Cell{{Agent: "a", Benchmark: "b"}}}
	results := []core.Result{
		{ID: "1", CaseID: "case|1", Cell: run.Cells[0], Trial: 1, Status: core.StatusPassed, Scores: []core.Score{{GraderID: "exact", Value: 1, Label: "pass", Status: "scored"}}},
		{ID: "2", CaseID: "case-2", Cell: run.Cells[0], Trial: 1, Status: core.StatusFailed, Scores: []core.Score{{GraderID: "exact", Value: 0, Label: "fail", Status: "scored", Rationale: "answer mismatch"}}},
	}
	body := RenderComment(run, report.Build(run, results), results, CommentOptions{RunURL: "https://example/run", ReportURL: "https://example/report"})
	for _, want := range []string{"<!-- agore-eval-report:v1 -->", "## Agore Eval", "pass_rate", "50.0", "case-2", "answer mismatch", "[Run details](https://example/run)", "[Full report](https://example/report)"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "case|1") {
		t.Fatalf("pipe in case id was not escaped:\n%s", body)
	}
}

func TestGateRenderingNoAnnotations(t *testing.T) {
	value := 0.9
	p := &Policy{Check: CheckConfig{Name: "gate"}, Rules: []Rule{{Metric: "pass_rate", Op: ">=", Value: &value, Level: "error"}}}
	r := &GateResult{Passed: false, Conclusion: "failure", Violations: []Violation{{Rule: p.Rules[0], Actual: 0.8}}}
	if text := GateText(p, r); !strings.Contains(text, "pass_rate") || !strings.Contains(text, "80.0%") {
		t.Fatalf("text = %q", text)
	}
	out := CheckOutputFor(p, r, "gate.yaml")
	if len(out.Annotations) != 0 {
		t.Fatalf("annotations should be empty: %+v", out.Annotations)
	}
	b, err := GateJSON(ProviderGitHub, r, 11, "https://example/check")
	if err != nil || !strings.Contains(string(b), `"provider": "github"`) || !strings.Contains(string(b), `"check_run_id": 11`) {
		t.Fatalf("json = %s err=%v", b, err)
	}
}
