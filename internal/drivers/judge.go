package drivers

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/redact"
)

type Judge struct {
	Catalog     *models.Catalog
	Client      *llm.Client
	Models      map[string]*models.Resolved
	ModelErrors map[string]error
	GateFor     func(*models.Resolved) *llm.Gate
}

func NewJudge(catalog *models.Catalog) *Judge { return &Judge{Catalog: catalog} }

// Configure attaches the shared runner client, named eval.yaml models, and rate gates.
func (j *Judge) Configure(client *llm.Client, named map[string]*models.Resolved, errs map[string]error, gateFor func(*models.Resolved) *llm.Gate) {
	if j == nil {
		return
	}
	j.Client, j.Models, j.ModelErrors, j.GateFor = client, named, errs, gateFor
}

func (j *Judge) Judge(ctx context.Context, req core.JudgeRequest) (core.JudgeResponse, error) {
	t, err := j.resolve(req.Model)
	if err != nil {
		return core.JudgeResponse{}, err
	}
	if t.APIKey == "" {
		env := t.APIKeyEnv
		if env == "" {
			env = "AGORE_EVAL_JUDGE_API_KEY"
		}
		return core.JudgeResponse{}, fmt.Errorf("%w: set %s or AGORE_EVAL_JUDGE_API_KEY", core.ErrJudgeUnconfigured, env)
	}
	client := j.Client
	if client == nil {
		client = llm.NewClient()
	}
	res, err := client.Chat(ctx, llm.Request{
		Protocol: t.Protocol, Model: t.ID, BaseURL: t.BaseURL, APIKey: t.APIKey, Headers: t.Headers,
		System: req.System, Messages: []llm.Message{{Role: "user", Content: req.User}},
		MaxTokens: t.Output, Temperature: t.Temperature, JSON: req.JSON,
		Extra: t.Extra, Timeout: t.Timeout, Gate: t.Gate, Retry: t.Retry,
	})
	if err != nil {
		return core.JudgeResponse{}, err
	}
	return core.JudgeResponse{Text: res.Text, Usage: core.Usage{InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens}}, nil
}

// Describe resolves a judge model without reading any API key environment
// variable. It is used to build cache keys that must never contain secrets.
func (j *Judge) Describe(ref string) (*ModelTarget, error) { return j.resolveWithKey(ref, false) }

func (j *Judge) resolve(ref string) (*ModelTarget, error) { return j.resolveWithKey(ref, true) }

func (j *Judge) resolveWithKey(ref string, withKey bool) (*ModelTarget, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		ref = strings.TrimSpace(os.Getenv("AGORE_EVAL_JUDGE_MODEL"))
	}
	if ref == "" {
		ref = "gpt-4o-mini"
	}
	orig := strings.TrimPrefix(ref, "models.dev:")
	if j != nil {
		if r, ok := j.Models[ref]; ok {
			return j.targetFromResolved(ref, r, withKey), nil
		}
		if r, ok := j.Models[orig]; ok {
			return j.targetFromResolved(ref, r, withKey), nil
		}
		if err, ok := j.ModelErrors[ref]; ok {
			return nil, fmt.Errorf("judge model %q: %w", ref, err)
		}
		if err, ok := j.ModelErrors[orig]; ok {
			return nil, fmt.Errorf("judge model %q: %w", ref, err)
		}
	}
	r, err := models.ResolveRef(j.Catalog, orig)
	if err != nil {
		return nil, fmt.Errorf("resolve judge model %q: %w", ref, err)
	}
	return j.targetFromResolved(ref, r, withKey), nil
}

func (j *Judge) targetFromResolved(ref string, r *models.Resolved, withKey bool) *ModelTarget {
	if r == nil {
		return &ModelTarget{Ref: ref}
	}
	t := &ModelTarget{
		Ref: ref, Provider: r.Provider, ID: r.ID, Protocol: r.Protocol, BaseURL: r.BaseURL, APIKeyEnv: r.APIKeyEnv,
		Headers: r.Headers, Output: r.Limits.Output, Temperature: r.Params.Temperature,
		CostInput: r.Cost.Input, CostOut: r.Cost.Output, Extra: r.Params.Extra,
		Timeout: time.Duration(r.TimeoutS) * time.Second, Retry: RetryPolicyFromConfig(r.Retry),
	}
	if j != nil && j.GateFor != nil {
		t.Gate = j.GateFor(r)
	}
	if t.Temperature == nil {
		zero := 0.0
		t.Temperature = &zero
	}
	if base := strings.TrimSpace(os.Getenv("AGORE_EVAL_JUDGE_BASE_URL")); base != "" {
		t.BaseURL = base
	}
	if withKey {
		t.APIKey = judgeAPIKey(t.APIKeyEnv, t.Protocol)
	}
	return t
}

func judgeAPIKey(envName, protocol string) string {
	if k := strings.TrimSpace(os.Getenv("AGORE_EVAL_JUDGE_API_KEY")); k != "" {
		redact.RegisterSecret(k)
		return k
	}
	if envName != "" {
		if k := strings.TrimSpace(os.Getenv(envName)); k != "" {
			redact.RegisterSecret(k)
			return k
		}
	}
	keys := []string{"OPENAI_API_KEY"}
	switch llm.NormalizeProtocol(protocol) {
	case "anthropic":
		keys = []string{"ANTHROPIC_API_KEY"}
	case "google":
		keys = []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GOOGLE_GENERATIVE_AI_API_KEY"}
	}
	for _, e := range keys {
		if k := strings.TrimSpace(os.Getenv(e)); k != "" {
			redact.RegisterSecret(k)
			return k
		}
	}
	return ""
}
