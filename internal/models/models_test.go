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
