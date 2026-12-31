package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

func ChatURL(base string) string {
	base = strings.TrimRight(base, "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	if strings.HasSuffix(base, "/chat/completions") { return base }
	if u, err := url.Parse(base); err == nil && strings.Trim(u.Path, "/") != "" { return base + "/chat/completions" }
	return base + "/v1/chat/completions"
}
func AnthropicURL(base string) string {
	base = strings.TrimRight(base, "/")
	if base == "" {
		base = "https://api.anthropic.com"
	}
	switch {
	case strings.HasSuffix(base, "/messages"):
		return base
	case strings.HasSuffix(base, "/v1"):
		return base + "/messages"
	}
	return base + "/v1/messages"
}
func GoogleURL(base, model string) string {
	base = strings.TrimRight(base, "/")
	if base == "" {
		base = "https://generativelanguage.googleapis.com"
	}
	if strings.Contains(base, ":generateContent") || strings.Contains(base, ":streamGenerateContent") { return base }
	model = url.PathEscape(model)
	if strings.HasSuffix(base, "/v1beta") || strings.HasSuffix(base, "/v1") { return base + "/models/" + model + ":generateContent" }
	return base + "/v1beta/models/" + model + ":generateContent"
}
func toolArgumentsString(c ToolCall) string {
	if c.RawArguments != "" { return c.RawArguments }
	if c.Arguments == nil { return "{}" }
	b, err := json.Marshal(c.Arguments)
	if err != nil { return "{}" }
	return string(b)
}
func parseArgs(raw string) (map[string]any, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" { return map[string]any{}, "" }
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m == nil { return map[string]any{}, raw }
	return m, raw
}
func (c *Client) chatOpenAI(ctx context.Context, req Request) (Response, error) {
	var msgs []any
	if req.System != "" { msgs = append(msgs, map[string]any{"role": "system", "content": req.System}) }
	for _, m := range req.Messages {
		item := map[string]any{"role": m.Role}
		if m.Role == "assistant" {
			if m.Content != "" {
				item["content"] = m.Content
			} else if len(m.ToolCalls) > 0 {
				item["content"] = nil
			} else { item["content"] = "" }
			if len(m.ToolCalls) > 0 {
				calls := make([]any, 0, len(m.ToolCalls))
				for _, cl := range m.ToolCalls { calls = append(calls, map[string]any{"id": cl.ID, "type": "function", "function": map[string]any{"name": cl.Name, "arguments": toolArgumentsString(cl)}}) }
				item["tool_calls"] = calls
			}
		} else {
			item["content"] = m.Content
			if m.Role == "tool" {
				item["tool_call_id"] = m.ToolCallID
				if m.Name != "" { item["name"] = m.Name }
			}
		}
		msgs = append(msgs, item)
	}
	body := map[string]any{"model": req.Model, "messages": msgs}
	if req.MaxTokens > 0 { body["max_tokens"] = req.MaxTokens }
	if req.Temperature != nil { body["temperature"] = *req.Temperature }
	if req.JSON { body["response_format"] = map[string]any{"type": "json_object"} }
	if len(req.Tools) > 0 {
		tools := make([]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			params := t.Parameters
			if params == nil { params = map[string]any{"type": "object", "properties": map[string]any{}} }
			tools = append(tools, map[string]any{"type": "function", "function": map[string]any{"name": t.Name, "description": t.Description, "parameters": params}})
		}
		body["tools"] = tools
	}
	mergeExtra(body, req.Extra, "model", "messages")
	headers := map[string]string{}
	if req.APIKey != "" { headers["Authorization"] = "Bearer " + req.APIKey }
	var out struct {
		ID      string `json:"id"`
		Choices []struct {
			Message struct {
				Content          any    `json:"content"`
				ReasoningContent string `json:"reasoning_content"`
				ToolCalls        []struct {
					ID       string                           `json:"id"`
					Function struct{ Name, Arguments string } `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			InputTokens      int `json:"input_tokens"`
			OutputTokens     int `json:"output_tokens"`
		} `json:"usage"`
	}
	if _, err := c.post(ctx, req, ChatURL(req.BaseURL), headers, body, &out); err != nil { return Response{}, err }
	res := Response{ResponseID: out.ID, Model: req.Model}
	if len(out.Choices) > 0 {
		res.Text = contentString(out.Choices[0].Message.Content)
		res.Reasoning = out.Choices[0].Message.ReasoningContent
		for _, cl := range out.Choices[0].Message.ToolCalls {
			args, raw := parseArgs(cl.Function.Arguments)
			res.ToolCalls = append(res.ToolCalls, ToolCall{ID: cl.ID, Name: cl.Function.Name, Arguments: args, RawArguments: raw})
		}
	}
	res.Usage.InputTokens = firstNonZero(out.Usage.PromptTokens, out.Usage.InputTokens)
	res.Usage.OutputTokens = firstNonZero(out.Usage.CompletionTokens, out.Usage.OutputTokens)
	return res, nil
}
func (c *Client) chatAnthropic(ctx context.Context, req Request) (Response, error) {
	body := map[string]any{"model": req.Model, "max_tokens": anthropicMaxTokens(req)}
	if req.System != "" { body["system"] = req.System }
	if req.Temperature != nil { body["temperature"] = *req.Temperature }
	var msgs []any
	appendMsg := func(role string, block map[string]any) {
		if n := len(msgs); n > 0 {
			last := msgs[n-1].(map[string]any)
			if last["role"] == role {
				last["content"] = append(last["content"].([]any), block)
				return
			}
		}
		msgs = append(msgs, map[string]any{"role": role, "content": []any{block}})
	}
	for _, m := range req.Messages {
		switch m.Role {
		case "system":
			if req.System == "" { body["system"] = m.Content }
		case "assistant":
			if m.Content != "" { appendMsg("assistant", map[string]any{"type": "text", "text": m.Content}) }
			for _, cl := range m.ToolCalls {
				args := cl.Arguments
				if args == nil { args = map[string]any{} }
				appendMsg("assistant", map[string]any{"type": "tool_use", "id": cl.ID, "name": cl.Name, "input": args})
			}
		case "tool":
			appendMsg("user", map[string]any{"type": "tool_result", "tool_use_id": m.ToolCallID, "content": m.Content})
		default:
			if m.ToolCallID != "" {
				appendMsg("user", map[string]any{"type": "tool_result", "tool_use_id": m.ToolCallID, "content": m.Content})
			} else { appendMsg("user", map[string]any{"type": "text", "text": m.Content}) }
		}
	}
	body["messages"] = msgs
	if len(req.Tools) > 0 {
		tools := make([]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			params := t.Parameters
			if params == nil { params = map[string]any{"type": "object", "properties": map[string]any{}} }
			tools = append(tools, map[string]any{"name": t.Name, "description": t.Description, "input_schema": params})
		}
		body["tools"] = tools
	}
	mergeExtra(body, req.Extra, "model", "messages")
	headers := map[string]string{"anthropic-version": "2023-06-01"}
	if req.APIKey != "" { headers["x-api-key"] = req.APIKey }
	var out struct {
		ID      string `json:"id"`
		Content []struct {
			Type     string         `json:"type"`
			Text     string         `json:"text"`
			Thinking string         `json:"thinking"`
			ID       string         `json:"id"`
			Name     string         `json:"name"`
			Input    map[string]any `json:"input"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if _, err := c.post(ctx, req, AnthropicURL(req.BaseURL), headers, body, &out); err != nil { return Response{}, err }
	res := Response{ResponseID: out.ID, Model: req.Model}
	for _, b := range out.Content {
		switch b.Type {
		case "", "text":
			res.Text += b.Text
		case "thinking":
			res.Reasoning += b.Thinking
		case "tool_use":
			args := b.Input
			if args == nil { args = map[string]any{} }
			raw, _ := json.Marshal(args)
			res.ToolCalls = append(res.ToolCalls, ToolCall{ID: b.ID, Name: b.Name, Arguments: args, RawArguments: string(raw)})
		}
	}
	res.Usage = Usage{InputTokens: out.Usage.InputTokens, OutputTokens: out.Usage.OutputTokens}
	return res, nil
}
func (c *Client) chatGoogle(ctx context.Context, req Request) (Response, error) {
	var contents []any
	add := func(role string, part map[string]any) {
		if n := len(contents); n > 0 {
			last := contents[n-1].(map[string]any)
			if last["role"] == role {
				last["parts"] = append(last["parts"].([]any), part)
				return
			}
		}
		contents = append(contents, map[string]any{"role": role, "parts": []any{part}})
	}
	for _, m := range req.Messages {
		switch m.Role {
		case "assistant":
			if m.Content != "" { add("model", map[string]any{"text": m.Content}) }
			for _, cl := range m.ToolCalls {
				args := cl.Arguments
				if args == nil { args = map[string]any{} }
				fc := map[string]any{"name": cl.Name, "args": args}
				if cl.ID != "" { fc["id"] = cl.ID }
				add("model", map[string]any{"functionCall": fc})
			}
		case "tool":
			var response any = map[string]any{"output": m.Content}
			var parsed map[string]any
			if json.Unmarshal([]byte(m.Content), &parsed) == nil && parsed != nil { response = parsed }
			fr := map[string]any{"name": m.Name, "response": response}
			if m.ToolCallID != "" { fr["id"] = m.ToolCallID }
			add("user", map[string]any{"functionResponse": fr})
		default:
			add("user", map[string]any{"text": m.Content})
		}
	}
	gen := map[string]any{}
	if req.Temperature != nil { gen["temperature"] = *req.Temperature }
	if req.MaxTokens > 0 { gen["maxOutputTokens"] = req.MaxTokens }
	if req.JSON { gen["responseMimeType"] = "application/json" }
	body := map[string]any{"contents": contents}
	if req.System != "" { body["systemInstruction"] = map[string]any{"parts": []any{map[string]any{"text": req.System}}} }
	if len(gen) > 0 { body["generationConfig"] = gen }
	if len(req.Tools) > 0 {
		decls := make([]any, 0, len(req.Tools))
		for _, t := range req.Tools {
			params := t.Parameters
			if params == nil { params = map[string]any{"type": "object", "properties": map[string]any{}} }
			decls = append(decls, map[string]any{"name": t.Name, "description": t.Description, "parameters": params})
		}
		body["tools"] = []any{map[string]any{"functionDeclarations": decls}}
	}
	mergeExtra(body, req.Extra, "contents", "model")
	headers := map[string]string{}
	if req.APIKey != "" { headers["x-goog-api-key"] = req.APIKey }
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text         string `json:"text"`
					FunctionCall *struct {
						ID   string         `json:"id"`
						Name string         `json:"name"`
						Args map[string]any `json:"args"`
					} `json:"functionCall"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
		ResponseID string `json:"responseId"`
	}
	if _, err := c.post(ctx, req, GoogleURL(req.BaseURL, req.Model), headers, body, &out); err != nil { return Response{}, err }
	res := Response{ResponseID: out.ResponseID, Model: req.Model}
	if len(out.Candidates) > 0 {
		for _, p := range out.Candidates[0].Content.Parts {
			if p.Text != "" { res.Text += p.Text }
			if p.FunctionCall != nil {
				args := p.FunctionCall.Args
				if args == nil { args = map[string]any{} }
				raw, _ := json.Marshal(args)
				res.ToolCalls = append(res.ToolCalls, ToolCall{ID: p.FunctionCall.ID, Name: p.FunctionCall.Name, Arguments: args, RawArguments: string(raw)})
			}
		}
	}
	res.Usage = Usage{InputTokens: out.UsageMetadata.PromptTokenCount, OutputTokens: out.UsageMetadata.CandidatesTokenCount}
	return res, nil
}
func contentString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var b strings.Builder
		for _, raw := range t {
			if item, ok := raw.(map[string]any); ok {
				if s, ok := item["text"].(string); ok { b.WriteString(s) }
			}
		}
		return b.String()
	}
	return ""
}
func firstNonZero(v ...int) int {
	for _, n := range v {
		if n != 0 { return n }
	}
	return 0
}
func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func asSlice(v any) []any        { s, _ := v.([]any); return s }
func asString(v any) string      { s, _ := v.(string); return s }
func asInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case float32:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return 0
}
func firstInt(v ...any) int {
	for _, x := range v {
		if n := asInt(x); n != 0 { return n }
	}
	return 0
}
func setPositive(dst *int, v int) {
	if v > 0 { *dst = v }
}

func anthropicMaxTokens(req Request) int {
	if req.MaxTokens > 0 {
		return req.MaxTokens
	}
	fallback := 4096
	if req.OutputLimit > 0 && req.OutputLimit < fallback {
		fallback = req.OutputLimit
	}
	return fallback
}

func mergeExtra(body map[string]any, extra map[string]any, protected ...string) {
	if len(extra) == 0 { return }
	skip := map[string]bool{}
	for _, k := range protected { skip[k] = true }
	for k, v := range extra {
		if skip[k] { continue }
		body[k] = v
	}
}

var _ = fmt.Sprintf
