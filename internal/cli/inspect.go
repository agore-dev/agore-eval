package cli

import (
	"context"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/inspect"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/ui"
	"github.com/spf13/cobra"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func newInspectCmd() *cobra.Command {
	var format, output string
	var strict, offline, verbose bool
	cmd := &cobra.Command{
		Use: "inspect <evaluation.yaml>", Short: "Inspect the environment and validation results of an Evaluation",
		Long: "Inspect an Evaluation without running it. The report contains the current environment and validation checks.",
		Args: cobra.ExactArgs(1), SilenceUsage: true,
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
			report := buildInspectReport(cmd.Context(), args[0], inspectOptions{Offline: offline, Strict: strict})
			if output != "" && output != "-" && format == "text" { ui.Init(true) }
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
			if err != nil { return &ExitError{Code: 2, Err: err} }
			if output != "" && output != "-" {
				if err := os.WriteFile(output, data, 0o644); err != nil { return &ExitError{Code: 2, Err: err} }
				fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", output)
			} else if _, err := cmd.OutOrStdout().Write(data); err != nil { return &ExitError{Code: 2, Err: err} }
			if report.Validation.ExitCode != 0 {
				msg := fmt.Sprintf("inspection failed: %d error(s)", report.Validation.Summary.Failed)
				if report.Validation.Valid && strict { msg = fmt.Sprintf("inspection failed: %d warning(s) under --strict", report.Validation.Summary.Warnings) }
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

type inspectOptions struct{ Offline, Strict bool }

var inspectCheckNames = map[string]string{
	"config.read": "Read evaluation", "config.parse": "Parse YAML", "config.load": "Load definitions",
	"eval.schema": "Validate Evaluation", "config.hash": "Compute config hash", "eval.axes": "Plan matrix",
	"benchmark.cases": "Expand benchmark cases", "benchmark.lock": "Check benchmark lock",
	"catalog.models": "Load model catalog", "model.resolve": "Resolve model",
}
var inspectCheckOrder = []string{"config.read", "config.parse", "config.load", "eval.schema", "config.hash", "eval.axes", "benchmark.cases", "benchmark.lock", "catalog.models", "model.resolve"}

func buildInspectReport(ctx context.Context, path string, opts inspectOptions) *inspect.Report {
	started := time.Now()
	cwd, _ := os.Getwd()
	abs, _ := filepath.Abs(path)
	r := inspect.NewReport(os.Args[0], Version, Commit, os.Args[1:], cwd, started.UTC())
	r.Environment.Runtime.Go, r.Environment.Runtime.OS, r.Environment.Runtime.Arch = runtime.Version(), runtime.GOOS, runtime.GOARCH
	r.Environment.Paths.Config, r.Environment.Paths.Workspace = abs, cwd
	ld, issues := config.LoadDetailed(path)
	if len(issues) > 0 {
		addInspectLoadFailure(r, issues[0])
		r.Finalize(opts.Strict)
		return r
	}
	for _, id := range []string{"config.read", "config.parse", "config.load", "eval.schema", "config.hash"} {
		msg := "ok"
		if id == "eval.schema" { msg = "Evaluation is valid" }
		addInspectCheck(r, id, inspect.StatusPassed, inspect.SeverityError, msg, nil)
	}
	fillInspectEnvironment(r, ld, abs, nil)
	cells, err := ld.Plan()
	if err != nil {
		addInspectCheck(r, "eval.axes", inspect.StatusFailed, inspect.SeverityError, err.Error(), inspectConfigLocation(r))
		skipInspectChecks(r, "benchmark.cases", "benchmark.lock", "catalog.models", "model.resolve")
		r.Finalize(opts.Strict)
		return r
	}
	addInspectCheck(r, "eval.axes", inspect.StatusPassed, inspect.SeverityError, inspectCount(len(cells), "cell", "cells"), nil)
	r.Environment.Config.Cells = len(cells)
	fillInspectEnvironment(r, ld, abs, cells)
	cases, err := ld.BenchmarkCasesWithOptions(ctx, opts.Offline)
	if err != nil {
		addInspectCheck(r, "benchmark.cases", inspect.StatusFailed, inspect.SeverityError, err.Error(), inspectBenchmarkLocation(ld))
		skipInspectChecks(r, "benchmark.lock", "catalog.models", "model.resolve")
		r.Finalize(opts.Strict)
		return r
	}
	addInspectCheck(r, "benchmark.cases", inspect.StatusPassed, inspect.SeverityError, inspectCount(len(cases), "case", "cases"), nil)
	fillInspectBenchmark(r, ld, len(cases))
	addInspectLockCheck(r, ld)
	catalogOK := true
	var catalog *models.Catalog
	if !needsCatalog(ld) {
		r.Environment.CatalogStatus = "not required"
		addInspectCheck(r, "catalog.models", inspect.StatusPassed, inspect.SeverityError, "not required", nil)
	} else if catalog, err = loadCatalogFor(ctx, ld, opts.Offline); err != nil {
		r.Environment.CatalogStatus = "unavailable"
		addInspectCheck(r, "catalog.models", inspect.StatusFailed, inspect.SeverityError, err.Error(), nil)
		catalogOK = false
	} else if catalog == nil {
		r.Environment.CatalogStatus = "unavailable"
		addInspectCheck(r, "catalog.models", inspect.StatusWarning, inspect.SeverityWarning, "catalog unavailable; explicit model definitions will be used", nil)
	} else {
		r.Environment.CatalogStatus = "loaded"
		addInspectCheck(r, "catalog.models", inspect.StatusPassed, inspect.SeverityError, "catalog loaded", nil)
	}
	if p, err := models.CachePath(); err == nil { r.Environment.CachePath = p }
	modelNames := inspectModelNames(cells)
	if len(modelNames) == 0 {
		addInspectCheck(r, "model.resolve", inspect.StatusSkipped, inspect.SeverityError, "no model axis", nil)
		r.Finalize(opts.Strict)
		return r
	}
	if !catalogOK {
		skipInspectChecks(r, "model.resolve")
		r.Finalize(opts.Strict)
		return r
	}
	for _, name := range modelNames {
		resolved, err := models.ResolveModel(catalog, ld.Models[name])
		if err != nil {
			addInspectCheckNamed(r, "model.resolve", "Resolve model "+name, inspect.StatusFailed, inspect.SeverityError, fmt.Sprintf("%s: %v", name, err), inspectModelLoc(ld, name))
			continue
		}
		if resolved.APIKeyEnv != "" {
			v := os.Getenv(resolved.APIKeyEnv)
			r.Environment.APIKeys = append(r.Environment.APIKeys, inspect.APIKeyStatus{Model: name, Env: resolved.APIKeyEnv, Set: v != ""})
		}
		addInspectCheckNamed(r, "model.resolve", "Resolve model "+name, inspect.StatusPassed, inspect.SeverityError, fmt.Sprintf("%s resolved to %s/%s", name, resolved.Provider, resolved.ID), nil)
	}
	r.Finalize(opts.Strict)
	return r
}
func addInspectLoadFailure(r *inspect.Report, issue config.Issue) {
	id := issue.Stage
	if _, ok := inspectCheckNames[id]; !ok { id = "config.load" }
	loc := inspectIssueLocation(issue)
	msg := issue.Message
	switch id {
	case "config.read":
		addInspectCheck(r, "config.read", inspect.StatusFailed, inspect.SeverityError, msg, loc)
	case "config.parse":
		addInspectCheck(r, "config.read", inspect.StatusPassed, inspect.SeverityError, "evaluation file is readable", nil)
		addInspectCheck(r, "config.parse", inspect.StatusFailed, inspect.SeverityError, msg, loc)
	case "config.load":
		addInspectCheck(r, "config.read", inspect.StatusPassed, inspect.SeverityError, "evaluation file is readable", nil)
		addInspectCheck(r, "config.parse", inspect.StatusPassed, inspect.SeverityError, "YAML parsed", nil)
		addInspectCheck(r, "config.load", inspect.StatusFailed, inspect.SeverityError, msg, loc)
	case "eval.schema":
		for _, k := range []string{"config.read", "config.parse", "config.load"} { addInspectCheck(r, k, inspect.StatusPassed, inspect.SeverityError, "ok", nil) }
		addInspectCheck(r, "eval.schema", inspect.StatusFailed, inspect.SeverityError, msg, loc)
	default:
		for _, k := range []string{"config.read", "config.parse", "config.load", "eval.schema"} { addInspectCheck(r, k, inspect.StatusPassed, inspect.SeverityError, "ok", nil) }
		addInspectCheck(r, "config.hash", inspect.StatusFailed, inspect.SeverityError, msg, loc)
	}
	skipInspectChecks(r, inspectCheckOrder...)
}
func inspectIssueLocation(i config.Issue) *inspect.Location {
	if i.Loc == nil || i.Loc.File == "" { return nil }
	line := i.Loc.Line
	if line < 1 { line = 1 }
	return &inspect.Location{Path: i.Loc.File, StartLine: line, StartColumn: i.Loc.Column}
}
func hasInspectCheck(r *inspect.Report, id string) bool {
	for _, c := range r.Validation.Checks {
		if c.ID == id { return true }
	}
	return false
}
func addInspectCheck(r *inspect.Report, id string, st inspect.Status, sev inspect.Severity, msg string, loc *inspect.Location) {
	name := inspectCheckNames[id]
	if name == "" { name = id }
	addInspectCheckNamed(r, id, name, st, sev, msg, loc)
}
func addInspectCheckNamed(r *inspect.Report, id, name string, st inspect.Status, sev inspect.Severity, msg string, loc *inspect.Location) { r.AddCheck(inspect.Check{ID: id, Name: name, Status: st, Severity: sev, Message: msg, Location: loc}) }
func skipInspectChecks(r *inspect.Report, ids ...string) {
	for _, id := range ids {
		if !hasInspectCheck(r, id) { addInspectCheck(r, id, inspect.StatusSkipped, inspect.SeverityError, "skipped after an earlier failure", nil) }
	}
}
func inspectConfigLocation(r *inspect.Report) *inspect.Location {
	if r.Environment.Paths.Config == "" { return nil }
	return &inspect.Location{Path: r.Environment.Paths.Config, StartLine: 1}
}
func inspectBenchmarkLocation(ld *config.Loaded) *inspect.Location {
	if ld.Benchmark != nil && ld.Benchmark.SourcePath != "" { return &inspect.Location{Path: ld.Benchmark.SourcePath, StartLine: 1} }
	return nil
}
func inspectModelLoc(ld *config.Loaded, name string) *inspect.Location {
	for _, k := range []string{"models." + name, "matrix.model", "base.model"} {
		if loc, ok := ld.Location(k); ok && loc.File != "" {
			line := loc.Line
			if line < 1 { line = 1 }
			return &inspect.Location{Path: loc.File, StartLine: line, StartColumn: loc.Column}
		}
	}
	if ld.Evaluation != nil { return &inspect.Location{Path: ld.Evaluation.SourcePath, StartLine: 1} }
	return nil
}
func fillInspectEnvironment(r *inspect.Report, ld *config.Loaded, abs string, cells []core.Cell) {
	ev := ld.Evaluation
	r.Environment.Config = &inspect.ConfigInfo{Path: abs, Name: ev.Name, Version: ev.Version, Description: ev.Description,
		Hash: ld.Hash, Trials: ev.Trials, Cells: len(cells), Agents: axisList(ev.Base.Agent, ev.Matrix.Agent),
		Models: axisList(ev.Base.Model, ev.Matrix.Model), Skills: axisList(ev.Base.Skill, ev.Matrix.Skill), MCPs: axisList(ev.Base.MCP, ev.Matrix.MCP)}
	if b := ld.Benchmark; b != nil {
		r.Environment.Benchmark = &inspect.BenchmarkInfo{Name: b.Name, Version: b.Version, Path: absInspectPath(b.SourcePath), Data: dataSource(b)}
		r.Environment.Paths.Benchmark, r.Environment.Paths.Lock = absInspectPath(b.SourcePath), absInspectPath(b.LockPath)
	}
}
func fillInspectBenchmark(r *inspect.Report, ld *config.Loaded, cases int) {
	if b := ld.Benchmark; b != nil {
		r.Environment.Benchmark = &inspect.BenchmarkInfo{Name: b.Name, Version: b.Version, Path: absInspectPath(b.SourcePath), Cases: cases, Data: dataSource(b)}
		r.Environment.Paths.Benchmark, r.Environment.Paths.Lock = absInspectPath(b.SourcePath), absInspectPath(b.LockPath)
	}
}
func addInspectLockCheck(r *inspect.Report, ld *config.Loaded) {
	b := ld.Benchmark
	if b == nil {
		addInspectCheck(r, "benchmark.lock", inspect.StatusSkipped, inspect.SeverityWarning, "benchmark is not defined", nil)
		return
	}
	if b.Data == nil {
		addInspectCheck(r, "benchmark.lock", inspect.StatusPassed, inspect.SeverityWarning, "local cases do not require a lock", nil)
		return
	}
	if b.Lock == nil {
		if r.Environment.Benchmark != nil { r.Environment.Benchmark.Lock = "missing" }
		addInspectCheck(r, "benchmark.lock", inspect.StatusWarning, inspect.SeverityWarning, "benchmark.lock.json not found", &inspect.Location{Path: b.SourcePath, StartLine: 1})
		return
	}
	r.Environment.Benchmark.Lock = "clean"
	addInspectCheck(r, "benchmark.lock", inspect.StatusPassed, inspect.SeverityWarning, "lock present", &inspect.Location{Path: b.LockPath, StartLine: 1})
}
func absInspectPath(p string) string {
	if p == "" { return "" }
	if abs, err := filepath.Abs(p); err == nil { return abs }
	return p
}
func inspectCount(n int, singular, plural string) string {
	if n == 1 { return "1 " + singular }
	return fmt.Sprintf("%d %s", n, plural)
}
func dataSource(b *config.Benchmark) string {
	if b == nil || b.Data == nil { return "" }
	return b.Data.Source
}
func axisList(base string, matrix []string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		if v == "" || v == "none" || seen[v] { return }
		seen[v] = true
		out = append(out, v)
	}
	add(base)
	for _, v := range matrix { add(v) }
	return out
}
func inspectModelNames(cells []core.Cell) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range cells {
		if c.Model == "" || seen[c.Model] { continue }
		seen[c.Model] = true
		out = append(out, c.Model)
	}
	return out
}
