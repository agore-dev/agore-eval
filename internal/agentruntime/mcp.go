package agentruntime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/toolutils"
	"google.golang.org/genai"
)

const mcpBodyLimit = 16 << 20

// mcpClient speaks JSON-RPC 2.0 to the loopback MCP gateway.
type mcpClient struct {
	url  string
	http *http.Client
	next atomic.Int64
}

type mcpTool struct {
	name        string
	description string
	schema      any
	client      *mcpClient
}

func buildMCPTools(ctx context.Context, endpoint, server string) ([]tool.Tool, error) {
	client := &mcpClient{url: endpoint, http: &http.Client{Timeout: 10 * time.Minute}}
	if _, err := client.call(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "agore-eval", "version": "0.1"},
	}); err != nil {
		return nil, fmt.Errorf("mcp %q: initialize: %w", server, err)
	}
	_ = client.notify(ctx, "notifications/initialized")
	raw, err := client.call(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, fmt.Errorf("mcp %q: tools/list: %w", server, err)
	}
	var listed struct {
		Tools []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			InputSchema any    `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &listed); err != nil {
		return nil, fmt.Errorf("mcp %q: decode tools/list: %w", server, err)
	}
	out := make([]tool.Tool, 0, len(listed.Tools))
	for _, t := range listed.Tools {
		if strings.TrimSpace(t.Name) == "" {
			continue
		}
		out = append(out, &mcpTool{
			name:        t.Name,
			description: t.Description,
			schema:      t.InputSchema,
			client:      client,
		})
	}
	return out, nil
}

// Name implements tool.Tool.
func (t *mcpTool) Name() string { return t.name }

// Description implements tool.Tool.
func (t *mcpTool) Description() string { return t.description }

// IsLongRunning implements tool.Tool.
func (t *mcpTool) IsLongRunning() bool { return false }

// ProcessRequest implements the structural ADK function-tool interface.
func (t *mcpTool) ProcessRequest(_ agent.Context, req *model.LLMRequest) error {
	return toolutils.PackTool(req, t)
}

// Declaration implements the structural ADK function-tool interface.
func (t *mcpTool) Declaration() *genai.FunctionDeclaration {
	decl := &genai.FunctionDeclaration{Name: t.name, Description: t.description}
	if t.schema != nil {
		decl.ParametersJsonSchema = t.schema
	}
	return decl
}

// Run implements the structural ADK function-tool interface and forwards the
// call to the MCP gateway, which records the original MCP tool name.
func (t *mcpTool) Run(ctx agent.Context, args any) (map[string]any, error) {
	arguments := map[string]any{}
	if m, ok := args.(map[string]any); ok {
		arguments = m
	}
	raw, err := t.client.call(ctx, "tools/call", map[string]any{
		"name":      t.name,
		"arguments": arguments,
	})
	if err != nil {
		return nil, err
	}
	var result struct {
		Content           []map[string]any `json:"content"`
		StructuredContent any              `json:"structuredContent"`
		IsError           bool             `json:"isError"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("mcp tool %q: decode result: %w", t.name, err)
	}
	text := contentText(result.Content)
	if result.IsError {
		if text == "" {
			text = "tool execution failed"
		}
		return nil, errors.New(text)
	}
	if result.StructuredContent != nil {
		return map[string]any{"output": result.StructuredContent}, nil
	}
	return map[string]any{"output": text}, nil
}

func contentText(blocks []map[string]any) string {
	var b strings.Builder
	for _, block := range blocks {
		if block == nil {
			continue
		}
		if text, ok := block["text"].(string); ok {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(text)
		}
	}
	return b.String()
}

func (c *mcpClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := c.next.Add(1)
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := c.post(ctx, payload, &resp); err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("%s (%d)", resp.Error.Message, resp.Error.Code)
	}
	return resp.Result, nil
}

func (c *mcpClient) notify(ctx context.Context, method string) error {
	payload, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method})
	if err != nil {
		return err
	}
	return c.post(ctx, payload, nil)
}

func (c *mcpClient) post(ctx context.Context, payload []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, mcpBodyLimit))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("gateway status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}
