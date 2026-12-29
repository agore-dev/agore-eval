package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/ui"
)

func TestEvalAndReportGitHubStepSummaryAndOutput(t *testing.T) {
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

	summaryPath := filepath.Join(dir, "step-summary.md")
	outputPath := filepath.Join(dir, "github-output.txt")
	if err := os.WriteFile(summaryPath, []byte("existing summary\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outputPath, []byte("existing=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_STEP_SUMMARY", summaryPath)
	t.Setenv("GITHUB_OUTPUT", outputPath)

	initCmd := newInitCmd()
	initCmd.SetOut(&bytes.Buffer{})
	if err := initCmd.Execute(); err != nil {
		t.Fatal(err)
	}

	evalCmd := NewRootCmd()
	evalCmd.SetOut(&bytes.Buffer{})
	evalCmd.SetArgs([]string{"--out", "runs", "eval", "--quiet", "--github-step-summary", "--github-output", "eval.yaml"})
	if err := evalCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	summary, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(summary), "existing summary") || !strings.Contains(string(summary), "# first-eval") || !strings.Contains(string(summary), "## Summary") {
		t.Fatalf("step summary = %q", summary)
	}
	output, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), "existing=1") || !strings.Contains(string(output), "run-id=run_") {
		t.Fatalf("github output = %q", output)
	}
	firstDir := outputValue(t, string(output), "run-dir")
	if !filepath.IsAbs(firstDir) {
		t.Fatalf("run-dir is not absolute: %q", firstDir)
	}
	if _, err := os.Stat(filepath.Join(firstDir, "summary.json")); err != nil {
		t.Fatalf("run-dir does not contain summary.json: %v", err)
	}

	reportCmd := NewRootCmd()
	var reportOut bytes.Buffer
	reportCmd.SetOut(&reportOut)
	reportCmd.SetArgs([]string{"--out", "runs", "report", "latest", "--format", "json", "--github-step-summary", "--github-output"})
	if err := reportCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	summary, err = os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(summary), "# first-eval") != 2 {
		t.Fatalf("report did not append step summary: %q", summary)
	}
	output, err = os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(output), "run-id=run_") != 2 {
		t.Fatalf("report did not append github output: %q", output)
	}
	if got := outputValue(t, string(output), "run-dir"); got != firstDir {
		t.Fatalf("report run-dir = %q, want %q", got, firstDir)
	}
}

func outputValue(t *testing.T, content, key string) string {
	t.Helper()
	prefix := key + "="
	var last string
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, prefix) {
			last = strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	if last == "" {
		t.Fatalf("missing %s in output:\n%s", key, content)
	}
	return last
}
