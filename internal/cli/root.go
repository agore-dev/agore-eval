package cli

import (
	"context"
	"errors"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/cache"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/runner"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/store"
	"github.com/agore-dev/agore-eval/internal/ui"
	"github.com/charmbracelet/fang"
	"github.com/spf13/cobra"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

func NewRootCmd() *cobra.Command {
	root := &cobra.Command{Use: "agore-eval", Short: "Black-box model and agent evaluation harness",
		Long: "agore-eval runs a reusable Benchmark against a matrix of agents, models, skills, and MCP servers,\nscores every case, and stores reproducible run artifacts."}
	root.PersistentFlags().String("out", "runs", "directory for run artifacts")
	root.PersistentFlags().Bool("no-color", false, "disable color output")
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		noColor, _ := cmd.Flags().GetBool("no-color")
		ui.Init(noColor)
		return nil
	}
	root.AddCommand(newEvalCmd(), newInitCmd(), newInspectCmd(), newReportCmd(), newModelsCmd(), newBenchmarkCmd(), newCICmd(), newCacheCmd(), newVersionCmd())
	return root
}

type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string { return e.Err.Error() }
func (e *ExitError) Unwrap() error { return e.Err }
func Execute() {
	err := fang.Execute(context.Background(), NewRootCmd(), fang.WithVersion(Version), fang.WithCommit(Commit))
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
func parseCacheMode(raw string, noCache bool) (cache.Mode, error) {
	if noCache { return cache.ModeOff, nil }
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "on", "": return cache.ModeReadWrite, nil
	case "off": return cache.ModeOff, nil
	case "read": return cache.ModeRead, nil
	case "refresh": return cache.ModeRefresh, nil
	case "rollout": return cache.ModeRollout, nil
	default:
		return "", fmt.Errorf("invalid --cache value %q (valid values: on, off, read, refresh, rollout)", raw)
	}
}
func newEvalCmd() *cobra.Command {
	var concurrency, trials, limit, maxSteps int
	var filter, replay string
	var cacheFlag string
	var noCache bool
	var offline, keepWorkspace, quiet bool
	var githubStepSummary, githubOutput bool
	cmd := &cobra.Command{Use: "eval <evaluation.yaml>", Short: "Run an Evaluation and persist its results", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			mode, err := parseCacheMode(cacheFlag, noCache)
			if err != nil { return err }
			ld, err := config.Load(args[0])
			if err != nil {
				return err
			}
			if maxSteps < 0 {
				return fmt.Errorf("--max-steps must be >= 0")
			}
			if !cmd.Flags().Changed("concurrency") && ld.Evaluation != nil {
				concurrency = ld.Evaluation.Concurrency
			}
			var re *regexp.Regexp
			if filter != "" {
				if re, err = regexp.Compile(filter); err != nil {
					return fmt.Errorf("invalid --filter: %w", err)
				}
			}
			ttlText := ""
			salt := ""
			if ld.Evaluation != nil {
				ttlText, salt = ld.Evaluation.Cache.TTL, ld.Evaluation.Cache.Salt
			}
			if v := strings.TrimSpace(os.Getenv("AGORE_EVAL_CACHE_TTL")); v != "" { ttlText = v }
			if v := os.Getenv("AGORE_EVAL_CACHE_SALT"); v != "" { salt = v }
			ttl, err := cache.ParseDuration(ttlText)
			if err != nil { return fmt.Errorf("invalid cache ttl %q: %w", ttlText, err) }
			if ttl < 0 { return fmt.Errorf("cache ttl must be non-negative") }
			cacheObj, err := cache.Open(cache.Options{Dir: cache.ResolveDir(""), Mode: mode, Scope: cache.ScopeAll, TTL: ttl, Salt: salt})
			if err != nil { return err }
			catalog, err := loadCatalogFor(ctx, ld, offline)
			if err != nil {
				return err
			}
			st := store.New(outDir(cmd))
			var replayData *runner.Replay
			if replay != "" {
				if replayData, err = loadReplay(st, replay); err != nil {
					return err
				}
			}
			cells, _ := ld.Plan()
			run, results, err := runWithProgress(ctx, cells, ui.Interactive() && replay == "", quiet, func(runCtx context.Context, onPlan func(int), onResult func(core.Result)) (*core.Run, []core.Result, error) {
				return runner.Run(runCtx, runner.Options{Loaded: ld, Store: st, Catalog: catalog, Cache: cacheObj, Concurrency: concurrency, Trials: trials, Filter: re, Limit: limit, MaxSteps: maxSteps, Replay: replayData, KeepWorkspace: keepWorkspace, OnPlan: onPlan, Progress: onResult})
			})
			if err != nil {
				return &ExitError{Code: 1, Err: err}
			}
			summary := report.Build(run, results)
			summary.Sessions = loadReportSessions(st, run, results)
			summary.RefreshComparisons()
			if b, e := report.JSON(summary); e == nil {
				_, _ = st.WriteFile(run, "summary.json", b)
			}
			_, _ = st.WriteFile(run, "report.md", report.Markdown(summary))
			_, _ = st.WriteFile(run, "report.html", report.HTML(summary))
			finishEval(cmd.OutOrStdout(), st, run, summary, args[0])
			if err := appendGitHubStepSummary(githubStepSummary, summary); err != nil {
				return err
			}
			if err := appendGitHubOutput(githubOutput, run, st.RunDir(run.ID)); err != nil {
				return err
			}
			return nil
		}}
	cmd.Flags().IntVar(&concurrency, "concurrency", 0, "maximum parallel results (overrides eval.yaml concurrency; default: CPU count, capped at 8)")
	cmd.Flags().IntVar(&trials, "trials", 0, "override trials per case")
	cmd.Flags().StringVar(&filter, "filter", "", "only run cases whose id or tags match this regexp")
	cmd.Flags().IntVar(&limit, "limit", 0, "run only the first N cases after filtering (smoke tests only)")
	cmd.Flags().IntVar(&maxSteps, "max-steps", 0, "override max_steps for all builtin agents when > 0")
	cmd.Flags().StringVar(&replay, "replay", "", "replay recorded results from a run instead of executing agents")
	cmd.Flags().StringVar(&cacheFlag, "cache", "on", "cache mode: on, off, read, refresh, or rollout")
	cmd.Flags().BoolVar(&noCache, "no-cache", false, "disable cache reads and writes (equivalent to --cache=off)")
	cmd.Flags().BoolVar(&offline, "offline", false, "use only the cached models.dev catalog")
	cmd.Flags().BoolVar(&keepWorkspace, "keep-workspace", false, "keep case workspaces after the run")
	cmd.Flags().BoolVar(&quiet, "quiet", false, "suppress progress output")
	cmd.Flags().BoolVar(&githubStepSummary, "github-step-summary", false, "append the Markdown summary to GITHUB_STEP_SUMMARY")
	cmd.Flags().BoolVar(&githubOutput, "github-output", false, "append run-id and run-dir outputs to GITHUB_OUTPUT")
	ciAlias := newCICmd()
	ciAlias.Use = "ci"
	ciAlias.Hidden = false
	cmd.AddCommand(ciAlias)
	return cmd
}
func newInitCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{Use: "init", Short: "Scaffold a runnable single-file starter Evaluation", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := os.Stat("eval.yaml"); err == nil && !force {
				return fmt.Errorf("eval.yaml already exists (use --force to overwrite)")
			}
			if err := os.WriteFile("eval.yaml", []byte(initEvalYAML), 0o644); err != nil {
				return fmt.Errorf("write eval.yaml: %w", err)
			}
			w := cmd.OutOrStdout()
			fmt.Fprintln(w, ui.Tree(".", "eval.yaml"), "\nnext:")
			for _, s := range []string{"agore-eval inspect eval.yaml", "agore-eval eval eval.yaml", "agore-eval report latest --format html -o report.html"} {
				fmt.Fprintf(w, "  → %s\n", s)
			}
			fmt.Fprintf(w, "\n%s\n", ui.StatusLine(ui.StatusSuccess, "created eval.yaml"))
			return nil
		}}
	cmd.Flags().BoolVar(&force, "force", false, "overwrite existing eval.yaml")
	return cmd
}

const initEvalYAML = `name: first-eval
version: "1"
description: My first agore-eval evaluation
trials: 1
agents:
  solver:
    driver: builtin
    instruction: |
      You are an evaluation agent. Work only in the workspace.
      Use tools when needed. When finished, output the final answer only.
    tools: [read_file, write_file, list_dir]
    limits:
      timeout_s: 120
      max_steps: 10
models:
  mock:
    protocol: mock
    script:
      - tool: list_dir
        args: {path: "."}
      - text: "workspace listed"
benchmark:
  name: first
  cases:
    - id: list-workspace
      input: "List the workspace, then report that it was listed."
  scorers:
    - ref: contains
      args: {text: "workspace listed"}
  metrics: [pass_rate, mean_score, latency_ms]
base:
  agent: solver
  model: mock
`

func newReportCmd() *cobra.Command {
	var format, output, templatePath string
	var githubStepSummary, githubOutput bool
	cmd := &cobra.Command{Use: "report <run-id|run-dir|latest>", Short: "Render a report from a stored run", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st := store.New(outDir(cmd))
			run, err := st.Load(args[0])
			if err != nil {
				return err
			}
			runDir, err := st.Resolve(args[0])
			if err != nil {
				return err
			}
			results, err := st.Results(run)
			if err != nil {
				return err
			}
			summary := report.Build(run, results)
			summary.Sessions = loadReportSessions(st, run, results)
			summary.RefreshComparisons()
			var b []byte
			switch strings.ToLower(format) {
			case "md", "markdown":
				if output == "" || output == "-" {
					b = report.MarkdownSummary(summary)
				} else {
					b = report.Markdown(summary)
				}
			case "html":
				if templatePath != "" {
					tpl, err := os.ReadFile(templatePath)
					if err != nil {
						return fmt.Errorf("read html template: %w", err)
					}
					b = report.HTMLWithTemplate(summary, string(tpl))
				} else {
					b = report.HTML(summary)
				}
			case "json":
				if b, err = report.JSON(summary); err != nil {
					return err
				}
			case "junit", "xml":
				b = report.JUnit(run, results)
			default:
				return fmt.Errorf("unknown --format %q (use md, html, json, junit)", format)
			}
			if output == "" || output == "-" {
				if _, err = cmd.OutOrStdout().Write(b); err != nil {
					return err
				}
			} else {
				if info, e := os.Stat(output); e == nil && info.IsDir() {
					output = filepath.Join(output, "report."+extFor(format))
				}
				if err := os.WriteFile(output, b, 0o644); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", output)
			}
			if err := appendGitHubStepSummary(githubStepSummary, summary); err != nil {
				return err
			}
			if err := appendGitHubOutput(githubOutput, run, runDir); err != nil {
				return err
			}
			return nil
		}}
	cmd.Flags().StringVar(&format, "format", "md", "output format: md, html, json, junit")
	cmd.Flags().StringVarP(&output, "output", "o", "", "write to a file instead of stdout")
	cmd.Flags().StringVar(&templatePath, "template", "", "custom self-contained HTML template for --format html (e.g. web/report/dist/index.html)")
	cmd.Flags().BoolVar(&githubStepSummary, "github-step-summary", false, "append the Markdown summary to GITHUB_STEP_SUMMARY")
	cmd.Flags().BoolVar(&githubOutput, "github-output", false, "append run-id and run-dir outputs to GITHUB_OUTPUT")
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
	}
	return "md"
}
func newModelsCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "models", Short: "Inspect the models.dev catalog"}
	cmd.AddCommand(newModelsShowCmd(), newModelsRefreshCmd())
	return cmd
}
func newModelsShowCmd() *cobra.Command {
	var provider, query string
	var limit int
	cmd := &cobra.Command{Use: "show [query]", Short: "Show providers and models from models.dev", Args: cobra.MaximumNArgs(1),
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
					t := ui.NewTable("PROPERTY", "VALUE")
					t.Row("model", m.Provider+"/"+m.ID)
					t.Row("name", m.Name)
					t.Row("context", fmt.Sprintf("%d", m.LimitContext))
					t.Row("output", fmt.Sprintf("%d", m.LimitOutput))
					t.Row("cost", fmt.Sprintf("input %.4f / output %.4f per 1M tokens", m.CostInput, m.CostOutput))
					fmt.Fprintln(w, t.Render())
					return nil
				}
			}
			table := ui.NewTable("PROVIDER", "MODEL", "CONTEXT", "INPUT/M", "OUTPUT/M").Right(2, 3, 4)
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
		}}
	cmd.Flags().StringVar(&provider, "provider", "", "filter by provider id")
	cmd.Flags().IntVar(&limit, "limit", 50, "maximum rows (0 = all)")
	return cmd
}
func newModelsRefreshCmd() *cobra.Command {
	return &cobra.Command{Use: "refresh", Short: "Fetch the latest models.dev catalog", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			catalog, err := models.Refresh(cmd.Context())
			if err != nil {
				return err
			}
			path, _ := models.CachePath()
			t := ui.NewTable("PROPERTY", "VALUE")
			t.Row("providers", fmt.Sprint(len(catalog.Providers)))
			t.Row("models", fmt.Sprint(len(catalog.Models)))
			t.Row("cache", path)
			fmt.Fprintln(cmd.OutOrStdout(), t.Render(), "\n"+ui.StatusLine(ui.StatusSuccess, "catalog refreshed"))
			return nil
		}}
}
func newVersionCmd() *cobra.Command {
	return &cobra.Command{Use: "version", Short: "Print version information", Args: cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "agore-eval %s (commit %s, built %s)\n", Version, Commit, Date)
		}}
}
func loadCatalog(ctx context.Context, offline bool) (*models.Catalog, error) {
	if offline {
		c, _, err := models.LoadCached()
		if err != nil {
			fmt.Fprintln(os.Stderr, "warning: no cached models.dev catalog; custom model definitions must be complete")
			return nil, nil
		}
		return c, nil
	}
	c, err := models.Load(ctx)
	if err == nil {
		return c, nil
	}
	if cached, _, cerr := models.LoadCached(); cerr == nil {
		fmt.Fprintf(os.Stderr, "warning: models.dev refresh failed (%v); using cache\n", err)
		return cached, nil
	}
	fmt.Fprintf(os.Stderr, "warning: models.dev unavailable (%v); custom model definitions must be complete\n", err)
	return nil, nil
}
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
		if m.BaseURL == "" || m.Protocol == "" {
			return true
		}
	}
	return false
}
func finishEval(w io.Writer, st *store.Store, run *core.Run, summary *report.Summary, evalPath string) {
	printSummary(w, summary)
	fmt.Fprintf(w, "\n%s %s\n", ui.Render(ui.Dim, "run:"), st.RunDir(run.ID))
	fmt.Fprintf(w, "\n%s\n  → %s\n  → %s\n", ui.Render(ui.Dim, "next:"), "agore-eval report latest --format html -o report.html", fmt.Sprintf("edit %s (try trials: 3) and run eval again", evalPath))
	kind, text := summaryStatus(summary)
	fmt.Fprintf(w, "\n%s\n", ui.StatusLine(kind, text))
}
func printSummary(w io.Writer, s *report.Summary) {
	headers := append([]string{"EVALUATION", "RESULTS"}, s.Metrics...)
	t := ui.NewTable(headers...).Right(1)
	for i := range s.Metrics {
		t.Right(i + 2)
	}
	for _, c := range s.Cells {
		row := []string{c.CellLabel, fmt.Sprintf("%d", c.Totals.Results)}
		for _, m := range s.Metrics {
			row = append(row, report.CellMetricValue(m, c))
		}
		t.Row(row...)
	}
	footer := []string{"TOTAL", fmt.Sprintf("%d", s.Total.Results)}
	for _, m := range s.Metrics {
		footer = append(footer, report.MetricValue(m, s))
	}
	t.Footer(footer...)
	fmt.Fprintln(w, t.Render())
	fmt.Fprintln(w, report.CacheText(s.Total))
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
func loadReportSessions(st *store.Store, run *core.Run, results []core.Result) map[string]*session.Session {
	out := make(map[string]*session.Session, len(results))
	for _, res := range results {
		if res.SessionPath == "" || res.SessionID == "" {
			continue
		}
		p := res.SessionPath
		if !filepath.IsAbs(p) {
			p = filepath.Join(st.RunDir(run.ID), p)
		}
		sess, err := session.Read(p)
		if err != nil {
			continue
		}
		_ = sess.Close()
		out[res.SessionID] = sess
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
	for _, r := range results {
		replay.Results[runner.ReplayKey(r.CaseID, r.Cell, r.Trial)] = r
	}
	return replay, nil
}
