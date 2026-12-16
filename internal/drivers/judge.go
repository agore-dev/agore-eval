package drivers

import (
	"context"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/models"
	"os"
	"strings"
)

type Judge struct{ Catalog *models.Catalog }

func NewJudge(catalog *models.Catalog) *Judge { return &Judge{Catalog: catalog} }
func (j *Judge) Judge(ctx context.Context, req core.JudgeRequest) (core.JudgeResponse, error) {
	t := j.resolve(req.Model)
	if t.APIKey == "" {
		env := t.APIKeyEnv
		if env == "" { env = "AGORE_EVAL_JUDGE_API_KEY" }
		return core.JudgeResponse{}, fmt.Errorf("%w: set %s or AGORE_EVAL_JUDGE_API_KEY", core.ErrJudgeUnconfigured, env)
	}
	res, err := llm.NewClient().Chat(ctx, llm.Request{Protocol: t.Protocol, Model: t.ID, BaseURL: t.BaseURL, APIKey: t.APIKey, Headers: t.Headers,
		System: req.System, Messages: []llm.Message{{Role: "user", Content: req.User}}, MaxTokens: t.Output, Temperature: t.Temperature, JSON: req.JSON})
	if err != nil { return core.JudgeResponse{}, err }
	return core.JudgeResponse{Text: res.Text, Usage: core.Usage{InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens}}, nil
}
func (j *Judge) resolve(ref string) *ModelTarget {
	ref = strings.TrimSpace(ref)
	if ref == "" { ref = strings.TrimSpace(os.Getenv("AGORE_EVAL_JUDGE_MODEL")) }
	if ref == "" { ref = "gpt-4o-mini" }
	orig := strings.TrimPrefix(ref, "models.dev:")
	t := &ModelTarget{Ref: orig}
	if j.Catalog != nil {
		if r, err := models.ResolveRef(j.Catalog, orig); err == nil {
			t.Provider, t.ID, t.Protocol, t.BaseURL, t.APIKeyEnv, t.Headers = r.Provider, r.ID, r.Protocol, r.BaseURL, r.APIKeyEnv, r.Headers
			t.Output, t.Temperature, t.CostInput, t.CostOut = r.Limits.Output, r.Params.Temperature, r.Cost.Input, r.Cost.Output
		}
	}
	if t.ID == "" {
		if p, id, ok := strings.Cut(orig, "/"); ok {
			t.Provider, t.ID = p, id
		} else { t.Provider, t.ID = "openai", orig }
	}
	if t.Protocol == "" {
		switch strings.ToLower(t.Provider) {
		case "anthropic":
			t.Protocol = "anthropic"
		case "google", "gemini":
			t.Protocol = "google"
		default:
			t.Protocol = "openai"
		}
	}
	if t.BaseURL == "" {
		switch t.Protocol {
		case "anthropic":
			t.BaseURL = "https://api.anthropic.com/v1"
		case "google":
			t.BaseURL = "https://generativelanguage.googleapis.com/v1beta"
		default:
			t.BaseURL = "https://api.openai.com/v1"
		}
	}
	if t.APIKeyEnv == "" {
		switch t.Protocol {
		case "anthropic":
			t.APIKeyEnv = "ANTHROPIC_API_KEY"
		case "google":
			t.APIKeyEnv = "GEMINI_API_KEY"
		default:
			t.APIKeyEnv = "OPENAI_API_KEY"
		}
	}
	if base := strings.TrimSpace(os.Getenv("AGORE_EVAL_JUDGE_BASE_URL")); base != "" { t.BaseURL = base }
	t.APIKey = judgeAPIKey(t.APIKeyEnv, t.Protocol)
	return t
}
func judgeAPIKey(envName, protocol string) string {
	if k := strings.TrimSpace(os.Getenv("AGORE_EVAL_JUDGE_API_KEY")); k != "" { return k }
	if envName != "" {
		if k := strings.TrimSpace(os.Getenv(envName)); k != "" { return k }
	}
	keys := []string{"OPENAI_API_KEY"}
	switch llm.NormalizeProtocol(protocol) {
	case "anthropic":
		keys = []string{"ANTHROPIC_API_KEY"}
	case "google":
		keys = []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENERATIVE_AI_API_KEY"}
	}
	for _, e := range keys {
		if k := strings.TrimSpace(os.Getenv(e)); k != "" { return k }
	}
	return ""
}
