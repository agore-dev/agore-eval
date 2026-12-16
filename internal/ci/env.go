package ci

import (
	"fmt"
	"os"
	"strconv"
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
	server := strings.TrimRight(os.Getenv("GITHUB_SERVER_URL"), "/")
	if id := os.Getenv("GITHUB_RUN_ID"); server != "" && e.Repo != "" && id != "" { e.RunURL = fmt.Sprintf("%s/%s/actions/runs/%s", server, e.Repo, id) }
	return e
}
func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" { return v }
	}
	return ""
}
func parseInt(raw string) int { n, _ := strconv.Atoi(strings.TrimSpace(raw)); return n }
func isTrue(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
