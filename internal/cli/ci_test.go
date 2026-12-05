package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/store"
)

func TestCIGateAndCommentLocal(t *testing.T) {
	clearCIContext(t)
	runsDir := t.TempDir()
	st := store.New(runsDir)
	run := &core.Run{
		ID:         "run_ci",
		Evaluation: "demo",
		StartedAt:  time.Now().UTC(),
		Cells:      []core.Cell{{Agent: "a", Benchmark: "b"}},
		Trials:     1,
	}
	if err := st.Create(run); err != nil {
		t.Fatal(err)
	}
	result := core.Result{
		ID: "r1", RunID: run.ID, CaseID: "case-1", Cell: run.Cells[0], Trial: 1,
		Status: core.StatusError, Error: "boom",
		Scores: []core.Score{{GraderID: "exact", Value: 0, Label: "fail", Status: "scored", Rationale: "mismatch"}},
	}
	if err := st.Append(run, &result); err != nil {
		t.Fatal(err)
	}
	policy := filepath.Join(t.TempDir(), "gate.yaml")
	if err := os.WriteFile(policy, []byte(`
version: 1
rules:
  - metric: errors
    op: "=="
    value: 0
`), 0o644); err != nil {
		t.Fatal(err)
	}

	gate := newCIGateCmd()
	var out bytes.Buffer
	gate.SetOut(&out)
	gate.SetArgs([]string{"--runs-dir", runsDir, "--policy", policy})
	err := gate.Execute()
	if err == nil {
		t.Fatal("gate should fail on errors")
	}
	if exit, ok := err.(*ExitError); !ok || exit.Code != 1 {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "errors") {
		t.Fatalf("gate output = %q", out.String())
	}

	comment := newCICommentCmd()
	out.Reset()
	comment.SetOut(&out)
	comment.SetArgs([]string{"--runs-dir", runsDir})
	if err := comment.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "<!-- agore-eval-report:v1 -->") || !strings.Contains(out.String(), "case-1") {
		t.Fatalf("comment = %q", out.String())
	}
}

// clearCIContext removes provider variables so the test always runs in local
// mode, even when the suite itself runs inside a CI.
func clearCIContext(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GITHUB_ACTIONS", "GITHUB_EVENT_PATH", "GITHUB_REPOSITORY", "GITHUB_SHA",
		"GITHUB_API_URL", "GITHUB_SERVER_URL", "GITHUB_RUN_ID", "GITHUB_WORKSPACE",
		"GITHUB_TOKEN", "GH_TOKEN", "AGORE_EVAL_CI_REPO", "AGORE_EVAL_CI_SHA",
		"AGORE_EVAL_CI_PR", "AGORE_EVAL_CI_RUN_URL", "AGORE_EVAL_CI_TOKEN",
		"GITLAB_CI", "CI_PROJECT_PATH", "CI_COMMIT_SHA", "CI_MERGE_REQUEST_IID",
		"JENKINS_URL", "BUILD_TAG", "CIRCLECI", "BUILDKITE", "TF_BUILD", "TRAVIS", "CI",
	} {
		t.Setenv(key, "")
	}
}

func TestCIGateAutoDetectsGitHub(t *testing.T) {
	clearCIContext(t)
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_REPOSITORY", "o/r")
	t.Setenv("GITHUB_SHA", "abc123")
	t.Setenv("GITHUB_TOKEN", "token")

	var created, updated bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/commits/abc123/pulls":
			_, _ = w.Write([]byte(`[]`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/check-runs":
			created = true
			_, _ = w.Write([]byte(`{"id":31,"html_url":"https://example/check/31"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/o/r/check-runs/31":
			updated = true
			_, _ = w.Write([]byte(`{"id":31,"html_url":"https://example/check/31"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("GITHUB_API_URL", srv.URL)

	runsDir := t.TempDir()
	st := store.New(runsDir)
	run := &core.Run{
		ID: "run_gh", Evaluation: "demo", StartedAt: time.Now().UTC(),
		Cells: []core.Cell{{Agent: "a", Benchmark: "b"}}, Trials: 1,
	}
	if err := st.Create(run); err != nil {
		t.Fatal(err)
	}
	if err := st.Append(run, &core.Result{
		ID: "r1", RunID: run.ID, CaseID: "case-1", Cell: run.Cells[0], Trial: 1,
		Status: core.StatusPassed,
	}); err != nil {
		t.Fatal(err)
	}
	policy := filepath.Join(t.TempDir(), "gate.yaml")
	if err := os.WriteFile(policy, []byte("version: 1\nrules:\n  - metric: errors\n    op: \"==\"\n    value: 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	gate := newCIGateCmd()
	var out bytes.Buffer
	gate.SetOut(&out)
	gate.SetArgs([]string{"--runs-dir", runsDir, "--policy", policy})
	if err := gate.Execute(); err != nil {
		t.Fatal(err)
	}
	if !created || !updated {
		t.Fatalf("check run created=%v updated=%v", created, updated)
	}
	if !strings.Contains(out.String(), "check: https://example/check/31") {
		t.Fatalf("output = %q", out.String())
	}
}
