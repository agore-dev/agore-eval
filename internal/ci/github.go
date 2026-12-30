package ci

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type GitHub struct {
	BaseURL   string
	Token     string
	Repo      string
	HTTP      *http.Client
	UserAgent string
}

func NewGitHub(c *Context) *GitHub {
	return NewGitHubClient(c.Repo, c.Token, c.APIURL)
}

func NewGitHubClient(repo, token, apiBase string) *GitHub {
	if strings.TrimSpace(apiBase) == "" {
		apiBase = "https://api.github.com"
	}
	return &GitHub{
		BaseURL: strings.TrimRight(apiBase, "/"),
		Token:   token,
		Repo:    repo,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

type CheckRequest struct {
	Name       string       `json:"name"`
	HeadSHA    string       `json:"head_sha"`
	DetailsURL string       `json:"details_url,omitempty"`
	ExternalID string       `json:"external_id,omitempty"`
	Status     string       `json:"status,omitempty"`
	Conclusion string       `json:"conclusion,omitempty"`
	Output     *CheckOutput `json:"output,omitempty"`
}
type CheckOutput struct {
	Title       string       `json:"title"`
	Summary     string       `json:"summary"`
	Text        string       `json:"text,omitempty"`
	Annotations []Annotation `json:"annotations,omitempty"`
}
type Annotation struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Level     string `json:"annotation_level"`
	Message   string `json:"message"`
	Title     string `json:"title,omitempty"`
}
type CheckUpdate struct {
	Status     string       `json:"status,omitempty"`
	Conclusion string       `json:"conclusion,omitempty"`
	DetailsURL string       `json:"details_url,omitempty"`
	Output     *CheckOutput `json:"output,omitempty"`
}
type CheckRun struct {
	ID      int64  `json:"id"`
	HTMLURL string `json:"html_url"`
}
type PullRequest struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Head   struct {
		SHA string `json:"sha"`
		Ref string `json:"ref"`
	} `json:"head"`
}
type IssueComment struct {
	ID      int64             `json:"id"`
	Body    string            `json:"body"`
	HTMLURL string            `json:"html_url"`
	User    *IssueCommentUser `json:"user,omitempty"`
}
type IssueCommentUser struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

func (g *GitHub) CreateCheck(ctx context.Context, req CheckRequest) (*CheckRun, error) {
	var out CheckRun
	if err := g.do(ctx, http.MethodPost, "/repos/"+g.repoPath()+"/check-runs", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (g *GitHub) UpdateCheck(ctx context.Context, id int64, req CheckUpdate) (*CheckRun, error) {
	var out CheckRun
	path := fmt.Sprintf("/repos/%s/check-runs/%d", g.repoPath(), id)
	if err := g.do(ctx, http.MethodPatch, path, req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (g *GitHub) GetPullRequest(ctx context.Context, number int) (*PullRequest, error) {
	var out PullRequest
	path := fmt.Sprintf("/repos/%s/pulls/%d", g.repoPath(), number)
	if err := g.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (g *GitHub) AddCommentReaction(ctx context.Context, commentID int64, content string) error {
	path := fmt.Sprintf("/repos/%s/issues/comments/%d/reactions", g.repoPath(), commentID)
	return g.do(ctx, http.MethodPost, path, map[string]string{"content": content}, nil)
}
func (g *GitHub) FindPullRequest(ctx context.Context, sha string) (*PullRequest, error) {
	if sha == "" {
		return nil, nil
	}
	var prs []PullRequest
	path := fmt.Sprintf("/repos/%s/commits/%s/pulls?per_page=100", g.repoPath(), url.PathEscape(sha))
	if err := g.do(ctx, http.MethodGet, path, nil, &prs); err != nil {
		return nil, err
	}
	var fallback *PullRequest
	for i := range prs {
		pr := &prs[i]
		if pr.State != "" && pr.State != "open" {
			continue
		}
		if fallback == nil {
			fallback = pr
		}
		if pr.Head.SHA == sha {
			return pr, nil
		}
	}
	return fallback, nil
}
func (g *GitHub) ListComments(ctx context.Context, pr int) ([]IssueComment, error) {
	var out []IssueComment
	for page := 1; page <= 10; page++ {
		var batch []IssueComment
		path := fmt.Sprintf("/repos/%s/issues/%d/comments?per_page=100&page=%d", g.repoPath(), pr, page)
		if err := g.do(ctx, http.MethodGet, path, nil, &batch); err != nil {
			return nil, err
		}
		out = append(out, batch...)
		if len(batch) < 100 {
			break
		}
	}
	return out, nil
}
func (g *GitHub) CreateComment(ctx context.Context, pr int, body string) (*IssueComment, error) {
	var out IssueComment
	path := fmt.Sprintf("/repos/%s/issues/%d/comments", g.repoPath(), pr)
	if err := g.do(ctx, http.MethodPost, path, map[string]string{"body": body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (g *GitHub) UpdateComment(ctx context.Context, id int64, body string) (*IssueComment, error) {
	var out IssueComment
	path := fmt.Sprintf("/repos/%s/issues/comments/%d", g.repoPath(), id)
	if err := g.do(ctx, http.MethodPatch, path, map[string]string{"body": body}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
func (g *GitHub) do(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.BaseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("User-Agent", "agore-eval")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := g.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(b))
		if len(msg) > 500 {
			msg = msg[:500]
		}
		return fmt.Errorf("github %s %s: %s: %s", method, path, resp.Status, msg)
	}
	if out == nil || len(b) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("decode github response: %w", err)
	}
	return nil
}
func (g *GitHub) repoPath() string {
	parts := strings.SplitN(g.Repo, "/", 2)
	if len(parts) != 2 {
		return url.PathEscape(g.Repo)
	}
	return url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1])
}
