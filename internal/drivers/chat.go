package drivers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
)

// chatRequest is one protocol-neutral chat turn. It is shared by the model
// driver and the llm_judge client.
type chatRequest struct {
	System      string
	User        string
	JSON        bool
	MaxTokens   int
	Temperature *float64
}

type chatResult struct {
	Text         string
	InputTokens  int
	OutputTokens int
}

// payloadRecorder records the raw request and response of a chat call.
type payloadRecorder func(session.Record, []byte)

// chatOnce calls one model turn using the OpenAI, Anthropic, or Google
// protocol. A nil recorder disables session payload recording.
func chatOnce(ctx context.Context, target *ModelTarget, req chatRequest, record payloadRecorder) (chatResult, *httpError) {
	if target == nil {
		return chatResult{}, &httpError{err: fmt.Errorf("chat requires a model target")}
	}
	switch normalizeProtocol(target.Protocol) {
	case "openai":
		return chatOpenAI(ctx, target, req, record)
	case "anthropic":
		return chatAnthropic(ctx, target, req, record)
	case "google":
		return chatGoogle(ctx, target, req, record)
	default:
		return chatResult{}, &httpError{err: fmt.Errorf("model %s: unsupported protocol %q", target.Ref, target.Protocol)}
	}
}

func chatOpenAI(ctx context.Context, target *ModelTarget, req chatRequest, record payloadRecorder) (chatResult, *httpError) {
	messages := []any{}
	if req.System != "" {
		messages = append(messages, map[string]any{"role": "system", "content": req.System})
	}
	messages = append(messages, map[string]any{"role": "user", "content": req.User})
	body := map[string]any{"model": target.ID, "messages": messages}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	if req.JSON {
		body["response_format"] = map[string]any{"type": "json_object"}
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
	if target.APIKey != "" {
		headers["Authorization"] = "Bearer " + target.APIKey
	}
	if err := postJSON(ctx, target, chatURL(target.BaseURL), body, target.Headers, headers, &out, record); err != nil {
		return chatResult{}, err
	}
	res := chatResult{
		InputTokens:  out.Usage.PromptTokens,
		OutputTokens: out.Usage.CompletionTokens,
	}
	if len(out.Choices) > 0 {
		res.Text = out.Choices[0].Message.Content
	}
	return res, nil
}

func chatAnthropic(ctx context.Context, target *ModelTarget, req chatRequest, record payloadRecorder) (chatResult, *httpError) {
	body := map[string]any{
		"model":      target.ID,
		"max_tokens": maxTokens(req.MaxTokens, 4096),
		"messages": []any{
			map[string]any{"role": "user", "content": req.User},
		},
	}
	if req.System != "" {
		body["system"] = req.System
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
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
	if target.APIKey != "" {
		headers["x-api-key"] = target.APIKey
	}
	if err := postJSON(ctx, target, anthropicURL(target.BaseURL), body, target.Headers, headers, &out, record); err != nil {
		return chatResult{}, err
	}
	var b strings.Builder
	for _, c := range out.Content {
		if c.Type == "" || c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	return chatResult{
		Text:         b.String(),
		InputTokens:  out.Usage.InputTokens,
		OutputTokens: out.Usage.OutputTokens,
	}, nil
}

func chatGoogle(ctx context.Context, target *ModelTarget, req chatRequest, record payloadRecorder) (chatResult, *httpError) {
	body := map[string]any{
		"contents": []any{
			map[string]any{"role": "user", "parts": []any{map[string]any{"text": req.User}}},
		},
		"generationConfig": map[string]any{
			"maxOutputTokens": maxTokens(req.MaxTokens, 4096),
		},
	}
	if req.System != "" {
		body["systemInstruction"] = map[string]any{"parts": []any{map[string]any{"text": req.System}}}
	}
	if req.Temperature != nil {
		body["generationConfig"].(map[string]any)["temperature"] = *req.Temperature
	}
	headers := map[string]string{}
	if target.APIKey != "" {
		headers["x-goog-api-key"] = target.APIKey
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
	if err := postJSON(ctx, target, googleURL(target.BaseURL, target.ID), body, target.Headers, headers, &out, record); err != nil {
		return chatResult{}, err
	}
	var b strings.Builder
	if len(out.Candidates) > 0 {
		for _, p := range out.Candidates[0].Content.Parts {
			b.WriteString(p.Text)
		}
	}
	return chatResult{
		Text:         b.String(),
		InputTokens:  out.UsageMetadata.PromptTokenCount,
		OutputTokens: out.UsageMetadata.CandidatesTokenCount,
	}, nil
}

// httpError carries a non-2xx response while preserving already-parsed output.
type httpError struct {
	outcome *core.Outcome
	err     error
}

func postJSON(ctx context.Context, target *ModelTarget, url string, body any, custom, headers map[string]string, out any, record payloadRecorder) *httpError {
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
	if record != nil {
		record(session.Record{Type: session.TypeModel, Turn: 1, Attrs: map[string]any{
			"eval.model.phase":      "request",
			"gen_ai.operation.name": "chat",
			"gen_ai.request.model":  target.Ref,
			"gen_ai.provider.name":  target.Provider,
			"http.request.method":   http.MethodPost,
			"url.full":              url,
		}}, b)
	}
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
	if record != nil {
		record(session.Record{Type: session.TypeModel, Turn: 1, Status: "ok", Attrs: map[string]any{
			"eval.model.phase":      "response",
			"gen_ai.operation.name": "chat",
			"gen_ai.request.model":  target.Ref,
			"gen_ai.response.id":    resp.Header.Get("x-request-id"),
		}}, raw)
	}
	return nil
}
