package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/inspect"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/ui"
)

func newInspectCmd() *cobra.Command {
	var (
		format  string
		output  string
		strict  bool
		offline bool
		verbose bool
	)
	cmd := &cobra.Command{
		Use:   "inspect <evaluation.yaml>",
		Short: "Inspect the environment and validation results of an Evaluation",
		Long: "Inspect an Evaluation without running it. The report contains the current\n" +
			"environment and validation checks, and can be written as text, JSON, or SARIF.",
		Args:         cobra.ExactArgs(1),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			format = strings.ToLower(strings.TrimSpace(format))
			if !cmd.Flags().Changed("format") && output != "" && output != "-" {
				switch strings.ToLower(filepath.Ext(output)) {
				case ".sarif":
					format = "sarif"
				case ".json":
					format = "json"
				case ".md", ".markdown":
					format = "markdown"
				}
			}
			switch format {
			case "text", "json", "sarif", "markdown", "md":
			default:
				return &ExitError{Code: 2, Err: fmt.Errorf("unsupported format %q (use text, json, sarif, or markdown)", format)}
			}
			report := buildInspectReport(cmd.Context(), args[0], inspectOptions{
				Offline: offline,
				Strict:  strict,
			})
			if output != "" && output != "-" && (format == "text") {
				// A file should never contain ANSI escapes just because the
				// terminal happens to support color.
				ui.Init(true)
			}
			var data []byte
			var err error
			switch format {
			case "json":
				data, err = inspect.RenderJSON(report)
			case "sarif":
				data, err = inspect.RenderSARIF(report)
			case "markdown", "md":
				data = []byte(inspect.RenderMarkdown(report))
			default:
				data = []byte(inspect.RenderText(report, inspect.TextOptions{Width: ui.Width(), Verbose: verbose}))
			}
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			if output != "" && output != "-" {
				if err := os.WriteFile(output, data, 0o644); err != nil {
					return &ExitError{Code: 2, Err: err}
				}
				fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", output)
			} else {
				if _, err := cmd.OutOrStdout().Write(data); err != nil {
					return &ExitError{Code: 2, Err: err}
				}
			}
			if report.Validation.ExitCode != 0 {
				msg := fmt.Sprintf("inspection failed: %d error(s)", report.Validation.Summary.Failed)
				if report.Validation.Valid && strict {
					msg = fmt.Sprintf("inspection failed: %d warning(s) under --strict", report.Validation.Summary.Warnings)
				}
				return &ExitError{Code: report.Validation.ExitCode, Err: fmt.Errorf("%s", msg)}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "text", "output format: text, json, sarif, or markdown")
	cmd.Flags().StringVarP(&output, "output", "o", "", "write to a file instead of stdout")
	cmd.Flags().BoolVar(&strict, "strict", false, "treat warnings as failures")
	cmd.Flags().BoolVar(&offline, "offline", false, "do not fetch models.dev or remote data")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "include check IDs in text output")
	return cmd
}

type inspectOptions struct {
	Offline bool
	Strict  bool
}

var inspectCheckNames = map[string]string{
	"config.read":     "Read evaluation",
	"config.parse":    "Parse YAML",
	"config.load":     "Load definitions",
	"eval.schema":     "Validate Evaluation",
	"config.hash":     "Compute config hash",
	"eval.axes":       "Plan matrix",
	"benchmark.cases": "Expand benchmark cases",
	"benchmark.lock":  "Check benchmark lock",
	"catalog.models":  "Load model catalog",
	"model.resolve":   "Resolve model",
}

var inspectCheckOrder = []string{
	"config.read",
	"config.parse",
	"config.load",
	"eval.schema",
	"config.hash",
	"eval.axes",
	"benchmark.cases",
	"benchmark.lock",
	"catalog.models",
	"model.resolve",
}

func buildInspectReport(ctx context.Context, path string, opts inspectOptions) *inspect.Report {
	started := time.Now()
	cwd, _ := os.Getwd()
	abs, _ := filepath.Abs(path)
	report := inspect.NewReport(os.Args[0], Version, Commit, os.Args[1:], cwd, started.UTC())
	report.Environment.Runtime.Go = runtime.Version()
	report.Environment.Runtime.OS = runtime.GOOS
	report.Environment.Runtime.Arch = runtime.GOARCH
	report.Environment.Paths.Config = abs
	report.Environment.Paths.Workspace = cwd

	ld, err := config.Load(path)
	if err != nil {
		addInspectLoadFailure(report, config.StageOf(err), err)
		report.Finalize(opts.Strict)
		return report
	}

	addInspectCheck(report, "config.read", inspect.StatusPassed, inspect.SeverityError, "evaluation file is readable", nil)
	addInspectCheck(report, "config.parse", inspect.StatusPassed, inspect.SeverityError, "YAML parsed", nil)
	addInspectCheck(report, "config.load", inspect.StatusPassed, inspect.SeverityError, "definitions loaded", nil)
	addInspectCheck(report, "eval.schema", inspect.StatusPassed, inspect.SeverityError, "Evaluation is valid", nil)
	addInspectCheck(report, "config.hash", inspect.StatusPassed, inspect.SeverityError, "config hash computed", nil)
	fillInspectEnvironment(report, ld, abs, nil)

	cells, err := ld.Plan()
	if err != nil {
		addInspectCheck(report, "eval.axes", inspect.StatusFailed, inspect.SeverityError, err.Error(), nil)
		skipInspectChecks(report, "benchmark.cases", "benchmark.lock", "catalog.models", "model.resolve")
		report.Finalize(opts.Strict)
		return report
	}
	addInspectCheck(report, "eval.axes", inspect.StatusPassed, inspect.SeverityError, inspectCount(len(cells), "cell", "cells"), nil)
	if report.Environment.Config != nil {
		report.Environment.Config.Cells = len(cells)
	}
	fillInspectEnvironment(report, ld, abs, cells)

	cases, err := ld.BenchmarkCasesWithOptions(ctx, opts.Offline)
	if err != nil {
		addInspectCheck(report, "benchmark.cases", inspect.StatusFailed, inspect.SeverityError, err.Error(), inspectBenchmarkLocation(ld))
		skipInspectChecks(report, "benchmark.lock", "catalog.models", "model.resolve")
		report.Finalize(opts.Strict)
		return report
	}
	addInspectCheck(report, "benchmark.cases", inspect.StatusPassed, inspect.SeverityError, inspectCount(len(cases), "case", "cases"), nil)
	fillInspectBenchmark(report, ld, len(cases))
	addInspectLockCheck(report, ld)

	catalogOK := true
	var catalog *models.Catalog
	if !needsCatalog(ld) {
		addInspectCheck(report, "catalog.models", inspect.StatusPassed, inspect.SeverityError, "not required", nil)
	} else {
		catalog, err = loadCatalogFor(ctx, ld, opts.Offline)
		if err != nil {
			addInspectCheck(report, "catalog.models", inspect.StatusFailed, inspect.SeverityError, err.Error(), nil)
			catalogOK = false
		} else if catalog == nil {
			addInspectCheck(report, "catalog.models", inspect.StatusWarning, inspect.SeverityWarning, "catalog unavailable; explicit model definitions will be used", nil)
		} else {
			addInspectCheck(report, "catalog.models", inspect.StatusPassed, inspect.SeverityError, "catalog loaded", nil)
		}
	}
	models := inspectModelNames(cells)
	if len(models) == 0 {
		addInspectCheck(report, "model.resolve", inspect.StatusSkipped, inspect.SeverityError, "no model axis", nil)
		report.Finalize(opts.Strict)
		return report
	}
	if !catalogOK {
		skipInspectChecks(report, "model.resolve")
		report.Finalize(opts.Strict)
		return report
	}
	for _, name := range models {
		resolved, err := resolveModel(ld, catalog, name)
		if err != nil {
			addInspectCheckNamed(report, "model.resolve", "Resolve model "+name, inspect.StatusFailed, inspect.SeverityError, fmt.Sprintf("%s: %v", name, err), nil)
			continue
		}
		addInspectCheckNamed(report, "model.resolve", "Resolve model "+name, inspect.StatusPassed, inspect.SeverityError,
			fmt.Sprintf("%s resolved to %s/%s", name, resolved.Provider, resolved.ID), nil)
	}
	report.Finalize(opts.Strict)
	return report
}

func addInspectLoadFailure(report *inspect.Report, stage string, err error) {
	if stage == "" {
		stage = config.StageLoad
	}
	switch stage {
	case config.StageRead:
		addInspectCheck(report, "config.read", inspect.StatusFailed, inspect.SeverityError, err.Error(), inspectConfigLocation(report))
	case config.StageParse:
		addInspectCheck(report, "config.read", inspect.StatusPassed, inspect.SeverityError, "evaluation file is readable", nil)
		addInspectCheck(report, "config.parse", inspect.StatusFailed, inspect.SeverityError, err.Error(), inspectConfigLocation(report))
	case config.StageLoad:
		addInspectCheck(report, "config.read", inspect.StatusPassed, inspect.SeverityError, "evaluation file is readable", nil)
		addInspectCheck(report, "config.parse", inspect.StatusPassed, inspect.SeverityError, "YAML parsed", nil)
		addInspectCheck(report, "config.load", inspect.StatusFailed, inspect.SeverityError, err.Error(), inspectConfigLocation(report))
	case config.StageValidate:
		addInspectCheck(report, "config.read", inspect.StatusPassed, inspect.SeverityError, "evaluation file is readable", nil)
		addInspectCheck(report, "config.parse", inspect.StatusPassed, inspect.SeverityError, "YAML parsed", nil)
		addInspectCheck(report, "config.load", inspect.StatusPassed, inspect.SeverityError, "definitions loaded", nil)
		addInspectCheck(report, "eval.schema", inspect.StatusFailed, inspect.SeverityError, err.Error(), inspectConfigLocation(report))
	case config.StageHash:
		for _, id := range []string{"config.read", "config.parse", "config.load", "eval.schema"} {
			addInspectCheck(report, id, inspect.StatusPassed, inspect.SeverityError, "ok", nil)
		}
		addInspectCheck(report, "config.hash", inspect.StatusFailed, inspect.SeverityError, err.Error(), nil)
	default:
		addInspectCheck(report, "config.load", inspect.StatusFailed, inspect.SeverityError, err.Error(), inspectConfigLocation(report))
	}
	skipInspectChecks(report, inspectCheckOrder...)
}

func hasInspectCheck(r *inspect.Report, id string) bool {
	for _, c := range r.Validation.Checks {
		if c.ID == id {
			return true
		}
	}
	return false
}

func addInspectCheck(r *inspect.Report, id string, status inspect.Status, sev inspect.Severity, msg string, loc *inspect.Location) {
	name := inspectCheckNames[id]
	if name == "" {
		name = id
	}
	addInspectCheckNamed(r, id, name, status, sev, msg, loc)
}

func addInspectCheckNamed(r *inspect.Report, id, name string, status inspect.Status, sev inspect.Severity, msg string, loc *inspect.Location) {
	r.AddCheck(inspect.Check{ID: id, Name: name, Status: status, Severity: sev, Message: msg, Location: loc})
}

func skipInspectChecks(r *inspect.Report, ids ...string) {
	for _, id := range ids {
		if hasInspectCheck(r, id) {
			continue
		}
		addInspectCheck(r, id, inspect.StatusSkipped, inspect.SeverityError, "skipped after an earlier failure", nil)
	}
}

func inspectConfigLocation(r *inspect.Report) *inspect.Location {
	if r.Environment.Paths.Config == "" {
		return nil
	}
	return &inspect.Location{Path: r.Environment.Paths.Config}
}

func inspectBenchmarkLocation(ld *config.Loaded) *inspect.Location {
	if b := ld.Benchmark(); b != nil && b.SourcePath != "" {
		return &inspect.Location{Path: b.SourcePath}
	}
	return nil
}

func fillInspectEnvironment(r *inspect.Report, ld *config.Loaded, abs string, cells []core.Cell) {
	ev := ld.Evaluation
	info := &inspect.ConfigInfo{
		Path:       abs,
		APIVersion: ev.APIVersion,
		Kind:       ev.Kind,
		Name:       ev.Metadata.Name,
		Version:    ev.Metadata.Version,
		Hash:       ld.Hash,
		Trials:     ev.Trials,
		Cells:      len(cells),
		Agents:     axisList(ev.Base.Agent, ev.Matrix.Agent),
		Models:     axisList(ev.Base.Model, ev.Matrix.Model),
		Skills:     axisList(ev.Base.Skill, ev.Matrix.Skill),
		MCPs:       axisList(ev.Base.MCP, ev.Matrix.MCP),
	}
	r.Environment.Config = info
	if b := ld.Benchmark(); b != nil {
		r.Environment.Benchmark = &inspect.BenchmarkInfo{
			Name:    b.Metadata.Name,
			Version: b.Metadata.Version,
			Path:    absInspectPath(b.SourcePath),
			Data:    dataSource(b),
		}
		r.Environment.Paths.Benchmark = absInspectPath(b.SourcePath)
		r.Environment.Paths.Lock = absInspectPath(b.LockPath)
	}
}

func fillInspectBenchmark(r *inspect.Report, ld *config.Loaded, cases int) {
	if b := ld.Benchmark(); b != nil {
		r.Environment.Benchmark = &inspect.BenchmarkInfo{
			Name:    b.Metadata.Name,
			Version: b.Metadata.Version,
			Path:    absInspectPath(b.SourcePath),
			Cases:   cases,
			Data:    dataSource(b),
		}
		r.Environment.Paths.Benchmark = absInspectPath(b.SourcePath)
		r.Environment.Paths.Lock = absInspectPath(b.LockPath)
	}
}

func addInspectLockCheck(r *inspect.Report, ld *config.Loaded) {
	b := ld.Benchmark()
	if b == nil {
		addInspectCheck(r, "benchmark.lock", inspect.StatusSkipped, inspect.SeverityWarning, "benchmark is not defined", nil)
		return
	}
	if b.Data == nil {
		addInspectCheck(r, "benchmark.lock", inspect.StatusPassed, inspect.SeverityWarning, "local cases do not require a lock", nil)
		return
	}
	if b.Lock == nil {
		if r.Environment.Benchmark != nil {
			r.Environment.Benchmark.Lock = "missing"
		}
		addInspectCheck(r, "benchmark.lock", inspect.StatusWarning, inspect.SeverityWarning, "benchmark.lock.json not found", &inspect.Location{Path: absInspectPath(b.SourcePath)})
		return
	}
	if r.Environment.Benchmark != nil {
		r.Environment.Benchmark.Lock = "clean"
	}
	addInspectCheck(r, "benchmark.lock", inspect.StatusPassed, inspect.SeverityWarning, "lock present", &inspect.Location{Path: absInspectPath(b.LockPath)})
}

func absInspectPath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

func inspectCount(n int, singular, plural string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", singular)
	}
	return fmt.Sprintf("%d %s", n, plural)
}

func dataSource(b *config.Benchmark) string {
	if b == nil || b.Data == nil {
		return ""
	}
	return b.Data.Source
}

func axisList(base string, matrix []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(matrix)+1)
	add := func(v string) {
		if v == "" || v == "none" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	add(base)
	for _, v := range matrix {
		add(v)
	}
	return out
}

func inspectModelNames(cells []core.Cell) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(cells))
	for _, c := range cells {
		if c.Model == "" || seen[c.Model] {
			continue
		}
		seen[c.Model] = true
		out = append(out, c.Model)
	}
	return out
}
