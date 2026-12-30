package ci

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode"
)

const DefaultAllowRoles = "OWNER,MEMBER,COLLABORATOR"

type TriggerOptions struct {
	EventName  string
	EventPath  string
	Command    string
	Label      string
	AllowRoles string
	Repo       string
	Token      string
	APIBase    string
	React      string
	DryRun     bool
	Warn       func(string)
}

type GitHubAPIError struct{ Err error }

func (e *GitHubAPIError) Error() string { return e.Err.Error() }
func (e *GitHubAPIError) Unwrap() error { return e.Err }

type TriggerResult struct {
	ShouldRun     bool   `json:"should_run"`
	TriggerSource string `json:"trigger_source"`
	PRNumber      int    `json:"pr_number"`
	HeadSHA       string `json:"head_sha"`
	HeadRef       string `json:"head_ref"`
	Args          string `json:"args"`
	Actor         string `json:"actor"`
	Reason        string `json:"reason"`
}

type triggerEvent struct {
	Action string `json:"action"`
	Issue  *struct {
		Number      int `json:"number"`
		PullRequest *struct {
			Number int `json:"number"`
		} `json:"pull_request"`
	} `json:"issue"`
	Comment *struct {
		ID                int64  `json:"id"`
		Body              string `json:"body"`
		AuthorAssociation string `json:"author_association"`
		User              *struct {
			Login string `json:"login"`
		} `json:"user"`
	} `json:"comment"`
	Label *struct {
		Name string `json:"name"`
	} `json:"label"`
	PullRequest *struct {
		Number int    `json:"number"`
		State  string `json:"state"`
		Head   struct {
			SHA string `json:"sha"`
			Ref string `json:"ref"`
		} `json:"head"`
		User *struct {
			Login string `json:"login"`
		} `json:"user"`
	} `json:"pull_request"`
	Inputs     map[string]json.RawMessage `json:"inputs"`
	Repository *struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	Sender *struct {
		Login string `json:"login"`
	} `json:"sender"`
}

func ResolveTrigger(ctx context.Context, opts TriggerOptions) (*TriggerResult, error) {
	if opts.Command == "" {
		opts.Command = "/eval"
	}
	if opts.Label == "" {
		opts.Label = "run-eval"
	}
	if opts.AllowRoles == "" {
		opts.AllowRoles = DefaultAllowRoles
	}
	if opts.APIBase == "" {
		opts.APIBase = "https://api.github.com"
	}
	res := &TriggerResult{TriggerSource: "none"}
	eventName := strings.TrimSpace(opts.EventName)
	if eventName == "" {
		res.Reason = "no GitHub event name was provided"
		return res, nil
	}
	b, err := os.ReadFile(opts.EventPath)
	if err != nil {
		return nil, fmt.Errorf("read event payload: %w", err)
	}
	var event triggerEvent
	if err := json.Unmarshal(b, &event); err != nil {
		return nil, fmt.Errorf("parse event payload: %w", err)
	}
	switch eventName {
	case "issue_comment":
		return resolveCommentTrigger(ctx, opts, &event, res)
	case "pull_request", "pull_request_target":
		return resolveLabelTrigger(opts, &event, res), nil
	case "workflow_dispatch":
		return resolveDispatchTrigger(opts, &event, res), nil
	default:
		res.Reason = fmt.Sprintf("unsupported event %q", eventName)
		return res, nil
	}
}

func resolveCommentTrigger(ctx context.Context, opts TriggerOptions, event *triggerEvent, res *TriggerResult) (*TriggerResult, error) {
	res.TriggerSource = "comment"
	if event.Comment != nil && event.Comment.User != nil {
		res.Actor = strings.TrimSpace(event.Comment.User.Login)
	}
	if res.Actor == "" && event.Sender != nil {
		res.Actor = strings.TrimSpace(event.Sender.Login)
	}
	if event.Issue != nil {
		res.PRNumber = event.Issue.Number
	}
	if event.PullRequest != nil && res.PRNumber == 0 {
		res.PRNumber = event.PullRequest.Number
	}
	if event.Action != "created" {
		res.Reason = fmt.Sprintf("comment action %q is ignored; only created comments trigger evaluation", event.Action)
		return res, nil
	}
	if event.Issue == nil || event.Issue.PullRequest == nil {
		res.Reason = "issue comment is not on a pull request"
		return res, nil
	}
	if res.PRNumber == 0 {
		res.PRNumber = event.Issue.Number
	}
	if event.Comment == nil {
		res.Reason = "event payload has no comment"
		return res, nil
	}
	args, ok := ParseTriggerCommand(event.Comment.Body, opts.Command)
	if !ok {
		res.Reason = fmt.Sprintf("comment does not contain a standalone %s command", opts.Command)
		return res, nil
	}
	res.Args = args
	allowed := parseAllowedRoles(opts.AllowRoles)
	role := strings.ToUpper(strings.TrimSpace(event.Comment.AuthorAssociation))
	if !allowed[role] {
		if role == "" {
			role = "NONE"
		}
		res.Reason = fmt.Sprintf("author association %s is not allowed (allowed: %s)", role, strings.Join(sortedRoles(allowed), ","))
		return res, nil
	}
	if opts.DryRun {
		res.ShouldRun = true
		res.Reason = fmt.Sprintf("comment matched %s and author association %s is allowed (dry-run: skipped GitHub API calls)", opts.Command, role)
		return res, nil
	}
	repo := strings.TrimSpace(opts.Repo)
	if repo == "" && event.Repository != nil {
		repo = strings.TrimSpace(event.Repository.FullName)
	}
	if repo == "" {
		return nil, fmt.Errorf("repository is required to resolve pull request context")
	}
	gh := NewGitHubClient(repo, opts.Token, opts.APIBase)
	if event.Comment.ID != 0 && strings.TrimSpace(opts.React) != "" {
		if err := gh.AddCommentReaction(ctx, event.Comment.ID, strings.TrimSpace(opts.React)); err != nil {
			warnTrigger(opts, fmt.Sprintf("add comment reaction: %v", err))
		}
	}
	pr, err := gh.GetPullRequest(ctx, res.PRNumber)
	if err != nil {
		return nil, &GitHubAPIError{Err: fmt.Errorf("fetch pull request #%d: %w", res.PRNumber, err)}
	}
	res.PRNumber = pr.Number
	res.HeadSHA = pr.Head.SHA
	res.HeadRef = pr.Head.Ref
	if !strings.EqualFold(pr.State, "open") {
		state := pr.State
		if state == "" {
			state = "unknown"
		}
		res.ShouldRun = false
		res.Reason = fmt.Sprintf("pull request #%d is %s; only open pull requests trigger evaluation", res.PRNumber, state)
		return res, nil
	}
	res.ShouldRun = true
	res.Reason = fmt.Sprintf("comment matched %s and author association %s is allowed", opts.Command, role)
	return res, nil
}

func resolveLabelTrigger(opts TriggerOptions, event *triggerEvent, res *TriggerResult) *TriggerResult {
	res.TriggerSource = "label"
	if event.Sender != nil {
		res.Actor = strings.TrimSpace(event.Sender.Login)
	}
	if event.PullRequest != nil {
		res.PRNumber = event.PullRequest.Number
		res.HeadSHA = event.PullRequest.Head.SHA
		res.HeadRef = event.PullRequest.Head.Ref
		if res.Actor == "" && event.PullRequest.User != nil {
			res.Actor = strings.TrimSpace(event.PullRequest.User.Login)
		}
	}
	if event.Action != "labeled" {
		res.Reason = fmt.Sprintf("pull_request action %q is ignored; only labeled events trigger evaluation", event.Action)
		return res
	}
	label := ""
	if event.Label != nil {
		label = event.Label.Name
	}
	if label != opts.Label {
		res.Reason = fmt.Sprintf("label %q does not match trigger label %q", label, opts.Label)
		return res
	}
	if event.PullRequest == nil || event.PullRequest.Number == 0 {
		res.Reason = "event payload has no pull request"
		return res
	}
	if !strings.EqualFold(event.PullRequest.State, "open") {
		state := strings.TrimSpace(event.PullRequest.State)
		if state == "" {
			state = "unknown"
		}
		res.ShouldRun = false
		res.Reason = fmt.Sprintf("pull request #%d is %s; only open pull requests trigger evaluation", event.PullRequest.Number, state)
		return res
	}
	res.ShouldRun = true
	res.Reason = fmt.Sprintf("label %q matched", opts.Label)
	return res
}

func resolveDispatchTrigger(opts TriggerOptions, event *triggerEvent, res *TriggerResult) *TriggerResult {
	res.TriggerSource = "dispatch"
	res.ShouldRun = true
	res.HeadSHA = strings.TrimSpace(os.Getenv("GITHUB_SHA"))
	res.HeadRef = strings.TrimSpace(os.Getenv("GITHUB_REF_NAME"))
	if event.Sender != nil {
		res.Actor = strings.TrimSpace(event.Sender.Login)
	}
	rawPR := inputValue(event.Inputs, "pr_number")
	if rawPR != "" {
		if n, err := strconv.Atoi(strings.TrimSpace(rawPR)); err == nil && n > 0 {
			res.PRNumber = n
		}
	}
	var parts []string
	for _, key := range []string{"args", "skill", "targets"} {
		if v := strings.TrimSpace(inputValue(event.Inputs, key)); v != "" {
			parts = append(parts, v)
		}
	}
	res.Args = strings.Join(parts, " ")
	res.Reason = "workflow_dispatch trigger"
	return res
}

func inputValue(inputs map[string]json.RawMessage, key string) string {
	raw, ok := inputs[key]
	if !ok || len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var v any
	if err := json.Unmarshal(raw, &v); err == nil && v != nil {
		return fmt.Sprint(v)
	}
	return strings.Trim(string(raw), `"`)
}

func stripHTMLComments(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if strings.HasPrefix(s[i:], "<!--") {
			rest := s[i+4:]
			end := strings.Index(rest, "-->")
			var comment string
			if end < 0 {
				comment = s[i:]
				i = len(s)
			} else {
				comment = s[i : i+4+end+3]
				i += 4 + end + 3
			}
			for j := 0; j < len(comment); j++ {
				if comment[j] == '\n' {
					b.WriteByte('\n')
				} else {
					b.WriteByte(' ')
				}
			}
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func ParseTriggerCommand(body, command string) (string, bool) {
	if command == "" {
		return "", false
	}
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	body = stripHTMLComments(body)
	inFence := false
	fence := ""
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if !inFence {
			if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
				fence = line[:3]
				inFence = true
				continue
			}
		} else if strings.HasPrefix(line, fence) {
			inFence = false
			fence = ""
			continue
		}
		if inFence {
			continue
		}
		if strings.HasPrefix(line, ">") {
			continue
		}
		if !strings.HasPrefix(line, command) {
			continue
		}
		rest := line[len(command):]
		if rest != "" {
			r, _ := utf8FirstRune(rest)
			if !unicode.IsSpace(r) {
				continue
			}
		}
		return strings.TrimSpace(rest), true
	}
	return "", false
}

func utf8FirstRune(s string) (rune, int) {
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 0
}

func parseAllowedRoles(raw string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		role := strings.ToUpper(strings.TrimSpace(part))
		if role != "" {
			out[role] = true
		}
	}
	return out
}

func sortedRoles(roles map[string]bool) []string {
	order := []string{"OWNER", "MEMBER", "COLLABORATOR", "CONTRIBUTOR", "FIRST_TIME_CONTRIBUTOR", "FIRST_TIMER", "MANNEQUIN", "NONE"}
	var out []string
	seen := map[string]bool{}
	for _, r := range order {
		if roles[r] {
			out = append(out, r)
			seen[r] = true
		}
	}
	var rest []string
	for r := range roles {
		if !seen[r] {
			rest = append(rest, r)
		}
	}
	// Keep deterministic output for custom role lists.
	for i := 0; i < len(rest); i++ {
		for j := i + 1; j < len(rest); j++ {
			if rest[j] < rest[i] {
				rest[i], rest[j] = rest[j], rest[i]
			}
		}
	}
	return append(out, rest...)
}

func warnTrigger(opts TriggerOptions, msg string) {
	if opts.Warn != nil {
		opts.Warn(msg)
		return
	}
	fmt.Fprintf(os.Stderr, "warning: %s\n", msg)
}
