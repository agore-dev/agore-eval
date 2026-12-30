package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/ci"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/store"
)

func clearTriggerEnv(t *testing.T) {
	t.Helper()
	clearCIContext(t)
	for _, key := range []string{
		"GITHUB_EVENT_NAME", "GITHUB_REF_NAME", "GITHUB_OUTPUT", "GITHUB_STEP_SUMMARY",
	} {
		t.Setenv(key, "")
	}
}

func writeEvent(t *testing.T, payload any) string {
	t.Helper()
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runTriggerCmd(t *testing.T, args ...string) (ci.TriggerResult, string, string, error) {
	t.Helper()
	full := append([]string{"ci", "trigger"}, args...)
	full = append(full, "--format", "json")
	out, errOut, err := runRootCLI(t, full...)
	var result ci.TriggerResult
	if out != "" {
		if uerr := json.Unmarshal([]byte(out), &result); uerr != nil {
			t.Fatalf("parse trigger json: %v\n%s", uerr, out)
		}
	}
	return result, out, errOut, err
}

func TestCITriggerAuthorizedCommentAndReaction(t *testing.T) {
	clearTriggerEnv(t)
	t.Setenv("GITHUB_TOKEN", "secret")
	var reacted bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Fatalf("authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/issues/comments/55/reactions":
			reacted = true
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["content"] != "eyes" {
				t.Fatalf("reaction body = %+v", body)
			}
			_, _ = w.Write([]byte(`{"content":"eyes"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/42":
			_, _ = w.Write([]byte(`{"number":42,"state":"open","head":{"sha":"headsha","ref":"feature/x"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	event := writeEvent(t, map[string]any{
		"action":     "created",
		"repository": map[string]any{"full_name": "o/r"},
		"issue":      map[string]any{"number": 42, "pull_request": map[string]any{"url": "https://api.github.com/repos/o/r/pulls/42"}},
		"comment": map[string]any{
			"id": 55, "body": "looks good\n/eval", "author_association": "member",
			"user": map[string]any{"login": "maintainer"},
		},
	})
	outputPath := filepath.Join(t.TempDir(), "github-output.txt")
	t.Setenv("GITHUB_OUTPUT", outputPath)
	result, _, _, err := runTriggerCmd(t,
		"--event-name", "issue_comment", "--event-path", event,
		"--repo", "o/r", "--api-url", srv.URL,
		"--github-output")
	if err != nil {
		t.Fatal(err)
	}
	if !reacted || !result.ShouldRun || result.TriggerSource != "comment" || result.PRNumber != 42 ||
		result.HeadSHA != "headsha" || result.HeadRef != "feature/x" || result.Args != "" || result.Actor != "maintainer" {
		t.Fatalf("result = %+v reacted=%v", result, reacted)
	}
	output, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"should_run=true", "trigger_source=comment", "pr_number=42", "head_sha=headsha", "head_ref=feature/x", "args=", "actor=maintainer", "reason="} {
		if !strings.Contains(string(output), want) {
			t.Fatalf("github output missing %q:\n%s", want, output)
		}
	}
}

func TestCITriggerCommandArgsAndSafetyGuards(t *testing.T) {
	clearTriggerEnv(t)
	t.Setenv("GITHUB_TOKEN", "secret")
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		_, _ = w.Write([]byte(`{"number":42,"state":"open","head":{"sha":"headsha","ref":"feature/x"}}`))
	}))
	defer srv.Close()

	t.Run("command args", func(t *testing.T) {
		event := writeEvent(t, map[string]any{
			"action": "created", "issue": map[string]any{"number": 42, "pull_request": map[string]any{}},
			"comment": map[string]any{"id": 1, "body": "/eval clean-code", "author_association": "OWNER"},
		})
		result, _, _, err := runTriggerCmd(t, "--event-name", "issue_comment", "--event-path", event,
			"--repo", "o/r", "--api-url", srv.URL)
		if err != nil || !result.ShouldRun || result.Args != "clean-code" {
			t.Fatalf("result = %+v err=%v", result, err)
		}
	})

	t.Run("quoted and fenced commands are ignored", func(t *testing.T) {
		body := "> /eval\n```bash\n/eval clean-code\n```\nplease run later"
		event := writeEvent(t, map[string]any{
			"action": "created", "issue": map[string]any{"number": 42, "pull_request": map[string]any{}},
			"comment": map[string]any{"id": 1, "body": body, "author_association": "OWNER"},
		})
		result, _, _, err := runTriggerCmd(t, "--event-name", "issue_comment", "--event-path", event,
			"--repo", "o/r", "--api-url", srv.URL)
		if err != nil || result.ShouldRun || !strings.Contains(result.Reason, "does not contain") {
			t.Fatalf("result = %+v err=%v", result, err)
		}
	})

	t.Run("contributor is rejected without API calls", func(t *testing.T) {
		before := atomic.LoadInt32(&hits)
		event := writeEvent(t, map[string]any{
			"action": "created", "issue": map[string]any{"number": 42, "pull_request": map[string]any{}},
			"comment": map[string]any{"id": 1, "body": "/eval", "author_association": "CONTRIBUTOR"},
		})
		result, _, _, err := runTriggerCmd(t, "--event-name", "issue_comment", "--event-path", event,
			"--repo", "o/r", "--api-url", srv.URL)
		if err != nil || result.ShouldRun || !strings.Contains(result.Reason, "CONTRIBUTOR") {
			t.Fatalf("result = %+v err=%v", result, err)
		}
		if atomic.LoadInt32(&hits) != before {
			t.Fatalf("unauthorized trigger must not call GitHub")
		}
	})

	t.Run("non pull request issue is ignored", func(t *testing.T) {
		event := writeEvent(t, map[string]any{
			"action": "created", "issue": map[string]any{"number": 42},
			"comment": map[string]any{"id": 1, "body": "/eval", "author_association": "OWNER"},
		})
		result, _, _, err := runTriggerCmd(t, "--event-name", "issue_comment", "--event-path", event,
			"--repo", "o/r", "--api-url", srv.URL)
		if err != nil || result.ShouldRun || !strings.Contains(result.Reason, "not on a pull request") {
			t.Fatalf("result = %+v err=%v", result, err)
		}
	})

	t.Run("edited comment is ignored", func(t *testing.T) {
		event := writeEvent(t, map[string]any{
			"action": "edited", "issue": map[string]any{"number": 42, "pull_request": map[string]any{}},
			"comment": map[string]any{"id": 1, "body": "/eval", "author_association": "OWNER"},
		})
		result, _, _, err := runTriggerCmd(t, "--event-name", "issue_comment", "--event-path", event,
			"--repo", "o/r", "--api-url", srv.URL)
		if err != nil || result.ShouldRun || !strings.Contains(result.Reason, "created") {
			t.Fatalf("result = %+v err=%v", result, err)
		}
	})
}

func TestCITriggerClosedPRAndReactionFailure(t *testing.T) {
	clearTriggerEnv(t)
	t.Setenv("GITHUB_TOKEN", "secret")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/reactions"):
			http.Error(w, "reaction unavailable", http.StatusInternalServerError)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/42":
			_, _ = w.Write([]byte(`{"number":42,"state":"open","head":{"sha":"headsha","ref":"feature/x"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/pulls/43":
			_, _ = w.Write([]byte(`{"number":43,"state":"closed","head":{"sha":"old","ref":"old-ref"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	open := writeEvent(t, map[string]any{
		"action": "created", "issue": map[string]any{"number": 42, "pull_request": map[string]any{}},
		"comment": map[string]any{"id": 8, "body": "/eval", "author_association": "OWNER", "user": map[string]any{"login": "m"}},
	})
	result, _, errOut, err := runTriggerCmd(t, "--event-name", "issue_comment", "--event-path", open,
		"--repo", "o/r", "--api-url", srv.URL)
	if err != nil || !result.ShouldRun || !strings.Contains(errOut, "reaction") {
		t.Fatalf("result = %+v err=%v stderr=%q", result, err, errOut)
	}

	closed := writeEvent(t, map[string]any{
		"action": "created", "issue": map[string]any{"number": 43, "pull_request": map[string]any{}},
		"comment": map[string]any{"id": 9, "body": "/eval", "author_association": "OWNER"},
	})
	result, _, _, err = runTriggerCmd(t, "--event-name", "issue_comment", "--event-path", closed,
		"--repo", "o/r", "--api-url", srv.URL, "--react", "")
	if err != nil || result.ShouldRun || !strings.Contains(result.Reason, "closed") {
		t.Fatalf("closed result = %+v err=%v", result, err)
	}
}

func TestCITriggerLabelAndDispatch(t *testing.T) {
	clearTriggerEnv(t)
	t.Run("label", func(t *testing.T) {
		event := writeEvent(t, map[string]any{
			"action": "labeled", "label": map[string]any{"name": "run-eval"},
			"sender":       map[string]any{"login": "maint"},
			"pull_request": map[string]any{"number": 9, "state": "open", "head": map[string]any{"sha": "abc", "ref": "pr-branch"}},
		})
		result, _, _, err := runTriggerCmd(t, "--event-name", "pull_request", "--event-path", event)
		if err != nil || !result.ShouldRun || result.TriggerSource != "label" || result.PRNumber != 9 ||
			result.HeadSHA != "abc" || result.HeadRef != "pr-branch" || result.Actor != "maint" {
			t.Fatalf("result = %+v err=%v", result, err)
		}
		other := writeEvent(t, map[string]any{
			"action": "labeled", "label": map[string]any{"name": "other"},
			"pull_request": map[string]any{"number": 9, "state": "open", "head": map[string]any{"sha": "abc", "ref": "pr-branch"}},
		})
		result, _, _, err = runTriggerCmd(t, "--event-name", "pull_request_target", "--event-path", other)
		if err != nil || result.ShouldRun || !strings.Contains(result.Reason, "does not match") {
			t.Fatalf("other label = %+v err=%v", result, err)
		}
	})

	t.Run("workflow_dispatch", func(t *testing.T) {
		t.Setenv("GITHUB_SHA", "dispatchsha")
		t.Setenv("GITHUB_REF_NAME", "main")
		event := writeEvent(t, map[string]any{
			"sender": map[string]any{"login": "maint"},
			"inputs": map[string]any{"pr_number": "123", "args": "clean-code", "skill": "pdf", "targets": "math"},
		})
		result, _, _, err := runTriggerCmd(t, "--event-name", "workflow_dispatch", "--event-path", event)
		if err != nil || !result.ShouldRun || result.TriggerSource != "dispatch" || result.PRNumber != 123 ||
			result.Args != "clean-code pdf math" || result.HeadSHA != "dispatchsha" || result.HeadRef != "main" || result.Actor != "maint" {
			t.Fatalf("result = %+v err=%v", result, err)
		}
	})
}

func writeSummaryFixture(t *testing.T, description string) string {
	t.Helper()
	now := time.Now().UTC()
	run := &core.Run{
		ID: "run_check", Evaluation: "demo", Description: description, StartedAt: now, FinishedAt: &now, Trials: 1,
		Cells: []core.Cell{
			{Agent: "a", Model: "m", Skill: "", MCP: ""},
			{Agent: "a", Model: "m", Skill: "pdf", MCP: ""},
		},
	}
	results := []core.Result{
		{ID: "1", CaseID: "case-1", Cell: run.Cells[0], Trial: 1, Status: core.StatusPassed, Scores: []core.Score{{GraderID: "exact", Value: 1, Label: "pass", Status: "scored"}}},
		{ID: "2", CaseID: "case-2", Cell: run.Cells[0], Trial: 1, Status: core.StatusFailed, Scores: []core.Score{{GraderID: "exact", Value: 0, Label: "fail", Status: "scored"}}},
		{ID: "3", CaseID: "case-1", Cell: run.Cells[1], Trial: 1, Status: core.StatusPassed, Scores: []core.Score{{GraderID: "exact", Value: 1, Label: "pass", Status: "scored"}}},
		{ID: "4", CaseID: "case-2", Cell: run.Cells[1], Trial: 1, Status: core.StatusPassed, Scores: []core.Score{{GraderID: "exact", Value: 1, Label: "pass", Status: "scored"}}},
	}
	summary := report.Build(run, results)
	b, err := report.JSON(summary)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "summary.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	var lines strings.Builder
	for _, r := range results {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		lines.Write(line)
		lines.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(lines.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runCheckCmd(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	return runRootCLI(t, append([]string{"ci", "check"}, args...)...)
}

func TestCICheckInProgressAndCompletedPatch(t *testing.T) {
	clearTriggerEnv(t)
	t.Setenv("GITHUB_TOKEN", "secret")
	summaryPath := writeSummaryFixture(t, "")
	policy := filepath.Join(t.TempDir(), "gate.yaml")
	if err := os.WriteFile(policy, []byte("version: 1\nrules:\n  - metric: pass_rate\n    op: \">=\"\n    value: 0.9\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var createBody ci.CheckRequest
	var patchBody ci.CheckUpdate
	var patchPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Fatalf("authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/check-runs":
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, &createBody); err != nil {
				t.Fatalf("decode create: %v\n%s", err, b)
			}
			_, _ = w.Write([]byte(`{"id":77,"html_url":"https://example/check/77"}`))
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/repos/o/r/check-runs/"):
			patchPath = r.URL.Path
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, &patchBody); err != nil {
				t.Fatalf("decode patch: %v\n%s", err, b)
			}
			_, _ = w.Write([]byte(`{"id":88,"html_url":"https://example/check/88"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	outputPath := filepath.Join(t.TempDir(), "github-output.txt")
	t.Setenv("GITHUB_OUTPUT", outputPath)
	out, _, err := runCheckCmd(t,
		"--repo", "o/r", "--sha", "abc", "--api-url", srv.URL,
		"--status", "in_progress", "--check-name", "Agore Eval", "--title", "Running", "--message", "evaluating", "--github-output")
	if err != nil {
		t.Fatal(err)
	}
	if createBody.Status != "in_progress" || createBody.Output == nil || createBody.Output.Title != "Running" || createBody.Output.Summary != "evaluating" {
		t.Fatalf("create body = %+v", createBody)
	}
	if !strings.Contains(out, "https://example/check/77") {
		t.Fatalf("stdout = %q", out)
	}
	gotOutput, _ := os.ReadFile(outputPath)
	for _, want := range []string{"check_run_id=77", "check_run_url=https://example/check/77"} {
		if !strings.Contains(string(gotOutput), want) {
			t.Fatalf("github output missing %q: %s", want, gotOutput)
		}
	}

	out, _, err = runCheckCmd(t,
		"--repo", "o/r", "--sha", "abc", "--api-url", srv.URL,
		"--status", "completed", "--check-run-id", "88", summaryPath, "--policy", policy,
		"--github-output")
	if err != nil {
		t.Fatal(err)
	}
	if patchPath != "/repos/o/r/check-runs/88" || patchBody.Status != "completed" || patchBody.Conclusion != "failure" {
		t.Fatalf("patch path=%q body=%+v", patchPath, patchBody)
	}
	if patchBody.Output == nil || !strings.Contains(patchBody.Output.Summary, "## Skill Lift (vs Baseline)") ||
		!strings.Contains(patchBody.Output.Summary, "## Case Matrix") || !strings.Contains(patchBody.Output.Summary, "pass_rate") ||
		!strings.Contains(patchBody.Output.Title, "Pass 75.0%") {
		t.Fatalf("patch output = %+v", patchBody.Output)
	}
	gotOutput, _ = os.ReadFile(outputPath)
	if !strings.Contains(string(gotOutput), "conclusion=failure") || !strings.Contains(string(gotOutput), "check_run_url=https://example/check/88") {
		t.Fatalf("github output = %s", gotOutput)
	}
	if !strings.Contains(out, "https://example/check/88") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestCICheckPolicyPassAndCancelledFallback(t *testing.T) {
	clearTriggerEnv(t)
	t.Setenv("GITHUB_TOKEN", "secret")
	summaryPath := writeSummaryFixture(t, "")
	policy := filepath.Join(t.TempDir(), "gate.yaml")
	if err := os.WriteFile(policy, []byte("version: 1\nrules:\n  - metric: pass_rate\n    op: \">=\"\n    value: 0.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var conclusions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost || r.URL.Path != "/repos/o/r/check-runs" {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		var body ci.CheckRequest
		_ = json.Unmarshal(b, &body)
		conclusions = append(conclusions, body.Conclusion)
		_, _ = w.Write([]byte(`{"id":99,"html_url":"https://example/check/99"}`))
	}))
	defer srv.Close()

	if _, _, err := runCheckCmd(t, "--repo", "o/r", "--sha", "abc", "--api-url", srv.URL,
		summaryPath, "--policy", policy); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCheckCmd(t, "--repo", "o/r", "--sha", "abc", "--api-url", srv.URL,
		"--status", "completed", "--conclusion", "cancelled", "--title", "Cancelled by workflow", "--message", "Run cancelled"); err != nil {
		t.Fatal(err)
	}
	if len(conclusions) != 2 || conclusions[0] != "success" || conclusions[1] != "cancelled" {
		t.Fatalf("conclusions = %+v", conclusions)
	}
}

func TestCICheckTruncationAndDryRun(t *testing.T) {
	clearTriggerEnv(t)
	t.Setenv("GITHUB_TOKEN", "secret")
	bigSummaryPath := writeSummaryFixture(t, strings.Repeat("x", 80000))
	summaryPath := writeSummaryFixture(t, "")
	var posted ci.CheckRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &posted)
		_, _ = w.Write([]byte(`{"id":5,"html_url":"https://example/check/5"}`))
	}))
	defer srv.Close()
	if _, _, err := runCheckCmd(t, "--repo", "o/r", "--sha", "abc", "--api-url", srv.URL, bigSummaryPath); err != nil {
		t.Fatal(err)
	}
	if posted.Output == nil || len(posted.Output.Summary) > ci.CheckFieldByteLimit || len(posted.Output.Text) > ci.CheckFieldByteLimit ||
		!strings.HasSuffix(posted.Output.Summary, "… (truncated)\n") {
		t.Fatalf("truncated output lens summary=%d text=%d", len(posted.Output.Summary), len(posted.Output.Text))
	}

	var hits int32
	blocked := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		http.Error(w, "should not be called", http.StatusInternalServerError)
	}))
	defer blocked.Close()
	out, _, err := runCheckCmd(t, "--repo", "o/r", "--sha", "abc", "--api-url", blocked.URL,
		summaryPath, "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&hits) != 0 {
		t.Fatalf("dry-run called GitHub")
	}
	for _, want := range []string{"POST /repos/o/r/check-runs", `"status": "completed"`, "Skill Lift (vs Baseline)", "Pass 75.0%"} {
		if !strings.Contains(out, want) {
			t.Fatalf("dry-run output missing %q:\n%s", want, out[:min(2000, len(out))])
		}
	}
}

func TestCICheckPositionalRunRefAndWarningNeutral(t *testing.T) {
	clearTriggerEnv(t)
	t.Setenv("GITHUB_TOKEN", "secret")
	runsDir := t.TempDir()
	st := store.New(runsDir)
	now := time.Now().UTC()
	run := &core.Run{
		ID: "run_check_pos", Evaluation: "demo", StartedAt: now, FinishedAt: &now, Trials: 1,
		Cells: []core.Cell{{Agent: "a", Model: "m"}},
	}
	if err := st.Create(run); err != nil {
		t.Fatal(err)
	}
	if err := st.Append(run, &core.Result{
		ID: "1", RunID: run.ID, CaseID: "case-1", Cell: run.Cells[0], Trial: 1,
		Status: core.StatusFailed, Scores: []core.Score{{GraderID: "exact", Value: 0, Label: "fail", Status: "scored"}},
	}); err != nil {
		t.Fatal(err)
	}
	policy := filepath.Join(t.TempDir(), "gate.yaml")
	if err := os.WriteFile(policy, []byte("version: 1\ncheck_name: policy-gate\nrules:\n  - metric: pass_rate\n    op: \">=\"\n    value: 0.9\n    level: warning\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := runCheckCmd(t, "--out", runsDir, "--repo", "o/r", "--sha", "abc",
		"--policy", policy, "--dry-run", run.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"name": "policy-gate"`, `"conclusion": "neutral"`, "Case Matrix"} {
		if !strings.Contains(out, want) {
			t.Fatalf("dry-run output missing %q:\n%s", want, out)
		}
	}
	out, _, err = runCheckCmd(t, "--out", runsDir, "--repo", "o/r", "--sha", "abc", "--dry-run", "latest")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"name": "Agore Eval"`, `"conclusion": "success"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("default check dry-run output missing %q:\n%s", want, out)
		}
	}
}

func TestEvalOfflinePropagatesToDataset(t *testing.T) {
	clearTriggerEnv(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	evalPath := filepath.Join(dir, "eval.yaml")
	body := `name: offline-data
models:
  mock:
    protocol: mock
    script: [{text: ok}]
benchmark:
  data:
    repo: offline-test/not-cached-anywhere
  cases: [{id: "{{ .RowIndex }}", input: hi}]
  scorers: [{ref: exact, args: {value: ok}}]
base: {model: mock}
`
	if err := os.WriteFile(evalPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := runRootCLI(t, "--out", filepath.Join(dir, "runs"), "eval", "--quiet", "--offline", evalPath)
	if err == nil || !strings.Contains(err.Error(), "offline mode") {
		t.Fatalf("err = %v, want offline dataset error", err)
	}
}
