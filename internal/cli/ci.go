package cli

import (
	"fmt"
	"github.com/agore-dev/agore-eval/internal/ci"
	"github.com/spf13/cobra"
	"os"
	"path/filepath"
)

func newCICmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ci",
		Short: "CI gate and pull request report helpers",
	}
	flags := &ciContextFlags{tokenEnv: "GITHUB_TOKEN"}
	pf := cmd.PersistentFlags()
	pf.StringVar(&flags.repo, "repo", "", "repository owner/name; implies GitHub reporting (default: detected CI repository)")
	pf.StringVar(&flags.sha, "sha", "", "commit SHA (default: event or detected CI revision)")
	pf.StringVar(&flags.eventPath, "event-path", "", "GitHub event JSON path; implies GitHub reporting (default: GITHUB_EVENT_PATH)")
	pf.StringVar(&flags.tokenEnv, "token-env", "GITHUB_TOKEN", "environment variable holding the GitHub token (falls back to GH_TOKEN for the default GITHUB_TOKEN)")
	pf.StringVar(&flags.apiURL, "api-url", "", "GitHub API base URL (default: GITHUB_API_URL or https://api.github.com)")
	pf.StringVar(&flags.detailsURL, "details-url", "", "URL for the run details (default: event or detected CI variables)")
	cmd.AddCommand(newCIGateCmd(flags), newCICommentCmd(flags), newCITriggerCmd(flags), newCICheckCmd(flags))
	return cmd
}

type ciContextFlags struct {
	repo       string
	sha        string
	pr         int
	detailsURL string
	eventPath  string
	tokenEnv   string
	apiURL     string
}

func (f *ciContextFlags) resolve() (*ci.Context, error) {
	return ci.ResolveContext(ci.ContextOptions{
		Repo:      f.repo,
		SHA:       f.sha,
		PR:        f.pr,
		RunURL:    f.detailsURL,
		EventPath: f.eventPath,
		TokenEnv:  f.tokenEnv,
		APIURL:    f.apiURL,
	})
}
func newCIGateCmd(flags *ciContextFlags) *cobra.Command {
	var (
		policyPath string
		checkName  string
		checkRunID int64
		format     string
	)
	cmd := &cobra.Command{
		Use:   "gate [run]",
		Short: "Evaluate a gate policy and report the result to the detected CI",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := "latest"
			if len(args) > 0 {
				ref = args[0]
			}
			if policyPath == "" {
				policyPath = filepath.Join(".agore", "gate.yaml")
			}
			if format != "text" && format != "json" {
				return &ExitError{Code: 2, Err: fmt.Errorf("unsupported format %q (use text or json)", format)}
			}
			p, err := ci.LoadPolicy(policyPath)
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			run, _, summary, _, err := ci.LoadRun(outDir(cmd), ref)
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			result, err := ci.EvaluateSummary(p, summary)
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			ctx, err := flags.resolve()
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			var checkID int64
			var checkURL string
			if ctx.GitHubEnabled() {
				gh := ci.NewGitHub(ctx)
				name := checkName
				if name == "" {
					name = p.Check.Name
				}
				if ctx.SHA == "" {
					return &ExitError{Code: 2, Err: fmt.Errorf("check run requires a SHA; set --sha or use a GitHub event")}
				}
				if checkRunID == 0 {
					created, err := gh.CreateCheck(cmd.Context(), ci.CheckRequest{
						Name:       name,
						HeadSHA:    ctx.SHA,
						DetailsURL: ctx.RunURL,
						ExternalID: run.ID,
						Status:     "in_progress",
					})
					if err != nil {
						return &ExitError{Code: 1, Err: err}
					}
					checkID = created.ID
				} else {
					checkID = checkRunID
				}
				output := ci.CheckOutputFor(p, result, policyPath)
				updated, err := gh.UpdateCheck(cmd.Context(), checkID, ci.CheckUpdate{
					Status:     "completed",
					Conclusion: result.Conclusion,
					DetailsURL: ctx.RunURL,
					Output:     output,
				})
				if err != nil {
					return &ExitError{Code: 1, Err: err}
				}
				checkURL = updated.HTMLURL
			}
			switch format {
			case "json":
				b, err := ci.GateJSON(ctx.Provider, result, checkID, checkURL)
				if err != nil {
					return &ExitError{Code: 2, Err: err}
				}
				fmt.Fprintln(cmd.OutOrStdout(), string(b))
			default:
				fmt.Fprint(cmd.OutOrStdout(), ci.GateText(p, result))
				if checkURL != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "check: %s\n", checkURL)
				} else if ctx.InCI() {
					fmt.Fprintf(cmd.OutOrStdout(), "provider: %s (local output)\n", ctx.Provider)
				}
			}
			if result.Conclusion == "failure" {
				return &ExitError{Code: 1, Err: fmt.Errorf("gate failed")}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&policyPath, "policy", "", "gate policy path (default: .agore/gate.yaml)")
	cmd.Flags().StringVar(&checkName, "check-name", "", "check run name (default: policy check.name or "+ci.DefaultCheckName+")")
	cmd.Flags().Int64Var(&checkRunID, "check-run-id", 0, "update an existing check run instead of creating one")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	return cmd
}
func newCICommentCmd(flags *ciContextFlags) *cobra.Command {
	var (
		marker    string
		reportURL string
		dryRun    bool
		output    string
	)
	cmd := &cobra.Command{
		Use:   "comment [run]",
		Short: "Create or update a simple pull request report comment",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := "latest"
			if len(args) > 0 {
				ref = args[0]
			}
			run, results, summary, _, err := ci.LoadRun(outDir(cmd), ref)
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			ctx, err := flags.resolve()
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			github := ctx.GitHubEnabled()
			if !dryRun && github {
				if err := ctx.ResolvePR(cmd.Context()); err != nil {
					return &ExitError{Code: 1, Err: err}
				}
				if ctx.PR == 0 {
					return &ExitError{Code: 2, Err: fmt.Errorf("pull request number is required; set --pr or provide a pull_request/workflow_run event")}
				}
			}
			body := ci.RenderComment(run, summary, results, ci.CommentOptions{
				Marker:    marker,
				RunURL:    ctx.RunURL,
				ReportURL: reportURL,
			})
			if output != "" {
				if err := os.WriteFile(output, []byte(body), 0o644); err != nil {
					return &ExitError{Code: 1, Err: err}
				}
				fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", output)
			}
			if dryRun || !github {
				if output == "" {
					fmt.Fprint(cmd.OutOrStdout(), body)
				}
				return nil
			}
			gh := ci.NewGitHub(ctx)
			comment, updated, err := ci.UpsertComment(cmd.Context(), gh, ctx.PR, marker, body)
			if err != nil {
				return &ExitError{Code: 1, Err: err}
			}
			if updated {
				fmt.Fprintf(cmd.OutOrStdout(), "updated comment %s\n", comment.HTMLURL)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "created comment %s\n", comment.HTMLURL)
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&flags.pr, "pr", 0, "pull request number (default: event or API lookup)")
	cmd.Flags().StringVar(&marker, "marker", "<!-- agore-eval-report:v1 -->", "comment marker used for updates")
	cmd.Flags().StringVar(&reportURL, "report-url", "", "full report URL")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "render the comment without calling GitHub")
	cmd.Flags().StringVarP(&output, "output", "o", "", "write the rendered comment to a file")
	return cmd
}
