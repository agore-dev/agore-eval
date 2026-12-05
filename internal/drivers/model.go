package drivers

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
)

// Model calls a model provider directly. It supports the OpenAI,
// Anthropic, and Google Generative Language protocols.
type Model struct{}

func (Model) Name() string { return "model" }

func (Model) Run(ctx context.Context, rc *Context) (*core.Outcome, error) {
	if rc.Model == nil {
		return nil, fmt.Errorf("model driver requires a resolved model")
	}
	timeout := rc.Timeout
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	if normalizeProtocol(rc.Model.Protocol) == "mock" {
		return runMockModel(rc, start), nil
	}
	res, httpErr := chatOnce(ctx, rc.Model, chatRequest{
		System:      caseString(rc, "system", "system_prompt"),
		User:        rc.Case.Input,
		MaxTokens:   rc.Model.Output,
		Temperature: rc.Model.Temperature,
	}, func(rec session.Record, b []byte) { rc.recordPayload(rec, b) })
	if httpErr != nil {
		return httpErr.outcome, httpErr.err
	}
	out := &core.Outcome{
		Final: res.Text,
		Usage: core.Usage{InputTokens: res.InputTokens, OutputTokens: res.OutputTokens},
	}
	if out.Usage.LatencyMS == 0 {
		out.Usage.LatencyMS = time.Since(start).Milliseconds()
	}
	if out.Usage.CostUSD == 0 {
		out.Usage.CostUSD = rc.Model.CostUSD(out.Usage.InputTokens, out.Usage.OutputTokens)
	}
	return out, nil
}

// runMockModel executes a scripted, single-turn mock model. A direct model
// call has no tool loop, so every tool step is recorded as an observable tool
// call and the last final step becomes the answer. This keeps model-axis mock
// evaluations usable for trajectory and contains scorers.
func runMockModel(rc *Context, start time.Time) *core.Outcome {
	steps := rc.Mock
	if len(steps) == 0 {
		steps = []config.MockStep{{Final: "done"}}
	}
	out := &core.Outcome{}
	for i, step := range steps {
		if step.Tool != "" {
			args := step.Args
			if args == nil {
				args = map[string]any{}
			}
			attrs := map[string]any{
				"gen_ai.operation.name":      "execute_tool",
				"gen_ai.tool.name":           step.Tool,
				"gen_ai.tool.call.arguments": args,
				"gen_ai.tool.call.id":        fmt.Sprintf("mock-call-%d", i+1),
			}
			rc.record(session.Record{
				Type:   session.TypeToolCall,
				Turn:   1,
				Span:   fmt.Sprintf("mock-call-%d", i+1),
				Status: "ok",
				Attrs:  attrs,
			})
		} else if step.Final != "" {
			out.Final = step.Final
		}
		out.Usage.InputTokens++
		out.Usage.OutputTokens++
		out.Usage.Steps++
	}
	if out.Final == "" {
		out.Final = "done"
	}
	out.Usage.LatencyMS = time.Since(start).Milliseconds()
	return out
}

func normalizeProtocol(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "openai", "openai-compatible", "openai_compatible", "chat":
		return "openai"
	case "anthropic", "claude":
		return "anthropic"
	case "google", "gemini", "google-generative-ai":
		return "google"
	default:
		return p
	}
}

func chatURL(base string) string {
	base = strings.TrimRight(base, "/")
	switch {
	case strings.HasSuffix(base, "/chat/completions"):
		return base
	case strings.HasSuffix(base, "/v1"):
		return base + "/chat/completions"
	default:
		return base + "/v1/chat/completions"
	}
}

func anthropicURL(base string) string {
	base = strings.TrimRight(base, "/")
	switch {
	case strings.HasSuffix(base, "/messages"):
		return base
	case strings.HasSuffix(base, "/v1"):
		return base + "/messages"
	default:
		return base + "/v1/messages"
	}
}

func googleURL(base, model string) string {
	base = strings.TrimRight(base, "/")
	if strings.Contains(base, ":generateContent") {
		return base
	}
	model = url.PathEscape(model)
	switch {
	case strings.HasSuffix(base, "/v1beta"), strings.HasSuffix(base, "/v1"):
		return base + "/models/" + model + ":generateContent"
	default:
		return base + "/v1beta/models/" + model + ":generateContent"
	}
}

func maxTokens(limit, fallback int) int {
	if limit > 0 {
		if limit > fallback {
			return fallback
		}
		return limit
	}
	return fallback
}

func caseString(rc *Context, keys ...string) string {
	for _, key := range keys {
		if v, ok := rc.Case.Expected[key].(string); ok && v != "" {
			return v
		}
	}
	return ""
}

// APIKeyFromEnv resolves a model API key from the configured environment
// variable name.
func APIKeyFromEnv(name string) string {
	if name == "" {
		return ""
	}
	return os.Getenv(name)
}
