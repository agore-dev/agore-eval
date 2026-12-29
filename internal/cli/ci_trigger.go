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

func newCITriggerCmd() *cobra.Command {
	var (
		eventName  string
		eventPath  string
		command    string
		label      string
		allowRoles string
		repo       string
		token      string
		apiBase    string
		react      string
		githubOut  bool
		jsonOut    bool
		dryRun     bool
	)
	cmd := &cobra.Command{
		Use:   "trigger",
		Short: "Resolve an on-demand eval trigger from a GitHub event",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			warn := func(msg string) {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", msg)
			}
			resolvedEventName := firstNonEmpty(eventName, os.Getenv("GITHUB_EVENT_NAME"))
			resolvedEventPath := firstNonEmpty(eventPath, os.Getenv("GITHUB_EVENT_PATH"))
			resolvedRepo := firstNonEmpty(repo, os.Getenv("GITHUB_REPOSITORY"))
			resolvedToken := firstNonEmpty(token, firstNonEmptyEnv("GITHUB_TOKEN", "GH_TOKEN"))
			resolvedAPIBase := firstNonEmpty(apiBase, firstNonEmptyEnv("GITHUB_API_URL", ""))
			result, err := ci.ResolveTrigger(cmd.Context(), ci.TriggerOptions{
				EventName:  resolvedEventName,
				EventPath:  resolvedEventPath,
				Command:    command,
				Label:      label,
				AllowRoles: allowRoles,
				Repo:       resolvedRepo,
				Token:      resolvedToken,
				APIBase:    resolvedAPIBase,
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
			if jsonOut {
				b, err := json.MarshalIndent(result, "", "  ")
				if err != nil {
					return &ExitError{Code: 2, Err: err}
				}
				fmt.Fprintln(cmd.OutOrStdout(), string(b))
			} else {
				for _, line := range triggerOutputLines(result) {
					fmt.Fprintln(cmd.OutOrStdout(), line)
				}
			}
			if githubOut {
				target := strings.TrimSpace(os.Getenv("GITHUB_OUTPUT"))
				if target != "" {
					payload := strings.Join(triggerOutputLines(result), "\n") + "\n"
					if err := appendFile(target, []byte(payload)); err != nil {
						return &ExitError{Code: 2, Err: fmt.Errorf("write GITHUB_OUTPUT: %w", err)}
					}
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&eventName, "event-name", "", "GitHub event name (default: $GITHUB_EVENT_NAME)")
	cmd.Flags().StringVar(&eventPath, "event-path", "", "GitHub event JSON path (default: $GITHUB_EVENT_PATH)")
	cmd.Flags().StringVar(&command, "command", "/eval", "PR comment command prefix")
	cmd.Flags().StringVar(&label, "label", "run-eval", "PR label that triggers evaluation")
	cmd.Flags().StringVar(&allowRoles, "allow-roles", ci.DefaultAllowRoles, "comma-separated allowed author_association values")
	cmd.Flags().StringVar(&repo, "repo", "", "repository owner/name (default: $GITHUB_REPOSITORY)")
	cmd.Flags().StringVar(&token, "token", "", "GitHub token (default: $GITHUB_TOKEN or $GH_TOKEN)")
	cmd.Flags().StringVar(&apiBase, "api-base", "", "GitHub API base URL (default: $GITHUB_API_URL or https://api.github.com)")
	cmd.Flags().StringVar(&react, "react", "eyes", "reaction to add to authorized comments; empty disables")
	cmd.Flags().BoolVar(&githubOut, "github-output", false, "append trigger outputs to GITHUB_OUTPUT")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "print the trigger result as JSON")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "resolve the trigger without calling GitHub")
	return cmd
}

func triggerOutputLines(r *ci.TriggerResult) []string {
	yesNo := "false"
	if r.ShouldRun {
		yesNo = "true"
	}
	sanitize := func(s string) string {
		s = strings.ReplaceAll(s, "\r", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		return strings.TrimSpace(s)
	}
	return []string{
		"should_run=" + yesNo,
		"trigger_source=" + sanitize(r.TriggerSource),
		"pr_number=" + fmt.Sprintf("%d", r.PRNumber),
		"head_sha=" + sanitize(r.HeadSHA),
		"head_ref=" + sanitize(r.HeadRef),
		"args=" + sanitize(r.Args),
		"actor=" + sanitize(r.Actor),
		"reason=" + sanitize(r.Reason),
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

func firstNonEmptyEnv(names ...string) string {
	for _, name := range names {
		if name == "" {
			continue
		}
		if v := strings.TrimSpace(os.Getenv(name)); v != "" {
			return v
		}
	}
	return ""
}
