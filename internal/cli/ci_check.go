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

func newCICheckCmd(flags *ciContextFlags) *cobra.Command {
	var (
		checkName  string
		status     string
		checkRunID int64
		policyPath string
		conclusion string
		title      string
		message    string
		githubOut  bool
		dryRun     bool
	)
	cmd := &cobra.Command{
		Use:   "check [run|summary.json]",
		Short: "Create or update a GitHub Check Run with evaluation results",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, err := flags.resolve()
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			var summary *report.Summary
			if len(args) == 1 && strings.TrimSpace(args[0]) != "" {
				ref := strings.TrimSpace(args[0])
				if info, statErr := os.Stat(ref); statErr == nil && !info.IsDir() {
					summary, err = ci.LoadSummary(ref)
				} else {
					_, _, summary, _, err = ci.LoadRun(outDir(cmd), ref)
				}
				if err != nil {
					return &ExitError{Code: 2, Err: err}
				}
			}
			var policy *ci.Policy
			if strings.TrimSpace(policyPath) != "" {
				policy, err = ci.LoadPolicy(policyPath)
				if err != nil {
					return &ExitError{Code: 2, Err: err}
				}
			}
			name := strings.TrimSpace(checkName)
			if name == "" && policy != nil {
				name = policy.Check.Name
			}
			if name == "" {
				name = ci.DefaultCheckName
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
			detailsURL := ctx.RunURL
			createReq := ci.CheckRequest{
				Name:       name,
				HeadSHA:    ctx.SHA,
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
			path := fmt.Sprintf("/repos/%s/check-runs", ctx.Repo)
			var payload any = createReq
			if checkRunID > 0 {
				method = "PATCH"
				path = fmt.Sprintf("/repos/%s/check-runs/%d", ctx.Repo, checkRunID)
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
				if strings.TrimSpace(ctx.Repo) == "" {
					return &ExitError{Code: 2, Err: fmt.Errorf("repository is required (--repo or GITHUB_REPOSITORY)")}
				}
				if checkRunID == 0 && strings.TrimSpace(ctx.SHA) == "" {
					return &ExitError{Code: 2, Err: fmt.Errorf("commit SHA is required to create a check run (--sha or GITHUB_SHA)")}
				}
				gh := ci.NewGitHub(ctx)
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
			if err := appendGitHubOutput(githubOut,
				githubOutputPair{"check_run_id", fmt.Sprintf("%d", resultID)},
				githubOutputPair{"check_run_url", resultURL},
				githubOutputPair{"conclusion", resolved},
			); err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&checkName, "check-name", "", "check run name (default: policy check.name or "+ci.DefaultCheckName+")")
	cmd.Flags().StringVar(&status, "status", "completed", "check run status: queued, in_progress, or completed")
	cmd.Flags().Int64Var(&checkRunID, "check-run-id", 0, "existing check run ID to update instead of creating one")
	cmd.Flags().StringVar(&policyPath, "policy", "", "optional gate policy YAML path")
	cmd.Flags().StringVar(&conclusion, "conclusion", "auto", "conclusion: auto, success, failure, neutral, cancelled, or skipped")
	cmd.Flags().StringVar(&title, "title", "", "custom check output title")
	cmd.Flags().StringVar(&message, "message", "", "custom check output message for in-progress or fallback runs")
	cmd.Flags().BoolVar(&githubOut, "github-output", false, "append check_run_id, check_run_url, and conclusion to GITHUB_OUTPUT")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print the request body and rendered summary without calling GitHub")
	return cmd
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
