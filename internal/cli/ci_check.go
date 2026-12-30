package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/agore-dev/agore-eval/internal/ci"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/spf13/cobra"
)

func newCICheckCmd() *cobra.Command {
	var (
		repo        string
		sha         string
		name        string
		status      string
		checkRunID  int64
		summaryPath string
		policyPath  string
		conclusion  string
		title       string
		message     string
		detailsURL  string
		token       string
		apiBase     string
		githubOut   bool
		dryRun      bool
	)
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Create or update a GitHub Check Run with evaluation results",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			repo = firstNonEmpty(repo, os.Getenv("GITHUB_REPOSITORY"))
			sha = firstNonEmpty(sha, os.Getenv("GITHUB_SHA"))
			token = firstNonEmpty(token, firstNonEmptyEnv("GITHUB_TOKEN", "GH_TOKEN"))
			apiBase = firstNonEmpty(apiBase, firstNonEmptyEnv("GITHUB_API_URL", ""))
			var summary *report.Summary
			if strings.TrimSpace(summaryPath) != "" {
				var err error
				summary, err = ci.LoadSummary(summaryPath)
				if err != nil {
					return &ExitError{Code: 2, Err: err}
				}
			}
			var policy *ci.Policy
			if strings.TrimSpace(policyPath) != "" {
				var err error
				policy, err = ci.LoadPolicy(policyPath)
				if err != nil {
					return &ExitError{Code: 2, Err: err}
				}
			}
			resolved, gateResult, err := ci.ResolveCheckConclusion(status, conclusion, summary, policy)
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			var output *ci.CheckOutput
			if status == "completed" {
				if summary != nil {
					output = ci.RenderSummaryCheckOutput(summary, title)
					if gateResult != nil && gateResult.Conclusion == "failure" && !strings.Contains(output.Summary, "## Gate") {
						output = appendGateSummary(output, policy, gateResult)
					}
				} else {
					output = ci.RenderFallbackCheckOutput(title, message, resolved)
				}
			} else {
				fallbackTitle := strings.TrimSpace(title)
				if fallbackTitle == "" {
					fallbackTitle = name
				}
				body := strings.TrimSpace(message)
				if body == "" {
					if status == "queued" {
						body = "Evaluation queued."
					} else {
						body = "Evaluation in progress."
					}
				}
				output = &ci.CheckOutput{
					Title:   fallbackTitle,
					Summary: ci.TruncateCheckField(body, ci.CheckFieldByteLimit),
					Text:    ci.TruncateCheckField(body, ci.CheckFieldByteLimit),
				}
			}
			if strings.TrimSpace(detailsURL) == "" {
				detailsURL = defaultDetailsURL()
			}
			createReq := ci.CheckRequest{
				Name:       name,
				HeadSHA:    sha,
				DetailsURL: detailsURL,
				Status:     status,
				Output:     output,
			}
			updateReq := ci.CheckUpdate{
				Status:     status,
				DetailsURL: detailsURL,
				Output:     output,
			}
			if status == "completed" {
				createReq.Conclusion = resolved
				updateReq.Conclusion = resolved
			}
			method := "POST"
			path := fmt.Sprintf("/repos/%s/check-runs", repo)
			var payload any = createReq
			if checkRunID > 0 {
				method = "PATCH"
				path = fmt.Sprintf("/repos/%s/check-runs/%d", repo, checkRunID)
				payload = updateReq
			}
			var resultID int64
			var resultURL string
			if dryRun {
				b, err := json.MarshalIndent(payload, "", "  ")
				if err != nil {
					return &ExitError{Code: 2, Err: err}
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%s %s\n%s\n", method, path, b)
				if output != nil {
					fmt.Fprintf(cmd.OutOrStdout(), "\n%s\n\n%s\n", output.Title, output.Summary)
				}
			} else {
				if strings.TrimSpace(repo) == "" {
					return &ExitError{Code: 2, Err: fmt.Errorf("repository is required (--repo or GITHUB_REPOSITORY)")}
				}
				if checkRunID == 0 && strings.TrimSpace(sha) == "" {
					return &ExitError{Code: 2, Err: fmt.Errorf("commit SHA is required to create a check run (--sha or GITHUB_SHA)")}
				}
				gh := ci.NewGitHubClient(repo, token, apiBase)
				if checkRunID > 0 {
					updated, err := gh.UpdateCheck(cmd.Context(), checkRunID, updateReq)
					if err != nil {
						return &ExitError{Code: 1, Err: err}
					}
					resultID = checkRunID
					if updated != nil {
						if updated.ID != 0 {
							resultID = updated.ID
						}
						resultURL = updated.HTMLURL
					}
				} else {
					created, err := gh.CreateCheck(cmd.Context(), createReq)
					if err != nil {
						return &ExitError{Code: 1, Err: err}
					}
					if created != nil {
						resultID = created.ID
						resultURL = created.HTMLURL
					}
				}
				if resultURL != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "check: %s\n", resultURL)
				} else if resultID != 0 {
					fmt.Fprintf(cmd.OutOrStdout(), "check_run_id: %d\n", resultID)
				}
			}
			if githubOut {
				target := strings.TrimSpace(os.Getenv("GITHUB_OUTPUT"))
				if target != "" {
					payload := fmt.Sprintf("check_run_id=%d\ncheck_run_url=%s\nconclusion=%s\n", resultID, sanitizeOutputValue(resultURL), sanitizeOutputValue(resolved))
					if err := appendFile(target, []byte(payload)); err != nil {
						return &ExitError{Code: 2, Err: fmt.Errorf("write GITHUB_OUTPUT: %w", err)}
					}
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "repository owner/name (default: $GITHUB_REPOSITORY)")
	cmd.Flags().StringVar(&sha, "sha", "", "commit SHA (default: $GITHUB_SHA)")
	cmd.Flags().StringVar(&name, "name", "Agore Eval", "check run name")
	cmd.Flags().StringVar(&status, "status", "completed", "check run status: queued, in_progress, or completed")
	cmd.Flags().Int64Var(&checkRunID, "check-run-id", 0, "existing check run ID to update instead of creating one")
	cmd.Flags().StringVar(&summaryPath, "summary", "", "summary.json path")
	cmd.Flags().StringVar(&policyPath, "policy", "", "optional gate policy YAML path")
	cmd.Flags().StringVar(&conclusion, "conclusion", "auto", "conclusion: auto, success, failure, neutral, cancelled, or skipped")
	cmd.Flags().StringVar(&title, "title", "", "custom check output title")
	cmd.Flags().StringVar(&message, "message", "", "custom check output message for in-progress or fallback runs")
	cmd.Flags().StringVar(&detailsURL, "details-url", "", "details URL (default: GitHub Actions run URL)")
	cmd.Flags().StringVar(&token, "token", "", "GitHub token (default: $GITHUB_TOKEN or $GH_TOKEN)")
	cmd.Flags().StringVar(&apiBase, "api-base", "", "GitHub API base URL (default: $GITHUB_API_URL or https://api.github.com)")
	cmd.Flags().BoolVar(&githubOut, "github-output", false, "append check_run_id, check_run_url, and conclusion to GITHUB_OUTPUT")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the request body and rendered summary without calling GitHub")
	return cmd
}

func defaultDetailsURL() string {
	server := strings.TrimRight(strings.TrimSpace(os.Getenv("GITHUB_SERVER_URL")), "/")
	repo := strings.TrimSpace(os.Getenv("GITHUB_REPOSITORY"))
	runID := strings.TrimSpace(os.Getenv("GITHUB_RUN_ID"))
	if server == "" || repo == "" || runID == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s/actions/runs/%s", server, repo, runID)
}

func appendGateSummary(output *ci.CheckOutput, policy *ci.Policy, result *ci.GateResult) *ci.CheckOutput {
	if output == nil || policy == nil || result == nil {
		return output
	}
	gateText := "\n\n## Gate\n\n" + ci.GateText(policy, result)
	output.Summary = ci.TruncateCheckField(output.Summary+gateText, ci.CheckFieldByteLimit)
	output.Text = ci.TruncateCheckField(output.Text+gateText, ci.CheckFieldByteLimit)
	return output
}
