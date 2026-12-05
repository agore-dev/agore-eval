package ci

import "testing"

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GITHUB_ACTIONS", "GITHUB_EVENT_PATH", "GITHUB_REPOSITORY", "GITHUB_SHA",
		"GITHUB_API_URL", "GITHUB_SERVER_URL", "GITHUB_RUN_ID", "GITHUB_WORKSPACE",
		"GITHUB_TOKEN", "GH_TOKEN", "AGORE_EVAL_CI_REPO", "AGORE_EVAL_CI_SHA",
		"AGORE_EVAL_CI_PR", "AGORE_EVAL_CI_RUN_URL", "AGORE_EVAL_CI_TOKEN",
		"GITLAB_CI", "CI_PROJECT_PATH", "CI_COMMIT_SHA", "CI_MERGE_REQUEST_IID",
		"CI_JOB_URL", "CI_PIPELINE_URL", "JENKINS_URL", "BUILD_TAG", "GIT_URL",
		"GIT_URL_1", "GIT_COMMIT", "CHANGE_ID", "BUILD_URL", "CIRCLECI",
		"CIRCLE_PROJECT_USERNAME", "CIRCLE_PROJECT_REPONAME", "CIRCLE_SHA1",
		"CIRCLE_PULL_REQUEST", "CIRCLE_BUILD_URL", "BUILDKITE", "BUILDKITE_REPO",
		"BUILDKITE_COMMIT", "BUILDKITE_PULL_REQUEST", "BUILDKITE_BUILD_URL",
		"TF_BUILD", "BUILD_REPOSITORY_NAME", "BUILD_SOURCEVERSION",
		"SYSTEM_PULLREQUEST_PULLREQUESTNUMBER", "SYSTEM_PULLREQUEST_PULLREQUESTID",
		"TRAVIS", "TRAVIS_REPO_SLUG", "TRAVIS_COMMIT", "TRAVIS_PULL_REQUEST",
		"TRAVIS_BUILD_WEB_URL", "CI",
	} {
		t.Setenv(key, "")
	}
}

func TestDetectEnvironment(t *testing.T) {
	t.Run("local ignores stray GitHub token", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GITHUB_TOKEN", "token")
		t.Setenv("GH_TOKEN", "token")
		c, err := ResolveContext(ContextOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if c.Provider != ProviderLocal || c.InCI() || c.GitHubEnabled() {
			t.Fatalf("context = %+v", c)
		}
	})

	t.Run("github actions", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GITHUB_ACTIONS", "true")
		t.Setenv("GITHUB_REPOSITORY", "o/r")
		t.Setenv("GITHUB_SHA", "abc")
		t.Setenv("GITHUB_TOKEN", "token")
		t.Setenv("GITHUB_SERVER_URL", "https://github.com")
		t.Setenv("GITHUB_RUN_ID", "9")
		c, err := ResolveContext(ContextOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if c.Provider != ProviderGitHub || !c.GitHubEnabled() || c.Repo != "o/r" || c.SHA != "abc" {
			t.Fatalf("context = %+v", c)
		}
		if c.RunURL != "https://github.com/o/r/actions/runs/9" {
			t.Fatalf("run url = %q", c.RunURL)
		}
	})

	t.Run("gitlab", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GITLAB_CI", "true")
		t.Setenv("CI_PROJECT_PATH", "group/project")
		t.Setenv("CI_COMMIT_SHA", "def")
		t.Setenv("CI_MERGE_REQUEST_IID", "12")
		t.Setenv("CI_JOB_URL", "https://gitlab.example/group/project/-/jobs/1")
		c, err := ResolveContext(ContextOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if c.Provider != ProviderGitLab || c.Repo != "group/project" || c.SHA != "def" || c.PR != 12 {
			t.Fatalf("context = %+v", c)
		}
		if c.GitHubEnabled() || !c.InCI() {
			t.Fatalf("context = %+v", c)
		}
	})

	t.Run("jenkins", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("JENKINS_URL", "https://jenkins.example")
		t.Setenv("GIT_URL", "https://github.com/o/r.git")
		t.Setenv("GIT_COMMIT", "c0ffee")
		t.Setenv("CHANGE_ID", "5")
		c, err := ResolveContext(ContextOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if c.Provider != ProviderJenkins || c.Repo != "o/r" || c.SHA != "c0ffee" || c.PR != 5 {
			t.Fatalf("context = %+v", c)
		}
	})

	t.Run("circleci", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("CIRCLECI", "true")
		t.Setenv("CIRCLE_PROJECT_USERNAME", "o")
		t.Setenv("CIRCLE_PROJECT_REPONAME", "r")
		t.Setenv("CIRCLE_SHA1", "abc")
		t.Setenv("CIRCLE_PULL_REQUEST", "https://github.com/o/r/pull/17")
		c, err := ResolveContext(ContextOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if c.Provider != ProviderCircleCI || c.Repo != "o/r" || c.PR != 17 {
			t.Fatalf("context = %+v", c)
		}
	})

	t.Run("buildkite ssh repo", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("BUILDKITE", "true")
		t.Setenv("BUILDKITE_REPO", "git@github.com:o/r.git")
		t.Setenv("BUILDKITE_COMMIT", "abc")
		t.Setenv("BUILDKITE_PULL_REQUEST", "false")
		c, err := ResolveContext(ContextOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if c.Provider != ProviderBuildkite || c.Repo != "o/r" || c.PR != 0 {
			t.Fatalf("context = %+v", c)
		}
	})

	t.Run("generic ci", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("CI", "true")
		t.Setenv("AGORE_EVAL_CI_REPO", "o/r")
		t.Setenv("AGORE_EVAL_CI_SHA", "abc")
		c, err := ResolveContext(ContextOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if c.Provider != ProviderGeneric || c.Repo != "o/r" || c.SHA != "abc" || c.GitHubEnabled() {
			t.Fatalf("context = %+v", c)
		}
	})

	t.Run("explicit repo enables github outside ci", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GITHUB_TOKEN", "token")
		c, err := ResolveContext(ContextOptions{Repo: "o/r", SHA: "abc"})
		if err != nil {
			t.Fatal(err)
		}
		if c.Provider != ProviderGitHub || !c.GitHubEnabled() {
			t.Fatalf("context = %+v", c)
		}
	})
}

func TestParseHelpers(t *testing.T) {
	if got := repoFromGitURL("ssh://git@github.com/o/r.git"); got != "o/r" {
		t.Fatalf("ssh repo = %q", got)
	}
	if got := repoFromGitURL("https://gitlab.example/group/sub/project.git"); got != "group/sub/project" {
		t.Fatalf("https repo = %q", got)
	}
	for raw, want := range map[string]int{
		"": 0, "false": 0, "42": 42, "https://github.com/o/r/pull/7": 7,
	} {
		if got := parsePR(raw); got != want {
			t.Fatalf("parsePR(%q) = %d, want %d", raw, got, want)
		}
	}
}
