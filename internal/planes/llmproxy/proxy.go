// Package llmproxy is a loopback LLM gateway for black-box CLI agents.
//
// The gateway listens on 127.0.0.1:<ephemeral> and speaks the OpenAI,
// Anthropic, and Google Generative Language wire formats. It forwards each
// request to the resolved model target while recording request/response
// payloads, tool calls, tool results, and token usage into session.jsonl. It
// also enforces agent max_steps and max_usd limits in real time.
//
// The package deliberately depends only on internal/session so that drivers
// and cli can import it without creating an import cycle.
package llmproxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/agore-dev/agore-eval/internal/session"
)

const (
	maxBodyBytes = 16 << 20
	// defaultProtocol is used when a request path does not identify the wire
	// format and the target does not either.
	defaultProtocol = "openai"
)

// MockStep scripts one response for protocol=mock models.
type MockStep struct {
	Tool  string         `json:"tool,omitempty" yaml:"tool,omitempty"`
	Args  map[string]any `json:"args,omitempty" yaml:"args,omitempty"`
	Final string         `json:"final,omitempty" yaml:"final,omitempty"`
}

// Target is the resolved upstream model. It intentionally mirrors the fields
// the drivers package resolves without importing it.
type Target struct {
	Protocol    string
	ID          string
	BaseURL     string
	APIKey      string
	Headers     map[string]string
	CostInput   float64
	CostOutput  float64
	Temperature *float64
	MaxTokens   int
	Mock        []MockStep
}

// CostUSD returns the USD cost for one completion.
func (t *Target) CostUSD(inputTokens, outputTokens int) float64 {
	if t == nil {
		return 0
	}
	return (float64(inputTokens)*t.CostInput + float64(outputTokens)*t.CostOutput) / 1_000_000
}

// Config configures one proxy server. Session and Record are optional; when
// both are nil the proxy still forwards traffic without recording it.
type Config struct {
	Target    *Target
	Session   *session.Session
	Record    func(session.Record)
	SessionID string
	// Turn reports the active case turn so records are attributed correctly.
	Turn func() int
	// MaxSteps rejects a request once this many completions have finished.
	MaxSteps int
	// MaxUSD rejects a request once accumulated cost reaches this value.
	MaxUSD float64
	// SkillContent is a fragment of the installed SKILL.md. The first request
	// whose text contains it produces a synthetic load_skill tool call.
	SkillContent string
	// SkillName is the installed skill name recorded with load_skill.
	SkillName string
	// MCPTools lists tool names served by the MCP gateway. The gateway records
	// their calls canonically as mcp:<server>/<tool>, so the proxy must not also
	// record the raw LLM tool call and its tool result.
	MCPTools []string
	// OnLimitExceeded is called once when a limit trips. Drivers use it to
	// cancel the agent subprocess context.
	OnLimitExceeded func()
	// Client overrides the upstream HTTP client.
	Client *http.Client
}

// Stats is the accumulated proxy accounting for one case.
type Stats struct {
	Steps        int
	InputTokens  int
	OutputTokens int
	CostUSD      float64
}

// Server is a running loopback LLM gateway.
type Server struct {
	cfg    Config
	target Target
	srv    *http.Server
	ln     net.Listener
	client *http.Client
	prefix string

	mu          sync.Mutex
	stats       Stats
	mockIndex   int
	skillSeen   bool
	mcpTools    map[string]bool
	mcpCalls    map[string]bool
	limitReason string
	limitOnce   sync.Once
	closeOnce   sync.Once
}

// Start binds a loopback listener and starts serving.
func Start(cfg Config) (*Server, error) {
	if cfg.Target == nil {
		return nil, errors.New("llmproxy: target is required")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("llmproxy: listen: %w", err)
	}
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	s := &Server{
		cfg:      cfg,
		target:   *cfg.Target,
		ln:       ln,
		client:   client,
		mcpTools: map[string]bool{},
		mcpCalls: map[string]bool{},
	}
	for _, name := range cfg.MCPTools {
		s.mcpTools[name] = true
	}
	id := cfg.SessionID
	if id == "" && cfg.Session != nil {
		id = cfg.Session.Manifest.SessionID
	}
	if id != "" {
		s.prefix = "/llm/" + url.PathEscape(id)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handle)
	s.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 30 * time.Second}
	go func() {
		_ = s.srv.Serve(ln)
	}()
	return s, nil
}

// BaseURL is the root the model environment variables point at.
func (s *Server) BaseURL() string {
	return "http://" + s.ln.Addr().String() + s.prefix
}

// OpenAIURL is the value for OPENAI_BASE_URL.
func (s *Server) OpenAIURL() string { return s.BaseURL() + "/v1" }

// AnthropicURL is the value for ANTHROPIC_BASE_URL.
func (s *Server) AnthropicURL() string { return s.BaseURL() }

// GoogleURL is the value for GOOGLE_GEMINI_BASE_URL and
// GEMINI_NEXT_GEN_API_BASE_URL.
func (s *Server) GoogleURL() string { return s.BaseURL() }

// Stats returns a snapshot of accumulated usage.
func (s *Server) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stats
}

// LimitReason returns the breaker message when a hard limit has tripped.
func (s *Server) LimitReason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.limitReason
}

// Close stops the server.
func (s *Server) Close() error {
	var err error
	s.closeOnce.Do(func() {
		err = s.srv.Close()
	})
	return err
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "llmproxy: method not allowed", http.StatusMethodNotAllowed)
		return
	}
	path, ok := s.stripPrefix(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	kind := detectProtocol(path)
	if kind == "" {
		kind = normalizeProtocol(s.target.Protocol)
	}
	if kind == "" || kind == "mock" {
		kind = defaultProtocol
	}
	if reason := s.checkLimits(); reason != "" {
		writeLimit(w, reason)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil {
		http.Error(w, "llmproxy: read request: "+err.Error(), http.StatusBadRequest)
		return
	}
	req := map[string]any{}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, "llmproxy: decode request: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	s.inspectRequest(kind, req)
	streaming := wantsStream(kind, path, req)
	s.rewriteRequest(kind, req)
	outgoing, err := json.Marshal(req)
	if err != nil {
		http.Error(w, "llmproxy: encode request: "+err.Error(), http.StatusBadRequest)
		return
	}
	upstream := upstreamURL(kind, &s.target, r.URL, path)
	s.recordPayload(session.Record{Type: session.TypeModel, Attrs: map[string]any{
		"eval.model.phase":      "request",
		"gen_ai.operation.name": "chat",
		"gen_ai.request.model":  s.target.ID,
		"gen_ai.provider.name":  normalizeProtocol(s.target.Protocol),
		"http.request.method":   http.MethodPost,
		"url.full":              upstream,
	}}, outgoing)

	if normalizeProtocol(s.target.Protocol) == "mock" {
		s.respondMock(w, kind, streaming, req, outgoing)
		return
	}
	s.forward(w, r, kind, streaming, req, outgoing)
}

func (s *Server) stripPrefix(path string) (string, bool) {
	if s.prefix == "" {
		return path, true
	}
	if path == s.prefix {
		return "/", true
	}
	if strings.HasPrefix(path, s.prefix+"/") {
		return strings.TrimPrefix(path, s.prefix), true
	}
	return "", false
}

func detectProtocol(path string) string {
	p := strings.ToLower(path)
	switch {
	case strings.Contains(p, "/chat/completions"), strings.Contains(p, "/completions"):
		return "openai"
	case strings.Contains(p, "/messages"):
		return "anthropic"
	case strings.Contains(p, "generatecontent"):
		return "google"
	default:
		return ""
	}
}

func normalizeProtocol(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "openai", "openai-compatible", "openai_compatible", "chat":
		return "openai"
	case "anthropic", "claude":
		return "anthropic"
	case "google", "gemini", "google-generative-ai":
		return "google"
	case "", "mock":
		return strings.ToLower(strings.TrimSpace(p))
	default:
		return strings.ToLower(strings.TrimSpace(p))
	}
}

func wantsStream(kind, path string, req map[string]any) bool {
	if kind == "google" && strings.Contains(strings.ToLower(path), ":streamgeneratecontent") {
		return true
	}
	if v, ok := req["stream"].(bool); ok {
		return v
	}
	return false
}

// checkLimits runs before each new request. Limits are not checked after a
// completion, so an agent that finishes exactly at max_steps is not killed.
func (s *Server) checkLimits() string {
	s.mu.Lock()
	reason := s.limitReasonLocked()
	s.mu.Unlock()
	if reason != "" {
		s.trip(reason)
	}
	return reason
}

func (s *Server) limitReasonLocked() string {
	if s.limitReason != "" {
		return s.limitReason
	}
	if s.cfg.MaxSteps > 0 && s.stats.Steps >= s.cfg.MaxSteps {
		return fmt.Sprintf("agent max_steps exceeded: %d >= %d", s.stats.Steps, s.cfg.MaxSteps)
	}
	if s.cfg.MaxUSD > 0 && s.stats.CostUSD >= s.cfg.MaxUSD {
		return fmt.Sprintf("agent max_usd exceeded: %.6f >= %.6f", s.stats.CostUSD, s.cfg.MaxUSD)
	}
	return ""
}

func (s *Server) trip(reason string) {
	if reason == "" {
		return
	}
	s.mu.Lock()
	if s.limitReason != "" {
		s.mu.Unlock()
		return
	}
	s.limitReason = reason
	s.mu.Unlock()
	s.record(session.Record{Type: session.TypeError, Status: "error", Attrs: map[string]any{
		"eval.error.kind":    "limit_exceeded",
		"eval.error.message": reason,
	}})
	s.limitOnce.Do(func() {
		if s.cfg.OnLimitExceeded != nil {
			s.cfg.OnLimitExceeded()
		}
	})
}

func writeLimit(w http.ResponseWriter, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"type":    "agore_eval_limit_exceeded",
			"message": reason,
		},
	})
}

func (s *Server) record(rec session.Record) {
	if rec.Turn == 0 {
		rec.Turn = s.turn()
	}
	if s.cfg.Session != nil {
		_, _ = s.cfg.Session.Append(rec)
		return
	}
	if s.cfg.Record != nil {
		s.cfg.Record(rec)
	}
}

func (s *Server) recordPayload(rec session.Record, payload []byte) {
	if rec.Turn == 0 {
		rec.Turn = s.turn()
	}
	if s.cfg.Session != nil {
		_, _ = s.cfg.Session.EmitPayload(rec, payload)
		return
	}
	if s.cfg.Record != nil {
		s.cfg.Record(rec)
	}
}

func (s *Server) turn() int {
	if s.cfg.Turn == nil {
		return 0
	}
	return s.cfg.Turn()
}

// inspectRequest records tool results and skill activation found in an
// incoming request before it is rewritten and forwarded.
// suppressMCPResult reports whether a tool result belongs to an MCP call the
// gateway already records. Calls seen in a model response are remembered by
// id so a later role=tool or tool_result message is not recorded twice.
func (s *Server) suppressMCPResult(id, name string) bool {
	if s.isMCPTool(name) {
		return true
	}
	if id == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mcpCalls[id]
}

func (s *Server) markMCPCall(id, name string) bool {
	if !s.isMCPTool(name) {
		return false
	}
	if id != "" {
		s.mu.Lock()
		s.mcpCalls[id] = true
		s.mu.Unlock()
	}
	return true
}

// isMCPTool reports whether name identifies a tool served by the MCP gateway.
// CLIs expose the same tool under several namespaced forms, so the bare leaf is
// matched as well as the exact name the gateway advertised.
func (s *Server) isMCPTool(name string) bool {
	if name == "" {
		return false
	}
	if s.mcpTools[name] {
		return true
	}
	leaf := mcpToolLeaf(name)
	return leaf != "" && leaf != name && s.mcpTools[leaf]
}

// mcpToolLeaf normalizes common CLI namespacing: mcp__<server>__<tool>,
// <server>__<tool>, and mcp.<server>.<tool> all resolve to <tool>.
func mcpToolLeaf(name string) string {
	name = strings.TrimSpace(name)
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

func (s *Server) inspectRequest(kind string, req map[string]any) {
	msgs := asSlice(req["messages"])
	if kind == "google" {
		msgs = asSlice(req["contents"])
	}
	for _, raw := range msgs {
		msg := asMap(raw)
		if msg == nil {
			continue
		}
		if kind == "openai" && asString(msg["role"]) == "tool" {
			id := asString(msg["tool_call_id"])
			if s.suppressMCPResult(id, asString(msg["name"])) {
				continue
			}
			attrs := map[string]any{
				"gen_ai.operation.name":   "execute_tool",
				"gen_ai.tool.call.result": msg["content"],
				"gen_ai.tool.call.id":     id,
				"gen_ai.tool.name":        asString(msg["name"]),
			}
			s.record(session.Record{Type: session.TypeToolResult, Span: id, Status: "ok", Attrs: cleanAttrs(attrs)})
		}
		for _, blockRaw := range asSlice(msg["content"]) {
			block := asMap(blockRaw)
			if block == nil {
				continue
			}
			switch asString(block["type"]) {
			case "tool_result":
				id := asString(block["tool_use_id"])
				if s.suppressMCPResult(id, "") {
					continue
				}
				attrs := map[string]any{
					"gen_ai.operation.name":   "execute_tool",
					"gen_ai.tool.call.id":     id,
					"gen_ai.tool.call.result": block["content"],
				}
				s.record(session.Record{Type: session.TypeToolResult, Span: id, Status: "ok", Attrs: cleanAttrs(attrs)})
			}
		}
		for _, partRaw := range asSlice(msg["parts"]) {
			part := asMap(partRaw)
			if part == nil {
				continue
			}
			if fr := asMap(part["functionResponse"]); fr != nil {
				id := asString(fr["id"])
				if s.suppressMCPResult(id, asString(fr["name"])) {
					continue
				}
				attrs := map[string]any{
					"gen_ai.operation.name":   "execute_tool",
					"gen_ai.tool.call.id":     id,
					"gen_ai.tool.name":        asString(fr["name"]),
					"gen_ai.tool.call.result": fr["response"],
				}
				s.record(session.Record{Type: session.TypeToolResult, Span: id, Status: "ok", Attrs: cleanAttrs(attrs)})
			}
		}
	}

	s.detectSkill(kind, req)
}

func (s *Server) detectSkill(kind string, req map[string]any) {
	if s.cfg.SkillContent == "" {
		return
	}
	s.mu.Lock()
	seen := s.skillSeen
	s.mu.Unlock()
	if seen {
		return
	}
	text := requestText(kind, req)
	if !strings.Contains(text, s.cfg.SkillContent) {
		return
	}
	s.mu.Lock()
	if s.skillSeen {
		s.mu.Unlock()
		return
	}
	s.skillSeen = true
	s.mu.Unlock()
	attrs := map[string]any{
		"gen_ai.operation.name": "execute_tool",
		"gen_ai.tool.name":      "load_skill",
	}
	if s.cfg.SkillName != "" {
		attrs["gen_ai.skill.name"] = s.cfg.SkillName
	}
	s.record(session.Record{Type: session.TypeToolCall, Status: "ok", Attrs: attrs})
}

func requestText(kind string, req map[string]any) string {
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
					if text, ok := item["text"].(string); ok {
						b.WriteString(text)
						b.WriteByte('\n')
					}
					if text, ok := item["content"].(string); ok {
						b.WriteString(text)
						b.WriteByte('\n')
					}
				}
			}
		}
	}
	switch kind {
	case "google":
		for _, raw := range asSlice(req["contents"]) {
			msg := asMap(raw)
			for _, partRaw := range asSlice(msg["parts"]) {
				part := asMap(partRaw)
				if text, ok := part["text"].(string); ok {
					b.WriteString(text)
					b.WriteByte('\n')
				}
			}
		}
		if sys := asMap(req["systemInstruction"]); sys != nil {
			for _, partRaw := range asSlice(sys["parts"]) {
				part := asMap(partRaw)
				if text, ok := part["text"].(string); ok {
					b.WriteString(text)
					b.WriteByte('\n')
				}
			}
		}
	default:
		if sys, ok := req["system"]; ok {
			appendContent(sys)
		}
		for _, raw := range asSlice(req["messages"]) {
			msg := asMap(raw)
			appendContent(msg["content"])
		}
	}
	return b.String()
}

func (s *Server) rewriteRequest(kind string, req map[string]any) {
	if s.target.ID != "" {
		req["model"] = s.target.ID
	}
	switch kind {
	case "openai":
		if s.target.Temperature != nil {
			if _, ok := req["temperature"]; !ok {
				req["temperature"] = *s.target.Temperature
			}
		}
		if s.target.MaxTokens > 0 {
			if _, ok := req["max_tokens"]; !ok {
				req["max_tokens"] = s.target.MaxTokens
			}
		}
	case "anthropic":
		if s.target.Temperature != nil {
			if _, ok := req["temperature"]; !ok {
				req["temperature"] = *s.target.Temperature
			}
		}
		if s.target.MaxTokens > 0 {
			if _, ok := req["max_tokens"]; !ok {
				req["max_tokens"] = s.target.MaxTokens
			}
		}
	case "google":
		gen, _ := req["generationConfig"].(map[string]any)
		if gen == nil {
			gen = map[string]any{}
			req["generationConfig"] = gen
		}
		if s.target.Temperature != nil {
			if _, ok := gen["temperature"]; !ok {
				gen["temperature"] = *s.target.Temperature
			}
		}
		if s.target.MaxTokens > 0 {
			if _, ok := gen["maxOutputTokens"]; !ok {
				gen["maxOutputTokens"] = s.target.MaxTokens
			}
		}
	}
}

func upstreamURL(kind string, target *Target, reqURL *url.URL, path string) string {
	base := strings.TrimRight(target.BaseURL, "/")
	if base == "" {
		switch kind {
		case "anthropic":
			base = "https://api.anthropic.com"
		case "google":
			base = "https://generativelanguage.googleapis.com"
		default:
			base = "https://api.openai.com"
		}
	}
	var full string
	switch kind {
	case "anthropic":
		full = messagesURL(base)
	case "google":
		full = googleURL(base, target.ID, path)
	default:
		full = chatURL(base)
	}
	if reqURL != nil && reqURL.RawQuery != "" {
		full += "?" + reqURL.RawQuery
	}
	return full
}

func chatURL(base string) string {
	base = strings.TrimRight(base, "/")
	switch {
	case strings.HasSuffix(base, "/chat/completions"):
		return base
	case strings.HasSuffix(base, "/v1"):
		return base + "/chat/completions"
	default:
		return base + "/v1/chat/completions"
	}
}

func messagesURL(base string) string {
	base = strings.TrimRight(base, "/")
	switch {
	case strings.HasSuffix(base, "/messages"):
		return base
	case strings.HasSuffix(base, "/v1"):
		return base + "/messages"
	default:
		return base + "/v1/messages"
	}
}

func googleURL(base, model, reqPath string) string {
	base = strings.TrimRight(base, "/")
	suffix := ":generateContent"
	if strings.Contains(strings.ToLower(reqPath), ":streamgeneratecontent") {
		suffix = ":streamGenerateContent"
	}
	if strings.Contains(base, ":generateContent") || strings.Contains(base, ":streamGenerateContent") {
		return base
	}
	model = url.PathEscape(model)
	switch {
	case strings.HasSuffix(base, "/v1beta"), strings.HasSuffix(base, "/v1"):
		return base + "/models/" + model + suffix
	default:
		return base + "/v1beta/models/" + model + suffix
	}
}

func (s *Server) forward(w http.ResponseWriter, r *http.Request, kind string, streaming bool, req map[string]any, body []byte) {
	upstream := upstreamURL(kind, &s.target, r.URL, r.URL.Path)
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstream, bytes.NewReader(body))
	if err != nil {
		http.Error(w, "llmproxy: upstream request: "+err.Error(), http.StatusBadGateway)
		return
	}
	s.applyHeaders(httpReq, r.Header, kind, streaming)
	resp, err := s.client.Do(httpReq)
	if err != nil {
		s.record(session.Record{Type: session.TypeError, Status: "error", Attrs: map[string]any{
			"eval.error.kind":    "upstream_request",
			"eval.error.message": err.Error(),
		}})
		http.Error(w, "llmproxy: upstream: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		s.streamResponse(w, resp, kind)
		return
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	copyResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(raw)
	if readErr != nil {
		s.record(session.Record{Type: session.TypeError, Status: "error", Attrs: map[string]any{
			"eval.error.kind":    "upstream_read",
			"eval.error.message": readErr.Error(),
		}})
		return
	}
	status := "ok"
	if resp.StatusCode >= 300 {
		status = "error"
	}
	comp := parseJSONResponse(kind, raw)
	if status == "error" {
		s.recordResponse(comp, raw, status, resp.Header.Get("x-request-id"), false)
		return
	}
	s.complete(comp, raw, resp.Header.Get("x-request-id"), false)
}

func (s *Server) streamResponse(w http.ResponseWriter, resp *http.Response, kind string) {
	copyResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	flusher, _ := w.(http.Flusher)
	var buf bytes.Buffer
	chunk := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(chunk)
		if n > 0 {
			buf.Write(chunk[:n])
			_, _ = w.Write(chunk[:n])
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			break
		}
	}
	raw := buf.Bytes()
	status := "ok"
	if resp.StatusCode >= 300 {
		status = "error"
	}
	comp := parseSSEResponse(kind, raw)
	if status == "error" {
		s.recordResponse(comp, raw, status, resp.Header.Get("x-request-id"), true)
		return
	}
	s.complete(comp, raw, resp.Header.Get("x-request-id"), true)
}

func (s *Server) applyHeaders(dst *http.Request, incoming http.Header, kind string, streaming bool) {
	for k, vals := range incoming {
		switch strings.ToLower(k) {
		case "host", "content-length", "connection", "accept-encoding":
			continue
		}
		for _, v := range vals {
			dst.Header.Add(k, v)
		}
	}
	dst.Header.Set("Content-Type", "application/json")
	if streaming && dst.Header.Get("Accept") == "" {
		dst.Header.Set("Accept", "text/event-stream")
	}
	switch kind {
	case "anthropic":
		dst.Header.Del("Authorization")
		dst.Header.Del("x-api-key")
		if s.target.APIKey != "" {
			dst.Header.Set("x-api-key", s.target.APIKey)
		}
		if dst.Header.Get("anthropic-version") == "" {
			dst.Header.Set("anthropic-version", "2023-06-01")
		}
	case "google":
		dst.Header.Del("Authorization")
		dst.Header.Del("x-goog-api-key")
		if s.target.APIKey != "" {
			dst.Header.Set("x-goog-api-key", s.target.APIKey)
		}
	default:
		dst.Header.Del("Authorization")
		dst.Header.Del("x-api-key")
		dst.Header.Del("x-goog-api-key")
		if s.target.APIKey != "" {
			dst.Header.Set("Authorization", "Bearer "+s.target.APIKey)
		}
	}
	for k, v := range s.target.Headers {
		dst.Header.Set(k, v)
	}
}

func copyResponseHeaders(dst, src http.Header) {
	for k, vals := range src {
		switch http.CanonicalHeaderKey(k) {
		case "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
			"Te", "Trailer", "Transfer-Encoding", "Upgrade", "Content-Length":
			continue
		}
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}

// toolCall is a normalized tool invocation extracted from any protocol.
type toolCall struct {
	ID        string
	Name      string
	Arguments string
}

type completion struct {
	Content      string
	ToolCalls    []toolCall
	InputTokens  int
	OutputTokens int
	ResponseID   string
}

func (s *Server) respondMock(w http.ResponseWriter, kind string, streaming bool, req map[string]any, body []byte) {
	s.mu.Lock()
	idx := s.mockIndex
	if idx < len(s.target.Mock) {
		s.mockIndex++
	}
	s.mu.Unlock()

	var step MockStep
	if idx < len(s.target.Mock) {
		step = s.target.Mock[idx]
	}
	comp := completion{Content: step.Final}
	if step.Tool != "" {
		args := []byte("{}")
		if step.Args != nil {
			args, _ = json.Marshal(step.Args)
		}
		comp.ToolCalls = append(comp.ToolCalls, toolCall{
			ID:        fmt.Sprintf("call_mock_%d", idx+1),
			Name:      step.Tool,
			Arguments: string(args),
		})
		comp.Content = ""
	}
	comp.InputTokens = estimateTokens(body)
	comp.OutputTokens = estimateTokens([]byte(comp.Content)) + len(comp.ToolCalls)*8
	comp.ResponseID = mockResponseID(kind, idx)

	payload := mockPayload(kind, &s.target, comp)
	raw, _ := json.Marshal(payload)
	if streaming {
		// Record exactly what the client receives: the SSE body, not the
		// equivalent JSON payload.
		var stream bytes.Buffer
		writeMockSSE(&stream, kind, &s.target, comp)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		raw = stream.Bytes()
		_, _ = w.Write(raw)
		s.complete(comp, raw, comp.ResponseID, true)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
	s.complete(comp, raw, comp.ResponseID, false)
}

func mockResponseID(kind string, idx int) string {
	switch kind {
	case "anthropic":
		return fmt.Sprintf("msg_mock_%d", idx+1)
	case "google":
		return fmt.Sprintf("mock-gen-%d", idx+1)
	default:
		return fmt.Sprintf("chatcmpl-mock-%d", idx+1)
	}
}

func mockPayload(kind string, target *Target, comp completion) map[string]any {
	model := target.ID
	if model == "" {
		model = "mock"
	}
	switch kind {
	case "anthropic":
		return mockAnthropicPayload(model, comp)
	case "google":
		return mockGooglePayload(model, comp)
	default:
		return mockOpenAIPayload(model, comp)
	}
}

func mockOpenAIPayload(model string, comp completion) map[string]any {
	message := map[string]any{"role": "assistant"}
	finish := "stop"
	if len(comp.ToolCalls) > 0 {
		message["content"] = nil
		finish = "tool_calls"
		calls := make([]any, 0, len(comp.ToolCalls))
		for _, call := range comp.ToolCalls {
			calls = append(calls, map[string]any{
				"id":   call.ID,
				"type": "function",
				"function": map[string]any{
					"name":      call.Name,
					"arguments": call.Arguments,
				},
			})
		}
		message["tool_calls"] = calls
	} else {
		message["content"] = comp.Content
	}
	return map[string]any{
		"id":      comp.ResponseID,
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []any{map[string]any{
			"index":         0,
			"message":       message,
			"finish_reason": finish,
		}},
		"usage": map[string]any{
			"prompt_tokens":     comp.InputTokens,
			"completion_tokens": comp.OutputTokens,
			"total_tokens":      comp.InputTokens + comp.OutputTokens,
		},
	}
}

func mockAnthropicPayload(model string, comp completion) map[string]any {
	content := make([]any, 0, len(comp.ToolCalls)+1)
	stop := "end_turn"
	if len(comp.ToolCalls) > 0 {
		stop = "tool_use"
		for _, call := range comp.ToolCalls {
			content = append(content, map[string]any{
				"type":  "tool_use",
				"id":    call.ID,
				"name":  call.Name,
				"input": mockToolArguments(call),
			})
		}
	} else {
		content = append(content, map[string]any{"type": "text", "text": comp.Content})
	}
	return map[string]any{
		"id":          comp.ResponseID,
		"type":        "message",
		"role":        "assistant",
		"model":       model,
		"content":     content,
		"stop_reason": stop,
		"usage": map[string]any{
			"input_tokens":  comp.InputTokens,
			"output_tokens": comp.OutputTokens,
		},
	}
}

func mockGooglePayload(model string, comp completion) map[string]any {
	parts := make([]any, 0, len(comp.ToolCalls)+1)
	finish := "STOP"
	if len(comp.ToolCalls) > 0 {
		for _, call := range comp.ToolCalls {
			parts = append(parts, map[string]any{
				"functionCall": map[string]any{
					"id":   call.ID,
					"name": call.Name,
					"args": mockToolArguments(call),
				},
			})
		}
	} else {
		parts = append(parts, map[string]any{"text": comp.Content})
	}
	return map[string]any{
		"candidates": []any{map[string]any{
			"content": map[string]any{
				"role":  "model",
				"parts": parts,
			},
			"finishReason": finish,
			"index":        0,
		}},
		"usageMetadata": map[string]any{
			"promptTokenCount":     comp.InputTokens,
			"candidatesTokenCount": comp.OutputTokens,
			"totalTokenCount":      comp.InputTokens + comp.OutputTokens,
		},
		"modelVersion": model,
		"responseId":   comp.ResponseID,
	}
}

func mockToolArguments(call toolCall) any {
	if strings.TrimSpace(call.Arguments) == "" {
		return map[string]any{}
	}
	var args any
	if err := json.Unmarshal([]byte(call.Arguments), &args); err != nil {
		return map[string]any{}
	}
	return args
}

func writeMockSSE(w io.Writer, kind string, target *Target, comp completion) {
	switch kind {
	case "anthropic":
		writeMockAnthropicSSE(w, target, comp)
	case "google":
		writeMockGoogleSSE(w, target, comp)
	default:
		writeMockOpenAISSE(w, target, comp)
	}
}

func writeMockOpenAISSE(w io.Writer, target *Target, comp completion) {
	model := target.ID
	if model == "" {
		model = "mock"
	}
	delta := map[string]any{"role": "assistant"}
	finish := "stop"
	if len(comp.ToolCalls) > 0 {
		finish = "tool_calls"
		calls := make([]any, 0, len(comp.ToolCalls))
		for i, call := range comp.ToolCalls {
			calls = append(calls, map[string]any{
				"index": i,
				"id":    call.ID,
				"type":  "function",
				"function": map[string]any{
					"name":      call.Name,
					"arguments": call.Arguments,
				},
			})
		}
		delta["tool_calls"] = calls
		delta["content"] = nil
	} else {
		delta["content"] = comp.Content
	}
	chunk := map[string]any{
		"id":      comp.ResponseID,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []any{map[string]any{
			"index":         0,
			"delta":         delta,
			"finish_reason": finish,
		}},
		"usage": map[string]any{
			"prompt_tokens":     comp.InputTokens,
			"completion_tokens": comp.OutputTokens,
			"total_tokens":      comp.InputTokens + comp.OutputTokens,
		},
	}
	b, _ := json.Marshal(chunk)
	_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}

func writeMockAnthropicSSE(w io.Writer, target *Target, comp completion) {
	model := target.ID
	if model == "" {
		model = "mock"
	}
	writeEvent := func(event string, payload map[string]any) {
		b, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
	}
	writeEvent("message_start", map[string]any{
		"type": "message_start",
		"message": map[string]any{
			"id": comp.ResponseID, "type": "message", "role": "assistant",
			"model": model, "content": []any{},
			"usage": map[string]any{"input_tokens": comp.InputTokens, "output_tokens": 0},
		},
	})
	stop := "end_turn"
	if len(comp.ToolCalls) > 0 {
		stop = "tool_use"
		for i, call := range comp.ToolCalls {
			writeEvent("content_block_start", map[string]any{
				"type": "content_block_start", "index": i,
				"content_block": map[string]any{
					"type": "tool_use", "id": call.ID, "name": call.Name, "input": map[string]any{},
				},
			})
			args, _ := json.Marshal(mockToolArguments(call))
			writeEvent("content_block_delta", map[string]any{
				"type": "content_block_delta", "index": i,
				"delta": map[string]any{"type": "input_json_delta", "partial_json": string(args)},
			})
			writeEvent("content_block_stop", map[string]any{"type": "content_block_stop", "index": i})
		}
	} else {
		writeEvent("content_block_start", map[string]any{
			"type": "content_block_start", "index": 0,
			"content_block": map[string]any{"type": "text", "text": ""},
		})
		writeEvent("content_block_delta", map[string]any{
			"type": "content_block_delta", "index": 0,
			"delta": map[string]any{"type": "text_delta", "text": comp.Content},
		})
		writeEvent("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
	}
	writeEvent("message_delta", map[string]any{
		"type":  "message_delta",
		"delta": map[string]any{"stop_reason": stop},
		"usage": map[string]any{"output_tokens": comp.OutputTokens},
	})
	writeEvent("message_stop", map[string]any{"type": "message_stop"})
}

func writeMockGoogleSSE(w io.Writer, target *Target, comp completion) {
	b, _ := json.Marshal(mockGooglePayload(target.ID, comp))
	_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
}

func (s *Server) complete(comp completion, raw []byte, responseID string, streamed bool) {
	s.recordResponse(comp, raw, "ok", responseID, streamed)
	for _, call := range comp.ToolCalls {
		if s.markMCPCall(call.ID, call.Name) {
			continue
		}
		args := call.Arguments
		if args == "" {
			args = "{}"
		}
		attrs := map[string]any{
			"gen_ai.operation.name":      "execute_tool",
			"gen_ai.tool.name":           call.Name,
			"gen_ai.tool.call.arguments": args,
		}
		if call.ID != "" {
			attrs["gen_ai.tool.call.id"] = call.ID
		}
		s.record(session.Record{Type: session.TypeToolCall, Span: call.ID, Status: "ok", Attrs: attrs})
	}

	s.mu.Lock()
	s.stats.Steps++
	s.stats.InputTokens += comp.InputTokens
	s.stats.OutputTokens += comp.OutputTokens
	s.stats.CostUSD += s.target.CostUSD(comp.InputTokens, comp.OutputTokens)
	stats := s.stats
	s.mu.Unlock()

	s.record(session.Record{Type: session.TypeUsage, Attrs: map[string]any{
		"gen_ai.usage.input_tokens":  comp.InputTokens,
		"gen_ai.usage.output_tokens": comp.OutputTokens,
		"gen_ai.usage.total_tokens":  comp.InputTokens + comp.OutputTokens,
		"eval.usage.input_tokens":    stats.InputTokens,
		"eval.usage.output_tokens":   stats.OutputTokens,
		"eval.usage.cost_usd":        stats.CostUSD,
		"eval.usage.steps":           stats.Steps,
		"gen_ai.response.model":      s.target.ID,
	}})
}

func (s *Server) recordResponse(comp completion, raw []byte, status, responseID string, streamed bool) {
	attrs := map[string]any{
		"eval.model.phase":           "response",
		"gen_ai.operation.name":      "chat",
		"gen_ai.request.model":       s.target.ID,
		"gen_ai.response.model":      s.target.ID,
		"eval.model.stream":          streamed,
		"gen_ai.usage.input_tokens":  comp.InputTokens,
		"gen_ai.usage.output_tokens": comp.OutputTokens,
	}
	if responseID != "" {
		attrs["gen_ai.response.id"] = responseID
	}
	s.recordPayload(session.Record{Type: session.TypeModel, Status: status, Attrs: attrs}, raw)
}

func parseJSONResponse(kind string, raw []byte) completion {
	comp := completion{}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return comp
	}
	switch kind {
	case "anthropic":
		for _, rawBlock := range asSlice(obj["content"]) {
			block := asMap(rawBlock)
			if block == nil {
				continue
			}
			switch asString(block["type"]) {
			case "", "text":
				comp.Content += asString(block["text"])
			case "tool_use":
				args := []byte("{}")
				if block["input"] != nil {
					args, _ = json.Marshal(block["input"])
				}
				comp.ToolCalls = append(comp.ToolCalls, toolCall{
					ID:        asString(block["id"]),
					Name:      asString(block["name"]),
					Arguments: string(args),
				})
			}
		}
		usage := asMap(obj["usage"])
		comp.InputTokens = asInt(usage["input_tokens"])
		comp.OutputTokens = asInt(usage["output_tokens"])
	case "google":
		candidates := asSlice(obj["candidates"])
		if len(candidates) > 0 {
			candidate := asMap(candidates[0])
			content := asMap(candidate["content"])
			for _, rawPart := range asSlice(content["parts"]) {
				part := asMap(rawPart)
				if part == nil {
					continue
				}
				if text := asString(part["text"]); text != "" {
					comp.Content += text
				}
				if fc := asMap(part["functionCall"]); fc != nil {
					args := []byte("{}")
					if fc["args"] != nil {
						args, _ = json.Marshal(fc["args"])
					}
					comp.ToolCalls = append(comp.ToolCalls, toolCall{
						ID:        asString(fc["id"]),
						Name:      asString(fc["name"]),
						Arguments: string(args),
					})
				}
			}
		}
		usage := asMap(obj["usageMetadata"])
		comp.InputTokens = asInt(usage["promptTokenCount"])
		comp.OutputTokens = asInt(usage["candidatesTokenCount"])
	default:
		choices := asSlice(obj["choices"])
		if len(choices) > 0 {
			choice := asMap(choices[0])
			msg := asMap(choice["message"])
			if msg != nil {
				comp.Content = contentString(msg["content"])
				comp.ToolCalls = parseOpenAIToolCalls(msg["tool_calls"])
			}
		}
		usage := asMap(obj["usage"])
		comp.InputTokens = firstInt(usage["prompt_tokens"], usage["input_tokens"])
		comp.OutputTokens = firstInt(usage["completion_tokens"], usage["output_tokens"])
	}
	return comp
}

func parseSSEResponse(kind string, raw []byte) completion {
	comp := completion{}
	openaiCalls := map[int]*toolCall{}
	anthropicCalls := map[int]*toolCall{}
	googleCalls := map[int]*toolCall{}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 1024), 8<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue
		}
		switch kind {
		case "anthropic":
			mergeAnthropicEvent(&comp, event, anthropicCalls)
		case "google":
			mergeGoogleChunk(&comp, event, googleCalls)
		default:
			mergeOpenAIChunk(&comp, event, openaiCalls)
		}
	}
	switch kind {
	case "anthropic":
		comp.ToolCalls = orderedCalls(anthropicCalls)
	case "google":
		comp.ToolCalls = orderedCalls(googleCalls)
	default:
		comp.ToolCalls = orderedCalls(openaiCalls)
	}
	return comp
}

func mergeOpenAIChunk(comp *completion, event map[string]any, calls map[int]*toolCall) {
	choices := asSlice(event["choices"])
	if len(choices) > 0 {
		choice := asMap(choices[0])
		delta := asMap(choice["delta"])
		if delta != nil {
			comp.Content += asString(delta["content"])
			for _, rawCall := range asSlice(delta["tool_calls"]) {
				item := asMap(rawCall)
				if item == nil {
					continue
				}
				idx := asInt(item["index"])
				call := calls[idx]
				if call == nil {
					call = &toolCall{}
					calls[idx] = call
				}
				if id := asString(item["id"]); id != "" {
					call.ID = id
				}
				fn := asMap(item["function"])
				if name := asString(fn["name"]); name != "" {
					call.Name = name
				}
				call.Arguments += asString(fn["arguments"])
			}
		}
	}
	mergeOpenAIUsage(comp, asMap(event["usage"]))
}

func mergeOpenAIUsage(comp *completion, usage map[string]any) {
	if usage == nil {
		return
	}
	setPositive(&comp.InputTokens, firstInt(usage["prompt_tokens"], usage["input_tokens"]))
	setPositive(&comp.OutputTokens, firstInt(usage["completion_tokens"], usage["output_tokens"]))
}

func mergeAnthropicEvent(comp *completion, event map[string]any, calls map[int]*toolCall) {
	switch asString(event["type"]) {
	case "content_block_start":
		block := asMap(event["content_block"])
		if asString(block["type"]) == "tool_use" {
			idx := asInt(event["index"])
			call := &toolCall{ID: asString(block["id"]), Name: asString(block["name"])}
			if arguments := asMap(block["input"]); len(arguments) > 0 {
				b, _ := json.Marshal(arguments)
				call.Arguments = string(b)
			}
			calls[idx] = call
		}
	case "content_block_delta":
		delta := asMap(event["delta"])
		switch asString(delta["type"]) {
		case "text_delta":
			comp.Content += asString(delta["text"])
		case "input_json_delta":
			idx := asInt(event["index"])
			call := calls[idx]
			if call == nil {
				call = &toolCall{}
				calls[idx] = call
			}
			call.Arguments += asString(delta["partial_json"])
		}
	case "message_start":
		msg := asMap(event["message"])
		mergeAnthropicUsage(comp, asMap(msg["usage"]))
	case "message_delta":
		mergeAnthropicUsage(comp, asMap(event["usage"]))
	}
}

func mergeAnthropicUsage(comp *completion, usage map[string]any) {
	if usage == nil {
		return
	}
	setPositive(&comp.InputTokens, asInt(usage["input_tokens"]))
	setPositive(&comp.OutputTokens, asInt(usage["output_tokens"]))
}

func mergeGoogleChunk(comp *completion, event map[string]any, calls map[int]*toolCall) {
	candidates := asSlice(event["candidates"])
	if len(candidates) > 0 {
		candidate := asMap(candidates[0])
		content := asMap(candidate["content"])
		for _, rawPart := range asSlice(content["parts"]) {
			part := asMap(rawPart)
			if part == nil {
				continue
			}
			comp.Content += asString(part["text"])
			if fc := asMap(part["functionCall"]); fc != nil {
				idx := len(calls)
				args := []byte("{}")
				if fc["args"] != nil {
					args, _ = json.Marshal(fc["args"])
				}
				calls[idx] = &toolCall{
					ID:        asString(fc["id"]),
					Name:      asString(fc["name"]),
					Arguments: string(args),
				}
			}
		}
	}
	usage := asMap(event["usageMetadata"])
	if usage != nil {
		setPositive(&comp.InputTokens, asInt(usage["promptTokenCount"]))
		setPositive(&comp.OutputTokens, asInt(usage["candidatesTokenCount"]))
	}
}

func parseOpenAIToolCalls(raw any) []toolCall {
	var calls []toolCall
	for _, rawCall := range asSlice(raw) {
		item := asMap(rawCall)
		if item == nil {
			continue
		}
		fn := asMap(item["function"])
		calls = append(calls, toolCall{
			ID:        asString(item["id"]),
			Name:      asString(fn["name"]),
			Arguments: asString(fn["arguments"]),
		})
	}
	return calls
}

func orderedCalls(calls map[int]*toolCall) []toolCall {
	if len(calls) == 0 {
		return nil
	}
	idxs := make([]int, 0, len(calls))
	for idx := range calls {
		idxs = append(idxs, idx)
	}
	sort.Ints(idxs)
	out := make([]toolCall, 0, len(idxs))
	for _, idx := range idxs {
		if call := calls[idx]; call != nil {
			out = append(out, *call)
		}
	}
	return out
}

func estimateTokens(b []byte) int {
	n := len(b) / 4
	if n < 1 && len(b) > 0 {
		n = 1
	}
	return n
}

func contentString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var b strings.Builder
		for _, raw := range t {
			if item, ok := raw.(map[string]any); ok {
				b.WriteString(asString(item["text"]))
			}
		}
		return b.String()
	default:
		return ""
	}
}

func cleanAttrs(attrs map[string]any) map[string]any {
	for k, v := range attrs {
		switch value := v.(type) {
		case string:
			if value == "" {
				delete(attrs, k)
			}
		case nil:
			delete(attrs, k)
		}
	}
	return attrs
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return nil
}

func asSlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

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
	default:
		return 0
	}
}

func firstInt(values ...any) int {
	for _, v := range values {
		if n := asInt(v); n != 0 {
			return n
		}
	}
	return 0
}

func setPositive(dst *int, v int) {
	if v > 0 {
		*dst = v
	}
}
