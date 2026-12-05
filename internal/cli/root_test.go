package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/agore-dev/agore-eval/internal/ui"
)

func TestShowWritesRawWhenNotInteractive(t *testing.T) {
	ui.Init(true)
	path := filepath.Join(t.TempDir(), "eval.yaml")
	body := "apiVersion: agore-eval/v2\nkind: Evaluation\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := newShowCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{path})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if out.String() != body {
		t.Fatalf("show output = %q, want raw %q", out.String(), body)
	}
}

func TestFenceLanguage(t *testing.T) {
	cases := map[string]string{
		"a.yaml": "yaml",
		"a.yml":  "yaml",
		"a.json": "json",
		"a.md":   "markdown",
		"a.go":   "go",
		"a.txt":  "text",
	}
	for path, want := range cases {
		if got := fenceLanguage(path); got != want {
			t.Fatalf("fenceLanguage(%q) = %q, want %q", path, got, want)
		}
	}
}
