package ci

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// ContextOptions are explicit overrides for values normally read from the CI
// environment or event payload.
type ContextOptions struct {
	Repo      string
	SHA       string
	PR        int
	RunURL    string
	EventPath string
	TokenEnv  string
	APIURL    string
}

// Context is the CI metadata used by gate and comment.
type Context struct {
	Provider  string
	Repo      string
	PR        int
	SHA       string
	RunURL    string
	Token     string
	APIURL    string
	EventPath string
}

type eventPayload struct {
	PullRequest *struct {
		Number int `json:"number"`
		Head   struct {
			SHA string `json:"sha"`
		} `json:"head"`
	} `json:"pull_request"`
	WorkflowRun *struct {
		HeadSHA      string `json:"head_sha"`
		HTMLURL      string `json:"html_url"`
		PullRequests []struct {
			Number int `json:"number"`
			Head   struct {
				SHA string `json:"sha"`
			} `json:"head"`
		} `json:"pull_requests"`
	} `json:"workflow_run"`
	Repository *struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	After string `json:"after"`
}

// ResolveContext reads explicit flags, the GitHub event payload, and the
// environment of the running CI in that order.
func ResolveContext(opts ContextOptions) (*Context, error) {
	env := detectEnvironment()
	explicitEvent := strings.TrimSpace(opts.EventPath)
	explicitRepo := strings.TrimSpace(opts.Repo)
	c := &Context{
		Provider: env.Name,
		Repo:     explicitRepo,
		SHA:      strings.TrimSpace(opts.SHA),
		PR:       opts.PR,
		RunURL:   strings.TrimSpace(opts.RunURL),
		APIURL:   strings.TrimSpace(opts.APIURL),
	}
	if c.APIURL == "" {
		c.APIURL = env.APIURL
	}
	if c.APIURL == "" {
		c.APIURL = "https://api.github.com"
	}
	c.EventPath = explicitEvent
	if c.EventPath == "" {
		c.EventPath = env.EventPath
	}

	var event *eventPayload
	if c.EventPath != "" {
		b, err := os.ReadFile(c.EventPath)
		if err != nil {
			if explicitEvent != "" {
				return nil, fmt.Errorf("read event payload: %w", err)
			}
		} else if len(b) > 0 {
			var payload eventPayload
			if err := json.Unmarshal(b, &payload); err != nil {
				return nil, fmt.Errorf("parse event payload: %w", err)
			}
			event = &payload
		}
	}
	if event != nil {
		if c.Repo == "" && event.Repository != nil {
			c.Repo = event.Repository.FullName
		}
		if event.PullRequest != nil {
			if c.PR == 0 {
				c.PR = event.PullRequest.Number
			}
			if c.SHA == "" {
				c.SHA = event.PullRequest.Head.SHA
			}
		}
		if event.WorkflowRun != nil {
			if c.SHA == "" {
				c.SHA = event.WorkflowRun.HeadSHA
			}
			if c.RunURL == "" {
				c.RunURL = event.WorkflowRun.HTMLURL
			}
			if c.PR == 0 && len(event.WorkflowRun.PullRequests) > 0 {
				c.PR = event.WorkflowRun.PullRequests[0].Number
				if head := event.WorkflowRun.PullRequests[0].Head.SHA; head != "" {
					c.SHA = head
				}
			}
		}
		if c.SHA == "" && event.After != "" {
			c.SHA = event.After
		}
	}

	if c.Repo == "" {
		c.Repo = env.Repo
	}
	if c.Repo == "" {
		c.Repo = firstEnv("AGORE_EVAL_CI_REPO")
	}
	if c.SHA == "" {
		c.SHA = env.SHA
	}
	if c.SHA == "" {
		c.SHA = firstEnv("AGORE_EVAL_CI_SHA")
	}
	if c.PR == 0 {
		c.PR = env.PR
	}
	if c.PR == 0 {
		c.PR = parseInt(firstEnv("AGORE_EVAL_CI_PR"))
	}
	if c.RunURL == "" {
		c.RunURL = env.RunURL
	}
	if c.RunURL == "" {
		c.RunURL = firstEnv("AGORE_EVAL_CI_RUN_URL")
	}

	// Explicit repository or event input means GitHub reporting was requested,
	// for example when another CI targets a GitHub repository.
	if explicitEvent != "" || explicitRepo != "" {
		c.Provider = ProviderGitHub
	}
	if c.Provider == ProviderGitHub {
		tokenEnv := strings.TrimSpace(opts.TokenEnv)
		if tokenEnv == "" {
			tokenEnv = "GITHUB_TOKEN"
		}
		c.Token = os.Getenv(tokenEnv)
		if c.Token == "" {
			c.Token = firstEnv("GH_TOKEN", "AGORE_EVAL_CI_TOKEN")
		}
	}
	return c, nil
}

// GitHubEnabled reports whether the command can call the GitHub API.
func (c *Context) GitHubEnabled() bool {
	return c.Provider == ProviderGitHub && c.Token != "" && c.Repo != ""
}

// InCI reports whether a CI environment was detected.
func (c *Context) InCI() bool {
	return c.Provider != ProviderLocal
}

// ResolvePR finds the pull request for the current head SHA when the event
// payload does not carry one, for example for fork pull requests.
func (c *Context) ResolvePR(ctx context.Context) error {
	if c.PR > 0 || !c.GitHubEnabled() {
		return nil
	}
	if c.SHA == "" || c.Repo == "" {
		return nil
	}
	pr, err := NewGitHub(c).FindPullRequest(ctx, c.SHA)
	if err != nil {
		return err
	}
	if pr == nil {
		return nil
	}
	c.PR = pr.Number
	if pr.Head.SHA != "" {
		c.SHA = pr.Head.SHA
	}
	return nil
}

func firstEnv(names ...string) string {
	for _, name := range names {
		if v := os.Getenv(name); v != "" {
			return v
		}
	}
	return ""
}
