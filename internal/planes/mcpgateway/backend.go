package mcpgateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/agore-dev/agore-eval/internal/procgroup"
)

// backend moves one JSON-RPC round trip to the real MCP server.
type backend interface {
	RoundTrip(ctx context.Context, body []byte, reqs []rpcRequest, batch bool) ([]byte, string, error)
	Close() error
}

// --- stdio backend ---

type stdioBackend struct {
	name string

	cmd    *exec.Cmd
	stdin  io.WriteCloser
	cancel context.CancelFunc

	writeMu sync.Mutex
	pendMu  sync.Mutex
	pending map[string]chan rpcResponse
	// roundMu serializes round trips. A run-scoped stdio process is shared by
	// concurrent sessions whose JSON-RPC ids may collide; one in-flight request
	// at a time keeps response routing unambiguous.
	roundMu sync.Mutex

	stderrMu sync.Mutex
	stderr   bytes.Buffer

	done    chan struct{}
	waitErr error
	once    sync.Once
}

func startStdioBackend(cfg Config) (*stdioBackend, error) {
	command, env, err := renderMCP(cfg)
	if err != nil {
		return nil, fmt.Errorf("mcpgateway: %s: %w", cfg.Name, err)
	}
	if len(command) == 0 {
		return nil, fmt.Errorf("mcpgateway: %s: command is empty after rendering", cfg.Name)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Dir = cfg.Workspace
	cmd.Env = mergeEnv(os.Environ(), env)
	procgroup.Configure(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("mcpgateway: %s: stdin: %w", cfg.Name, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("mcpgateway: %s: stdout: %w", cfg.Name, err)
	}
	b := &stdioBackend{
		name:    cfg.Name,
		cmd:     cmd,
		stdin:   stdin,
		cancel:  cancel,
		pending: map[string]chan rpcResponse{},
		done:    make(chan struct{}),
	}
	cmd.Stderr = &lockedWriter{mu: &b.stderrMu, w: &b.stderr}
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("mcpgateway: %s: start %q: %w", cfg.Name, command[0], err)
	}
	go b.readLoop(stdout)
	go b.wait()
	return b, nil
}

func (b *stdioBackend) wait() {
	b.waitErr = b.cmd.Wait()
	close(b.done)
}

func (b *stdioBackend) readLoop(stdout io.Reader) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64<<10), 16<<20)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var resp rpcResponse
		if err := json.Unmarshal(line, &resp); err != nil {
			continue
		}
		key := idKey(resp.ID)
		if key == "" {
			continue
		}
		b.pendMu.Lock()
		ch := b.pending[key]
		b.pendMu.Unlock()
		if ch != nil {
			select {
			case ch <- resp:
			default:
			}
		}
	}
}

func (b *stdioBackend) RoundTrip(ctx context.Context, body []byte, reqs []rpcRequest, batch bool) ([]byte, string, error) {
	b.roundMu.Lock()
	defer b.roundMu.Unlock()
	responses := make([]rpcResponse, 0, len(reqs))
	for _, req := range reqs {
		raw, err := json.Marshal(req)
		if err != nil {
			return nil, "", err
		}
		key := idKey(req.ID)
		var ch chan rpcResponse
		if key != "" {
			ch = make(chan rpcResponse, 1)
			b.pendMu.Lock()
			b.pending[key] = ch
			b.pendMu.Unlock()
		}
		if err := b.write(raw); err != nil {
			if key != "" {
				b.removePending(key)
			}
			return nil, "", err
		}
		if key == "" {
			continue
		}
		select {
		case resp := <-ch:
			responses = append(responses, resp)
		case <-b.done:
			b.removePending(key)
			return nil, "", fmt.Errorf("mcp server %q exited: %v%s", b.name, b.waitErr, b.stderrTail())
		case <-ctx.Done():
			b.removePending(key)
			return nil, "", ctx.Err()
		}
		b.removePending(key)
	}
	if len(responses) == 0 {
		return nil, "application/json", nil
	}
	if !batch && len(responses) == 1 {
		out, err := json.Marshal(responses[0])
		return out, "application/json", err
	}
	out, err := json.Marshal(responses)
	return out, "application/json", err
}

func (b *stdioBackend) write(raw []byte) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	if _, err := b.stdin.Write(append(raw, '\n')); err != nil {
		return fmt.Errorf("mcpgateway: %s: write stdin: %w", b.name, err)
	}
	return nil
}

func (b *stdioBackend) removePending(key string) {
	b.pendMu.Lock()
	delete(b.pending, key)
	b.pendMu.Unlock()
}

func (b *stdioBackend) stderrTail() string {
	b.stderrMu.Lock()
	defer b.stderrMu.Unlock()
	s := strings.TrimSpace(b.stderr.String())
	if len(s) > 2000 {
		s = s[len(s)-2000:]
	}
	if s == "" {
		return ""
	}
	return ": " + s
}

func (b *stdioBackend) Close() error {
	var err error
	b.once.Do(func() {
		_ = b.stdin.Close()
		select {
		case <-b.done:
		case <-time.After(2 * time.Second):
			_ = procgroup.Kill(b.cmd)
			select {
			case <-b.done:
			case <-time.After(2 * time.Second):
			}
		}
		b.cancel()
	})
	return err
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// --- HTTP backend ---

type httpBackend struct {
	url     string
	headers map[string]string
	client  *http.Client

	mu        sync.Mutex
	sessionID string
}

func startHTTPBackend(cfg Config) (*httpBackend, error) {
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Minute}
	}
	return &httpBackend{
		url:     strings.TrimSpace(cfg.URL),
		headers: cfg.Headers,
		client:  client,
	}, nil
}

func (b *httpBackend) RoundTrip(ctx context.Context, body []byte, reqs []rpcRequest, batch bool) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.url, bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range b.headers {
		req.Header.Set(k, v)
	}
	b.mu.Lock()
	sessionID := b.sessionID
	b.mu.Unlock()
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		b.mu.Lock()
		b.sessionID = sid
		b.mu.Unlock()
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("upstream status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		raw = ssePayload(raw)
	}
	return raw, "application/json", nil
}

func (b *httpBackend) Close() error { return nil }

// ssePayload returns the JSON-RPC payloads carried by data: lines. A single
// response is returned as-is; several are combined into a JSON array.
func ssePayload(raw []byte) []byte {
	var events [][]byte
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 64<<10), maxBodyBytes)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		events = append(events, []byte(data))
	}
	switch len(events) {
	case 0:
		return nil
	case 1:
		return events[0]
	default:
		joined := append([]byte("["), bytes.Join(events, []byte(","))...)
		return append(joined, ']')
	}
}

// --- templating ---

type mcpTemplateData struct {
	Workspace string
	Env       map[string]string
}

// renderMCP renders {{ .Workspace }} and {{ .Env.XXX }} in the command and in
// the environment values using the process environment plus Config.Env.
func renderMCP(cfg Config) ([]string, map[string]string, error) {
	data := mcpTemplateData{Workspace: cfg.Workspace, Env: environment()}
	for k, v := range cfg.Env {
		data.Env[k] = v
	}
	renderedEnv := make(map[string]string, len(cfg.Env))
	for k, v := range cfg.Env {
		out, err := renderText(v, data)
		if err != nil {
			return nil, nil, fmt.Errorf("render env %s: %w", k, err)
		}
		renderedEnv[k] = out
	}
	command := make([]string, 0, len(cfg.Command))
	for _, arg := range cfg.Command {
		out, err := renderText(arg, data)
		if err != nil {
			return nil, nil, fmt.Errorf("render command: %w", err)
		}
		command = append(command, out)
	}
	return command, renderedEnv, nil
}

func renderText(text string, data mcpTemplateData) (string, error) {
	if !strings.Contains(text, "{{") {
		return text, nil
	}
	t, err := template.New("value").Option("missingkey=error").Parse(text)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, data); err != nil {
		return "", err
	}
	return b.String(), nil
}
