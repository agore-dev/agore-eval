package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/report"
)

func appendGitHubStepSummary(enabled bool, summary *report.Summary) error {
	if !enabled || summary == nil {
		return nil
	}
	target := strings.TrimSpace(os.Getenv("GITHUB_STEP_SUMMARY"))
	if target == "" {
		return nil
	}
	body := redact.Redact(string(report.MarkdownSummary(summary)))
	if err := appendFile(target, ensureTrailingNewline([]byte(body))); err != nil {
		return fmt.Errorf("write GITHUB_STEP_SUMMARY: %w", err)
	}
	return nil
}

func appendGitHubOutput(enabled bool, run *core.Run, runDir string) error {
	if !enabled || run == nil {
		return nil
	}
	target := strings.TrimSpace(os.Getenv("GITHUB_OUTPUT"))
	if target == "" {
		return nil
	}
	absDir, err := filepath.Abs(runDir)
	if err != nil {
		return fmt.Errorf("resolve run directory: %w", err)
	}
	payload := fmt.Sprintf("run-id=%s\nrun-dir=%s\n", sanitizeOutputValue(run.ID), sanitizeOutputValue(filepath.ToSlash(absDir)))
	if err := appendFile(target, []byte(payload)); err != nil {
		return fmt.Errorf("write GITHUB_OUTPUT: %w", err)
	}
	return nil
}

func sanitizeOutputValue(v string) string {
	v = strings.ReplaceAll(v, "\r", " ")
	v = strings.ReplaceAll(v, "\n", " ")
	return strings.TrimSpace(v)
}

func appendFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
}

func ensureTrailingNewline(b []byte) []byte {
	if len(b) == 0 || b[len(b)-1] == '\n' {
		return b
	}
	return append(append([]byte(nil), b...), '\n')
}
