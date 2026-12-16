package ci

import "testing"

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GITHUB_ACTIONS", "GITHUB_EVENT_PATH", "GITHUB_REPOSITORY", "GITHUB_SHA",
		"GITHUB_API_URL", "GITHUB_SERVER_URL", "GITHUB_RUN_ID", "GITHUB_TOKEN", "GH_TOKEN",
		"AGORE_EVAL_CI_REPO", "AGORE_EVAL_CI_SHA", "AGORE_EVAL_CI_PR", "AGORE_EVAL_CI_RUN_URL", "AGORE_EVAL_CI_TOKEN",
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
}
