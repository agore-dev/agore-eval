package drivers

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/models"
)

// Judge implements core.JudgeClient for the llm_judge scorer. It resolves a
// provider/model reference through the models.dev catalog and calls the model
// with the same OpenAI, Anthropic, and Google transport used by Model.
type Judge struct {
	Catalog *models.Catalog
}

func NewJudge(catalog *models.Catalog) *Judge {
	return &Judge{Catalog: catalog}
}

func (j *Judge) Judge(ctx context.Context, req core.JudgeRequest) (core.JudgeResponse, error) {
	target := j.resolve(req.Model)
	if target.APIKey == "" {
		env := target.APIKeyEnv
		if env == "" {
			env = "AGORE_EVAL_JUDGE_API_KEY"
		}
		return core.JudgeResponse{}, fmt.Errorf("%w: set %s or AGORE_EVAL_JUDGE_API_KEY", core.ErrJudgeUnconfigured, env)
	}
	res, httpErr := chatOnce(ctx, target, chatRequest{
		System:      req.System,
		User:        req.User,
		JSON:        req.JSON,
		MaxTokens:   target.Output,
		Temperature: target.Temperature,
	}, nil)
	if httpErr != nil {
		if httpErr.err != nil {
			return core.JudgeResponse{}, httpErr.err
		}
		if httpErr.outcome != nil {
			return core.JudgeResponse{}, errors.New(httpErr.outcome.Error)
		}
		return core.JudgeResponse{}, fmt.Errorf("judge call failed")
	}
	return core.JudgeResponse{
		Text: res.Text,
		Usage: core.Usage{
			InputTokens:  res.InputTokens,
			OutputTokens: res.OutputTokens,
		},
	}, nil
}

func (j *Judge) resolve(ref string) *ModelTarget {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		ref = strings.TrimSpace(os.Getenv("AGORE_EVAL_JUDGE_MODEL"))
	}
	if ref == "" {
		ref = "gpt-4o-mini"
	}
	ref = strings.TrimPrefix(ref, "models.dev:")
	original := ref

	provider, id := "", ref
	if i := strings.Index(ref, "/"); i > 0 {
		provider, id = ref[:i], ref[i+1:]
	}
	if provider == "" && j.Catalog != nil {
		if m, ok := j.Catalog.Lookup(ref); ok {
			provider, id = m.Provider, m.ID
		}
	}
	if provider == "" {
		provider = "openai"
	}

	target := &ModelTarget{Provider: provider, ID: id, Ref: provider + "/" + id}
	if j.Catalog != nil {
		if r, err := j.Catalog.Resolve(models.Spec{Ref: original, Provider: provider, ID: id}, nil); err == nil {
			target.Protocol = r.Protocol
			target.BaseURL = r.BaseURL
			target.APIKeyEnv = r.APIKeyEnv
			target.Headers = r.Headers
			target.CostInput = r.Cost.Input
			target.CostOut = r.Cost.Output
		}
	}
	if target.Protocol == "" {
		target.Protocol = judgeProtocol(provider)
	}
	if target.BaseURL == "" {
		target.BaseURL = judgeBaseURL(provider)
	}
	if target.APIKeyEnv == "" {
		target.APIKeyEnv = judgeKeyEnv(provider)
	}
	if base := strings.TrimSpace(os.Getenv("AGORE_EVAL_JUDGE_BASE_URL")); base != "" {
		target.BaseURL = base
	}
	target.APIKey = judgeAPIKey(target.APIKeyEnv, target.Protocol)
	return target
}

func judgeProtocol(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "anthropic":
		return "anthropic"
	case "google", "gemini":
		return "google"
	default:
		return "openai"
	}
}

func judgeBaseURL(provider string) string {
	switch judgeProtocol(provider) {
	case "anthropic":
		return "https://api.anthropic.com/v1"
	case "google":
		return "https://generativelanguage.googleapis.com/v1beta"
	default:
		return "https://api.openai.com/v1"
	}
}

func judgeKeyEnv(provider string) string {
	switch judgeProtocol(provider) {
	case "anthropic":
		return "ANTHROPIC_API_KEY"
	case "google":
		return "GEMINI_API_KEY"
	default:
		return "OPENAI_API_KEY"
	}
}

func judgeAPIKey(envName, protocol string) string {
	if key := strings.TrimSpace(os.Getenv("AGORE_EVAL_JUDGE_API_KEY")); key != "" {
		return key
	}
	if envName != "" {
		if key := strings.TrimSpace(os.Getenv(envName)); key != "" {
			return key
		}
	}
	var fallbacks []string
	switch normalizeProtocol(protocol) {
	case "anthropic":
		fallbacks = []string{"ANTHROPIC_API_KEY"}
	case "google":
		fallbacks = []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENERATIVE_AI_API_KEY"}
	default:
		fallbacks = []string{"OPENAI_API_KEY"}
	}
	for _, env := range fallbacks {
		if key := strings.TrimSpace(os.Getenv(env)); key != "" {
			return key
		}
	}
	return ""
}
