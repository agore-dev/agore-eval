package ci

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Provider names reported by environment detection.
const (
	ProviderGitHub    = "github"
	ProviderGitLab    = "gitlab"
	ProviderJenkins   = "jenkins"
	ProviderCircleCI  = "circleci"
	ProviderBuildkite = "buildkite"
	ProviderAzure     = "azure"
	ProviderTravis    = "travis"
	ProviderGeneric   = "generic"
	ProviderLocal     = "local"
)

// environment is the CI metadata detected from provider-specific variables.
type environment struct {
	Name      string
	Repo      string
	SHA       string
	PR        int
	RunURL    string
	EventPath string
	APIURL    string
}

// detectEnvironment identifies the running CI from its environment variables.
// The first matching provider wins, and local is returned outside CI.
func detectEnvironment() environment {
	switch {
	case isTrue(os.Getenv("GITHUB_ACTIONS")) ||
		(os.Getenv("GITHUB_EVENT_PATH") != "" && os.Getenv("GITHUB_REPOSITORY") != ""):
		return githubEnvironment()
	case isTrue(os.Getenv("GITLAB_CI")):
		return environment{
			Name:   ProviderGitLab,
			Repo:   os.Getenv("CI_PROJECT_PATH"),
			SHA:    os.Getenv("CI_COMMIT_SHA"),
			PR:     parseInt(os.Getenv("CI_MERGE_REQUEST_IID")),
			RunURL: firstEnv("CI_JOB_URL", "CI_PIPELINE_URL"),
		}
	case os.Getenv("JENKINS_URL") != "" || strings.HasPrefix(os.Getenv("BUILD_TAG"), "jenkins-"):
		return environment{
			Name:   ProviderJenkins,
			Repo:   repoFromGitURL(firstEnv("GIT_URL", "GIT_URL_1")),
			SHA:    os.Getenv("GIT_COMMIT"),
			PR:     parseInt(os.Getenv("CHANGE_ID")),
			RunURL: os.Getenv("BUILD_URL"),
		}
	case isTrue(os.Getenv("CIRCLECI")):
		repo := strings.Trim(strings.Join([]string{
			os.Getenv("CIRCLE_PROJECT_USERNAME"),
			os.Getenv("CIRCLE_PROJECT_REPONAME"),
		}, "/"), "/")
		return environment{
			Name:   ProviderCircleCI,
			Repo:   repo,
			SHA:    os.Getenv("CIRCLE_SHA1"),
			PR:     parsePR(os.Getenv("CIRCLE_PULL_REQUEST")),
			RunURL: os.Getenv("CIRCLE_BUILD_URL"),
		}
	case isTrue(os.Getenv("BUILDKITE")):
		return environment{
			Name:   ProviderBuildkite,
			Repo:   repoFromGitURL(os.Getenv("BUILDKITE_REPO")),
			SHA:    os.Getenv("BUILDKITE_COMMIT"),
			PR:     parsePR(os.Getenv("BUILDKITE_PULL_REQUEST")),
			RunURL: os.Getenv("BUILDKITE_BUILD_URL"),
		}
	case isTrue(os.Getenv("TF_BUILD")):
		return environment{
			Name:   ProviderAzure,
			Repo:   os.Getenv("BUILD_REPOSITORY_NAME"),
			SHA:    os.Getenv("BUILD_SOURCEVERSION"),
			PR:     parsePR(firstEnv("SYSTEM_PULLREQUEST_PULLREQUESTNUMBER", "SYSTEM_PULLREQUEST_PULLREQUESTID")),
			RunURL: azureRunURL(),
		}
	case isTrue(os.Getenv("TRAVIS")):
		return environment{
			Name:   ProviderTravis,
			Repo:   os.Getenv("TRAVIS_REPO_SLUG"),
			SHA:    os.Getenv("TRAVIS_COMMIT"),
			PR:     parsePR(os.Getenv("TRAVIS_PULL_REQUEST")),
			RunURL: os.Getenv("TRAVIS_BUILD_WEB_URL"),
		}
	case os.Getenv("CI") != "":
		return environment{Name: ProviderGeneric}
	default:
		return environment{Name: ProviderLocal}
	}
}

func githubEnvironment() environment {
	e := environment{
		Name:      ProviderGitHub,
		Repo:      os.Getenv("GITHUB_REPOSITORY"),
		SHA:       os.Getenv("GITHUB_SHA"),
		EventPath: os.Getenv("GITHUB_EVENT_PATH"),
		APIURL:    os.Getenv("GITHUB_API_URL"),
	}
	server := strings.TrimRight(os.Getenv("GITHUB_SERVER_URL"), "/")
	runID := os.Getenv("GITHUB_RUN_ID")
	if server != "" && e.Repo != "" && runID != "" {
		e.RunURL = fmt.Sprintf("%s/%s/actions/runs/%s", server, e.Repo, runID)
	}
	return e
}

func azureRunURL() string {
	base := strings.TrimRight(os.Getenv("SYSTEM_TEAMFOUNDATIONCOLLECTIONURI"), "/")
	project := os.Getenv("SYSTEM_TEAMPROJECT")
	build := os.Getenv("BUILD_BUILDID")
	if base == "" || build == "" {
		return ""
	}
	if project == "" {
		return fmt.Sprintf("%s/_build/results?buildId=%s", base, build)
	}
	return fmt.Sprintf("%s/%s/_build/results?buildId=%s", base, url.PathEscape(project), build)
}

func repoFromGitURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "git@") {
		if i := strings.IndexByte(raw, ':'); i >= 0 {
			return trimRepoPath(raw[i+1:])
		}
	}
	if u, err := url.Parse(raw); err == nil && u.Path != "" {
		return trimRepoPath(u.Path)
	}
	return trimRepoPath(raw)
}

func trimRepoPath(path string) string {
	path = strings.Trim(strings.TrimSpace(path), "/")
	return strings.TrimSuffix(path, ".git")
}

func parsePR(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "false") {
		return 0
	}
	if n, err := strconv.Atoi(raw); err == nil {
		return n
	}
	u, err := url.Parse(raw)
	if err != nil {
		return 0
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 0 {
		return 0
	}
	return parseInt(parts[len(parts)-1])
}

func parseInt(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0
	}
	return n
}

func isTrue(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
