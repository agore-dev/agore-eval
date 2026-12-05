package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/runner"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
	"github.com/agore-dev/agore-eval/internal/ui"
	"github.com/charmbracelet/fang"
	"github.com/charmbracelet/log"
	"github.com/spf13/cobra"
)

var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:   "agore-eval",
		Short: "Black-box model and agent evaluation harness",
		Long: "agore-eval runs a reusable Benchmark against a matrix of agents, models, and skills,\n" +
			"scores every case, and stores reproducible run artifacts.",
	}
	root.PersistentFlags().String("out", "runs", "directory for run artifacts")
	root.PersistentFlags().Bool("no-color", false, "disable color output")
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		noColor, _ := cmd.Flags().GetBool("no-color")
		ui.Init(noColor)
		return nil
	}
	root.AddCommand(
		newEvalCmd(),
		newInitCmd(),
		newShowCmd(),
		newValidateCmd(),
		newReportCmd(),
		newModelsCmd(),
		newBenchmarkCmd(),
		newVersionCmd(),
	)
	return root
}

type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }

// Execute runs the CLI. fang renders help, usage, and errors; this function
// only maps ExitError to its exit code.
func Execute() {
	err := fang.Execute(context.Background(), NewRootCmd(),
		fang.WithVersion(Version),
		fang.WithCommit(Commit),
	)
	if err == nil {
		return
	}
	var ee *ExitError
	if errors.As(err, &ee) {
		os.Exit(ee.Code)
	}
	os.Exit(2)
}

func outDir(cmd *cobra.Command) string {
	v, _ := cmd.Flags().GetString("out")
	if v == "" {
		return "runs"
	}
	return v
}

func newEvalCmd() *cobra.Command {
	var (
		concurrency    int
		trials         int
		filter         string
		limit          int
		replay         string
		replayProtocol bool
		offline        bool
		keepWorkspace  bool
		quiet          bool
	)
	cmd := &cobra.Command{
		Use:   "eval <evaluation.yaml>",
		Short: "Run an Evaluation and persist its results",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			ld, err := config.Load(args[0])
			if err != nil {
				return err
			}
			var re *regexp.Regexp
			if filter != "" {
				re, err = regexp.Compile(filter)
				if err != nil {
					return fmt.Errorf("invalid --filter: %w", err)
				}
			}
			catalog, err := loadCatalogFor(ctx, ld, offline)
			if err != nil {
				return err
			}
			st := store.New(outDir(cmd))
			var replayData *runner.Replay
			if replay != "" {
				replayData, err = loadReplay(st, replay)
				if err != nil {
					return err
				}
			}
			interactive := ui.Interactive() && replay == ""
			if interactive && !quiet {
				return runEvalTUI(cmd, args[0], ld, st, catalog, concurrency, trials, re, limit, keepWorkspace)
			}
			progress := ui.NewProgress(!quiet)
			defer progress.Clear()
			progressFn := func(r core.Result) {
				if !interactive {
					if !quiet {
						logResult(r)
					}
					return
				}
				caseWidth := 32
				if ui.Width() < 80 {
					caseWidth = 24
				}
				labelWidth := ui.Width() - caseWidth - 5
				if labelWidth < 16 {
					labelWidth = 16
				}
				progress.Line(fmt.Sprintf("%s %s %s", ui.StatusMark(statusKind(r.Status)), ui.Render(ui.Dim, fmt.Sprintf("%-*s", caseWidth, short(r.CaseID, caseWidth))), short(r.Cell.Label(), labelWidth)))
			}
			run, results, err := runner.Run(ctx, runner.Options{
				Loaded:        ld,
				Store:         st,
				Catalog:       catalog,
				Concurrency:   concurrency,
				Trials:        trials,
				Filter:        re,
				Limit:         limit,
				Replay:        replayData,
				KeepWorkspace: keepWorkspace,
				Progress:      progressFn,
			})
			if err != nil {
				return &ExitError{Code: 1, Err: err}
			}
			progress.Clear()
			summary := report.Build(run, results)
			summary.Sessions = loadReportSessions(st, run, results)
			if b, err := report.JSON(summary); err == nil {
				_, _ = st.WriteFile(run, "summary.json", b)
			}
			_, _ = st.WriteFile(run, "report.md", report.Markdown(summary))
			if !interactive {
				logRunCompleted(summary, st.RunDir(run.ID))
				return nil
			}
			finishEval(cmd.OutOrStdout(), st, run, summary, args[0])
			return nil
		},
	}
	cmd.Flags().IntVar(&concurrency, "concurrency", 0, "maximum parallel results (default: CPU count, capped at 8)")
	cmd.Flags().IntVar(&trials, "trials", 0, "override trials per case")
	cmd.Flags().StringVar(&filter, "filter", "", "only run cases whose id or tags match this regexp")
	cmd.Flags().IntVar(&limit, "limit", 0, "run only the first N cases after filtering (smoke tests only)")
	cmd.Flags().StringVar(&replay, "replay", "", "replay recorded results from a run instead of executing agents")
	cmd.Flags().BoolVar(&replayProtocol, "replay-protocol", false, "replay the recorded ACP protocol instead of semantic results")
	cmd.Flags().BoolVar(&offline, "offline", false, "use only the cached models.dev catalog")
	cmd.Flags().BoolVar(&keepWorkspace, "keep-workspace", false, "keep case workspaces after the run")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "suppress per-result progress lines")
	return cmd
}

func newInitCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Scaffold a runnable starter Evaluation in the current directory",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			files := map[string]string{
				"eval.yaml":          initEvalYAML,
				"agent-builtin.yaml": initAgentYAML,
				"model-mock.yaml":    initModelYAML,
				"benchmark.yaml":     initBenchmarkYAML,
			}
			order := []string{"eval.yaml", "agent-builtin.yaml", "model-mock.yaml", "benchmark.yaml"}
			for _, name := range order {
				if _, err := os.Stat(name); err == nil && !force {
					return fmt.Errorf("%q already exists (use --force to overwrite)", name)
				}
			}
			for _, name := range order {
				if err := os.WriteFile(name, []byte(files[name]), 0o644); err != nil {
					return fmt.Errorf("write %s: %w", name, err)
				}
			}
			w := cmd.OutOrStdout()
			fileTree := ui.NewFileTree(".", order...)
			fmt.Fprintln(w, fileTree.Render())
			steps := ui.NewSteps("next:",
				"agore-eval validate eval.yaml",
				"agore-eval eval eval.yaml",
				"agore-eval report latest",
			)
			fmt.Fprintf(w, "\n%s\n", steps.Render())
			fmt.Fprintf(w, "\n%s\n", ui.StatusLine(ui.StatusSuccess, fmt.Sprintf("created %d files", len(order))))
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "overwrite existing files")
	return cmd
}

const initEvalYAML = `apiVersion: agore-eval/v2
kind: Evaluation
metadata:
  name: first-eval
  version: "1"
  description: My first agore-eval evaluation
definitions:
  agents:
    agore-eval: ./agent-builtin.yaml
  models:
    mock: ./model-mock.yaml
  benchmarks:
    first: ./benchmark.yaml
base:
  benchmark: first
  agent: agore-eval
  model: mock
trials: 1
`

const initAgentYAML = `apiVersion: agore-eval/v2
kind: Agent
metadata:
  name: agore-eval
  description: Built-in benchmark agent
driver:
  type: builtin
  instruction: |
    You are an evaluation agent. Work only in the workspace.
    Use tools when needed. When finished, output the final answer only.
  tools: [read_file, write_file, list_dir]
  temperature: 0
limits:
  wall_clock_s: 120
  max_steps: 10
`

const initModelYAML = `apiVersion: agore-eval/v2
kind: Model
metadata:
  name: mock
  description: Scripted model used by the zero-key starter evaluation
protocol: mock
mock:
  - tool: list_dir
    args:
      path: "."
  - final: "workspace listed"
`

const initBenchmarkYAML = `apiVersion: agore-eval/v2
kind: Benchmark
metadata:
  name: first
  version: "1"
cases:
  - id: list-workspace
    turns:
      - input: "List the workspace, then report that it was listed."
scorers:
  - ref: contains
    args:
      text: "workspace listed"
`

func newShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <file>",
		Short: "Render a file with syntax highlighting",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if info.IsDir() {
				return fmt.Errorf("%s is a directory", path)
			}
			if info.Size() > 1<<20 {
				return fmt.Errorf("%s exceeds 1 MiB", path)
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			w := cmd.OutOrStdout()
			if !ui.Interactive() {
				_, err = w.Write(b)
				return err
			}
			content := string(b)
			lang := fenceLanguage(path)
			if lang == "markdown" {
				_, err = io.WriteString(w, ui.Markdown(content))
				return err
			}
			_, err = io.WriteString(w, ui.Markdown("```"+lang+"\n"+content+"\n```"))
			return err
		},
	}
}

func fenceLanguage(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return "markdown"
	case ".yml", ".yaml":
		return "yaml"
	case ".json":
		return "json"
	case ".go":
		return "go"
	case ".sh", ".bash":
		return "bash"
	case ".toml":
		return "toml"
	case ".js", ".mjs":
		return "javascript"
	case ".ts":
		return "typescript"
	case ".py":
		return "python"
	default:
		return "text"
	}
}

func newValidateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate <evaluation.yaml>",
		Short: "Validate an Evaluation definition",
		Long: "Validate an Evaluation definition, including data expansion, benchmark lock, and model resolution.\n" +
			"Data and model catalogs are read from cache when available.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			ld, err := config.Load(args[0])
			if err != nil {
				return err
			}
			cells, err := ld.Plan()
			if err != nil {
				return err
			}
			cases, err := ld.BenchmarkCases(ctx)
			if err != nil {
				return err
			}
			catalog, err := loadCatalogFor(ctx, ld, false)
			if err != nil {
				return err
			}
			for _, c := range cells {
				if c.Model == "" {
					continue
				}
				if _, err := resolveModel(ld, catalog, c.Model); err != nil {
					return err
				}
			}
			w := cmd.OutOrStdout()
			label := ld.Evaluation.Metadata.Name
			if v := ld.Evaluation.Metadata.Version; v != "" {
				label += " (" + v + ")"
			}
			meta := ui.NewProperties()
			meta.Row("benchmark", ld.Evaluation.Base.Benchmark)
			meta.Row("evaluations", fmt.Sprint(len(cells)))
			meta.Row("trials", fmt.Sprint(ld.Evaluation.Trials))
			meta.Row("cases", fmt.Sprint(len(cases)))
			meta.Row("models", "resolved")
			fmt.Fprintln(w, meta.Render())
			if len(cells) > 0 {
				cellTable := ui.NewTable("EVALUATIONS")
				for _, c := range cells {
					cellTable.Row(c.Label())
				}
				fmt.Fprintf(w, "\n%s\n", cellTable.Render())
			}
			fmt.Fprintf(w, "\n%s\n", ui.StatusLine(ui.StatusSuccess, "ok  "+ui.Render(ui.Header, label)))
			return nil
		},
	}
	return cmd
}

func newReportCmd() *cobra.Command {
	var (
		format string
		output string
	)
	cmd := &cobra.Command{
		Use:   "report <run-id|run-dir|latest>",
		Short: "Render a report from a stored run",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st := store.New(outDir(cmd))
			run, err := st.Load(args[0])
			if err != nil {
				return err
			}
			results, err := st.Results(run)
			if err != nil {
				return err
			}
			summary := report.Build(run, results)
			summary.Sessions = loadReportSessions(st, run, results)
			if ui.Interactive() && output == "" && (format == "md" || format == "markdown") {
				fullMD := ""
				if b, err := os.ReadFile(filepath.Join(st.RunDir(run.ID), "report.md")); err == nil {
					fullMD = string(b)
				}
				return runReportTUI(cmd, run, summary, results, fullMD, loadRunCases(st, run))
			}
			var b []byte
			switch strings.ToLower(format) {
			case "md", "markdown":
				if output == "" || output == "-" {
					b = report.MarkdownSummary(summary)
				} else {
					// A Markdown file is the shareable artifact and stays complete;
					// stdout is the terminal view and stays compact.
					b = report.Markdown(summary)
				}
			case "html":
				b = report.HTML(summary)
			case "json":
				b, err = report.JSON(summary)
				if err != nil {
					return err
				}
			case "junit", "xml":
				b = report.JUnit(run, results)
			default:
				return fmt.Errorf("unknown --format %q (use md, html, json, junit)", format)
			}
			if output == "" || output == "-" {
				if (format == "md" || format == "markdown") && ui.Interactive() {
					b = []byte(ui.Markdown(string(b)))
				}
				_, err = cmd.OutOrStdout().Write(b)
				return err
			}
			if info, statErr := os.Stat(output); statErr == nil && info.IsDir() {
				output = filepath.Join(output, "report."+extFor(format))
			}
			if err := os.WriteFile(output, b, 0o644); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", output)
			return nil
		},
	}
	cmd.Flags().StringVar(&format, "format", "md", "output format: md, html, json, junit")
	cmd.Flags().StringVarP(&output, "output", "o", "", "write to a file instead of stdout")
	return cmd
}

func extFor(format string) string {
	switch strings.ToLower(format) {
	case "html":
		return "html"
	case "json":
		return "json"
	case "junit", "xml":
		return "xml"
	default:
		return "md"
	}
}

func newModelsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "models",
		Short: "Inspect the models.dev catalog",
	}
	cmd.AddCommand(newModelsShowCmd(), newModelsRefreshCmd())
	return cmd
}

func newModelsShowCmd() *cobra.Command {
	var (
		provider string
		query    string
		limit    int
	)
	cmd := &cobra.Command{
		Use:   "show [query]",
		Short: "Show providers and models from models.dev",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				query = args[0]
			}
			catalog, err := loadCatalog(cmd.Context(), false)
			if err != nil {
				return err
			}
			if catalog == nil {
				return fmt.Errorf("models.dev catalog is unavailable")
			}
			w := cmd.OutOrStdout()
			if query != "" && strings.Contains(query, "/") {
				if m, ok := catalog.Models[query]; ok {
					printModel(w, m)
					return nil
				}
			}
			table := ui.NewTable("PROVIDER", "MODEL", "CONTEXT", "INPUT/M", "OUTPUT/M")
			table.Right(2, 3, 4)
			n := 0
			for _, m := range catalog.SortedModels() {
				if provider != "" && m.Provider != provider {
					continue
				}
				if query != "" && !strings.Contains(strings.ToLower(m.Provider+"/"+m.ID+" "+m.Name), strings.ToLower(query)) {
					continue
				}
				table.Row(m.Provider, m.ID, fmt.Sprintf("%d", m.LimitContext), fmt.Sprintf("%.2f", m.CostInput), fmt.Sprintf("%.2f", m.CostOutput))
				n++
				if limit > 0 && n >= limit {
					break
				}
			}
			fmt.Fprintln(w, table.Render())
			return nil
		},
	}
	cmd.Flags().StringVar(&provider, "provider", "", "filter by provider id")
	cmd.Flags().IntVar(&limit, "limit", 50, "maximum rows (0 = all)")
	return cmd
}

func newModelsRefreshCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "refresh",
		Short: "Fetch the latest models.dev catalog",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			v, err := ui.Spinner("Refreshing models.dev catalog", func() (any, error) {
				return models.Refresh(cmd.Context())
			})
			if err != nil {
				return err
			}
			catalog := v.(*models.Catalog)
			path, _ := models.CachePath()
			w := cmd.OutOrStdout()
			props := ui.NewProperties()
			props.Row("providers", fmt.Sprint(len(catalog.Providers)))
			props.Row("models", fmt.Sprint(len(catalog.Models)))
			props.Row("cache", path)
			fmt.Fprintln(w, props.Render())
			fmt.Fprintf(w, "\n%s\n", ui.StatusLine(ui.StatusSuccess, "catalog refreshed"))
			return nil
		},
	}
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "agore-eval %s (commit %s, built %s)\n", Version, Commit, Date)
		},
	}
}

func loadCatalog(ctx context.Context, offline bool) (*models.Catalog, error) {
	if offline {
		c, _, err := models.LoadCached()
		if err != nil {
			log.Warn("no cached models.dev catalog; custom model definitions must be complete")
			return nil, nil
		}
		return c, nil
	}
	c, err := models.Load(ctx)
	if err == nil {
		return c, nil
	}
	if cached, _, cerr := models.LoadCached(); cerr == nil {
		log.Warnf("models.dev refresh failed (%v); using cache", err)
		return cached, nil
	}
	log.Warnf("models.dev unavailable (%v); custom model definitions must be complete", err)
	return nil, nil
}

// loadCatalogFor only touches models.dev when a model needs it.
func loadCatalogFor(ctx context.Context, ld *config.Loaded, offline bool) (*models.Catalog, error) {
	if !needsCatalog(ld) {
		return nil, nil
	}
	return loadCatalog(ctx, offline)
}

func needsCatalog(ld *config.Loaded) bool {
	for _, m := range ld.Models {
		if strings.EqualFold(m.Protocol, "mock") {
			continue
		}
		if m.Ref != "" {
			return true
		}
		base, protocol := m.BaseURL, m.Protocol
		if p := ld.Providers[m.Provider]; p != nil && p.Ref == "" {
			if base == "" {
				base = p.BaseURL
			}
			if protocol == "" {
				protocol = p.Protocol
			}
		}
		if base == "" || protocol == "" {
			return true
		}
	}
	return false
}

func resolveModel(ld *config.Loaded, catalog *models.Catalog, name string) (*models.Resolved, error) {
	def := ld.Models[name]
	if def == nil {
		return nil, fmt.Errorf("model %q is not defined", name)
	}
	if strings.EqualFold(def.Protocol, "mock") {
		return &models.Resolved{Provider: "mock", ID: "mock", Protocol: "mock", Name: "mock"}, nil
	}
	spec := models.Spec{
		Ref:       def.Ref,
		Provider:  def.Provider,
		ID:        def.ID,
		BaseURL:   def.BaseURL,
		Protocol:  def.Protocol,
		APIKeyEnv: def.APIKeyEnv,
		Headers:   def.Headers,
		Limits:    models.Limits{Context: def.Limits.Context, Output: def.Limits.Output},
		Cost:      models.Cost{Input: def.Cost.Input, Output: def.Cost.Output},
	}
	var provider *models.ProviderSpec
	if def.Provider != "" {
		if p := ld.Providers[def.Provider]; p != nil {
			provider = &models.ProviderSpec{
				Ref:       p.Ref,
				Protocol:  p.Protocol,
				BaseURL:   p.BaseURL,
				APIKeyEnv: p.APIKeyEnv,
				Headers:   p.Headers,
			}
		}
	}
	resolved, err := catalog.Resolve(spec, provider)
	if err != nil {
		return nil, fmt.Errorf("model %q: %w", name, err)
	}
	return resolved, nil
}

func statusKind(s core.Status) ui.StatusKind {
	switch s {
	case core.StatusPassed:
		return ui.StatusSuccess
	case core.StatusFailed:
		return ui.StatusFailure
	case core.StatusError:
		return ui.StatusError
	case core.StatusSkipped:
		return ui.StatusSkipped
	default:
		return ui.StatusInfo
	}
}

func short(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

// finishEval prints the terminal summary tail after a successful run: the
// matrix summary, the run directory, next-step hints, and the status line.
func finishEval(w io.Writer, st *store.Store, run *core.Run, summary *report.Summary, evalPath string) {
	printSummary(w, summary)
	fmt.Fprintf(w, "\n%s %s\n", ui.Render(ui.Dim, "run:"), st.RunDir(run.ID))
	steps := ui.NewSteps("next:",
		"agore-eval report latest --format html -o report.html",
		fmt.Sprintf("edit %s (try trials: 3) and run eval again", evalPath))
	fmt.Fprintf(w, "\n%s\n", steps.Render())
	kind, text := summaryStatus(summary)
	fmt.Fprintf(w, "\n%s\n", ui.StatusLine(kind, text))
}

// logResult emits one structured log line for a finished result. It is the
// non-TTY progress channel: stdout stays silent so pipes and CI read logs on
// stderr instead of a rendered summary.
func logResult(r core.Result) {
	kv := []any{
		"case", r.CaseID,
		"cell", r.Cell.Label(),
		"status", string(r.Status),
		"latency_ms", r.Usage.LatencyMS,
	}
	if r.Error != "" {
		kv = append(kv, "error", firstLogLine(r.Error))
	}
	switch r.Status {
	case core.StatusFailed:
		log.Warn("result", kv...)
	case core.StatusError:
		log.Error("result", kv...)
	default:
		log.Info("result", kv...)
	}
}

// logRunCompleted emits the single summary line that replaces the TTY matrix
// summary when stdout is not a terminal.
func logRunCompleted(s *report.Summary, runDir string) {
	log.Info("run completed",
		"results", s.Total.Results,
		"passed", s.Total.Passed,
		"failed", s.Total.Failed,
		"errors", s.Total.Errors,
		"skipped", s.Total.Skipped,
		"pass_rate", fmt.Sprintf("%.4f", s.Total.PassRate),
		"cost_usd", fmt.Sprintf("%.4f", s.Total.CostUSD),
		"run", runDir,
	)
}

func firstLogLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func printSummary(w io.Writer, s *report.Summary) {
	headers := []string{"EVALUATION", "RESULTS"}
	for _, spec := range s.Metrics {
		headers = append(headers, spec.Name)
	}
	table := ui.NewTable(headers...)
	table.Right(1)
	for i := range s.Metrics {
		table.Right(i + 2)
	}
	for _, c := range s.Cells {
		row := []string{c.CellLabel, fmt.Sprintf("%d", c.Totals.Results)}
		for _, spec := range s.Metrics {
			row = append(row, report.MetricValue(spec, c.Totals))
		}
		table.Row(row...)
	}
	footer := []string{"TOTAL", fmt.Sprintf("%d", s.Total.Results)}
	for _, spec := range s.Metrics {
		footer = append(footer, report.MetricValue(spec, s.Total))
	}
	table.Footer(footer...)
	fmt.Fprintln(w, table.Render())
}

func summaryStatus(s *report.Summary) (ui.StatusKind, string) {
	t := s.Total
	kind := ui.StatusSuccess
	switch {
	case t.Results == 0:
		kind = ui.StatusInfo
	case t.Errors > 0:
		kind = ui.StatusError
	case t.Failed > 0:
		kind = ui.StatusFailure
	case t.Passed == 0 && t.Skipped > 0:
		kind = ui.StatusSkipped
	}
	parts := []string{fmt.Sprintf("%d passed", t.Passed)}
	if t.Failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", t.Failed))
	}
	if t.Errors > 0 {
		parts = append(parts, fmt.Sprintf("%d errors", t.Errors))
	}
	if t.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", t.Skipped))
	}
	if t.Results == 0 {
		return kind, "no results"
	}
	return kind, strings.Join(parts, " · ")
}

func printModel(w io.Writer, m models.Model) {
	props := ui.NewProperties()
	props.Row("model", m.Provider+"/"+m.ID)
	props.Row("name", m.Name)
	props.Row("context", fmt.Sprintf("%d", m.LimitContext))
	props.Row("output", fmt.Sprintf("%d", m.LimitOutput))
	props.Row("cost", fmt.Sprintf("input %.4f / output %.4f per 1M tokens", m.CostInput, m.CostOutput))
	props.Row("tools", fmt.Sprintf("%v", m.ToolCall))
	props.Row("reasoning", fmt.Sprintf("%v", m.Reasoning))
	fmt.Fprintln(w, props.Render())
}

func loadReportSessions(st *store.Store, run *core.Run, results []core.Result) map[string]*session.Session {
	out := make(map[string]*session.Session, len(results))
	for _, result := range results {
		if result.SessionPath == "" || result.SessionID == "" {
			continue
		}
		path := result.SessionPath
		if !filepath.IsAbs(path) {
			path = filepath.Join(st.RunDir(run.ID), path)
		}
		sess, err := session.Open(path)
		if err != nil {
			continue
		}
		_ = sess.Close()
		out[result.SessionID] = sess
	}
	return out
}

// loadRunCases 读取 run 目录里持久化的 cases.json（runner 在运行时落盘），
// 返回 case ID → spec 的映射；文件缺失或损坏时返回 nil（详情页降级隐藏 expected 段）。
func loadRunCases(st *store.Store, run *core.Run) map[string]core.CaseSpec {
	b, err := os.ReadFile(filepath.Join(st.RunDir(run.ID), "cases.json"))
	if err != nil {
		return nil
	}
	var cases []core.CaseSpec
	if json.Unmarshal(b, &cases) != nil {
		return nil
	}
	out := make(map[string]core.CaseSpec, len(cases))
	for _, c := range cases {
		out[c.ID] = c
	}
	return out
}

func loadReplay(st *store.Store, ref string) (*runner.Replay, error) {
	dir, err := st.Resolve(ref)
	if err != nil {
		return nil, err
	}
	old := store.New(filepath.Dir(dir))
	run, err := old.Load(dir)
	if err != nil {
		return nil, err
	}
	results, err := old.Results(run)
	if err != nil {
		return nil, err
	}
	replay := &runner.Replay{Results: make(map[string]core.Result, len(results)), RunDir: dir}
	for _, result := range results {
		replay.Results[runner.ReplayKey(result.CaseID, result.Cell, result.Trial)] = result
	}
	return replay, nil
}
