package drivers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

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

	var (
		out *core.Outcome
		err error
	)
	start := time.Now()
	switch normalizeProtocol(rc.Model.Protocol) {
	case "openai":
		out, err = runOpenAI(ctx, rc)
	case "anthropic":
		out, err = runAnthropic(ctx, rc)
	case "google":
		out, err = runGoogle(ctx, rc)
	default:
		return nil, fmt.Errorf("model %s: unsupported protocol %q", rc.Model.Ref, rc.Model.Protocol)
	}
	if out == nil {
		return nil, err
	}
	if out.Usage.LatencyMS == 0 {
		out.Usage.LatencyMS = time.Since(start).Milliseconds()
	}
	if out.Usage.CostUSD == 0 {
		out.Usage.CostUSD = rc.Model.CostUSD(out.Usage.InputTokens, out.Usage.OutputTokens)
	}
	return out, err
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

func runOpenAI(ctx context.Context, rc *Context) (*core.Outcome, error) {
	messages := []any{}
	if sys := caseString(rc, "system", "system_prompt"); sys != "" {
		messages = append(messages, map[string]any{"role": "system", "content": sys})
	}
	messages = append(messages, map[string]any{"role": "user", "content": rc.Case.FirstInput()})
	body := map[string]any{"model": rc.Model.ID, "messages": messages}
	if v, ok := caseInt(rc, "max_tokens"); ok {
		body["max_tokens"] = v
	}
	if v, ok := caseFloat(rc, "temperature"); ok {
		body["temperature"] = v
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	headers := map[string]string{}
	if rc.Model.APIKey != "" {
		headers["Authorization"] = "Bearer " + rc.Model.APIKey
	}
	if err := postJSON(ctx, chatURL(rc.Model.BaseURL), body, rc.Model.Headers, headers, &out, rc); err != nil {
		return err.outcome, err.err
	}
	final := ""
	if len(out.Choices) > 0 {
		final = out.Choices[0].Message.Content
	}
	return &core.Outcome{
		Final: final,
		Usage: core.Usage{InputTokens: out.Usage.PromptTokens, OutputTokens: out.Usage.CompletionTokens},
	}, nil
}

func runAnthropic(ctx context.Context, rc *Context) (*core.Outcome, error) {
	body := map[string]any{
		"model":      rc.Model.ID,
		"max_tokens": maxTokens(rc, rc.Model.Output, 4096),
		"messages": []any{
			map[string]any{"role": "user", "content": rc.Case.FirstInput()},
		},
	}
	if sys := caseString(rc, "system", "system_prompt"); sys != "" {
		body["system"] = sys
	}
	if v, ok := caseFloat(rc, "temperature"); ok {
		body["temperature"] = v
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	headers := map[string]string{"anthropic-version": "2023-06-01"}
	if rc.Model.APIKey != "" {
		headers["x-api-key"] = rc.Model.APIKey
	}
	if err := postJSON(ctx, anthropicURL(rc.Model.BaseURL), body, rc.Model.Headers, headers, &out, rc); err != nil {
		return err.outcome, err.err
	}
	var b strings.Builder
	for _, c := range out.Content {
		if c.Type == "" || c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	return &core.Outcome{
		Final: b.String(),
		Usage: core.Usage{InputTokens: out.Usage.InputTokens, OutputTokens: out.Usage.OutputTokens},
	}, nil
}

func runGoogle(ctx context.Context, rc *Context) (*core.Outcome, error) {
	body := map[string]any{
		"contents": []any{
			map[string]any{"role": "user", "parts": []any{map[string]any{"text": rc.Case.FirstInput()}}},
		},
		"generationConfig": map[string]any{
			"maxOutputTokens": maxTokens(rc, rc.Model.Output, 4096),
		},
	}
	if sys := caseString(rc, "system", "system_prompt"); sys != "" {
		body["systemInstruction"] = map[string]any{"parts": []any{map[string]any{"text": sys}}}
	}
	if v, ok := caseFloat(rc, "temperature"); ok {
		body["generationConfig"].(map[string]any)["temperature"] = v
	}
	headers := map[string]string{}
	if rc.Model.APIKey != "" {
		headers["x-goog-api-key"] = rc.Model.APIKey
	}
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := postJSON(ctx, googleURL(rc.Model.BaseURL, rc.Model.ID), body, rc.Model.Headers, headers, &out, rc); err != nil {
		return err.outcome, err.err
	}
	var b strings.Builder
	if len(out.Candidates) > 0 {
		for _, p := range out.Candidates[0].Content.Parts {
			b.WriteString(p.Text)
		}
	}
	return &core.Outcome{
		Final: b.String(),
		Usage: core.Usage{
			InputTokens:  out.UsageMetadata.PromptTokenCount,
			OutputTokens: out.UsageMetadata.CandidatesTokenCount,
		},
	}, nil
}

// httpError carries a non-2xx response while preserving already-parsed output.
type httpError struct {
	outcome *core.Outcome
	err     error
}

func postJSON(ctx context.Context, url string, body any, custom, headers map[string]string, out any, rc *Context) *httpError {
	b, err := json.Marshal(body)
	if err != nil {
		return &httpError{err: err}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return &httpError{err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for k, v := range custom {
		req.Header.Set(k, v)
	}
	rc.recordPayload(session.Record{Type: session.TypeModel, Turn: 1, Attrs: map[string]any{
		"eval.model.phase":      "request",
		"gen_ai.operation.name": "chat",
		"gen_ai.request.model":  rc.Model.Ref,
		"gen_ai.provider.name":  rc.Model.Provider,
		"http.request.method":   http.MethodPost,
		"url.full":              url,
	}}, b)
	start := time.Now()
	resp, err := (&http.Client{Timeout: 120 * time.Second}).Do(req)
	if err != nil {
		return &httpError{outcome: &core.Outcome{Error: err.Error(), Usage: core.Usage{LatencyMS: time.Since(start).Milliseconds()}}}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 300 {
		return &httpError{outcome: &core.Outcome{
			Error: fmt.Sprintf("model HTTP %d: %s", resp.StatusCode, truncate(string(raw), 1000)),
			Usage: core.Usage{LatencyMS: time.Since(start).Milliseconds()},
		}}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &httpError{err: fmt.Errorf("decode model response: %w", err)}
	}
	rc.recordPayload(session.Record{Type: session.TypeModel, Turn: 1, Status: "ok", Attrs: map[string]any{
		"eval.model.phase":      "response",
		"gen_ai.operation.name": "chat",
		"gen_ai.request.model":  rc.Model.Ref,
		"gen_ai.response.id":    resp.Header.Get("x-request-id"),
	}}, raw)
	return nil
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

func maxTokens(rc *Context, limit, fallback int) int {
	if v, ok := caseInt(rc, "max_tokens"); ok && v > 0 {
		return v
	}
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

func caseInt(rc *Context, key string) (int, bool) {
	switch v := rc.Case.Expected[key].(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	case uint64:
		return int(v), true
	default:
		return 0, false
	}
}

func caseFloat(rc *Context, key string) (float64, bool) {
	switch v := rc.Case.Expected[key].(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

// APIKeyFromEnv resolves a model API key from the configured environment
// variable name.
func APIKeyFromEnv(name string) string {
	if name == "" {
		return ""
	}
	return os.Getenv(name)
}
