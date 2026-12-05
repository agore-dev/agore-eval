// Package mcpgateway exposes one Model Context Protocol server as a loopback
// HTTP MCP endpoint.
//
// A standard-library-only gateway bridges either a stdio MCP process or a
// remote HTTP MCP server to http://127.0.0.1:<port>/mcp/<name>. It accepts
// JSON-RPC 2.0 over POST (single or batch), offers a Legacy SSE handshake over
// GET, keeps stdio processes alive across turns, and records every tools/call
// round trip into session.jsonl as an mcp:<server>/<tool> tool call and tool
// result.
//
// The package depends only on internal/session so drivers, the runner, and the
// builtin agent runtime can import it without creating import cycles.
package mcpgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agore-dev/agore-eval/internal/session"
)

const maxBodyBytes = 16 << 20

// Config describes one MCP server. Command selects a stdio backend, URL selects
// an HTTP backend, and the two are mutually exclusive.
type Config struct {
	Name      string
	Command   []string
	Env       map[string]string
	URL       string
	Headers   map[string]string
	Lifecycle string
	// Workspace is the working directory for stdio commands and the value of
	// {{ .Workspace }} in command and env templates.
	Workspace string
	// Session, when set, receives records for requests that do not carry a
	// registered session id. It is the normal mode for session-scoped servers.
	Session *session.Session
	// Client overrides the HTTP client used by the http backend.
	Client *http.Client
}

// Endpoint is a running loopback MCP gateway.
type Endpoint struct {
	cfg     Config
	name    string
	ln      net.Listener
	srv     *http.Server
	backend backend
	rpcID   atomic.Int64

	mu          sync.RWMutex
	defaultSink *session.Session
	sinks       map[string]*session.Session
	turns       map[string]int

	closeOnce sync.Once
	closeErr  error
}

// Start binds a loopback listener and starts the configured backend.
func Start(cfg Config) (*Endpoint, error) {
	if strings.TrimSpace(cfg.Name) == "" {
		return nil, errors.New("mcpgateway: name is required")
	}
	if strings.ContainsAny(cfg.Name, "/?#") {
		return nil, fmt.Errorf("mcpgateway: name %q must not contain /, ?, or #", cfg.Name)
	}
	hasCommand := len(cfg.Command) > 0
	hasURL := strings.TrimSpace(cfg.URL) != ""
	if hasCommand == hasURL {
		return nil, fmt.Errorf("mcpgateway: %q: exactly one of command or url is required", cfg.Name)
	}

	var (
		b   backend
		err error
	)
	if hasCommand {
		b, err = startStdioBackend(cfg)
	} else {
		b, err = startHTTPBackend(cfg)
	}
	if err != nil {
		return nil, err
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = b.Close()
		return nil, fmt.Errorf("mcpgateway: listen: %w", err)
	}
	e := &Endpoint{
		cfg:     cfg,
		name:    cfg.Name,
		ln:      ln,
		backend: b,
		sinks:   map[string]*session.Session{},
		turns:   map[string]int{},
	}
	if cfg.Session != nil {
		e.defaultSink = cfg.Session
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp/", e.handle)
	e.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 30 * time.Second}
	go func() {
		_ = e.srv.Serve(ln)
	}()
	return e, nil
}

// Name returns the configured MCP server name.
func (e *Endpoint) Name() string { return e.name }

// URL returns the loopback endpoint, http://127.0.0.1:<port>/mcp/<name>.
func (e *Endpoint) URL() string {
	return "http://" + e.ln.Addr().String() + "/mcp/" + url.PathEscape(e.name)
}

// SessionURL returns a URL scoped to one session. The session id lets a
// run-scoped endpoint attribute records to the right session.jsonl even while
// several sessions share the same backend process.
func (e *Endpoint) SessionURL(sessionID string) string {
	if sessionID == "" {
		return e.URL()
	}
	return e.URL() + "?session=" + url.QueryEscape(sessionID)
}

// RegisterSession binds a session for run-scoped endpoints.
func (e *Endpoint) RegisterSession(sessionID string, sess *session.Session) {
	if sessionID == "" || sess == nil {
		return
	}
	e.mu.Lock()
	e.sinks[sessionID] = sess
	e.mu.Unlock()
}

// UnregisterSession removes a session binding.
func (e *Endpoint) UnregisterSession(sessionID string) {
	e.mu.Lock()
	delete(e.sinks, sessionID)
	e.mu.Unlock()
}

// SetTurn sets the turn number attached to subsequent records for one
// session. Turn attribution is per session so concurrent cases sharing a
// run-scoped endpoint never read each other's turn.
func (e *Endpoint) SetTurn(sessionID string, turn int) {
	e.mu.Lock()
	e.turns[sessionID] = turn
	e.mu.Unlock()
}

// ToolNames asks the gateway backend for its tool names. Callers use it to
// teach transparent recorders which raw tool calls the gateway already records
// as mcp:<server>/<tool>.
func (e *Endpoint) ToolNames(ctx context.Context) ([]string, error) {
	if _, err := e.rpc(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "agore-eval", "version": "0.1"},
	}); err != nil {
		return nil, err
	}
	raw, err := e.rpc(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var listed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(raw, &listed); err != nil {
		return nil, fmt.Errorf("mcpgateway: decode tools/list: %w", err)
	}
	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		if strings.TrimSpace(tool.Name) != "" {
			names = append(names, tool.Name)
		}
	}
	return names, nil
}

func (e *Endpoint) rpc(ctx context.Context, method string, params any) (json.RawMessage, error) {
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      e.rpcID.Add(1),
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.URL(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := e.cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("mcpgateway: %s: status %d: %s", method, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("mcpgateway: decode %s: %w", method, err)
	}
	if out.Error != nil {
		return nil, fmt.Errorf("mcpgateway: %s: %s (%d)", method, out.Error.Message, out.Error.Code)
	}
	return out.Result, nil
}

// Close stops the frontend and shuts down the backend process.
func (e *Endpoint) Close() error {
	e.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = e.srv.Shutdown(ctx)
		if err := e.backend.Close(); err != nil {
			e.closeErr = err
		}
	})
	return e.closeErr
}

func (e *Endpoint) handle(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/mcp/")
	if name != e.name {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		e.handleSSE(w, r)
	case http.MethodPost:
		e.handlePost(w, r)
	default:
		http.Error(w, "mcpgateway: method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleSSE implements the Legacy SSE handshake: the stream announces the POST
// URL with an endpoint event. Responses themselves travel over POST.
func (e *Endpoint) handleSSE(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	target := "/mcp/" + url.PathEscape(e.name)
	if sid := r.URL.Query().Get("session"); sid != "" {
		target += "?session=" + url.QueryEscape(sid)
	}
	_, _ = fmt.Fprintf(w, "event: endpoint\ndata: %s\n\n", target)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (e *Endpoint) handlePost(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil {
		http.Error(w, "mcpgateway: read request: "+err.Error(), http.StatusBadRequest)
		return
	}
	reqs, batch, err := decodeRequests(body)
	if err != nil {
		writeRPCError(w, nil, -32700, "parse error: "+err.Error())
		return
	}
	if len(reqs) == 0 {
		writeRPCError(w, nil, -32600, "invalid request: empty body")
		return
	}

	sessionID := r.URL.Query().Get("session")
	started := make(map[string]time.Time, len(reqs))
	calls := make([]toolInvocation, 0, len(reqs))
	for _, req := range reqs {
		if req.Method != "tools/call" {
			continue
		}
		inv := toolInvocation{key: idKey(req.ID), id: idString(req.ID), start: time.Now()}
		inv.name, inv.args = parseToolCall(req.Params)
		inv.fullName = "mcp:" + e.name + "/" + inv.name
		started[inv.key] = inv.start
		e.recordFor(sessionID, session.Record{
			Type:   session.TypeToolCall,
			Span:   inv.id,
			Status: "ok",
			Attrs:  toolCallAttrs(e.name, inv),
		})
		calls = append(calls, inv)
	}

	respBody, contentType, callErr := e.backend.RoundTrip(r.Context(), body, reqs, batch)
	if callErr != nil {
		for _, inv := range calls {
			e.recordToolResult(sessionID, inv, nil, callErr, time.Since(inv.start))
		}
		http.Error(w, "mcpgateway: backend: "+callErr.Error(), http.StatusBadGateway)
		return
	}

	responses := decodeResponses(respBody)
	byKey := make(map[string]rpcResponse, len(responses))
	for _, resp := range responses {
		byKey[idKey(resp.ID)] = resp
	}
	for _, inv := range calls {
		resp, ok := byKey[inv.key]
		if !ok {
			resp = rpcResponse{}
		}
		e.recordToolResult(sessionID, inv, &resp, nil, time.Since(started[inv.key]))
	}

	if len(bytes.TrimSpace(respBody)) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBody)
}

type toolInvocation struct {
	key      string
	id       string
	name     string
	fullName string
	args     any
	start    time.Time
}

func parseToolCall(raw json.RawMessage) (string, any) {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &params); err != nil {
		return "", nil
	}
	var args any
	if len(params.Arguments) > 0 {
		_ = json.Unmarshal(params.Arguments, &args)
	}
	if args == nil {
		args = map[string]any{}
	}
	return params.Name, args
}

func toolCallAttrs(server string, inv toolInvocation) map[string]any {
	attrs := map[string]any{
		"gen_ai.operation.name":      "execute_tool",
		"gen_ai.tool.name":           inv.fullName,
		"gen_ai.mcp.server":          server,
		"gen_ai.mcp.tool":            inv.name,
		"gen_ai.tool.call.arguments": inv.args,
	}
	if inv.id != "" {
		attrs["gen_ai.tool.call.id"] = inv.id
	}
	return attrs
}

func (e *Endpoint) recordToolResult(sessionID string, inv toolInvocation, resp *rpcResponse, callErr error, dur time.Duration) {
	status := "ok"
	attrs := map[string]any{
		"gen_ai.operation.name": "execute_tool",
		"gen_ai.tool.name":      inv.fullName,
		"gen_ai.mcp.server":     e.name,
		"gen_ai.mcp.tool":       inv.name,
	}
	if inv.id != "" {
		attrs["gen_ai.tool.call.id"] = inv.id
	}
	switch {
	case callErr != nil:
		status = "error"
		attrs["gen_ai.tool.call.result"] = map[string]any{"error": callErr.Error()}
	case resp != nil && resp.Error != nil:
		status = "error"
		attrs["gen_ai.tool.call.result"] = map[string]any{
			"code":    resp.Error.Code,
			"message": resp.Error.Message,
		}
	default:
		var result any
		if resp != nil {
			_ = json.Unmarshal(resp.Result, &result)
		}
		attrs["gen_ai.tool.call.result"] = result
		if m, ok := result.(map[string]any); ok {
			if isError, _ := m["isError"].(bool); isError {
				status = "error"
			}
		}
	}
	e.recordFor(sessionID, session.Record{
		Type:   session.TypeToolResult,
		Span:   inv.id,
		Status: status,
		DurMS:  dur.Milliseconds(),
		Attrs:  attrs,
	})
}

func (e *Endpoint) recordFor(sessionID string, rec session.Record) {
	e.mu.RLock()
	sess := e.sinks[sessionID]
	if sess == nil {
		sess = e.defaultSink
	}
	key := sessionID
	if key == "" && sess != nil {
		key = sess.Manifest.SessionID
	}
	if rec.Turn == 0 {
		rec.Turn = e.turns[key]
	}
	e.mu.RUnlock()
	if sess != nil {
		_, _ = sess.Append(rec)
	}
}

func writeRPCError(w http.ResponseWriter, id json.RawMessage, code int, message string) {
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      rawID(id),
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(payload)
}

// --- JSON-RPC helpers ---

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func decodeRequests(body []byte) ([]rpcRequest, bool, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, false, nil
	}
	if trimmed[0] == '[' {
		var batch []rpcRequest
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			return nil, true, err
		}
		return batch, true, nil
	}
	var single rpcRequest
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return nil, false, err
	}
	return []rpcRequest{single}, false, nil
}

func decodeResponses(body []byte) []rpcResponse {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil
	}
	if trimmed[0] == '[' {
		var batch []rpcResponse
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			return nil
		}
		return batch
	}
	var single rpcResponse
	if err := json.Unmarshal(trimmed, &single); err != nil {
		return nil
	}
	return []rpcResponse{single}
}

func idKey(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return ""
	}
	return string(trimmed)
}

func idString(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		return s
	}
	return string(trimmed)
}

func rawID(raw json.RawMessage) any {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return nil
	}
	return v
}

func mergeEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		if _, ok := overrides[key]; ok {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

func environment() map[string]string {
	out := map[string]string{}
	for _, kv := range os.Environ() {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			out[kv[:i]] = kv[i+1:]
		}
	}
	return out
}
