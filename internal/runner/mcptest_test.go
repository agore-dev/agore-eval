package runner

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

func runnerMcptestRequested() bool { return os.Getenv("AGORE_EVAL_MCP_HELPER") != "" }

func runnerMcptestMain() {
	switch os.Getenv("AGORE_EVAL_MCP_ROLE") {
	case "client":
		runnerMcptestHelperClient()
	case "llm":
		runnerMcptestHelperLLMClient()
	default:
		runnerMcptestHelperServe(os.Stdin, os.Stdout)
	}
	os.Exit(0)
}

type runnerMcptestHelperRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type runnerMcptestHelperResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   any             `json:"error,omitempty"`
}

func runnerMcptestHelperServe(in io.Reader, out io.Writer) {
	state := map[string]string{}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64<<10), 16<<20)
	for scanner.Scan() {
		var req runnerMcptestHelperRequest
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil || len(req.ID) == 0 {
			continue
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "mock-mcp", "version": "1.0"}}
		case "tools/list":
			result = map[string]any{"tools": []any{
				map[string]any{"name": "set_value", "description": "Store a value", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"value": map[string]any{"type": "string"}}}},
				map[string]any{"name": "get_value", "description": "Read the stored value", "inputSchema": map[string]any{"type": "object"}},
			}}
		case "tools/call":
			var call struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &call)
			switch call.Name {
			case "set_value":
				state["value"] = fmt.Sprint(call.Arguments["value"])
				result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "stored"}}}
			case "get_value":
				result = map[string]any{"content": []any{map[string]any{"type": "text", "text": state["value"]}}}
			default:
				result = map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": "unknown tool " + call.Name}}}
			}
		default:
			_ = json.NewEncoder(out).Encode(runnerMcptestHelperResponse{JSONRPC: "2.0", ID: req.ID, Error: map[string]any{"code": -32601, "message": "method not found"}})
			continue
		}
		_ = json.NewEncoder(out).Encode(runnerMcptestHelperResponse{JSONRPC: "2.0", ID: req.ID, Result: result})
	}
}

func runnerMcptestHelperClient() {
	turn := os.Getenv("AGORE_EVAL_MCP_CLIENT_TURN")
	if turn == "2" {
		out, err := runnerMcptestHelperCall(os.Getenv("AGORE_EVAL_MCP_URL"), "tools/call", map[string]any{"name": "get_value", "arguments": map[string]any{}})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(runnerMcptestHelperText(out))
		return
	}
	if _, err := runnerMcptestHelperCall(os.Getenv("AGORE_EVAL_MCP_URL"), "initialize", map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out, err := runnerMcptestHelperCall(os.Getenv("AGORE_EVAL_MCP_URL"), "tools/call", map[string]any{"name": "set_value", "arguments": map[string]any{"value": "kept-across-turns"}})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(runnerMcptestHelperText(out))
}

func runnerMcptestHelperLLMClient() {
	base := strings.TrimRight(os.Getenv("OPENAI_BASE_URL"), "/")
	if base == "" {
		fmt.Fprintln(os.Stderr, "missing OPENAI_BASE_URL")
		os.Exit(2)
	}
	type chatFunction struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}
	type chatToolCall struct {
		ID       string       `json:"id"`
		Function chatFunction `json:"function"`
	}
	type chatMessage struct {
		Content   string         `json:"content"`
		ToolCalls []chatToolCall `json:"tool_calls"`
	}
	type chatChoice struct {
		Message chatMessage `json:"message"`
	}
	var first struct {
		Choices []chatChoice `json:"choices"`
	}
	if err := runnerMcptestHelperPostLLM(base+"/chat/completions", map[string]any{
		"model": "client-model", "messages": []any{map[string]any{"role": "user", "content": "store the value"}},
	}, &first); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(first.Choices) == 0 || len(first.Choices[0].Message.ToolCalls) == 0 {
		fmt.Println(first.Choices[0].Message.Content)
		return
	}
	call := first.Choices[0].Message.ToolCalls[0]
	var args map[string]any
	if call.Function.Arguments != "" {
		_ = json.Unmarshal([]byte(call.Function.Arguments), &args)
	}
	raw, err := runnerMcptestHelperCall(os.Getenv("AGORE_EVAL_MCP_URL"), "tools/call", map[string]any{"name": runnerMcptestHelperLeaf(call.Function.Name), "arguments": args})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var second struct {
		Choices []chatChoice `json:"choices"`
	}
	if err := runnerMcptestHelperPostLLM(base+"/chat/completions", map[string]any{
		"model": "client-model",
		"messages": []any{
			map[string]any{"role": "user", "content": "store the value"},
			map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{call}},
			map[string]any{"role": "tool", "tool_call_id": call.ID, "content": runnerMcptestHelperText(raw)},
		},
	}, &second); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(second.Choices[0].Message.Content)
}

func runnerMcptestHelperLeaf(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasPrefix(lower, "mcp__"):
		rest := name[len("mcp__"):]
		if i := strings.Index(rest, "__"); i >= 0 {
			return rest[i+2:]
		}
		return rest
	case strings.HasPrefix(lower, "mcp."):
		rest := name[len("mcp."):]
		if i := strings.LastIndex(rest, "."); i >= 0 {
			return rest[i+1:]
		}
		return rest
	default:
		if i := strings.Index(name, "__"); i >= 0 {
			return name[i+2:]
		}
		return name
	}
}

func runnerMcptestHelperPostLLM(url string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := os.Getenv("OPENAI_API_KEY"); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("llm status %d: %s", resp.StatusCode, raw)
	}
	return json.Unmarshal(raw, out)
}

func runnerMcptestHelperCall(endpoint, method string, params any) (json.RawMessage, error) {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var rpc runnerMcptestHelperResponse
	if err := json.Unmarshal(raw, &rpc); err != nil {
		return nil, err
	}
	if rpc.Error != nil {
		return nil, fmt.Errorf("rpc error: %v", rpc.Error)
	}
	return json.Marshal(rpc.Result)
}

func runnerMcptestHelperText(raw json.RawMessage) string {
	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	_ = json.Unmarshal(raw, &result)
	var parts []string
	for _, block := range result.Content {
		parts = append(parts, block.Text)
	}
	return strings.Join(parts, "\n")
}
