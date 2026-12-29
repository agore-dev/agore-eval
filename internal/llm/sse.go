package llm

import (
	"bufio"
	"bytes"
	"encoding/json"
	"sort"
	"strings"
)

func ParseResponse(protocol string, raw []byte) Response {
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil { return Response{} }
	res := Response{}
	switch NormalizeProtocol(protocol) {
	case "anthropic":
		for _, r := range asSlice(obj["content"]) {
			b := asMap(r)
			if b == nil { continue }
			switch asString(b["type"]) {
			case "", "text":
				res.Text += asString(b["text"])
			case "thinking":
				res.Reasoning += asString(b["thinking"])
			case "tool_use":
				args := asMap(b["input"])
				if args == nil { args = map[string]any{} }
				j, _ := json.Marshal(args)
				res.ToolCalls = append(res.ToolCalls, ToolCall{ID: asString(b["id"]), Name: asString(b["name"]), Arguments: args, RawArguments: string(j)})
			}
		}
		u := asMap(obj["usage"])
		res.Usage = Usage{asInt(u["input_tokens"]), asInt(u["output_tokens"])}
	case "google":
		if cs := asSlice(obj["candidates"]); len(cs) > 0 {
			for _, rp := range asSlice(asMap(asMap(cs[0])["content"])["parts"]) {
				p := asMap(rp)
				if p == nil { continue }
				res.Text += asString(p["text"])
				if fc := asMap(p["functionCall"]); fc != nil {
					args := asMap(fc["args"])
					if args == nil { args = map[string]any{} }
					j, _ := json.Marshal(args)
					res.ToolCalls = append(res.ToolCalls, ToolCall{ID: asString(fc["id"]), Name: asString(fc["name"]), Arguments: args, RawArguments: string(j)})
				}
			}
		}
		u := asMap(obj["usageMetadata"])
		res.Usage = Usage{asInt(u["promptTokenCount"]), asInt(u["candidatesTokenCount"])}
		res.ResponseID = asString(obj["responseId"])
	default:
		if cs := asSlice(obj["choices"]); len(cs) > 0 {
			msg := asMap(asMap(cs[0])["message"])
			if msg != nil {
				res.Text = contentString(msg["content"])
				res.Reasoning = asString(msg["reasoning_content"])
				res.ToolCalls = parseOpenAIToolCalls(msg["tool_calls"])
			}
		}
		u := asMap(obj["usage"])
		res.Usage = Usage{firstInt(u["prompt_tokens"], u["input_tokens"]), firstInt(u["completion_tokens"], u["output_tokens"])}
		res.ResponseID = asString(obj["id"])
	}
	return res
}
func parseOpenAIToolCalls(raw any) []ToolCall {
	var out []ToolCall
	for _, rc := range asSlice(raw) {
		it := asMap(rc)
		if it == nil { continue }
		fn := asMap(it["function"])
		rawArgs := asString(fn["arguments"])
		args, kept := parseArgs(rawArgs)
		out = append(out, ToolCall{ID: asString(it["id"]), Name: asString(fn["name"]), Arguments: args, RawArguments: kept})
	}
	return out
}
func ParseSSE(protocol string, raw []byte) Response {
	kind := NormalizeProtocol(protocol)
	res := Response{}
	oai, ant, goo := map[int]*ToolCall{}, map[int]*ToolCall{}, map[int]*ToolCall{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 1024), 8<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") { continue }
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" { continue }
		var ev map[string]any
		if json.Unmarshal([]byte(data), &ev) != nil { continue }
		switch kind {
		case "anthropic":
			mergeAnthropic(&res, ev, ant)
		case "google":
			mergeGoogle(&res, ev, goo)
		default:
			mergeOpenAI(&res, ev, oai)
		}
	}
	switch kind {
	case "anthropic":
		res.ToolCalls = orderedCalls(ant)
	case "google":
		res.ToolCalls = orderedCalls(goo)
	default:
		res.ToolCalls = orderedCalls(oai)
	}
	return res
}
func mergeOpenAI(res *Response, ev map[string]any, calls map[int]*ToolCall) {
	if cs := asSlice(ev["choices"]); len(cs) > 0 {
		d := asMap(asMap(cs[0])["delta"])
		if d != nil {
			res.Text += asString(d["content"])
			res.Reasoning += asString(d["reasoning_content"])
			for _, rc := range asSlice(d["tool_calls"]) {
				it := asMap(rc)
				if it == nil { continue }
				idx := asInt(it["index"])
				cl := calls[idx]
				if cl == nil {
					cl = &ToolCall{}
					calls[idx] = cl
				}
				if id := asString(it["id"]); id != "" { cl.ID = id }
				fn := asMap(it["function"])
				if n := asString(fn["name"]); n != "" { cl.Name = n }
				cl.RawArguments += asString(fn["arguments"])
			}
		}
	}
	if u := asMap(ev["usage"]); u != nil {
		setPositive(&res.Usage.InputTokens, firstInt(u["prompt_tokens"], u["input_tokens"]))
		setPositive(&res.Usage.OutputTokens, firstInt(u["completion_tokens"], u["output_tokens"]))
	}
	if id := asString(ev["id"]); id != "" { res.ResponseID = id }
}
func mergeAnthropic(res *Response, ev map[string]any, calls map[int]*ToolCall) {
	switch asString(ev["type"]) {
	case "content_block_start":
		b := asMap(ev["content_block"])
		if b != nil && asString(b["type"]) == "tool_use" {
			cl := &ToolCall{ID: asString(b["id"]), Name: asString(b["name"])}
			if a := asMap(b["input"]); len(a) > 0 {
				j, _ := json.Marshal(a)
				cl.RawArguments = string(j)
			}
			calls[asInt(ev["index"])] = cl
		}
	case "content_block_delta":
		d := asMap(ev["delta"])
		if d == nil { return }
		switch asString(d["type"]) {
		case "text_delta":
			res.Text += asString(d["text"])
		case "thinking_delta":
			res.Reasoning += asString(d["thinking"])
		case "input_json_delta":
			idx := asInt(ev["index"])
			cl := calls[idx]
			if cl == nil {
				cl = &ToolCall{}
				calls[idx] = cl
			}
			cl.RawArguments += asString(d["partial_json"])
		}
	case "message_start":
		mergeUsage(res, asMap(asMap(ev["message"])["usage"]))
	case "message_delta":
		mergeUsage(res, asMap(ev["usage"]))
	}
}
func mergeUsage(res *Response, u map[string]any) {
	if u == nil { return }
	setPositive(&res.Usage.InputTokens, asInt(u["input_tokens"]))
	setPositive(&res.Usage.OutputTokens, asInt(u["output_tokens"]))
}
func mergeGoogle(res *Response, ev map[string]any, calls map[int]*ToolCall) {
	if cs := asSlice(ev["candidates"]); len(cs) > 0 {
		for _, rp := range asSlice(asMap(asMap(cs[0])["content"])["parts"]) {
			p := asMap(rp)
			if p == nil { continue }
			res.Text += asString(p["text"])
			if fc := asMap(p["functionCall"]); fc != nil {
				args := asMap(fc["args"])
				if args == nil { args = map[string]any{} }
				j, _ := json.Marshal(args)
				calls[len(calls)] = &ToolCall{ID: asString(fc["id"]), Name: asString(fc["name"]), Arguments: args, RawArguments: string(j)}
			}
		}
	}
	if u := asMap(ev["usageMetadata"]); u != nil {
		setPositive(&res.Usage.InputTokens, asInt(u["promptTokenCount"]))
		setPositive(&res.Usage.OutputTokens, asInt(u["candidatesTokenCount"]))
	}
}
func orderedCalls(calls map[int]*ToolCall) []ToolCall {
	if len(calls) == 0 { return nil }
	var idxs []int
	for i := range calls { idxs = append(idxs, i) }
	sort.Ints(idxs)
	var out []ToolCall
	for _, i := range idxs {
		if c := calls[i]; c != nil {
			if c.RawArguments != "" { c.Arguments, _ = parseArgs(c.RawArguments) }
			out = append(out, *c)
		}
	}
	return out
}
