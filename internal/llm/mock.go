package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

type MockStep struct {
	Tool string
	Args map[string]any
	Text string
}
type Mock struct {
	Model string
	mu    sync.Mutex
	steps []MockStep
	index int
}

func NewMock(model string, steps []MockStep) *Mock { return &Mock{Model: model, steps: append([]MockStep(nil), steps...)} }
func (m *Mock) Next() Response {
	m.mu.Lock()
	idx := m.index
	if idx < len(m.steps) { m.index++ }
	model := m.Model
	m.mu.Unlock()
	step := MockStep{Text: "done"}
	if idx < len(m.steps) { step = m.steps[idx] }
	resp := Response{Model: model, ResponseID: fmt.Sprintf("mock-%d", idx+1)}
	if step.Tool != "" {
		args := step.Args
		if args == nil { args = map[string]any{} }
		raw, _ := json.Marshal(args)
		resp.ToolCalls = []ToolCall{{ID: fmt.Sprintf("call_mock_%d", idx+1), Name: step.Tool, Arguments: args, RawArguments: string(raw)}}
		resp.Usage = Usage{1, 1}
		return resp
	}
	resp.Text = step.Text
	if resp.Text == "" { resp.Text = "done" }
	out := estimateTokens([]byte(resp.Text))
	if out < 1 { out = 1 }
	resp.Usage = Usage{1, out}
	return resp
}
func (m *Mock) Chat(_ context.Context, req Request) (Response, error) {
	m.mu.Lock()
	if m.Model == "" { m.Model = req.Model }
	m.mu.Unlock()
	return m.Next(), nil
}
func estimateTokens(b []byte) int {
	n := len(b) / 4
	if n < 1 && len(b) > 0 { n = 1 }
	return n
}
func EncodeMockResponse(protocol, model string, resp Response) []byte {
	if model == "" { model = resp.Model }
	if model == "" { model = "mock" }
	if resp.ResponseID == "" { resp.ResponseID = "mock" }
	switch NormalizeProtocol(protocol) {
	case "anthropic":
		var content []any
		stop := "end_turn"
		if len(resp.ToolCalls) > 0 {
			stop = "tool_use"
			for _, c := range resp.ToolCalls { content = append(content, map[string]any{"type": "tool_use", "id": c.ID, "name": c.Name, "input": nonNilArgs(c)}) }
		} else { content = append(content, map[string]any{"type": "text", "text": resp.Text}) }
		return mustJSON(map[string]any{"id": resp.ResponseID, "type": "message", "role": "assistant", "model": model, "content": content, "stop_reason": stop,
			"usage": map[string]any{"input_tokens": resp.Usage.InputTokens, "output_tokens": resp.Usage.OutputTokens}})
	case "google":
		var parts []any
		if len(resp.ToolCalls) > 0 {
			for _, c := range resp.ToolCalls {
				fc := map[string]any{"name": c.Name, "args": nonNilArgs(c)}
				if c.ID != "" { fc["id"] = c.ID }
				parts = append(parts, map[string]any{"functionCall": fc})
			}
		} else { parts = append(parts, map[string]any{"text": resp.Text}) }
		return mustJSON(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"role": "model", "parts": parts}, "finishReason": "STOP", "index": 0}},
			"usageMetadata": map[string]any{"promptTokenCount": resp.Usage.InputTokens, "candidatesTokenCount": resp.Usage.OutputTokens, "totalTokenCount": resp.Usage.InputTokens + resp.Usage.OutputTokens},
			"modelVersion":  model, "responseId": resp.ResponseID})
	default:
		msg := map[string]any{"role": "assistant"}
		finish := "stop"
		if len(resp.ToolCalls) > 0 {
			msg["content"] = nil
			finish = "tool_calls"
			var calls []any
			for _, c := range resp.ToolCalls { calls = append(calls, map[string]any{"id": c.ID, "type": "function", "function": map[string]any{"name": c.Name, "arguments": toolArgumentsString(c)}}) }
			msg["tool_calls"] = calls
		} else { msg["content"] = resp.Text }
		return mustJSON(map[string]any{"id": resp.ResponseID, "object": "chat.completion", "created": time.Now().Unix(), "model": model,
			"choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": finish}},
			"usage":   map[string]any{"prompt_tokens": resp.Usage.InputTokens, "completion_tokens": resp.Usage.OutputTokens, "total_tokens": resp.Usage.InputTokens + resp.Usage.OutputTokens}})
	}
}
func EncodeMockSSE(protocol, model string, resp Response) []byte {
	if model == "" { model = resp.Model }
	if model == "" { model = "mock" }
	if resp.ResponseID == "" { resp.ResponseID = "mock" }
	var w bytes.Buffer
	switch NormalizeProtocol(protocol) {
	case "anthropic":
		ev := func(name string, payload map[string]any) { fmt.Fprintf(&w, "event: %s\ndata: %s\n\n", name, mustJSON(payload)) }
		ev("message_start", map[string]any{"type": "message_start", "message": map[string]any{"id": resp.ResponseID, "type": "message", "role": "assistant", "model": model, "content": []any{}, "usage": map[string]any{"input_tokens": resp.Usage.InputTokens, "output_tokens": 0}}})
		stop := "end_turn"
		if len(resp.ToolCalls) > 0 {
			stop = "tool_use"
			for i, c := range resp.ToolCalls {
				ev("content_block_start", map[string]any{"type": "content_block_start", "index": i, "content_block": map[string]any{"type": "tool_use", "id": c.ID, "name": c.Name, "input": map[string]any{}}})
				ev("content_block_delta", map[string]any{"type": "content_block_delta", "index": i, "delta": map[string]any{"type": "input_json_delta", "partial_json": toolArgumentsString(c)}})
				ev("content_block_stop", map[string]any{"type": "content_block_stop", "index": i})
			}
		} else {
			ev("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": map[string]any{"type": "text", "text": ""}})
			ev("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": map[string]any{"type": "text_delta", "text": resp.Text}})
			ev("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
		}
		ev("message_delta", map[string]any{"type": "message_delta", "delta": map[string]any{"stop_reason": stop}, "usage": map[string]any{"output_tokens": resp.Usage.OutputTokens}})
		ev("message_stop", map[string]any{"type": "message_stop"})
	case "google":
		fmt.Fprintf(&w, "data: %s\n\n", EncodeMockResponse("google", model, resp))
	default:
		delta := map[string]any{"role": "assistant"}
		finish := "stop"
		if len(resp.ToolCalls) > 0 {
			finish = "tool_calls"
			var calls []any
			for i, c := range resp.ToolCalls { calls = append(calls, map[string]any{"index": i, "id": c.ID, "type": "function", "function": map[string]any{"name": c.Name, "arguments": toolArgumentsString(c)}}) }
			delta["tool_calls"] = calls
			delta["content"] = nil
		} else { delta["content"] = resp.Text }
		chunk := map[string]any{"id": resp.ResponseID, "object": "chat.completion.chunk", "created": time.Now().Unix(), "model": model,
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
			"usage":   map[string]any{"prompt_tokens": resp.Usage.InputTokens, "completion_tokens": resp.Usage.OutputTokens, "total_tokens": resp.Usage.InputTokens + resp.Usage.OutputTokens}}
		fmt.Fprintf(&w, "data: %s\n\n", mustJSON(chunk))
		io.WriteString(&w, "data: [DONE]\n\n")
	}
	return w.Bytes()
}
func nonNilArgs(c ToolCall) map[string]any {
	if c.Arguments == nil { return map[string]any{} }
	return c.Arguments
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
func RequestText(body []byte) string {
	var obj map[string]any
	if json.Unmarshal(body, &obj) != nil { return "" }
	var b strings.Builder
	appendContent := func(v any) {
		switch t := v.(type) {
		case string:
			b.WriteString(t)
			b.WriteByte('\n')
		case []any:
			for _, raw := range t {
				switch item := raw.(type) {
				case string:
					b.WriteString(item)
					b.WriteByte('\n')
				case map[string]any:
					if s, ok := item["text"].(string); ok {
						b.WriteString(s)
						b.WriteByte('\n')
					}
					if s, ok := item["content"].(string); ok {
						b.WriteString(s)
						b.WriteByte('\n')
					}
				}
			}
		}
	}
	appendContent(obj["system"])
	for _, raw := range asSlice(obj["messages"]) { appendContent(asMap(raw)["content"]) }
	for _, raw := range asSlice(obj["contents"]) {
		for _, pr := range asSlice(asMap(raw)["parts"]) {
			if s, ok := asMap(pr)["text"].(string); ok {
				b.WriteString(s)
				b.WriteByte('\n')
			}
		}
	}
	if sys := asMap(obj["systemInstruction"]); sys != nil {
		for _, pr := range asSlice(sys["parts"]) {
			if s, ok := asMap(pr)["text"].(string); ok {
				b.WriteString(s)
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}
