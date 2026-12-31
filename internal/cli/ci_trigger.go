package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/agore-dev/agore-eval/internal/ci"
	"github.com/spf13/cobra"
)

func newCITriggerCmd(flags *ciContextFlags) *cobra.Command {
	var (
		eventName  string
		command    string
		label      string
		allowRoles string
		react      string
		githubOut  bool
		format     string
		dryRun     bool
	)
	cmd := &cobra.Command{
		Use:   "trigger",
		Short: "Resolve an on-demand eval trigger from a GitHub event",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if format != "text" && format != "json" {
				return &ExitError{Code: 2, Err: fmt.Errorf("unsupported format %q (use text or json)", format)}
			}
			warn := func(msg string) {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", msg)
			}
			ctx, err := flags.resolve()
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			resolvedEventName := firstNonEmpty(eventName, os.Getenv("GITHUB_EVENT_NAME"))
			eventPath := firstNonEmpty(ctx.EventPath, os.Getenv("GITHUB_EVENT_PATH"))
			token := ctx.Token
			if token == "" {
				token = ci.ResolveToken(flags.tokenEnv)
			}
			result, err := ci.ResolveTrigger(cmd.Context(), ci.TriggerOptions{
				EventName:  resolvedEventName,
				EventPath:  eventPath,
				Command:    command,
				Label:      label,
				AllowRoles: allowRoles,
				Repo:       ctx.Repo,
				Token:      token,
				APIBase:    ctx.APIURL,
				React:      react,
				DryRun:     dryRun,
				Warn:       warn,
			})
			if err != nil {
				code := 2
				var apiErr *ci.GitHubAPIError
				if errors.As(err, &apiErr) {
					code = 1
				}
				return &ExitError{Code: code, Err: err}
			}
			if format == "json" {
				b, err := json.MarshalIndent(result, "", "  ")
				if err != nil {
					return &ExitError{Code: 2, Err: err}
				}
				fmt.Fprintln(cmd.OutOrStdout(), string(b))
			} else {
				for _, pair := range triggerOutputPairs(result) {
					fmt.Fprintf(cmd.OutOrStdout(), "%s=%s\n", pair.Key, sanitizeOutputValue(pair.Value))
				}
			}
			if err := appendGitHubOutput(githubOut, triggerOutputPairs(result)...); err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&eventName, "event-name", "", "GitHub event name (default: $GITHUB_EVENT_NAME)")
	cmd.Flags().StringVar(&command, "command", "/eval", "PR comment command prefix")
	cmd.Flags().StringVar(&label, "label", "run-eval", "PR label that triggers evaluation")
	cmd.Flags().StringVar(&allowRoles, "allow-roles", ci.DefaultAllowRoles, "comma-separated allowed author_association values")
	cmd.Flags().StringVar(&react, "react", "eyes", "reaction to add to authorized comments; empty disables")
	cmd.Flags().BoolVar(&githubOut, "github-output", false, "append trigger outputs to GITHUB_OUTPUT")
	cmd.Flags().StringVar(&format, "format", "text", "output format: text or json")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "resolve the trigger without calling GitHub")
	return cmd
}

func triggerOutputPairs(r *ci.TriggerResult) []githubOutputPair {
	yesNo := "false"
	if r.ShouldRun {
		yesNo = "true"
	}
	return []githubOutputPair{
		{"should_run", yesNo},
		{"trigger_source", r.TriggerSource},
		{"pr_number", fmt.Sprintf("%d", r.PRNumber)},
		{"head_sha", r.HeadSHA},
		{"head_ref", r.HeadRef},
		{"args", r.Args},
		{"actor", r.Actor},
		{"reason", r.Reason},
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
