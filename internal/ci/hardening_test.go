package ci

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/report"
)

func TestUpsertCommentPrefersBotAndFallsBackOn403(t *testing.T) {
	var updatedID int64
	var created bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/comments"):
			_, _ = w.Write([]byte(`[
				{"id":21,"body":"<!-- agore-eval-report:v1 --> spoofed","user":{"login":"attacker","type":"User"}},
				{"id":22,"body":"<!-- agore-eval-report:v1 --> old","user":{"login":"github-actions[bot]","type":"Bot"}}
			]`))
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/o/r/issues/comments/22":
			updatedID = 22
			_, _ = w.Write([]byte(`{"id":22,"body":"new","html_url":"https://example/comment/22"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/issues/7/comments":
			created = true
			_, _ = w.Write([]byte(`{"id":23,"body":"new"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	gh := &GitHub{BaseURL: srv.URL, Token: "t", Repo: "o/r", HTTP: srv.Client()}
	c, updated, err := UpsertComment(context.Background(), gh, 7, "<!-- agore-eval-report:v1 -->", "new")
	if err != nil || !updated || c.ID != 22 || updatedID != 22 || created {
		t.Fatalf("comment=%+v updated=%v updatedID=%d created=%v err=%v", c, updated, updatedID, created, err)
	}

	srv403 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/comments"):
			_, _ = w.Write([]byte(`[{"id":22,"body":"<!-- agore-eval-report:v1 --> old","user":{"login":"github-actions[bot]","type":"Bot"}}]`))
		case r.Method == http.MethodPatch:
			http.Error(w, "forbidden", http.StatusForbidden)
		case r.Method == http.MethodPost:
			created = true
			_, _ = w.Write([]byte(`{"id":24,"body":"new"}`))
		}
	}))
	defer srv403.Close()
	created = false
	gh2 := &GitHub{BaseURL: srv403.URL, Token: "t", Repo: "o/r", HTTP: srv403.Client()}
	c2, updated2, err := UpsertComment(context.Background(), gh2, 7, "<!-- agore-eval-report:v1 -->", "new")
	if err != nil || updated2 || !created || c2.ID != 24 {
		t.Fatalf("403 fallback comment=%+v updated=%v created=%v err=%v", c2, updated2, created, err)
	}
}

func TestRenderCommentValidatesURLsAndRedacts(t *testing.T) {
	secret := "render-secret-9999"
	redact.RegisterSecret(secret)
	now := time.Now().UTC()
	run := &core.Run{ID: "r", Evaluation: "e", StartedAt: now, FinishedAt: &now, Trials: 1, Cells: []core.Cell{{Agent: "a", Benchmark: "b"}}}
	results := []core.Result{{
		ID: "1", CaseID: "c", Cell: run.Cells[0], Trial: 1, Status: core.StatusFailed,
		Scores: []core.Score{{GraderID: "exact", Value: 0, Label: "fail", Status: "scored", Rationale: "leaked " + secret}},
	}}
	body := RenderComment(run, report.Build(run, results), results, CommentOptions{
		RunURL: "javascript:alert(1)", ReportURL: "https://example.com/report",
	})
	if strings.Contains(body, "javascript:") {
		t.Fatalf("unsafe URL rendered:\n%s", body)
	}
	if !strings.Contains(body, "[Full report](https://example.com/report)") {
		t.Fatalf("valid report URL missing:\n%s", body)
	}
	if strings.Contains(body, secret) {
		t.Fatalf("comment leaked secret:\n%s", body)
	}
}

func TestParseTriggerCommandSkipsHTMLCommentsAndTildeFences(t *testing.T) {
	body := "<!--\n/eval hidden\n-->\n~~~bash\n/eval fenced\n~~~\n<!-- /eval inline -->\n/eval visible arg\n"
	if args, ok := ParseTriggerCommand(body, "/eval"); !ok || args != "visible arg" {
		t.Fatalf("ParseTriggerCommand = %q, %v", args, ok)
	}
}

func TestLabelTriggerRequiresOpenPR(t *testing.T) {
	closed := &triggerEvent{Action: "labeled", Label: &struct {
		Name string `json:"name"`
	}{Name: "run-eval"}}
	closed.PullRequest = &struct {
		Number int    `json:"number"`
		State  string `json:"state"`
		Head   struct {
			SHA string `json:"sha"`
			Ref string `json:"ref"`
		} `json:"head"`
		User *struct {
			Login string `json:"login"`
		} `json:"user"`
	}{Number: 9, State: "closed"}
	res := &TriggerResult{}
	out := resolveLabelTrigger(TriggerOptions{Label: "run-eval"}, closed, res)
	if out.ShouldRun || !strings.Contains(out.Reason, "closed") {
		t.Fatalf("closed label trigger = %+v", out)
	}
	openEvent := *closed
	pr := *closed.PullRequest
	pr.State = "open"
	openEvent.PullRequest = &pr
	out = resolveLabelTrigger(TriggerOptions{Label: "run-eval"}, &openEvent, &TriggerResult{})
	if !out.ShouldRun {
		t.Fatalf("open label trigger rejected: %+v", out)
	}
	_ = json.Marshal
}
