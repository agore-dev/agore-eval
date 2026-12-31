package ci

import (
	"fmt"
	"os"
	"strings"
)

const (
	ProviderGitHub = "github"
	ProviderLocal  = "local"
)

type environment struct{ Name, Repo, SHA, RunURL, EventPath, APIURL string }

func detectEnvironment() environment {
	if isTrue(os.Getenv("GITHUB_ACTIONS")) || (os.Getenv("GITHUB_EVENT_PATH") != "" && os.Getenv("GITHUB_REPOSITORY") != "") { return githubEnvironment() }
	return environment{Name: ProviderLocal}
}
func githubEnvironment() environment {
	e := environment{Name: ProviderGitHub, Repo: os.Getenv("GITHUB_REPOSITORY"), SHA: os.Getenv("GITHUB_SHA"), EventPath: os.Getenv("GITHUB_EVENT_PATH"), APIURL: os.Getenv("GITHUB_API_URL")}
	e.RunURL = DefaultRunURL()
	return e
}

// DefaultRunURL builds the GitHub Actions run details URL from standard
// environment variables, or returns an empty string when any part is missing.
func DefaultRunURL() string {
	server := strings.TrimRight(strings.TrimSpace(os.Getenv("GITHUB_SERVER_URL")), "/")
	repo := strings.TrimSpace(os.Getenv("GITHUB_REPOSITORY"))
	runID := strings.TrimSpace(os.Getenv("GITHUB_RUN_ID"))
	if server == "" || repo == "" || runID == "" { return "" }
	return fmt.Sprintf("%s/%s/actions/runs/%s", server, repo, runID)
}
func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" { return v }
	}
	return ""
}
func isTrue(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
