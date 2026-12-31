package dataset

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeJSONL(t *testing.T, path string, rows []map[string]any) {
	t.Helper()
	var body []byte
	for _, r := range rows {
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		body = append(body, b...)
		body = append(body, '\n')
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFetchFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rows.jsonl")
	writeJSONL(t, path, []map[string]any{
		{"question": "2+2?", "answer": "4"},
		{"question": "3+3?", "answer": float64(6)}, // JSON number -> stringified
	})
	rows, err := Fetch(context.Background(), Source{Source: "file", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if rows[0]["question"] != "2+2?" || rows[1]["answer"] != "6" {
		t.Fatalf("unexpected rows: %v", rows)
	}
}

func TestFetchHuggingFacePagination(t *testing.T) {
	total := 250
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/splits":
			_ = json.NewEncoder(w).Encode(map[string]any{"splits": []map[string]string{
				{"dataset": "demo/set", "config": "main", "split": "train"},
				{"dataset": "demo/set", "config": "main", "split": "test"},
			}})
		case "/rows":
			q := r.URL.Query()
			if l := q.Get("length"); l != "100" && l != "50" {
				t.Errorf("length = %s", l)
			}
			offset := 0
			_, _ = fmt.Sscanf(q.Get("offset"), "%d", &offset)
			rows := []map[string]any{}
			for i := offset; i < offset+100 && i < total; i++ {
				rows = append(rows, map[string]any{"id": i, "text": "row"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"rows":           wrapRows(rows),
				"num_rows_total": total,
			})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	hubBaseURL, datasetsBaseURL = srv.URL, srv.URL

	rows, err := Fetch(context.Background(), Source{Source: "huggingface", Repo: "demo/set", Limit: 250})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 250 {
		t.Fatalf("rows = %d, want 250 (paged)", len(rows))
	}
	if rows[0]["id"] != "0" || rows[249]["id"] != "249" {
		t.Fatalf("unexpected ids: %v %v", rows[0]["id"], rows[249]["id"])
	}
}

func TestFetchHuggingFaceLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/splits":
			_ = json.NewEncoder(w).Encode(map[string]any{"splits": []map[string]string{
				{"dataset": "demo/set", "config": "main", "split": "train"},
			}})
		case "/rows":
			rows := []map[string]any{}
			for i := 0; i < 100; i++ {
				rows = append(rows, map[string]any{"id": i})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"rows": wrapRows(rows), "num_rows_total": 10000})
		}
	}))
	defer srv.Close()
	hubBaseURL, datasetsBaseURL = srv.URL, srv.URL

	rows, err := Fetch(context.Background(), Source{Source: "huggingface", Repo: "demo/set", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 5 {
		t.Fatalf("rows = %d, want 5", len(rows))
	}
}

func TestFetchHuggingFaceError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Error-Code", "RepoNotFound")
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	hubBaseURL, datasetsBaseURL = srv.URL, srv.URL

	_, err := Fetch(context.Background(), Source{Source: "huggingface", Repo: "no/such"})
	if err == nil || !strings.Contains(err.Error(), "RepoNotFound") {
		t.Fatalf("err = %v, want RepoNotFound", err)
	}
}

func wrapRows(rows []map[string]any) []map[string]any {
	out := make([]map[string]any, len(rows))
	for i, r := range rows {
		out[i] = map[string]any{"row": r}
	}
	return out
}

func TestHashRowsAndVerify(t *testing.T) {
	rows := []Row{{"a": "1"}, {"b": "2"}}
	h, err := HashRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 64 {
		t.Fatalf("hash = %q", h)
	}
	path := filepath.Join(t.TempDir(), "rows.jsonl")
	writeJSONL(t, path, []map[string]any{{"a": "1"}, {"b": "2"}})
	if _, err := Fetch(context.Background(), Source{Source: "file", Path: path, ExpectedRows: 2, ExpectedSHA256: h}); err != nil {
		t.Fatal(err)
	}
	if _, err := Fetch(context.Background(), Source{Source: "file", Path: path, ExpectedRows: 3}); err == nil {
		t.Fatal("expected row count error")
	}
	if _, err := Fetch(context.Background(), Source{Source: "file", Path: path, ExpectedSHA256: strings.Repeat("0", 64)}); err == nil {
		t.Fatal("expected hash error")
	}
}

func TestLatestRevision(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/datasets/demo/set" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"sha": "abc123"})
	}))
	defer srv.Close()
	hubBaseURL, datasetsBaseURL = srv.URL, srv.URL
	rev, err := LatestRevision(context.Background(), "demo/set")
	if err != nil {
		t.Fatal(err)
	}
	if rev != "abc123" {
		t.Fatalf("rev = %q", rev)
	}
}

func TestFetchUsesCache(t *testing.T) {
	oldHub, oldDS := hubBaseURL, datasetsBaseURL
	defer func() { hubBaseURL, datasetsBaseURL = oldHub, oldDS }()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	var splits, rowsCalls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/splits":
			splits++
			_ = json.NewEncoder(w).Encode(map[string]any{"splits": []map[string]string{
				{"dataset": "demo/cache", "config": "main", "split": "train"},
			}})
		case "/rows":
			rowsCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"rows":           wrapRows([]map[string]any{{"id": 1}}),
				"num_rows_total": 1,
			})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	hubBaseURL, datasetsBaseURL = srv.URL, srv.URL

	src := Source{Source: "huggingface", Repo: "demo/cache"}
	if _, err := Fetch(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	if _, err := Fetch(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	if splits != 1 || rowsCalls != 1 {
		t.Fatalf("expected one network fetch, got splits=%d rows=%d", splits, rowsCalls)
	}
}

func TestFetchFileHonorsLimit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rows.jsonl")
	writeJSONL(t, path, []map[string]any{
		{"id": "1"}, {"id": "2"}, {"id": "3"},
	})
	rows, err := Fetch(context.Background(), Source{Source: "file", Path: path, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0]["id"] != "1" || rows[1]["id"] != "2" {
		t.Fatalf("rows = %+v, want first 2", rows)
	}
	all, err := Fetch(context.Background(), Source{Source: "file", Path: path})
	if err != nil || len(all) != 3 {
		t.Fatalf("all rows = %+v err=%v", all, err)
	}
}
