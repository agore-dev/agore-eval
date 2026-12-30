package drivers

import (
	"context"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/session"
	"os"
	"time"
)

type Model struct{}

func (Model) Name() string { return "model" }
func (Model) Run(ctx context.Context, rc *Context) (*core.Outcome, error) {
	if rc.Model == nil { return nil, fmt.Errorf("model driver requires a resolved model") }
	timeout := rc.Timeout
	if rc.Model.Timeout > 0 { timeout = rc.Model.Timeout }
	if timeout <= 0 { timeout = 120 * time.Second }
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	if llm.NormalizeProtocol(rc.Model.Protocol) == "mock" { return runMockModel(rc, start), nil }
	turns := rc.Case.CaseTurns()
	user := rc.Case.Input
	if len(turns) > 0 && user == "" { user = turns[0].Input }
	system := rc.Case.System
	client := rc.Client
	if client == nil { client = llm.NewClient() }
	res, err := client.Chat(ctx, llm.Request{
		Protocol: rc.Model.Protocol, Model: rc.Model.ID, BaseURL: rc.Model.BaseURL, APIKey: rc.Model.APIKey,
		Headers: rc.Model.Headers, System: system, Messages: []llm.Message{{Role: "user", Content: user}},
		MaxTokens: rc.Model.Output, Temperature: rc.Model.Temperature, Extra: rc.Model.Extra, Timeout: rc.Model.Timeout, Gate: rc.Model.Gate, Retry: rc.Model.Retry,
		OnRequest: func(url string, body []byte) {
			rc.recordPayload(session.Record{Type: session.TypeModel, Turn: 1, Attrs: map[string]any{"eval.model.phase": "request", "gen_ai.operation.name": "chat",
				"gen_ai.request.model": rc.Model.Ref, "gen_ai.provider.name": rc.Model.Provider, "http.request.method": "POST", "url.full": url}}, body)
		},
		OnResponse: func(status int, body []byte) {
			st := "ok"
			if status >= 300 { st = "error" }
			rc.recordPayload(session.Record{Type: session.TypeModel, Turn: 1, Status: st, Attrs: map[string]any{"eval.model.phase": "response",
				"gen_ai.operation.name": "chat", "gen_ai.request.model": rc.Model.Ref}}, body)
		},
	})
	if err != nil { return &core.Outcome{Error: err.Error(), Usage: core.Usage{LatencyMS: time.Since(start).Milliseconds()}}, nil }
	if res.Reasoning != "" {
		rc.recordPayload(session.Record{Type: session.TypeModel, Turn: 1, Attrs: map[string]any{"eval.model.phase": "reasoning",
			"gen_ai.operation.name": "chat", "gen_ai.request.model": rc.Model.Ref, "eval.model.reasoning_chars": len(res.Reasoning)}}, []byte(res.Reasoning))
	}
	out := &core.Outcome{Final: res.Text, Usage: core.Usage{InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens, LatencyMS: time.Since(start).Milliseconds()}}
	out.Usage.CostUSD = rc.Model.CostUSD(out.Usage.InputTokens, out.Usage.OutputTokens)
	return out, nil
}
func runMockModel(rc *Context, start time.Time) *core.Outcome {
	steps := rc.Mock
	if len(steps) == 0 { steps = []config.MockStep{{Text: "done"}} }
	out := &core.Outcome{}
	for i, step := range steps {
		if step.Tool != "" {
			args := step.Args
			if args == nil { args = map[string]any{} }
			rc.record(session.Record{Type: session.TypeToolCall, Turn: 1, Span: fmt.Sprintf("mock-call-%d", i+1), Status: "ok", Attrs: map[string]any{
				"gen_ai.operation.name": "execute_tool", "gen_ai.tool.name": step.Tool, "gen_ai.tool.call.arguments": args, "gen_ai.tool.call.id": fmt.Sprintf("mock-call-%d", i+1)}})
		} else if step.Text != "" { out.Final = step.Text }
		out.Usage.InputTokens++
		out.Usage.OutputTokens++
		out.Usage.Steps++
	}
	if out.Final == "" { out.Final = "done" }
	out.Usage.LatencyMS = time.Since(start).Milliseconds()
	return out
}
func APIKeyFromEnv(name string) string {
	if name == "" { return "" }
	v := os.Getenv(name)
	if v != "" { redact.RegisterSecret(v) }
	return v
}
