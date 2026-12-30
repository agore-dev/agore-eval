package mcpgateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/procgroup"
	"github.com/agore-dev/agore-eval/internal/util"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type backend interface {
	RoundTrip(ctx context.Context, body []byte, reqs []rpcRequest, batch bool) ([]byte, string, error)
	Close() error
}
type stdioBackend struct {
	name                      string
	cmd                       *exec.Cmd
	stdin                     io.WriteCloser
	cancel                    context.CancelFunc
	writeMu, stderrMu, pendMu sync.Mutex
	pending                   map[string]chan rpcResponse
	stderr                    *procgroup.Buffer
	cleanup                   func()
	done                      chan struct{}
	waitErr                   error
	once                      sync.Once
}

func startStdioBackend(cfg Config) (*stdioBackend, error) {
	command, env, err := renderMCP(cfg)
	if err != nil { return nil, fmt.Errorf("mcpgateway: %s: %w", cfg.Name, err) }
	if len(command) == 0 { return nil, fmt.Errorf("mcpgateway: %s: command is empty after rendering", cfg.Name) }
	home, tmp, cleanup, err := util.NewIsolatedTemp("agore-eval-mcp-")
	if err != nil { return nil, fmt.Errorf("mcpgateway: %s: %w", cfg.Name, err) }
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Dir = cfg.Workspace
	cmd.Env = config.MergeEnv(util.BaseEnv(home, tmp), env)
	procgroup.Configure(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		cleanup()
		return nil, fmt.Errorf("mcpgateway: %s: stdin: %w", cfg.Name, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		cleanup()
		return nil, fmt.Errorf("mcpgateway: %s: stdout: %w", cfg.Name, err)
	}
	b := &stdioBackend{name: cfg.Name, cmd: cmd, stdin: stdin, cancel: cancel, pending: map[string]chan rpcResponse{},
		stderr: procgroup.NewBuffer(64 << 10), cleanup: cleanup, done: make(chan struct{})}
	cmd.Stderr = lockedWriter{&b.stderrMu, b.stderr}
	if err := cmd.Start(); err != nil {
		cancel()
		cleanup()
		return nil, fmt.Errorf("mcpgateway: %s: start %q: %w", cfg.Name, command[0], err)
	}
	go b.readLoop(stdout)
	go func() { b.waitErr = b.cmd.Wait(); procgroup.Cleanup(b.cmd); close(b.done) }()
	return b, nil
}
func (b *stdioBackend) readLoop(stdout io.Reader) {
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 { continue }
		var resp rpcResponse
		if json.Unmarshal(line, &resp) != nil { continue }
		key := idKey(resp.ID)
		if key == "" { continue }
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
	var responses []rpcResponse
	for _, req := range reqs {
		raw, err := json.Marshal(req)
		if err != nil { return nil, "", err }
		key := idKey(req.ID)
		var ch chan rpcResponse
		if key != "" {
			ch = make(chan rpcResponse, 1)
			b.pendMu.Lock()
			b.pending[key] = ch
			b.pendMu.Unlock()
		}
		if err := b.write(raw); err != nil {
			if key != "" { b.removePending(key) }
			return nil, "", err
		}
		if key == "" { continue }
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
	if len(responses) == 0 { return nil, "application/json", nil }
	var out []byte
	var err error
	if !batch && len(responses) == 1 {
		out, err = json.Marshal(responses[0])
	} else { out, err = json.Marshal(responses) }
	return out, "application/json", err
}
func (b *stdioBackend) write(raw []byte) error {
	b.writeMu.Lock()
	defer b.writeMu.Unlock()
	if _, err := b.stdin.Write(append(raw, '\n')); err != nil { return fmt.Errorf("mcpgateway: %s: write stdin: %w", b.name, err) }
	return nil
}
func (b *stdioBackend) removePending(k string) {
	b.pendMu.Lock()
	delete(b.pending, k)
	b.pendMu.Unlock()
}
func (b *stdioBackend) stderrTail() string {
	b.stderrMu.Lock()
	defer b.stderrMu.Unlock()
	s := strings.TrimSpace(b.stderr.String())
	if len(s) > 2000 { s = s[len(s)-2000:] }
	if s == "" { return "" }
	return ": " + s
}
func (b *stdioBackend) Close() error {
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
		if b.cleanup != nil { b.cleanup() }
	})
	return nil
}

type lockedWriter struct {
	mu *sync.Mutex
	w  io.Writer
}

func (l lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

type httpBackend struct {
	url       string
	headers   map[string]string
	client    *http.Client
	mu        sync.Mutex
	sessionID string
}

func startHTTPBackend(cfg Config) (*httpBackend, error) {
	client := cfg.Client
	if client == nil { client = &http.Client{Timeout: 10 * time.Minute} }
	return &httpBackend{url: strings.TrimSpace(cfg.URL), headers: cfg.Headers, client: client}, nil
}
func (b *httpBackend) RoundTrip(ctx context.Context, body []byte, reqs []rpcRequest, batch bool) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.url, bytes.NewReader(body))
	if err != nil { return nil, "", err }
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range b.headers { req.Header.Set(k, v) }
	b.mu.Lock()
	sid := b.sessionID
	b.mu.Unlock()
	if sid != "" { req.Header.Set("Mcp-Session-Id", sid) }
	resp, err := b.client.Do(req)
	if err != nil { return nil, "", err }
	defer resp.Body.Close()
	if ns := resp.Header.Get("Mcp-Session-Id"); ns != "" {
		b.mu.Lock()
		b.sessionID = ns
		b.mu.Unlock()
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil { return nil, "", err }
	if resp.StatusCode >= 300 { return nil, "", fmt.Errorf("upstream status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw))) }
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") { raw = ssePayload(raw) }
	return raw, "application/json", nil
}
func (b *httpBackend) Close() error { return nil }
func ssePayload(raw []byte) []byte {
	var events [][]byte
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 64<<10), maxBodyBytes)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") { continue }
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" { continue }
		events = append(events, []byte(data))
	}
	switch len(events) {
	case 0:
		return nil
	case 1:
		return events[0]
	}
	return append(append([]byte("["), bytes.Join(events, []byte(","))...), ']')
}

type mcpTemplateData struct {
	Workspace string
	Env       map[string]string
}

func renderMCP(cfg Config) ([]string, map[string]string, error) {
	data := mcpTemplateData{Workspace: cfg.Workspace, Env: map[string]string{}}
	for _, k := range []string{"PATH", "LANG", "LC_ALL"} {
		if v, ok := os.LookupEnv(k); ok { data.Env[k] = v }
	}
	for k, v := range cfg.Env { data.Env[k] = v }
	outEnv := make(map[string]string, len(cfg.Env))
	for k, v := range cfg.Env {
		out, err := config.Render(v, data)
		if err != nil { return nil, nil, fmt.Errorf("render env %s: %w", k, err) }
		outEnv[k] = out
	}
	command := make([]string, 0, len(cfg.Command))
	for _, a := range cfg.Command {
		out, err := config.Render(a, data)
		if err != nil { return nil, nil, fmt.Errorf("render command: %w", err) }
		command = append(command, out)
	}
	return command, outEnv, nil
}
