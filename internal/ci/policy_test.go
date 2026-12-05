package ci

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
