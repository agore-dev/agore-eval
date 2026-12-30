package llmproxy

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/procgroup"
	"github.com/agore-dev/agore-eval/internal/redact"
	"github.com/agore-dev/agore-eval/internal/session"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const defaultProtocol = "openai"

var maxBodyBytes = 16 << 20

type Target struct {
	Protocol, ID, BaseURL, APIKey string
	Headers                       map[string]string
	CostInput, CostOutput         float64
	Temperature                   *float64
	MaxTokens                     int
	OutputLimit                   int
	Timeout                       time.Duration
	Mock                          []llm.MockStep
	Extra                         map[string]any
}

func (t *Target) CostUSD(in, out int) float64 {
	if t == nil {
		return 0
	}
	return (float64(in)*t.CostInput + float64(out)*t.CostOutput) / 1_000_000
}

type Config struct {
	Target                  *Target
	Session                 *session.Session
	Record                  func(session.Record)
	SessionID               string
	Turn                    func() int
	MaxSteps                int
	MaxUSD                  float64
	SkillContent, SkillName string
	MCPTools                []string
	OnLimitExceeded         func()
	Client                  *http.Client
	Retry                   llm.RetryPolicy
	Gate                    *llm.Gate
}
type Stats struct {
	Steps, InputTokens, OutputTokens int
	CostUSD                          float64
}
type Server struct {
	cfg                                 Config
	target                              Target
	srv                                 *http.Server
	ln                                  net.Listener
	client                              *http.Client
	prefix                              string
	token                               string
	mu                                  sync.Mutex
	stats                               Stats
	limiter                             llm.Limiter
	mock                                *llm.Mock
	skillSeen                           bool
	mcpTools, mcpCalls, seenToolResults map[string]bool
	limitReason                         string
	limitOnce, closeOnce                sync.Once
	retry                               llm.RetryPolicy
}

func Start(cfg Config) (*Server, error) {
	if cfg.Target == nil {
		return nil, errors.New("llmproxy: target is required")
	}
	proto := llm.NormalizeProtocol(cfg.Target.Protocol)
	if proto == "" {
		proto = defaultProtocol
	}
	switch proto {
	case "openai", "anthropic", "google", "mock":
	default:
		return nil, fmt.Errorf("llmproxy: unsupported target protocol %q", cfg.Target.Protocol)
	}
	target := *cfg.Target
	target.Protocol = proto
	if target.APIKey != "" {
		redact.RegisterSecret(target.APIKey)
	}
	token, err := randomToken()
	if err != nil {
		return nil, fmt.Errorf("llmproxy: token: %w", err)
	}
	redact.RegisterSecret(token)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("llmproxy: listen: %w", err)
	}
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	if target.Timeout > 0 {
		cloned := *client
		cloned.Timeout = target.Timeout
		client = &cloned
	}
	s := &Server{cfg: cfg, target: target, ln: ln, client: client, token: token,
		mcpTools: map[string]bool{}, mcpCalls: map[string]bool{}, seenToolResults: map[string]bool{},
		limiter: llm.Limiter{MaxSteps: cfg.MaxSteps, MaxUSD: cfg.MaxUSD}, retry: cfg.Retry.Normalize()}
	if proto == "mock" {
		s.mock = llm.NewMock(target.ID, append([]llm.MockStep(nil), target.Mock...))
	}
	for _, n := range cfg.MCPTools {
		s.mcpTools[n] = true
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
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Token returns the per-server random proxy credential required on every
// client request.
func (s *Server) Token() string { return s.token }

func (s *Server) authorized(r *http.Request) bool {
	if s.token == "" {
		return false
	}
	var candidates []string
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); auth != "" {
		if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
			candidates = append(candidates, strings.TrimSpace(auth[7:]))
		}
	}
	for _, h := range []string{"x-api-key", "x-goog-api-key"} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			candidates = append(candidates, v)
		}
	}
	if v := strings.TrimSpace(r.URL.Query().Get("key")); v != "" {
		candidates = append(candidates, v)
	}
	ok := 0
	for _, c := range candidates {
		if len(c) == len(s.token) && subtle.ConstantTimeCompare([]byte(c), []byte(s.token)) == 1 {
			ok = 1
		}
	}
	return ok == 1
}
func (s *Server) BaseURL() string      { return "http://" + s.ln.Addr().String() + s.prefix }
func (s *Server) OpenAIURL() string    { return s.BaseURL() + "/v1" }
func (s *Server) AnthropicURL() string { return s.BaseURL() }
func (s *Server) GoogleURL() string    { return s.BaseURL() }
func (s *Server) Stats() Stats         { s.mu.Lock(); defer s.mu.Unlock(); return s.stats }
func (s *Server) LimitReason() string  { s.mu.Lock(); defer s.mu.Unlock(); return s.limitReason }
func (s *Server) Close() error {
	var err error
	s.closeOnce.Do(func() { err = s.srv.Close() })
	return err
}
func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "llmproxy: method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.authorized(r) {
		http.Error(w, "llmproxy: unauthorized", http.StatusUnauthorized)
		return
	}
	path, ok := s.stripPrefix(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	kind := s.target.Protocol
	if kind == "mock" {
		kind = detectProtocol(path)
		if kind == "" {
			kind = defaultProtocol
		}
	} else if detected := detectProtocol(path); detected != "" && detected != kind {
		http.Error(w, "llmproxy: protocol mismatch", http.StatusBadRequest)
		return
	}
	if reason := s.checkLimits(); reason != "" {
		writeLimit(w, reason)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, int64(maxBodyBytes)+1))
	if err != nil {
		http.Error(w, "llmproxy: read request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if len(body) > maxBodyBytes {
		http.Error(w, "llmproxy: request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	req := map[string]any{}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, "llmproxy: decode request: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	s.inspectRequest(kind, req, body)
	streaming := wantsStream(kind, path, req)
	s.rewriteRequest(kind, req)
	outgoing, err := json.Marshal(req)
	if err != nil {
		http.Error(w, "llmproxy: encode request: "+err.Error(), http.StatusBadRequest)
		return
	}
	upstream := upstreamURL(kind, &s.target, r.URL, path)
	s.recordPayload(session.Record{Type: session.TypeModel, Attrs: map[string]any{"eval.model.phase": "request", "gen_ai.operation.name": "chat",
		"gen_ai.request.model": s.target.ID, "gen_ai.provider.name": llm.NormalizeProtocol(s.target.Protocol), "http.request.method": "POST", "url.full": redact.SanitizeURL(upstream)}}, outgoing)
	if s.target.Protocol == "mock" {
		s.respondMock(w, kind, streaming)
		return
	}
	s.forward(w, r, kind, streaming, path, outgoing)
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
	}
	return ""
}
func wantsStream(kind, path string, req map[string]any) bool {
	if kind == "google" && strings.Contains(strings.ToLower(path), ":streamgeneratecontent") {
		return true
	}
	v, _ := req["stream"].(bool)
	return v
}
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
	if err := s.limiter.Check(); err != nil {
		return err.Error()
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
	s.record(session.Record{Type: session.TypeError, Status: "error", Attrs: map[string]any{"eval.error.kind": "limit_exceeded", "eval.error.message": reason}})
	s.limitOnce.Do(func() {
		if s.cfg.OnLimitExceeded != nil {
			s.cfg.OnLimitExceeded()
		}
	})
}
func writeLimit(w http.ResponseWriter, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"type": "agore_eval_limit_exceeded", "message": reason}})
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
func (s *Server) markToolResultSeen(id, name string) bool {
	key := id
	if key == "" {
		key = "name:" + name
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seenToolResults[key] {
		return true
	}
	s.seenToolResults[key] = true
	return false
}
func (s *Server) inspectRequest(kind string, req map[string]any, raw []byte) {
	msgs := asSlice(req["messages"])
	if kind == "google" {
		msgs = asSlice(req["contents"])
	}
	for _, rawMsg := range msgs {
		msg := asMap(rawMsg)
		if msg == nil {
			continue
		}
		if kind == "openai" && asString(msg["role"]) == "tool" {
			id, name := asString(msg["tool_call_id"]), asString(msg["name"])
			if !s.suppressMCPResult(id, name) && !s.markToolResultSeen(id, name) {
				s.record(session.Record{Type: session.TypeToolResult, Span: id, Status: "ok", Attrs: cleanAttrs(map[string]any{"gen_ai.operation.name": "execute_tool", "gen_ai.tool.call.result": msg["content"], "gen_ai.tool.call.id": id, "gen_ai.tool.name": name})})
			}
		}
		for _, rb := range asSlice(msg["content"]) {
			b := asMap(rb)
			if b != nil && asString(b["type"]) == "tool_result" {
				id := asString(b["tool_use_id"])
				if !s.suppressMCPResult(id, "") && !s.markToolResultSeen(id, "") {
					s.record(session.Record{Type: session.TypeToolResult, Span: id, Status: "ok", Attrs: cleanAttrs(map[string]any{"gen_ai.operation.name": "execute_tool", "gen_ai.tool.call.id": id, "gen_ai.tool.call.result": b["content"]})})
				}
			}
		}
		for _, rp := range asSlice(msg["parts"]) {
			p := asMap(rp)
			if p == nil {
				continue
			}
			if fr := asMap(p["functionResponse"]); fr != nil {
				id, name := asString(fr["id"]), asString(fr["name"])
				if !s.suppressMCPResult(id, name) && !s.markToolResultSeen(id, name) {
					s.record(session.Record{Type: session.TypeToolResult, Span: id, Status: "ok", Attrs: cleanAttrs(map[string]any{"gen_ai.operation.name": "execute_tool", "gen_ai.tool.call.id": id, "gen_ai.tool.name": name, "gen_ai.tool.call.result": fr["response"]})})
				}
			}
		}
	}
	s.detectSkill(raw)
}
func (s *Server) detectSkill(raw []byte) {
	if s.cfg.SkillContent == "" {
		return
	}
	s.mu.Lock()
	seen := s.skillSeen
	s.mu.Unlock()
	if seen || !strings.Contains(llm.RequestText(raw), s.cfg.SkillContent) {
		return
	}
	s.mu.Lock()
	if s.skillSeen {
		s.mu.Unlock()
		return
	}
	s.skillSeen = true
	s.mu.Unlock()
	attrs := map[string]any{"gen_ai.operation.name": "execute_tool", "gen_ai.tool.name": "load_skill"}
	if s.cfg.SkillName != "" {
		attrs["gen_ai.skill.name"] = s.cfg.SkillName
	}
	s.record(session.Record{Type: session.TypeToolCall, Status: "ok", Attrs: attrs})
}
func (s *Server) rewriteRequest(kind string, req map[string]any) {
	for k, v := range s.target.Extra {
		switch k {
		case "model", "messages", "contents":
			continue
		}
		req[k] = v
	}
	switch kind {
	case "openai", "anthropic":
		if s.target.ID != "" {
			req["model"] = s.target.ID
		}
		if s.target.Temperature != nil {
			if _, ok := req["temperature"]; !ok {
				req["temperature"] = *s.target.Temperature
			}
		}
		if s.target.MaxTokens > 0 {
			if _, ok := req["max_tokens"]; !ok {
				req["max_tokens"] = s.target.MaxTokens
			}
		} else if kind == "anthropic" {
			if existing, ok := req["max_tokens"]; !ok || existing == nil || existing == float64(0) {
				fallback := 4096
				if s.target.OutputLimit > 0 && s.target.OutputLimit < fallback {
					fallback = s.target.OutputLimit
				}
				req["max_tokens"] = fallback
			}
		}
	case "google":
		delete(req, "model")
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
		full = llm.AnthropicURL(base)
	case "google":
		full = googleURL(base, target.ID, path)
	default:
		full = llm.ChatURL(base)
	}
	if reqURL != nil && reqURL.RawQuery != "" {
		full += "?" + reqURL.RawQuery
	}
	return full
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
	if strings.HasSuffix(base, "/v1beta") || strings.HasSuffix(base, "/v1") {
		return base + "/models/" + model + suffix
	}
	return base + "/v1beta/models/" + model + suffix
}
func (s *Server) forward(w http.ResponseWriter, r *http.Request, kind string, streaming bool, path string, body []byte) {
	if s.cfg.Gate != nil {
		release, err := s.cfg.Gate.Acquire(r.Context())
		if err != nil {
			http.Error(w, "llmproxy: canceled: "+err.Error(), http.StatusRequestTimeout)
			return
		}
		defer release()
	}
	upstream := upstreamURL(kind, &s.target, r.URL, path)
	policy := s.retry.Normalize()
	var resp *http.Response
	for attempt := 0; ; attempt++ {
		hr, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstream, bytes.NewReader(body))
		if err != nil {
			http.Error(w, "llmproxy: upstream request: "+err.Error(), http.StatusBadGateway)
			return
		}
		s.applyHeaders(hr, r.Header, kind, streaming)
		resp, err = s.client.Do(hr)
		if err != nil {
			if r.Context().Err() != nil {
				s.record(session.Record{Type: session.TypeError, Status: "error", Attrs: map[string]any{"eval.error.kind": "upstream_request", "eval.error.message": r.Context().Err().Error()}})
				return
			}
			if attempt < policy.MaxRetries {
				if err := llm.SleepContext(r.Context(), llm.RetryDelay(policy, attempt, nil, time.Now())); err != nil {
					s.record(session.Record{Type: session.TypeError, Status: "error", Attrs: map[string]any{"eval.error.kind": "upstream_request", "eval.error.message": err.Error()}})
					return
				}
				continue
			}
			s.record(session.Record{Type: session.TypeError, Status: "error", Attrs: map[string]any{"eval.error.kind": "upstream_request", "eval.error.message": err.Error()}})
			http.Error(w, "llmproxy: upstream: "+err.Error(), http.StatusBadGateway)
			return
		}
		if llm.RetryableStatus(resp.StatusCode) && attempt < policy.MaxRetries {
			hdr := resp.Header.Clone()
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
			_ = resp.Body.Close()
			delay := llm.RetryDelay(policy, attempt, hdr, time.Now())
			if resp.StatusCode == http.StatusTooManyRequests && s.cfg.Gate != nil {
				s.cfg.Gate.Cooldown(delay)
			}
			if err := llm.SleepContext(r.Context(), delay); err != nil {
				s.record(session.Record{Type: session.TypeError, Status: "error", Attrs: map[string]any{"eval.error.kind": "upstream_request", "eval.error.message": err.Error()}})
				return
			}
			continue
		}
		break
	}
	defer resp.Body.Close()
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		s.streamResponse(w, resp, kind)
		return
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, int64(maxBodyBytes)))
	copyResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(raw)
	if readErr != nil {
		s.record(session.Record{Type: session.TypeError, Status: "error", Attrs: map[string]any{"eval.error.kind": "upstream_read", "eval.error.message": readErr.Error()}})
		return
	}
	parsed := llm.ParseResponse(kind, raw)
	if resp.StatusCode >= 300 {
		s.recordResponse(parsed, raw, "error", resp.Header.Get("x-request-id"), false)
		return
	}
	s.complete(parsed, raw, resp.Header.Get("x-request-id"), false)
}
func (s *Server) streamResponse(w http.ResponseWriter, resp *http.Response, kind string) {
	copyResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	flusher, _ := w.(http.Flusher)
	captured := procgroup.NewBuffer(maxBodyBytes)
	chunk := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(chunk)
		if n > 0 {
			_, _ = captured.Write(chunk[:n])
			_, _ = w.Write(chunk[:n])
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				s.record(session.Record{Type: session.TypeError, Status: "error", Attrs: map[string]any{"eval.error.kind": "upstream_read", "eval.error.message": err.Error()}})
			}
			break
		}
	}
	raw := []byte(captured.String())
	parsed := llm.ParseSSE(kind, raw)
	if resp.StatusCode >= 300 {
		s.recordResponse(parsed, raw, "error", resp.Header.Get("x-request-id"), true)
		return
	}
	s.complete(parsed, raw, resp.Header.Get("x-request-id"), true)
}
func (s *Server) applyHeaders(dst *http.Request, in http.Header, kind string, streaming bool) {
	for k, vals := range in {
		switch strings.ToLower(k) {
		case "accept", "user-agent", "anthropic-version", "anthropic-beta", "openai-beta",
			"openai-organization", "openai-project", "x-goog-api-client":
		default:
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
		case "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade", "Content-Length":
			continue
		}
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
}
func (s *Server) respondMock(w http.ResponseWriter, kind string, streaming bool) {
	resp := s.mock.Next()
	if resp.Model == "" {
		resp.Model = s.target.ID
	}
	if streaming {
		raw := llm.EncodeMockSSE(kind, s.target.ID, resp)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(raw)
		s.complete(resp, raw, resp.ResponseID, true)
		return
	}
	raw := llm.EncodeMockResponse(kind, s.target.ID, resp)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
	s.complete(resp, raw, resp.ResponseID, false)
}
func (s *Server) complete(resp llm.Response, raw []byte, responseID string, streamed bool) {
	s.recordResponse(resp, raw, "ok", responseID, streamed)
	lastTool := ""
	for _, call := range resp.ToolCalls {
		if call.Name != "" {
			lastTool = call.Name
		}
		if s.markMCPCall(call.ID, call.Name) {
			continue
		}
		args := call.RawArguments
		if args == "" {
			if b, err := json.Marshal(call.Arguments); err == nil {
				args = string(b)
			}
		}
		if args == "" {
			args = "{}"
		}
		attrs := map[string]any{"gen_ai.operation.name": "execute_tool", "gen_ai.tool.name": call.Name, "gen_ai.tool.call.arguments": args}
		if call.ID != "" {
			attrs["gen_ai.tool.call.id"] = call.ID
		}
		s.record(session.Record{Type: session.TypeToolCall, Span: call.ID, Status: "ok", Attrs: attrs})
	}
	s.mu.Lock()
	s.stats.Steps++
	s.stats.InputTokens += resp.Usage.InputTokens
	s.stats.OutputTokens += resp.Usage.OutputTokens
	cost := s.target.CostUSD(resp.Usage.InputTokens, resp.Usage.OutputTokens)
	s.stats.CostUSD += cost
	s.limiter.Add(resp.Usage.InputTokens, resp.Usage.OutputTokens, cost)
	s.limiter.SetLastTool(lastTool)
	stats := s.stats
	s.mu.Unlock()
	s.record(session.Record{Type: session.TypeUsage, Attrs: map[string]any{"gen_ai.usage.input_tokens": resp.Usage.InputTokens, "gen_ai.usage.output_tokens": resp.Usage.OutputTokens,
		"gen_ai.usage.total_tokens": resp.Usage.InputTokens + resp.Usage.OutputTokens, "eval.usage.input_tokens": stats.InputTokens, "eval.usage.output_tokens": stats.OutputTokens,
		"eval.usage.cost_usd": stats.CostUSD, "eval.usage.steps": stats.Steps, "gen_ai.response.model": s.target.ID}})
}
func (s *Server) recordResponse(resp llm.Response, raw []byte, status, responseID string, streamed bool) {
	attrs := map[string]any{"eval.model.phase": "response", "gen_ai.operation.name": "chat", "gen_ai.request.model": s.target.ID, "gen_ai.response.model": s.target.ID,
		"eval.model.stream": streamed, "gen_ai.usage.input_tokens": resp.Usage.InputTokens, "gen_ai.usage.output_tokens": resp.Usage.OutputTokens}
	if responseID != "" {
		attrs["gen_ai.response.id"] = responseID
	}
	if resp.Reasoning != "" {
		attrs["eval.model.reasoning_chars"] = len(resp.Reasoning)
	}
	s.recordPayload(session.Record{Type: session.TypeModel, Status: status, Attrs: attrs}, raw)
	if resp.Reasoning != "" {
		s.recordPayload(session.Record{Type: session.TypeModel, Status: status, Attrs: map[string]any{"eval.model.phase": "reasoning",
			"gen_ai.operation.name": "chat", "gen_ai.request.model": s.target.ID, "eval.model.reasoning_chars": len(resp.Reasoning)}}, []byte(resp.Reasoning))
	}
}
func cleanAttrs(a map[string]any) map[string]any {
	for k, v := range a {
		if v == nil {
			delete(a, k)
			continue
		}
		if s, ok := v.(string); ok && s == "" {
			delete(a, k)
		}
	}
	return a
}
func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func asSlice(v any) []any        { s, _ := v.([]any); return s }
func asString(v any) string      { s, _ := v.(string); return s }
