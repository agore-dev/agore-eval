package mcpgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agore-dev/agore-eval/internal/session"
)

// TestMCPHelperProcess is the re-exec entry point for the mock stdio server and
// mock CLI agent.
func TestMCPHelperProcess(t *testing.T) {
	if !mcptestRequested() {
		return
	}
	mcptestMain()
}

func helperCommand(t *testing.T) []string {
	t.Helper()
	binary, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	return []string{binary, "-test.run=TestMCPHelperProcess"}
}

func newSession(t *testing.T) *session.Session {
	t.Helper()
	sess, err := session.Create(t.TempDir(), session.Manifest{})
	if err != nil {
		t.Fatal(err)
	}
	return sess
}

func postJSON(t *testing.T, endpoint string, payload any) (int, []byte) {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, raw
}

func rpcCall(t *testing.T, endpoint string, id int, method string, params any) map[string]any {
	t.Helper()
	status, raw := postJSON(t, endpoint, map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
	if status != http.StatusOK {
		t.Fatalf("%s: status %d: %s", method, status, raw)
	}
	var resp map[string]any
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("%s: decode %s: %v", method, raw, err)
	}
	if errObj, ok := resp["error"]; ok {
		t.Fatalf("%s: rpc error: %v", method, errObj)
	}
	return resp
}

func TestStdioCrossTurnAndRecording(t *testing.T) {
	sess := newSession(t)
	workspace := t.TempDir()
	ep, err := Start(Config{
		Name:      "mock",
		Command:   helperCommand(t),
		Env:       map[string]string{"AGORE_EVAL_MCP_HELPER": "1", "AGORE_EVAL_MCP_ROLE": "stdio"},
		Workspace: workspace,
		Session:   sess,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ep.Close()

	rpcCall(t, ep.URL(), 1, "initialize", map[string]any{"protocolVersion": "2024-11-05"})
	rpcCall(t, ep.URL(), 2, "tools/list", map[string]any{})

	ep.SetTurn(sess.Manifest.SessionID, 1)
	rpcCall(t, ep.URL(), 3, "tools/call", map[string]any{"name": "set_value", "arguments": map[string]any{"value": "kept"}})
	ep.SetTurn(sess.Manifest.SessionID, 2)
	got := rpcCall(t, ep.URL(), 4, "tools/call", map[string]any{"name": "get_value", "arguments": map[string]any{}})
	result, _ := got["result"].(map[string]any)
	content, _ := result["content"].([]any)
	if len(content) != 1 || content[0].(map[string]any)["text"] != "kept" {
		t.Fatalf("cross-turn state lost: %v", got)
	}

	var calls, results int
	for _, rec := range mustRead(t, sess) {
		switch {
		case rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.tool.name"] == "mcp:mock/set_value":
			calls++
			if rec.Attrs["gen_ai.mcp.server"] != "mock" || rec.Attrs["gen_ai.mcp.tool"] != "set_value" {
				t.Fatalf("call attrs = %+v", rec.Attrs)
			}
		case rec.Type == session.TypeToolResult && rec.Attrs["gen_ai.tool.name"] == "mcp:mock/get_value":
			results++
			if rec.Status != "ok" || rec.Turn != 2 {
				t.Fatalf("result record = %+v", rec)
			}
			if text := resultText(rec.Attrs["gen_ai.tool.call.result"]); text != "kept" {
				t.Fatalf("recorded result = %v", rec.Attrs["gen_ai.tool.call.result"])
			}
		}
	}
	if calls != 1 || results != 1 {
		t.Fatalf("recorded calls=%d results=%d", calls, results)
	}
}

func TestToolNames(t *testing.T) {
	ep, err := Start(Config{
		Name:      "mock",
		Command:   helperCommand(t),
		Env:       map[string]string{"AGORE_EVAL_MCP_HELPER": "1", "AGORE_EVAL_MCP_ROLE": "stdio"},
		Workspace: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ep.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	names, err := ep.ToolNames(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(names, ",") != "set_value,get_value" {
		t.Fatalf("names = %v", names)
	}
}

func TestTurnAttributionIsPerSession(t *testing.T) {
	a := newSession(t)
	b := newSession(t)
	ep, err := Start(Config{
		Name:      "mock",
		Command:   helperCommand(t),
		Env:       map[string]string{"AGORE_EVAL_MCP_HELPER": "1", "AGORE_EVAL_MCP_ROLE": "stdio"},
		Workspace: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ep.Close()
	ep.RegisterSession("case-a", a)
	ep.RegisterSession("case-b", b)

	ep.SetTurn("case-a", 1)
	ep.SetTurn("case-b", 2)
	rpcCall(t, ep.SessionURL("case-a"), 1, "tools/call", map[string]any{"name": "set_value", "arguments": map[string]any{"value": "a"}})
	rpcCall(t, ep.SessionURL("case-b"), 2, "tools/call", map[string]any{"name": "set_value", "arguments": map[string]any{"value": "b"}})

	assertTurn := func(name string, sess *session.Session, want int) {
		t.Helper()
		for _, rec := range mustRead(t, sess) {
			if rec.Type == session.TypeToolCall && rec.Attrs["gen_ai.tool.name"] == "mcp:mock/set_value" {
				if rec.Turn != want {
					t.Fatalf("%s turn = %d, want %d", name, rec.Turn, want)
				}
				return
			}
		}
		t.Fatalf("%s missing MCP tool call", name)
	}
	assertTurn("case-a", a, 1)
	assertTurn("case-b", b, 2)
}

func TestHTTPBackendAndToolError(t *testing.T) {
	var calls int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("X-Test") != "yes" {
			t.Errorf("missing configured header: %v", r.Header)
		}
		var req struct {
			ID     any            `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		result := map[string]any{"ok": true}
		if req.Method == "tools/call" {
			name, _ := req.Params["name"].(string)
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "from-http"}}}
			if name == "boom" {
				result = map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": "failed"}}}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer upstream.Close()

	sess := newSession(t)
	ep, err := Start(Config{Name: "remote", URL: upstream.URL, Headers: map[string]string{"X-Test": "yes"}, Session: sess})
	if err != nil {
		t.Fatal(err)
	}
	defer ep.Close()

	rpcCall(t, ep.URL(), 1, "tools/call", map[string]any{"name": "echo", "arguments": map[string]any{}})
	rpcCall(t, ep.URL(), 2, "tools/call", map[string]any{"name": "boom", "arguments": map[string]any{}})
	if calls != 2 {
		t.Fatalf("upstream calls = %d", calls)
	}
	var ok, failed int
	for _, rec := range mustRead(t, sess) {
		if rec.Type != session.TypeToolResult {
			continue
		}
		switch rec.Status {
		case "ok":
			ok++
		case "error":
			failed++
		}
	}
	if ok != 1 || failed != 1 {
		t.Fatalf("results ok=%d error=%d", ok, failed)
	}
}

func TestB7BatchAndHTTPOnlyNoLegacySSE(t *testing.T) {
	sess := newSession(t)
	ep, err := Start(Config{
		Name:      "mock",
		Command:   helperCommand(t),
		Env:       map[string]string{"AGORE_EVAL_MCP_HELPER": "1", "AGORE_EVAL_MCP_ROLE": "stdio"},
		Workspace: t.TempDir(),
		Session:   sess,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer ep.Close()

	status, raw := postJSON(t, ep.URL(), []any{
		map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{}},
		map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}},
	})
	if status != http.StatusOK {
		t.Fatalf("batch status %d: %s", status, raw)
	}
	var batch []map[string]any
	if err := json.Unmarshal(raw, &batch); err != nil || len(batch) != 2 {
		t.Fatalf("batch = %s, err = %v", raw, err)
	}

	resp, err := http.Get(ep.URL())
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("legacy SSE GET status = %d, want 405", resp.StatusCode)
	}
}

// B8: ToolNames initializes the backend once and later client initialize calls
// are answered from the cached result instead of being forwarded twice.
func TestB8DuplicateInitializeIsCached(t *testing.T) {
	var initCalls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var result any
		switch req.Method {
		case "initialize":
			initCalls.Add(1)
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{"tools": map[string]any{}}}
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "echo"}}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}))
	defer upstream.Close()
	ep, err := Start(Config{Name: "remote", URL: upstream.URL})
	if err != nil {
		t.Fatal(err)
	}
	defer ep.Close()
	names, err := ep.ToolNames(context.Background())
	if err != nil || strings.Join(names, ",") != "echo" {
		t.Fatalf("names = %v err=%v", names, err)
	}
	status, raw := postJSON(t, ep.URL(), map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{},
	})
	if status != http.StatusOK || strings.Contains(string(raw), "error") {
		t.Fatalf("cached initialize status=%d body=%s", status, raw)
	}
	if got := initCalls.Load(); got != 1 {
		t.Fatalf("upstream initialize calls = %d, want 1", got)
	}
}

func mustRead(t *testing.T, sess *session.Session) []session.Record {
	t.Helper()
	records, err := sess.Records()
	if err != nil {
		t.Fatal(err)
	}
	return records
}

func resultText(v any) string {
	m, _ := v.(map[string]any)
	content, _ := m["content"].([]any)
	var parts []string
	for _, raw := range content {
		block, _ := raw.(map[string]any)
		if text, ok := block["text"].(string); ok {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n")
}
