package ci

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveContextEvents(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "token")
	path := filepath.Join(t.TempDir(), "event.json")
	payload := map[string]any{
		"repository":   map[string]any{"full_name": "o/r"},
		"pull_request": map[string]any{"number": 42, "head": map[string]any{"sha": "abc123"}},
	}
	b, _ := json.Marshal(payload)
	_ = os.WriteFile(path, b, 0o644)
	c, err := ResolveContext(ContextOptions{EventPath: path})
	if err != nil || c.Provider != "github" || c.Repo != "o/r" || c.PR != 42 || c.SHA != "abc123" {
		t.Fatalf("context = %+v err=%v", c, err)
	}
	payload = map[string]any{
		"repository": map[string]any{"full_name": "o/r"},
		"workflow_run": map[string]any{
			"head_sha": "merge123", "html_url": "https://github.com/o/r/actions/runs/9",
			"pull_requests": []any{map[string]any{"number": 7, "head": map[string]any{"sha": "head123"}}},
		},
	}
	b, _ = json.Marshal(payload)
	_ = os.WriteFile(path, b, 0o644)
	c, err = ResolveContext(ContextOptions{EventPath: path})
	if err != nil || c.PR != 7 || c.SHA != "head123" || c.RunURL == "" {
		t.Fatalf("context = %+v err=%v", c, err)
	}
}

func TestResolvePR(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/commits/merge123/pulls" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`[{"number":7,"state":"open","head":{"sha":"head123"}}]`))
	}))
	defer srv.Close()
	c := &Context{Provider: "github", Repo: "o/r", SHA: "merge123", Token: "token", APIURL: srv.URL}
	if err := c.ResolvePR(context.Background()); err != nil || c.PR != 7 || c.SHA != "head123" {
		t.Fatalf("context = %+v err=%v", c, err)
	}
}
