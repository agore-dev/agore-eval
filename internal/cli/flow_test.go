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
	var initOut bytes.Buffer
	initCmd.SetOut(&initOut)
	if err := initCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(initOut.String(), "agore-eval run eval.yaml") {
		t.Fatalf("init output missing run next step:\n%s", initOut.String())
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "eval.yaml" {
		t.Fatalf("init entries = %v err=%v", entries, err)
	}
	initYAML, err := os.ReadFile(filepath.Join(dir, "eval.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(initYAML), "\nversion:") {
		t.Fatalf("init template must not emit a misleading schema version:\n%s", initYAML)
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
	evalCmd.SetArgs([]string{"--out", "runs", "run", "--quiet", "eval.yaml"})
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
	if !strings.Contains(string(auto), `<div id="root">`) || strings.Contains(string(auto), "tbody tr.clickable") {
		t.Fatalf("eval must write the SPA report.html by default")
	}

	tplPath := filepath.Join(dir, "spa-template.html")
	if err := os.WriteFile(tplPath, []byte(`<!doctype html><div id="root"></div><script id="report-data" type="application/json">__AGORE_REPORT_DATA__</script>`), 0o644); err != nil {
		t.Fatal(err)
	}
	spaOut := filepath.Join(dir, "spa-report.html")
	spaCmd := NewRootCmd()
	spaCmd.SetOut(&bytes.Buffer{})
	spaCmd.SetArgs([]string{"--out", "runs", "report", "latest", "--format", "html", "--template", tplPath, "-o", spaOut})
	if err := spaCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	spaData, err := os.ReadFile(spaOut)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(spaData), "list-workspace") || strings.Contains(string(spaData), "__AGORE_REPORT_DATA__") {
		t.Fatalf("custom template report missing data")
	}
}
