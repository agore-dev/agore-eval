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
	MaxRetries                       int
	RetryBase                        time.Duration
	RetryMax                         time.Duration
	Retry                            RetryPolicy
	Timeout                          time.Duration
	Extra                            map[string]any
	Gate                             *Gate
	OnRequest                        func(url string, body []byte)
	OnResponse                       func(status int, body []byte)
}
type Response struct {
	Text       string
	Reasoning  string
	ToolCalls  []ToolCall
	Usage      Usage
	ResponseID string
	Model      string
}
type Client struct {
	HTTP       *http.Client
	MaxRetries int
	RetryBase  time.Duration
	RetryMax   time.Duration
	Retry      RetryPolicy
}

func NewClient() *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 128
	transport.MaxIdleConnsPerHost = 32
	transport.IdleConnTimeout = 90 * time.Second
	return &Client{
		HTTP: &http.Client{
			Timeout:   120 * time.Second,
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) == 0 {
					return nil
				}
				if len(via) >= 10 {
					return fmt.Errorf("stopped after 10 redirects")
				}
				if !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
		MaxRetries: DefaultMaxRetries,
	}
}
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
func overlayRetry(base, over RetryPolicy) RetryPolicy {
	if over.MaxAttempts != 0 {
		base.MaxAttempts, base.MaxRetries = over.MaxAttempts, 0
	}
	if over.MaxRetries != 0 {
		base.MaxRetries, base.MaxAttempts = over.MaxRetries, 0
	}
	if over.BaseDelay > 0 {
		base.BaseDelay = over.BaseDelay
	}
	if over.MaxDelay > 0 {
		base.MaxDelay = over.MaxDelay
	}
	return base
}
func (c *Client) retryPolicy(req Request) RetryPolicy {
	p := c.Retry
	if p.MaxAttempts == 0 && p.MaxRetries == 0 && c.MaxRetries != 0 {
		p.MaxRetries = c.MaxRetries
	}
	if p.BaseDelay <= 0 {
		p.BaseDelay = c.RetryBase
	}
	if p.MaxDelay <= 0 {
		p.MaxDelay = c.RetryMax
	}
	p = overlayRetry(p, req.Retry)
	if req.MaxRetries != 0 {
		p.MaxRetries, p.MaxAttempts = req.MaxRetries, 0
	}
	if req.RetryBase > 0 {
		p.BaseDelay = req.RetryBase
	}
	if req.RetryMax > 0 {
		p.MaxDelay = req.RetryMax
	}
	if p.MaxAttempts == 0 && p.MaxRetries == 0 {
		p.MaxRetries = DefaultMaxRetries
	}
	return p.normalized()
}
func (c *Client) post(ctx context.Context, req Request, endpoint string, headers map[string]string, body, out any) ([]byte, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	cl := c.HTTP
	if cl == nil {
		cl = &http.Client{Timeout: 120 * time.Second}
	}
	if req.Timeout > 0 {
		cp := *cl
		cp.Timeout = req.Timeout
		cl = &cp
	}
	policy := c.retryPolicy(req)
	var lastErr error
	var lastRaw []byte
	for attempt := 0; ; attempt++ {
		release := func() {}
		if req.Gate != nil {
			r, err := req.Gate.Acquire(ctx)
			if err != nil {
				return nil, err
			}
			release = r
		}
		if req.OnRequest != nil {
			req.OnRequest(endpoint, b)
		}
		hr, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
		if err != nil {
			release()
			return nil, err
		}
		hr.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			hr.Header.Set(k, v)
		}
		for k, v := range req.Headers {
			hr.Header.Set(k, v)
		}
		resp, err := cl.Do(hr)
		if err != nil {
			release()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = err
			if attempt < policy.MaxRetries {
				if err := SleepContext(ctx, retryDelay(policy, attempt, nil, time.Now())); err != nil {
					return nil, err
				}
				continue
			}
			return nil, lastErr
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		release()
		if req.OnResponse != nil {
			req.OnResponse(resp.StatusCode, raw)
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return raw, ctx.Err()
			}
			lastErr, lastRaw = readErr, raw
			if attempt < policy.MaxRetries {
				if err := SleepContext(ctx, retryDelay(policy, attempt, resp.Header, time.Now())); err != nil {
					return raw, err
				}
				continue
			}
			return lastRaw, lastErr
		}
		if resp.StatusCode >= 300 {
			if RetryableStatus(resp.StatusCode) && attempt < policy.MaxRetries {
				delay := retryDelay(policy, attempt, resp.Header, time.Now())
				if resp.StatusCode == http.StatusTooManyRequests && req.Gate != nil {
					req.Gate.Cooldown(delay)
				}
				if err := SleepContext(ctx, delay); err != nil {
					return raw, err
				}
				continue
			}
			msg := string(raw)
			if len(msg) > 1000 {
				msg = msg[:1000] + "...[truncated]"
			}
			return raw, fmt.Errorf("model HTTP %d: %s", resp.StatusCode, msg)
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return raw, fmt.Errorf("decode model response: %w", err)
		}
		return raw, nil
	}
}
func maxTokens(limit, fallback int) int {
	if limit > 0 {
		return limit
	}
	return fallback
}
