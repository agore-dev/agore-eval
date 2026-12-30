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

func TestCacheFileUsesFullSHA256Key(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("HOME", dir)
	path, err := cacheFile(Source{Source: "huggingface", Repo: "a/b"})
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Base(path)
	if len(base) != 64+len(".jsonl") || strings.HasSuffix(base, ".jsonl") == false {
		t.Fatalf("cache file name = %q, want full 64-char SHA-256", base)
	}
}

func TestValidateHFEndpointRequiresHTTPS(t *testing.T) {
	for _, bad := range []string{"", "http://hf.example", "ftp://hf.example", "https://", "not a url"} {
		if validateHFEndpoint(bad) {
			t.Fatalf("validateHFEndpoint(%q) accepted", bad)
		}
	}
	if !validateHFEndpoint("https://hf.example/mirror") {
		t.Fatal("https endpoint rejected")
	}
}

func TestWriteCachePrivatePermissions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("HOME", dir)
	src := Source{Source: "huggingface", Repo: "demo/perm", Revision: "r1"}
	writeCache(src, []Row{{"a": "1"}})
	path, err := cacheFile(src)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("dataset cache mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestFetchHuggingFaceMaxPages(t *testing.T) {
	oldHub, oldDS := hubBaseURL, datasetsBaseURL
	defer func() { hubBaseURL, datasetsBaseURL = oldHub, oldDS }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/splits":
			_ = json.NewEncoder(w).Encode(map[string]any{"splits": []map[string]string{{"config": "main", "split": "train"}}})
		case "/rows":
			rows := make([]map[string]any, 100)
			for i := range rows {
				rows[i] = map[string]any{"id": i}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"rows": wrapRows(rows), "num_rows_total": 1_000_000_000})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	hubBaseURL, datasetsBaseURL = srv.URL, srv.URL
	_, err := Fetch(context.Background(), Source{Source: "huggingface", Repo: "demo/loop", Refresh: true})
	if err == nil || !strings.Contains(err.Error(), "maximum page count") {
		t.Fatalf("err = %v, want page limit error", err)
	}
	_ = fmt.Sprint()
}
