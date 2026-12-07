package ci

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGitHubCheckAndComment(t *testing.T) {
	var created, updated, commentUpdated bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer token" {
			t.Fatalf("authorization = %q", got)
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/repos/o/r/check-runs":
			created = true
			var body CheckRequest
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Name != "gate" || body.HeadSHA != "sha" {
				t.Fatalf("body = %+v", body)
			}
			_, _ = w.Write([]byte(`{"id":11,"html_url":"https://example/check/11"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/o/r/check-runs/11":
			updated = true
			var body CheckUpdate
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &body)
			if body.Conclusion != "failure" || body.Output == nil || len(body.Output.Annotations) != 1 {
				t.Fatalf("body = %s", b)
			}
			_, _ = w.Write([]byte(`{"id":11,"html_url":"https://example/check/11"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/repos/o/r/issues/7/comments":
			if r.URL.Query().Get("page") == "2" {
				_, _ = w.Write([]byte(`[]`))
				return
			}
			_, _ = w.Write([]byte(`[{"id":21,"body":"<!-- agore-eval-report:v1 --> old","html_url":"https://example/comment/21"}]`))
		case r.Method == http.MethodPatch && r.URL.Path == "/repos/o/r/issues/comments/21":
			commentUpdated = true
			_, _ = w.Write([]byte(`{"id":21,"body":"new","html_url":"https://example/comment/21"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	gh := &GitHub{BaseURL: srv.URL, Token: "token", Repo: "o/r", HTTP: srv.Client()}
	run, err := gh.CreateCheck(context.Background(), CheckRequest{Name: "gate", HeadSHA: "sha", Status: "in_progress"})
	if err != nil || !created || run.ID != 11 {
		t.Fatalf("create = %+v, err = %v", run, err)
	}
	_, err = gh.UpdateCheck(context.Background(), run.ID, CheckUpdate{
		Status: "completed", Conclusion: "failure",
		Output: &CheckOutput{Title: "gate", Summary: "failed", Annotations: []Annotation{
			{Path: "gate.yaml", StartLine: 1, EndLine: 1, Level: "failure", Message: "failed"},
		}},
	})
	if err != nil || !updated {
		t.Fatalf("update err = %v", err)
	}
	comment, updatedComment, err := UpsertComment(context.Background(), gh, 7, "<!-- agore-eval-report:v1 -->", "new")
	if err != nil || !updatedComment || !commentUpdated || comment.ID != 21 {
		t.Fatalf("comment = %+v updated=%v err=%v", comment, updatedComment, err)
	}
	if strings.Contains(comment.Body, "old") {
		t.Fatalf("comment body = %q", comment.Body)
	}
}
