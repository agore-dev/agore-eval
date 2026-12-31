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
	"github.com/agore-dev/agore-eval/internal/ui"
)

func runRootCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	ui.Init(true)
	cmd := NewRootCmd()
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), errOut.String(), err
}

func TestRunCommandAndRemovedEval(t *testing.T) {
	root := NewRootCmd()
	runCmd, _, err := root.Find([]string{"run"})
	if err != nil {
		t.Fatal(err)
	}
	if runCmd.Name() != "run" || len(runCmd.Commands()) != 0 {
		t.Fatalf("run subcommands = %+v, want none", runCmd.Commands())
	}
	if _, _, err := runRootCLI(t, "run", "ci", "trigger"); err == nil {
		t.Fatal("agore-eval run ci still accepted")
	}
	if _, _, err := runRootCLI(t, "eval", "eval.yaml"); err == nil {
		t.Fatal("removed eval command still accepted")
	}
}

func TestCIPersistentFlagsAndTokenEnv(t *testing.T) {
	clearCIContext(t)
	ciCmd := newCICmd()
	for _, name := range []string{"repo", "sha", "event-path", "token-env", "api-url", "details-url"} {
		if ciCmd.PersistentFlags().Lookup(name) == nil {
			t.Fatalf("ci missing persistent flag --%s", name)
		}
	}
	for _, name := range []string{"gate", "comment", "trigger", "check"} {
		sub, _, err := ciCmd.Find([]string{name})
		if err != nil {
			t.Fatal(err)
		}
		for _, flag := range []string{"runs-dir", "event", "run-url", "api-base", "token", "max-failures", "summary", "json"} {
			if sub.Flags().Lookup(flag) != nil || sub.PersistentFlags().Lookup(flag) != nil {
				t.Fatalf("ci %s still exposes removed flag --%s", name, flag)
			}
		}
	}

	var auths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auths = append(auths, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":1,"html_url":"https://example/check/1"}`))
	}))
	defer srv.Close()
	t.Setenv("CUSTOM_CI_TOKEN", "custom-secret")
	t.Setenv("GITHUB_TOKEN", "wrong-token")
	if _, _, err := runRootCLI(t, "ci", "check", "--repo", "o/r", "--sha", "abc",
		"--api-url", srv.URL, "--token-env", "CUSTOM_CI_TOKEN",
		"--status", "completed", "--conclusion", "success"); err != nil {
		t.Fatalf("custom token-env: %v", err)
	}
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "gh-fallback")
	if _, _, err := runRootCLI(t, "ci", "check", "--repo", "o/r", "--sha", "abc",
		"--api-url", srv.URL, "--status", "completed", "--conclusion", "success"); err != nil {
		t.Fatalf("gh fallback: %v", err)
	}
	if len(auths) != 2 || auths[0] != "Bearer custom-secret" || auths[1] != "Bearer gh-fallback" {
		t.Fatalf("authorization headers = %+v", auths)
	}
}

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
check:
  name: local-gate
rules:
  - metric: errors
    op: "=="
    value: 0
`), 0o644); err != nil {
		t.Fatal(err)
	}

	out, _, err := runRootCLI(t, "--out", runsDir, "ci", "gate", "--policy", policy)
	if err == nil {
		t.Fatal("gate should fail on errors")
	}
	if exit, ok := err.(*ExitError); !ok || exit.Code != 1 {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out, "errors") {
		t.Fatalf("gate output = %q", out)
	}

	out, _, err = runRootCLI(t, "--out", runsDir, "ci", "comment")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<!-- agore-eval-report:v1 -->") || !strings.Contains(out, "case-1") {
		t.Fatalf("comment = %q", out)
	}
}

// clearCIContext removes provider variables so the test always runs in local
// mode, even when the suite itself runs inside a CI.
func clearCIContext(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GITHUB_ACTIONS", "GITHUB_EVENT_PATH", "GITHUB_REPOSITORY", "GITHUB_SHA",
		"GITHUB_API_URL", "GITHUB_SERVER_URL", "GITHUB_RUN_ID", "GITHUB_WORKSPACE",
		"GITHUB_TOKEN", "GH_TOKEN", "CUSTOM_CI_TOKEN",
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

	var created, updated, resolvedPR bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/commits/abc123/pulls":
			resolvedPR = true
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
	if err := os.WriteFile(policy, []byte("rules:\n  - metric: errors\n    op: \"==\"\n    value: 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, _, err := runRootCLI(t, "--out", runsDir, "ci", "gate", "--policy", policy)
	if err != nil {
		t.Fatal(err)
	}
	if !created || !updated {
		t.Fatalf("check run created=%v updated=%v", created, updated)
	}
	if resolvedPR {
		t.Fatal("ci gate must not resolve pull requests over the network")
	}
	if !strings.Contains(out, "check: https://example/check/31") {
		t.Fatalf("output = %q", out)
	}
}
