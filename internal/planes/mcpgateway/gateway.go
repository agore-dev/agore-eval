package mcpgateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/session"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const maxBodyBytes = 16 << 20

type Config struct {
	Name                 string
	Command              []string
	Env                  map[string]string
	URL                  string
	Headers              map[string]string
	Lifecycle, Workspace string
	Session              *session.Session
	Client               *http.Client
}
type ToolInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	InputSchema any    `json:"inputSchema,omitempty"`
}
type Endpoint struct {
	cfg          Config
	name         string
	ln           net.Listener
	srv          *http.Server
	backend      backend
	rpcID        atomic.Int64
	initMu       sync.Mutex
	mu           sync.RWMutex
	defaultSink  *session.Session
	defaultToken string
	sinks        map[string]*session.Session
	sessionToken map[string]string
	turns        map[string]int
	cachedInit   json.RawMessage
	cachedTools  []ToolInfo
	closeOnce    sync.Once
	closeErr     error
}

func Start(cfg Config) (*Endpoint, error) {
	if strings.TrimSpace(cfg.Name) == "" {
		return nil, errors.New("mcpgateway: name is required")
	}
	if strings.ContainsAny(cfg.Name, "/?#") {
		return nil, fmt.Errorf("mcpgateway: name %q must not contain /, ?, or #", cfg.Name)
	}
	hasCmd, hasURL := len(cfg.Command) > 0, strings.TrimSpace(cfg.URL) != ""
	if hasCmd == hasURL {
		return nil, fmt.Errorf("mcpgateway: %q: exactly one of command or url is required", cfg.Name)
	}
	var b backend
	var err error
	if hasCmd {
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
	token, err := mcpToken()
	if err != nil {
		_ = b.Close()
		_ = ln.Close()
		return nil, fmt.Errorf("mcpgateway: token: %w", err)
	}
	redact.RegisterSecret(token)
	e := &Endpoint{cfg: cfg, name: cfg.Name, ln: ln, backend: b, defaultToken: token,
		sinks: map[string]*session.Session{}, sessionToken: map[string]string{}, turns: map[string]int{}}
	if cfg.Session != nil {
		e.defaultSink = cfg.Session
		id := cfg.Session.Manifest.SessionID
		if id != "" {
			e.sessionToken[id] = token
			e.sinks[id] = cfg.Session
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp/", e.handle)
	e.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 30 * time.Second}
	go func() { _ = e.srv.Serve(ln) }()
	return e, nil
}
func mcpToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func equalToken(a, b string) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}
func (e *Endpoint) Name() string { return e.name }
func (e *Endpoint) baseURL() string {
	return "http://" + e.ln.Addr().String() + "/mcp/" + url.PathEscape(e.name)
}
func (e *Endpoint) URL() string {
	e.mu.RLock()
	id, token := "", e.defaultToken
	if e.defaultSink != nil {
		id = e.defaultSink.Manifest.SessionID
		if t := e.sessionToken[id]; t != "" {
			token = t
		}
	}
	e.mu.RUnlock()
	if id != "" {
		return e.baseURL() + "?session=" + url.QueryEscape(id) + "&token=" + url.QueryEscape(token)
	}
	return e.baseURL() + "?token=" + url.QueryEscape(token)
}
func (e *Endpoint) SessionURL(id string) string {
	if id == "" {
		return e.URL()
	}
	e.mu.Lock()
	token := e.sessionToken[id]
	if token == "" {
		token = e.defaultToken
	}
	e.mu.Unlock()
	return e.baseURL() + "?session=" + url.QueryEscape(id) + "&token=" + url.QueryEscape(token)
}
func (e *Endpoint) RegisterSession(id string, s *session.Session) {
	if id == "" || s == nil {
		return
	}
	e.mu.Lock()
	e.sinks[id] = s
	if e.sessionToken[id] == "" {
		if token, err := mcpToken(); err == nil {
			redact.RegisterSecret(token)
			e.sessionToken[id] = token
		} else {
			e.sessionToken[id] = e.defaultToken
		}
	}
	e.mu.Unlock()
}
func (e *Endpoint) UnregisterSession(id string) {
	e.mu.Lock()
	delete(e.sinks, id)
	delete(e.turns, id)
	if e.defaultSink == nil || e.defaultSink.Manifest.SessionID != id || e.cfg.Session == nil {
		delete(e.sessionToken, id)
	}
	e.mu.Unlock()
}
func (e *Endpoint) authorize(sessionID, token string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if sessionID == "" {
		if e.defaultSink != nil {
			id := e.defaultSink.Manifest.SessionID
			return equalToken(token, e.sessionToken[id])
		}
		return equalToken(token, e.defaultToken)
	}
	expected, ok := e.sessionToken[sessionID]
	if !ok {
		return false
	}
	if e.cfg.Session != nil && e.defaultSink != nil && sessionID != e.defaultSink.Manifest.SessionID {
		if _, registered := e.sinks[sessionID]; !registered {
			return false
		}
	}
	return equalToken(token, expected)
}
func (e *Endpoint) SetTurn(id string, turn int) { e.mu.Lock(); e.turns[id] = turn; e.mu.Unlock() }
func (e *Endpoint) ToolNames(ctx context.Context) ([]string, error) {
	tools, err := e.ListTools(ctx)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, t := range tools {
		if strings.TrimSpace(t.Name) != "" {
			names = append(names, t.Name)
		}
	}
	return names, nil
}
func (e *Endpoint) ListTools(ctx context.Context) ([]ToolInfo, error) {
	e.initMu.Lock()
	defer e.initMu.Unlock()
	e.mu.RLock()
	cached := append([]ToolInfo(nil), e.cachedTools...)
	e.mu.RUnlock()
	if len(cached) > 0 {
		return cached, nil
	}
	if _, err := e.rpc(ctx, "initialize", map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "agore-eval", "version": "0.1"}}); err != nil {
		return nil, err
	}
	raw, err := e.rpc(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var listed struct {
		Tools []ToolInfo `json:"tools"`
	}
	if err := json.Unmarshal(raw, &listed); err != nil {
		return nil, fmt.Errorf("mcpgateway: decode tools/list: %w", err)
	}
	e.mu.Lock()
	e.cachedTools = append([]ToolInfo(nil), listed.Tools...)
	e.mu.Unlock()
	return listed.Tools, nil
}
func (e *Endpoint) rpc(ctx context.Context, method string, params any) (json.RawMessage, error) {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": e.rpcID.Add(1), "method": method, "params": params})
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
func (e *Endpoint) Close() error {
	e.closeOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = e.srv.Shutdown(ctx)
		e.closeErr = e.backend.Close()
	})
	return e.closeErr
}
func (e *Endpoint) handle(w http.ResponseWriter, r *http.Request) {
	if strings.TrimPrefix(r.URL.Path, "/mcp/") != e.name {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "mcpgateway: only Streamable HTTP POST is supported", http.StatusMethodNotAllowed)
		return
	}
	e.handlePost(w, r)
}
func (e *Endpoint) handlePost(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("session")
	if !e.authorize(sessionID, r.URL.Query().Get("token")) {
		http.Error(w, "mcpgateway: unauthorized", http.StatusUnauthorized)
		return
	}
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
	e.mu.RLock()
	cachedInit := append(json.RawMessage(nil), e.cachedInit...)
	e.mu.RUnlock()
	var handled []rpcResponse
	var forward []rpcRequest
	for _, req := range reqs {
		if req.Method == "initialize" && len(cachedInit) > 0 {
			handled = append(handled, rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: cachedInit})
			continue
		}
		forward = append(forward, req)
	}
	var forwarded []rpcResponse
	if len(forward) > 0 {
		fwdBody, fwdBatch := body, batch
		if len(handled) > 0 {
			var mErr error
			if batch {
				fwdBody, mErr = json.Marshal(forward)
			} else {
				fwdBody, mErr = json.Marshal(forward[0])
				fwdBatch = false
			}
			if mErr != nil {
				writeRPCError(w, nil, -32603, mErr.Error())
				return
			}
		}
		started := map[string]time.Time{}
		var calls []toolInvocation
		for _, req := range forward {
			if req.Method != "tools/call" {
				continue
			}
			inv := toolInvocation{key: idKey(req.ID), id: idString(req.ID), start: time.Now()}
			inv.name, inv.args = parseToolCall(req.Params)
			inv.fullName = "mcp:" + e.name + "/" + inv.name
			started[inv.key] = inv.start
			e.recordFor(sessionID, session.Record{Type: session.TypeToolCall, Span: inv.id, Status: "ok", Attrs: toolCallAttrs(e.name, inv)})
			calls = append(calls, inv)
		}
		respBody, contentType, callErr := e.backend.RoundTrip(r.Context(), fwdBody, forward, fwdBatch)
		if callErr != nil {
			for _, inv := range calls {
				e.recordToolResult(sessionID, inv, nil, callErr, time.Since(inv.start))
			}
			http.Error(w, "mcpgateway: backend: "+callErr.Error(), http.StatusBadGateway)
			return
		}
		responses := decodeResponses(respBody)
		byKey := map[string]rpcResponse{}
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
		e.captureInitResult(forward, byKey)
		forwarded = responses
		if len(handled) == 0 {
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
			return
		}
	}
	merged := append(handled, forwarded...)
	if len(merged) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	var out []byte
	if !batch && len(merged) == 1 {
		out, err = json.Marshal(merged[0])
	} else {
		out, err = json.Marshal(merged)
	}
	if err != nil {
		http.Error(w, "mcpgateway: encode response: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}
func (e *Endpoint) captureInitResult(reqs []rpcRequest, byKey map[string]rpcResponse) {
	for _, req := range reqs {
		if req.Method != "initialize" {
			continue
		}
		resp, ok := byKey[idKey(req.ID)]
		if !ok || len(resp.Result) == 0 || resp.Error != nil {
			continue
		}
		e.mu.Lock()
		if len(e.cachedInit) == 0 {
			e.cachedInit = append(json.RawMessage(nil), resp.Result...)
		}
		e.mu.Unlock()
	}
}

type toolInvocation struct {
	key, id, name, fullName string
	args                    any
	start                   time.Time
}

func parseToolCall(raw json.RawMessage) (string, any) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return "", nil
	}
	var args any
	if len(p.Arguments) > 0 {
		_ = json.Unmarshal(p.Arguments, &args)
	}
	if args == nil {
		args = map[string]any{}
	}
	return p.Name, args
}
func toolCallAttrs(server string, inv toolInvocation) map[string]any {
	a := map[string]any{"gen_ai.operation.name": "execute_tool", "gen_ai.tool.name": inv.fullName, "gen_ai.mcp.server": server, "gen_ai.mcp.tool": inv.name, "gen_ai.tool.call.arguments": inv.args}
	if inv.id != "" {
		a["gen_ai.tool.call.id"] = inv.id
	}
	return a
}
func (e *Endpoint) recordToolResult(sessionID string, inv toolInvocation, resp *rpcResponse, callErr error, dur time.Duration) {
	status := "ok"
	attrs := map[string]any{"gen_ai.operation.name": "execute_tool", "gen_ai.tool.name": inv.fullName, "gen_ai.mcp.server": e.name, "gen_ai.mcp.tool": inv.name}
	if inv.id != "" {
		attrs["gen_ai.tool.call.id"] = inv.id
	}
	switch {
	case callErr != nil:
		status = "error"
		attrs["gen_ai.tool.call.result"] = map[string]any{"error": callErr.Error()}
	case resp != nil && resp.Error != nil:
		status = "error"
		attrs["gen_ai.tool.call.result"] = map[string]any{"code": resp.Error.Code, "message": resp.Error.Message}
	default:
		var result any
		if resp != nil {
			_ = json.Unmarshal(resp.Result, &result)
		}
		attrs["gen_ai.tool.call.result"] = result
		if m, ok := result.(map[string]any); ok {
			if isErr, _ := m["isError"].(bool); isErr {
				status = "error"
			}
		}
	}
	e.recordFor(sessionID, session.Record{Type: session.TypeToolResult, Span: inv.id, Status: status, DurMS: dur.Milliseconds(), Attrs: attrs})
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
func writeRPCError(w http.ResponseWriter, id json.RawMessage, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": rawID(id), "error": map[string]any{"code": code, "message": msg}})
}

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
	t := bytes.TrimSpace(body)
	if len(t) == 0 {
		return nil, false, nil
	}
	if t[0] == '[' {
		var b []rpcRequest
		if err := json.Unmarshal(t, &b); err != nil {
			return nil, true, err
		}
		return b, true, nil
	}
	var one rpcRequest
	if err := json.Unmarshal(t, &one); err != nil {
		return nil, false, err
	}
	return []rpcRequest{one}, false, nil
}
func decodeResponses(body []byte) []rpcResponse {
	t := bytes.TrimSpace(body)
	if len(t) == 0 {
		return nil
	}
	if t[0] == '[' {
		var b []rpcResponse
		if json.Unmarshal(t, &b) != nil {
			return nil
		}
		return b
	}
	var one rpcResponse
	if json.Unmarshal(t, &one) != nil {
		return nil
	}
	return []rpcResponse{one}
}
func idKey(raw json.RawMessage) string {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || string(t) == "null" {
		return ""
	}
	return string(t)
}
func idString(raw json.RawMessage) string {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 || string(t) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(t, &s) == nil {
		return s
	}
	return string(t)
}
func rawID(raw json.RawMessage) any {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return nil
	}
	var v any
	if json.Unmarshal(t, &v) != nil {
		return nil
	}
	return v
}
