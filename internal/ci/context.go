package ci

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type ContextOptions struct {
	Repo, SHA, RunURL, EventPath, TokenEnv, APIURL string
	PR                                             int
}
type Context struct {
	Provider, Repo, SHA, RunURL, Token, APIURL, EventPath string
	PR                                                    int
}

func (c *Context) GitHubEnabled() bool { return c.Provider == ProviderGitHub && c.Token != "" && c.Repo != "" }
func (c *Context) InCI() bool { return c.Provider != ProviderLocal }
func (c *Context) ResolvePR(ctx context.Context) error {
	if c.PR > 0 || !c.GitHubEnabled() || c.SHA == "" || c.Repo == "" { return nil }
	pr, err := NewGitHub(c).FindPullRequest(ctx, c.SHA)
	if err != nil || pr == nil { return err }
	c.PR = pr.Number
	if pr.Head.SHA != "" { c.SHA = pr.Head.SHA }
	return nil
}
func ResolveContext(opts ContextOptions) (*Context, error) {
	env := detectEnvironment()
	explicitEvent, explicitRepo := strings.TrimSpace(opts.EventPath), strings.TrimSpace(opts.Repo)
	c := &Context{Provider: env.Name, Repo: explicitRepo, SHA: strings.TrimSpace(opts.SHA), PR: opts.PR, RunURL: strings.TrimSpace(opts.RunURL), APIURL: strings.TrimSpace(opts.APIURL)}
	if c.APIURL == "" { c.APIURL = env.APIURL }
	if c.APIURL == "" { c.APIURL = firstEnv("GITHUB_API_URL") }
	if c.APIURL == "" {
		c.APIURL = "https://api.github.com"
	}
	c.EventPath = explicitEvent
	if c.EventPath == "" { c.EventPath = env.EventPath }
	if c.EventPath != "" {
		b, err := os.ReadFile(c.EventPath)
		if err != nil {
			if explicitEvent != "" { return nil, fmt.Errorf("read event payload: %w", err) }
		} else if len(b) > 0 {
			var p struct {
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
			if err := json.Unmarshal(b, &p); err != nil { return nil, fmt.Errorf("parse event payload: %w", err) }
			if c.Repo == "" && p.Repository != nil { c.Repo = p.Repository.FullName }
			if p.PullRequest != nil {
				if c.PR == 0 { c.PR = p.PullRequest.Number }
				if c.SHA == "" { c.SHA = p.PullRequest.Head.SHA }
			}
			if p.WorkflowRun != nil {
				if c.SHA == "" { c.SHA = p.WorkflowRun.HeadSHA }
				if c.RunURL == "" { c.RunURL = p.WorkflowRun.HTMLURL }
				if c.PR == 0 && len(p.WorkflowRun.PullRequests) > 0 {
					pr := p.WorkflowRun.PullRequests[0]
					c.PR = pr.Number
					if pr.Head.SHA != "" { c.SHA = pr.Head.SHA }
				}
			}
			if c.SHA == "" { c.SHA = p.After }
		}
	}
	if c.Repo == "" { c.Repo = env.Repo }
	if c.SHA == "" { c.SHA = env.SHA }
	if c.RunURL == "" { c.RunURL = env.RunURL }
	if c.RunURL == "" { c.RunURL = DefaultRunURL() }
	if explicitEvent != "" || explicitRepo != "" { c.Provider = ProviderGitHub }
	if c.Provider == ProviderGitHub {
		c.Token = ResolveToken(opts.TokenEnv)
	}
	return c, nil
}

// ResolveToken reads the configured token environment variable. When using the
// default GITHUB_TOKEN variable and it is empty, GH_TOKEN is used as fallback.
func ResolveToken(tokenEnv string) string {
	te := strings.TrimSpace(tokenEnv)
	if te == "" { te = "GITHUB_TOKEN" }
	token := strings.TrimSpace(os.Getenv(te))
	if token == "" && te == "GITHUB_TOKEN" { token = firstEnv("GH_TOKEN") }
	return token
}
