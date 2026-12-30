package ci

import "testing"

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GITHUB_ACTIONS", "GITHUB_EVENT_PATH", "GITHUB_REPOSITORY", "GITHUB_SHA",
		"GITHUB_API_URL", "GITHUB_SERVER_URL", "GITHUB_RUN_ID", "GITHUB_TOKEN", "GH_TOKEN",
		"TEST_GITHUB_TOKEN", "TEST_TOKEN_EMPTY",
	} {
		t.Setenv(key, "")
	}
}

func TestDetectEnvironment(t *testing.T) {
	t.Run("local ignores stray GitHub token", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GITHUB_TOKEN", "token")
		c, err := ResolveContext(ContextOptions{})
		if err != nil || c.Provider != ProviderLocal || c.InCI() || c.GitHubEnabled() {
			t.Fatalf("context = %+v err=%v", c, err)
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
		if err != nil || c.Provider != ProviderGitHub || !c.GitHubEnabled() || c.RunURL != "https://github.com/o/r/actions/runs/9" {
			t.Fatalf("context = %+v err=%v", c, err)
		}
	})
	t.Run("explicit repo enables github", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GITHUB_TOKEN", "token")
		c, err := ResolveContext(ContextOptions{Repo: "o/r", SHA: "abc"})
		if err != nil || c.Provider != ProviderGitHub || !c.GitHubEnabled() {
			t.Fatalf("context = %+v err=%v", c, err)
		}
	})
	t.Run("local explicit values", func(t *testing.T) {
		clearEnv(t)
		c, err := ResolveContext(ContextOptions{SHA: "abc", PR: 3, RunURL: "https://example/run"})
		if err != nil || c.Provider != ProviderLocal || c.SHA != "abc" || c.PR != 3 || c.GitHubEnabled() {
			t.Fatalf("context = %+v err=%v", c, err)
		}
	})
	t.Run("token env default falls back to GH_TOKEN", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GH_TOKEN", "gh-token")
		c, err := ResolveContext(ContextOptions{Repo: "o/r", SHA: "abc"})
		if err != nil || c.Token != "gh-token" {
			t.Fatalf("context = %+v err=%v", c, err)
		}
	})
	t.Run("token env default prefers GITHUB_TOKEN", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GITHUB_TOKEN", "github-token")
		t.Setenv("GH_TOKEN", "gh-token")
		c, err := ResolveContext(ContextOptions{Repo: "o/r", SHA: "abc"})
		if err != nil || c.Token != "github-token" {
			t.Fatalf("context = %+v err=%v", c, err)
		}
	})
	t.Run("custom token env does not read GITHUB_TOKEN or GH_TOKEN", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GITHUB_TOKEN", "github-token")
		t.Setenv("GH_TOKEN", "gh-token")
		t.Setenv("TEST_GITHUB_TOKEN", "custom-token")
		c, err := ResolveContext(ContextOptions{Repo: "o/r", SHA: "abc", TokenEnv: "TEST_GITHUB_TOKEN"})
		if err != nil || c.Token != "custom-token" {
			t.Fatalf("context = %+v err=%v", c, err)
		}
	})
	t.Run("legacy CI env variables are ignored", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("GITHUB_ACTIONS", "true")
		t.Setenv("AGORE_EVAL_CI_REPO", "legacy/repo")
		t.Setenv("AGORE_EVAL_CI_SHA", "legacy-sha")
		t.Setenv("AGORE_EVAL_CI_PR", "99")
		t.Setenv("AGORE_EVAL_CI_RUN_URL", "https://legacy/run")
		t.Setenv("AGORE_EVAL_CI_TOKEN", "legacy-token")
		c, err := ResolveContext(ContextOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if c.Repo == "legacy/repo" || c.SHA == "legacy-sha" || c.PR == 99 || c.RunURL == "https://legacy/run" || c.Token == "legacy-token" {
			t.Fatalf("legacy AGORE_EVAL_CI_* variables still affect context: %+v", c)
		}
	})
}
