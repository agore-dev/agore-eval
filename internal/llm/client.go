package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Usage struct{ InputTokens, OutputTokens int }
type ToolCall struct {
	ID, Name     string
	Arguments    map[string]any
	RawArguments string
}
type ToolDef struct {
	Name, Description string
	Parameters        map[string]any
}
type Message struct {
	Role, Content, ToolCallID, Name string
	ToolCalls                       []ToolCall
}
type Request struct {
	Protocol, Model, BaseURL, APIKey string
	Headers                          map[string]string
	System                           string
	Messages                         []Message
	Tools                            []ToolDef
	MaxTokens                        int
	Temperature                      *float64
	JSON                             bool
	OnRequest                        func(url string, body []byte)
	OnResponse                       func(status int, body []byte)
}
type Response struct {
	Text       string
	ToolCalls  []ToolCall
	Usage      Usage
	ResponseID string
	Model      string
}
type Client struct{ HTTP *http.Client }

func NewClient() *Client { return &Client{HTTP: &http.Client{Timeout: 120 * time.Second}} }
func NormalizeProtocol(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "openai", "openai-compatible", "openai_compatible", "chat":
		return "openai"
	case "anthropic", "claude":
		return "anthropic"
	case "google", "gemini", "google-generative-ai":
		return "google"
	}
	return strings.ToLower(strings.TrimSpace(p))
}
func (c *Client) Chat(ctx context.Context, req Request) (Response, error) {
	switch NormalizeProtocol(req.Protocol) {
	case "openai":
		return c.chatOpenAI(ctx, req)
	case "anthropic":
		return c.chatAnthropic(ctx, req)
	case "google":
		return c.chatGoogle(ctx, req)
	}
	return Response{}, fmt.Errorf("model %s: unsupported protocol %q", req.Model, req.Protocol)
}
func (c *Client) post(ctx context.Context, req Request, endpoint string, headers map[string]string, body, out any) ([]byte, error) {
	b, err := json.Marshal(body)
	if err != nil { return nil, err }
	if req.OnRequest != nil { req.OnRequest(endpoint, b) }
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil { return nil, err }
	hr.Header.Set("Content-Type", "application/json")
	for k, v := range headers { hr.Header.Set(k, v) }
	for k, v := range req.Headers { hr.Header.Set(k, v) }
	cl := c.HTTP
	if cl == nil { cl = &http.Client{Timeout: 120 * time.Second} }
	resp, err := cl.Do(hr)
	if err != nil { return nil, err }
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil { return nil, err }
	if req.OnResponse != nil { req.OnResponse(resp.StatusCode, raw) }
	if resp.StatusCode >= 300 {
		msg := string(raw)
		if len(msg) > 1000 { msg = msg[:1000] + "...[truncated]" }
		return raw, fmt.Errorf("model HTTP %d: %s", resp.StatusCode, msg)
	}
	if err := json.Unmarshal(raw, out); err != nil { return raw, fmt.Errorf("decode model response: %w", err) }
	return raw, nil
}
func maxTokens(limit, fallback int) int {
	if limit > 0 { return limit }
	return fallback
}
