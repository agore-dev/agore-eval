package models

import (
	"testing"

	"github.com/agore-dev/agore-eval/internal/config"
)

const rawCatalog = `{
  "openai": {"id":"openai","name":"OpenAI","api":"https://api.openai.com/v1","env":"OPENAI_API_KEY","npm":"@ai-sdk/openai",
    "models":{"gpt-4o":{"id":"gpt-4o","name":"GPT-4o","limit":{"context":128000,"output":16384},"cost":{"input":2.5,"output":10}}}},
  "anthropic": {"id":"anthropic","name":"Anthropic","api":"https://api.anthropic.com","env":["ANTHROPIC_API_KEY"],"npm":"@ai-sdk/anthropic",
    "models":{"claude":{"id":"claude","name":"Claude","cost":{"input":3,"output":15}}}}
}`

func testCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, err := ParseCatalog([]byte(rawCatalog))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestResolveFromCatalog(t *testing.T) {
	c := testCatalog(t)
	r, err := c.Resolve(Spec{Ref: "models.dev:openai/gpt-4o"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Provider != "openai" || r.ID != "gpt-4o" || r.BaseURL != "https://api.openai.com/v1" || r.Protocol != "openai" {
		t.Fatalf("resolved = %+v", r)
	}
	if r.Limits.Context != 128000 || r.Limits.Output != 16384 || r.Cost.Input != 2.5 || r.APIKeyEnv != "OPENAI_API_KEY" {
		t.Fatalf("resolved = %+v", r)
	}
}

func TestResolveModelExplicitAndRef(t *testing.T) {
	c := testCatalog(t)
	r, err := ResolveModel(c, &config.Model{Ref: "models.dev:openai/gpt-4o"})
	if err != nil || r.Provider != "openai" || r.ID != "gpt-4o" {
		t.Fatalf("resolved = %+v err=%v", r, err)
	}
	r, err = ResolveModel(c, &config.Model{
		Provider: "openai", ID: "gpt-4o", BaseURL: "https://explicit.example", Protocol: "openai",
		APIKeyEnv: "EXPLICIT_KEY", Cost: config.ModelCost{Input: 1, Output: 2},
	})
	if err != nil || r.BaseURL != "https://explicit.example" || r.APIKeyEnv != "EXPLICIT_KEY" || r.Cost.Input != 1 {
		t.Fatalf("resolved = %+v err=%v", r, err)
	}
	r, err = ResolveModel(nil, &config.Model{Protocol: "mock", Script: []config.MockStep{{Text: "x"}}})
	if err != nil || r.Protocol != "mock" {
		t.Fatalf("mock resolved = %+v err=%v", r, err)
	}
}

func TestResolveCostAndDefaults(t *testing.T) {
	c := testCatalog(t)
	r, err := ResolveModel(c, &config.Model{Ref: "models.dev:openai/gpt-4o"})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.CostUSD(1_000_000, 1_000_000); got != 12.5 {
		t.Fatalf("cost = %v", got)
	}
	if c.Cost("openai/gpt-4o", 1_000_000, 0) != 2.5 {
		t.Fatalf("catalog cost = %v", c.Cost("openai/gpt-4o", 1_000_000, 0))
	}
	c2, err := ParseCatalog([]byte(`{"openai":{"id":"openai","npm":"@ai-sdk/openai"},"groq":{"id":"groq","npm":"@ai-sdk/groq"}}`))
	if err != nil {
		t.Fatal(err)
	}
	r, err = ResolveModel(c2, &config.Model{Ref: "models.dev:openai/x"})
	if err != nil || r.BaseURL != "https://api.openai.com/v1" || r.Protocol != "openai" {
		t.Fatalf("defaults = %+v err=%v", r, err)
	}
	if _, err := ResolveModel(c2, &config.Model{Provider: "unknown", ID: "x"}); err == nil {
		t.Fatal("expected missing base_url error")
	}
}

func TestZhipuaiAndZaiOfflineFallbacks(t *testing.T) {
	cases := map[string]struct{ base, env string }{
		"zhipuai": {base: "https://open.bigmodel.cn/api/paas/v4", env: "ZHIPUAI_API_KEY"},
		"zai":     {base: "https://api.z.ai/api/paas/v4", env: "ZAI_API_KEY"},
	}
	for provider, want := range cases {
		r, err := ResolveRef(nil, provider+"/glm-4-flash")
		if err != nil {
			t.Fatalf("%s resolve: %v", provider, err)
		}
		if r.BaseURL != want.base || r.Protocol != "openai" || r.APIKeyEnv != want.env {
			t.Fatalf("%s resolved = %+v", provider, r)
		}
		if got := guessProtocol(provider); got != "openai" {
			t.Fatalf("guessProtocol(%s) = %q", provider, got)
		}
		if got := protocolFromProvider(provider); got != "openai" {
			t.Fatalf("protocolFromProvider(%s) = %q", provider, got)
		}
		r, err = ResolveModel(nil, &config.Model{Ref: "models.dev:" + provider + "/glm-4-flash", Transport: config.ModelTransport{TimeoutS: 30, RateLimit: config.ModelRateLimit{Concurrency: 2}}})
		if err != nil || r.Transport.TimeoutS != 30 || r.Transport.RateLimit.Concurrency != 2 {
			t.Fatalf("%s ResolveModel = %+v err=%v", provider, r, err)
		}
	}
	raw := `{"zhipuai":{"id":"zhipuai","models":{"glm":{"id":"glm"}}},"zai":{"id":"zai","models":{"glm":{"id":"glm"}}}}`
	c, err := ParseCatalog([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{"zhipuai", "zai"} {
		p := c.Providers[provider]
		if p.API != cases[provider].base || p.Protocol != "openai" {
			t.Fatalf("%s provider = %+v", provider, p)
		}
	}
}

func TestResolveModelPassesPacingAndRetry(t *testing.T) {
	c := testCatalog(t)
	r, err := ResolveModel(c, &config.Model{
		Provider: "openai", ID: "gpt-4o",
		Transport: config.ModelTransport{
			RateLimit: config.ModelRateLimit{Concurrency: 1, RPM: 20, MinIntervalMS: 250},
			Retry:     config.RetryConfig{MaxAttempts: 8, BaseDelayMS: 1200, MaxDelayMS: 15000},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.Transport.RateLimit.MinIntervalMS != 250 || r.Transport.Retry.MaxAttempts != 8 || r.Transport.Retry.BaseDelayMS != 1200 || r.Transport.Retry.MaxDelayMS != 15000 {
		t.Fatalf("resolved pacing/retry = %+v / %+v", r.Transport.RateLimit, r.Transport.Retry)
	}
	mock, err := ResolveModel(nil, &config.Model{Protocol: "mock", Script: []config.MockStep{{Text: "ok"}}, Transport: config.ModelTransport{Retry: config.RetryConfig{MaxAttempts: 3}}})
	if err != nil || mock.Transport.Retry.MaxAttempts != 3 {
		t.Fatalf("mock resolved = %+v err=%v", mock, err)
	}
}

func TestResolveAPIKeySharedProtocolFallback(t *testing.T) {
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GOOGLE_GENERATIVE_AI_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "google-key")
	if got := ResolveAPIKey("GEMINI_API_KEY", "google"); got != "google-key" {
		t.Fatalf("google fallback = %q", got)
	}
	if got := ResolveAPIKey("MISSING_CUSTOM_KEY", "google"); got != "google-key" {
		t.Fatalf("google fallback from custom env = %q", got)
	}
	t.Setenv("CUSTOM_KEY", "custom-key")
	if got := ResolveAPIKey("CUSTOM_KEY", "google"); got != "custom-key" {
		t.Fatalf("explicit env should win: %q", got)
	}
}
