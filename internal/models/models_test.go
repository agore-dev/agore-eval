package models

import (
	"testing"
)

func testCatalog() *Catalog {
	return buildCatalog(map[string]providerJSON{
		"openai": {
			ID:   "openai",
			Name: "OpenAI",
			API:  "https://api.openai.com/v1",
			Env:  stringList{"OPENAI_API_KEY"},
			NPM:  "@ai-sdk/openai",
			Models: map[string]modelJSON{
				"gpt-4o": {
					ID:   "gpt-4o",
					Name: "GPT-4o",
					Limit: struct {
						Context int `json:"context"`
						Output  int `json:"output"`
					}{128000, 16384},
					Cost: struct {
						Input  float64 `json:"input"`
						Output float64 `json:"output"`
					}{2.5, 10},
				},
			},
		},
		"anthropic": {
			ID:   "anthropic",
			Name: "Anthropic",
			API:  "https://api.anthropic.com",
			Env:  stringList{"ANTHROPIC_API_KEY"},
			NPM:  "@ai-sdk/anthropic",
			Models: map[string]modelJSON{
				"claude": {
					ID:   "claude",
					Name: "Claude",
					Cost: struct {
						Input  float64 `json:"input"`
						Output float64 `json:"output"`
					}{3, 15},
				},
			},
		},
	})
}

func TestResolveFromCatalog(t *testing.T) {
	c := testCatalog()
	r, err := c.Resolve(Spec{Ref: "models.dev:openai/gpt-4o"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Provider != "openai" || r.ID != "gpt-4o" || r.BaseURL != "https://api.openai.com/v1" {
		t.Fatalf("resolved = %+v", r)
	}
	if r.Protocol != "openai" {
		t.Fatalf("protocol = %q", r.Protocol)
	}
	if r.Limits.Context != 128000 || r.Limits.Output != 16384 {
		t.Fatalf("limits = %+v", r.Limits)
	}
	if r.Cost.Input != 2.5 || r.Cost.Output != 10 {
		t.Fatalf("cost = %+v", r.Cost)
	}
	if r.APIKeyEnv != "OPENAI_API_KEY" {
		t.Fatalf("api key env = %q", r.APIKeyEnv)
	}
}

func TestExplicitWinsOverProviderAndCatalog(t *testing.T) {
	c := testCatalog()
	provider := &ProviderSpec{Protocol: "anthropic", BaseURL: "https://proxy.example", APIKeyEnv: "PROXY_KEY"}
	r, err := c.Resolve(Spec{
		Provider:  "openai",
		ID:        "gpt-4o",
		BaseURL:   "https://explicit.example",
		Protocol:  "openai",
		APIKeyEnv: "EXPLICIT_KEY",
		Cost:      Cost{Input: 1, Output: 2},
	}, provider)
	if err != nil {
		t.Fatal(err)
	}
	if r.BaseURL != "https://explicit.example" || r.Protocol != "openai" || r.APIKeyEnv != "EXPLICIT_KEY" {
		t.Fatalf("resolved = %+v", r)
	}
	if r.Cost.Input != 1 || r.Cost.Output != 2 {
		t.Fatalf("cost = %+v", r.Cost)
	}
}

func TestProviderWinsOverCatalog(t *testing.T) {
	c := testCatalog()
	r, err := c.Resolve(Spec{Provider: "openai", ID: "gpt-4o"}, &ProviderSpec{
		BaseURL:   "https://gateway.example/v1",
		Protocol:  "openai",
		APIKeyEnv: "GATEWAY_KEY",
		Headers:   map[string]string{"X-Test": "1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r.BaseURL != "https://gateway.example/v1" || r.APIKeyEnv != "GATEWAY_KEY" || r.Headers["X-Test"] != "1" {
		t.Fatalf("resolved = %+v", r)
	}
}

func TestProviderModelsDevRef(t *testing.T) {
	c := testCatalog()
	r, err := c.Resolve(Spec{Provider: "my-anthropic", ID: "claude"}, &ProviderSpec{Ref: "models.dev:anthropic"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Provider != "my-anthropic" || r.BaseURL != "https://api.anthropic.com" || r.Protocol != "anthropic" {
		t.Fatalf("resolved = %+v", r)
	}
	if r.Cost.Input != 3 {
		t.Fatalf("cost = %+v", r.Cost)
	}
}

func TestMissingBaseURL(t *testing.T) {
	c := testCatalog()
	_, err := c.Resolve(Spec{Provider: "unknown", ID: "x"}, nil)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestCost(t *testing.T) {
	c := testCatalog()
	r, _ := c.Resolve(Spec{Ref: "models.dev:openai/gpt-4o"}, nil)
	got := r.CostUSD(1_000_000, 1_000_000)
	if got != 12.5 {
		t.Fatalf("cost = %v", got)
	}
	if c.Cost("openai/gpt-4o", 1_000_000, 0) != 2.5 {
		t.Fatalf("catalog cost = %v", c.Cost("openai/gpt-4o", 1_000_000, 0))
	}
}

func TestString(t *testing.T) {
	r := &Resolved{Provider: "p", ID: "m"}
	if r.String() != "p/m" {
		t.Fatalf("string = %q", r.String())
	}
}

func TestBuiltinDefaultsWhenCatalogOmitsAPI(t *testing.T) {
	c := buildCatalog(map[string]providerJSON{
		"openai": {ID: "openai", NPM: "@ai-sdk/openai"},
		"groq":   {ID: "groq", NPM: "@ai-sdk/groq"},
	})
	r, err := c.Resolve(Spec{Ref: "models.dev:openai/x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.BaseURL != "https://api.openai.com/v1" || r.Protocol != "openai" {
		t.Fatalf("resolved = %+v", r)
	}
	r, err = c.Resolve(Spec{Ref: "models.dev:groq/x"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.BaseURL != "https://api.groq.com/openai/v1" || r.Protocol != "openai" {
		t.Fatalf("resolved = %+v", r)
	}
}
