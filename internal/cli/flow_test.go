package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/inspect"
	"github.com/agore-dev/agore-eval/internal/ui"
)

func TestInitInspectEvalReportHTMLFlow(t *testing.T) {
	ui.Init(true)
	dir := t.TempDir()
	oldWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(oldWD) }()

	initCmd := newInitCmd()
	initCmd.SetOut(&bytes.Buffer{})
	if err := initCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "eval.yaml" {
		t.Fatalf("init entries = %v err=%v", entries, err)
	}

	inspectCmd := newInspectCmd()
	var inspectOut bytes.Buffer
	inspectCmd.SetOut(&inspectOut)
	inspectCmd.SetArgs([]string{"--format", "json", "--offline", "eval.yaml"})
	if err := inspectCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var rep inspect.Report
	if err := json.Unmarshal(inspectOut.Bytes(), &rep); err != nil || !rep.Validation.Valid {
		t.Fatalf("inspect invalid: %s err=%v", inspectOut.String(), err)
	}

	evalCmd := NewRootCmd()
	evalCmd.SetOut(&bytes.Buffer{})
	evalCmd.SetArgs([]string{"--out", "runs", "eval", "--quiet", "eval.yaml"})
	if err := evalCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	runs, err := os.ReadDir(filepath.Join(dir, "runs"))
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v err=%v", runs, err)
	}
	runDir := filepath.Join(dir, "runs", runs[0].Name())
	for _, name := range []string{"report.html", "report.md", "summary.json", "results.jsonl"} {
		if _, err := os.Stat(filepath.Join(runDir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
	reportCmd := NewRootCmd()
	reportCmd.SetOut(&bytes.Buffer{})
	reportCmd.SetArgs([]string{"--out", "runs", "report", "latest", "--format", "html", "-o", "report.html"})
	if err := reportCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if !strings.Contains(html, "filter-status") || !strings.Contains(html, "Workspace Diff") || strings.Contains(html, "<script src=") {
		t.Fatalf("report.html is not self-contained interactive HTML")
	}
	auto, _ := os.ReadFile(filepath.Join(runDir, "report.html"))
	if !strings.Contains(string(auto), "list-workspace") {
		t.Fatalf("auto report.html missing case id")
	}
}
