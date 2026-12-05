package drivers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/coder/acp-go-sdk"
)

// ACP drives an Agent Client Protocol agent over stdio. It keeps one ACP
// session for all turns of a case, so the agent retains conversation state.
type ACP struct{}

func (ACP) Name() string { return "acp" }

func (ACP) Run(ctx context.Context, rc *Context) (*core.Outcome, error) {
	if rc.ProtocolReplay {
		return ACP{}.RunReplay(ctx, rc)
	}
	if len(rc.Command) == 0 {
		return nil, fmt.Errorf("acp driver requires a command")
	}
	timeout := rc.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, rc.Command[0], rc.Command[1:]...)
	configureProcessGroup(cmd)
	cmd.Cancel = func() error { return killProcessGroup(cmd) }
	cmd.Dir = rc.Workspace
	cmd.Env = MergeEnv(os.Environ(), rc.Env)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr := newCapBuffer(8 << 20)
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer func() {
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = killProcessGroup(cmd)
		}
		_ = cmd.Wait()
	}()

	start := time.Now()
	client := newACPClient(rc)
	rc.Turn = client.currentTurn
	var stdinWriter io.Writer = stdin
	var stdoutReader io.Reader = stdout
	if rc.Session != nil {
		stdinWriter = recordingWriter{w: stdin, direction: "client_to_agent", rc: rc}
		stdoutReader = recordingReader{r: stdout, direction: "agent_to_client", rc: rc}
	}
	conn := acp.NewClientSideConnection(client, stdinWriter, stdoutReader)
	initResp, err := conn.Initialize(ctx, acp.InitializeRequest{
		ProtocolVersion: acp.ProtocolVersionNumber,
		ClientCapabilities: acp.ClientCapabilities{
			Fs: acp.FileSystemCapabilities{ReadTextFile: true, WriteTextFile: true},
		},
		ClientInfo: &acp.Implementation{Name: "agore-eval", Version: "dev"},
	})
	if err != nil {
		return nil, fmt.Errorf("acp initialize: %w", err)
	}
	if rc.AuthMethod != "" {
		if _, err := conn.Authenticate(ctx, acp.AuthenticateRequest{MethodId: acp.AuthMethodId(rc.AuthMethod)}); err != nil {
			return nil, fmt.Errorf("acp authenticate: %w", err)
		}
	}
	cwd := rc.AgentCwd
	if cwd == "" {
		cwd = rc.Workspace
	}
	var sessionID acp.SessionId
	if rc.SessionID != "" {
		if !initResp.AgentCapabilities.LoadSession {
			return nil, fmt.Errorf("acp agent does not support session/load")
		}
		if _, err := conn.LoadSession(ctx, acp.LoadSessionRequest{
			Cwd:        cwd,
			McpServers: []acp.McpServer{},
			SessionId:  acp.SessionId(rc.SessionID),
		}); err != nil {
			return nil, fmt.Errorf("acp session/load: %w", err)
		}
		sessionID = acp.SessionId(rc.SessionID)
	} else {
		created, err := conn.NewSession(ctx, acp.NewSessionRequest{
			Cwd:        cwd,
			McpServers: []acp.McpServer{},
		})
		if err != nil {
			return nil, fmt.Errorf("acp session/new: %w", err)
		}
		sessionID = created.SessionId
	}

	out := &core.Outcome{}
	turns := rc.Case.CaseTurns()
	for i, turn := range turns {
		client.beginTurn(i + 1)
		rc.recordPayload(session.Record{Type: session.TypeMessage, Turn: i + 1, Attrs: map[string]any{
			session.AttrMessageRole: "user",
		}}, []byte(turn.Input))
		resp, err := conn.Prompt(ctx, acp.PromptRequest{
			SessionId: sessionID,
			Prompt:    []acp.ContentBlock{acp.TextBlock(turn.Input)},
		})
		final := client.finishTurn()
		rc.recordPayload(session.Record{Type: session.TypeMessage, Turn: i + 1, Attrs: map[string]any{
			session.AttrMessageRole: "assistant",
		}}, []byte(final))
		if err != nil {
			out.Error = err.Error()
			break
		}
		if resp.Usage != nil {
			out.Usage.InputTokens = int(resp.Usage.InputTokens)
			out.Usage.OutputTokens = int(resp.Usage.OutputTokens)
			rc.record(session.Record{Type: session.TypeUsage, Turn: i + 1, Attrs: map[string]any{
				"gen_ai.usage.input_tokens":  resp.Usage.InputTokens,
				"gen_ai.usage.output_tokens": resp.Usage.OutputTokens,
			}})
		}
		out.Final = final
		if rc.Session != nil {
			if tree, err := rc.Session.Workspace.Snapshot(rc.Workspace); err == nil {
				_, _ = rc.Session.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: i + 1, Attrs: map[string]any{
					session.AttrWorkspaceTree: tree,
				}})
			}
		}
	}
	out.SessionID = string(sessionID)
	out.Usage.LatencyMS = time.Since(start).Milliseconds()
	return out, nil
}

type acpClient struct {
	rc         *Context
	ws         string
	container  string
	permission string
	mu         sync.Mutex
	turn       int
	text       strings.Builder
	names      map[string]string
}

func newACPClient(rc *Context) *acpClient {
	container := ""
	if rc.AgentCwd != "" && rc.AgentCwd != rc.Workspace {
		container = rc.AgentCwd
	}
	return &acpClient{rc: rc, ws: rc.Workspace, container: container, permission: rc.Permissions, names: map[string]string{}}
}

func (c *acpClient) beginTurn(turn int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.turn = turn
	c.text.Reset()
}

func (c *acpClient) currentTurn() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.turn
}

func (c *acpClient) finishTurn() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text.String()
}

func (c *acpClient) SessionUpdate(_ context.Context, params acp.SessionNotification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	u := params.Update
	switch {
	case u.AgentMessageChunk != nil:
		if u.AgentMessageChunk.Content.Text != nil {
			c.text.WriteString(u.AgentMessageChunk.Content.Text.Text)
		}
	case u.ToolCall != nil:
		name := ""
		if u.ToolCall.Name != nil {
			name = *u.ToolCall.Name
		}
		if name == "" {
			name = u.ToolCall.Title
		}
		if u.ToolCall.ToolCallId != "" {
			c.names[string(u.ToolCall.ToolCallId)] = name
		}
		attrs := toolCallAttrs(name, string(u.ToolCall.ToolCallId), u.ToolCall.RawInput)
		c.rc.record(session.Record{Type: session.TypeToolCall, Turn: c.turn, Span: string(u.ToolCall.ToolCallId), Status: "ok", Attrs: attrs})
	case u.ToolCallUpdate != nil:
		id := string(u.ToolCallUpdate.ToolCallId)
		name := c.names[id]
		if n, ok := u.ToolCallUpdate.Name.Value(); ok {
			name = n
			if id != "" {
				c.names[id] = name
			}
		}
		status, _ := u.ToolCallUpdate.Status.Value()
		if _, seen := c.names[id]; !seen && id != "" && name != "" {
			raw, _ := u.ToolCallUpdate.RawInput.Value()
			attrs := toolCallAttrs(name, id, raw)
			c.rc.record(session.Record{Type: session.TypeToolCall, Turn: c.turn, Span: id, Status: "ok", Attrs: attrs})
			c.names[id] = name
		}
		if status == acp.ToolCallStatusCompleted || status == acp.ToolCallStatusFailed {
			raw, _ := u.ToolCallUpdate.RawOutput.Value()
			attrs := map[string]any{
				"gen_ai.tool.name":        name,
				"gen_ai.tool.call.id":     id,
				"gen_ai.tool.call.result": decodeRaw(raw),
			}
			c.rc.record(session.Record{Type: session.TypeToolResult, Turn: c.turn, Span: id, Status: acpStatus(status), Attrs: attrs})
		}

	}
	return nil
}

func (c *acpClient) RequestPermission(_ context.Context, params acp.RequestPermissionRequest) (acp.RequestPermissionResponse, error) {
	allow := c.permission != "deny"
	var selected *acp.PermissionOption
	for i := range params.Options {
		opt := params.Options[i]
		if allow && (opt.Kind == acp.PermissionOptionKindAllowAlways || opt.Kind == acp.PermissionOptionKindAllowOnce) {
			selected = &opt
			break
		}
		if !allow && (opt.Kind == acp.PermissionOptionKindRejectOnce || opt.Kind == acp.PermissionOptionKindRejectAlways) {
			selected = &opt
			break
		}
	}
	if selected == nil {
		return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeCancelled()}, nil
	}
	return acp.RequestPermissionResponse{Outcome: acp.NewRequestPermissionOutcomeSelected(selected.OptionId)}, nil
}

func (c *acpClient) ReadTextFile(_ context.Context, params acp.ReadTextFileRequest) (acp.ReadTextFileResponse, error) {
	path, err := c.hostPath(params.Path)
	if err != nil {
		return acp.ReadTextFileResponse{}, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return acp.ReadTextFileResponse{}, err
	}
	content := string(b)
	if params.Line != nil || params.Limit != nil {
		lines := strings.Split(content, "\n")
		start := 0
		if params.Line != nil && *params.Line > 0 {
			start = int(min(uint64(*params.Line-1), uint64(len(lines))))
		}
		end := len(lines)
		if params.Limit != nil && *params.Limit > 0 {
			end = start + int(min(uint64(*params.Limit), uint64(end-start)))
		}
		content = strings.Join(lines[start:end], "\n")
	}
	return acp.ReadTextFileResponse{Content: content}, nil
}

func (c *acpClient) WriteTextFile(_ context.Context, params acp.WriteTextFileRequest) (acp.WriteTextFileResponse, error) {
	path, err := c.hostPath(params.Path)
	if err != nil {
		return acp.WriteTextFileResponse{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return acp.WriteTextFileResponse{}, err
	}
	if err := os.WriteFile(path, []byte(params.Content), 0o644); err != nil {
		return acp.WriteTextFileResponse{}, err
	}
	c.rc.record(session.Record{Type: session.TypeWorkspaceChange, Turn: c.currentTurn(), Attrs: map[string]any{
		session.AttrWorkspaceOp:   "write",
		session.AttrWorkspacePath: filepath.ToSlash(path),
		session.AttrWorkspaceType: "file",
	}})

	return acp.WriteTextFileResponse{}, nil
}

func (c *acpClient) hostPath(path string) (string, error) {
	if c.container != "" {
		rel, err := filepath.Rel(c.container, path)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return filepath.Join(c.ws, rel), nil
		}
	}
	if err := c.withinWorkspace(path); err != nil {
		return "", err
	}
	return path, nil
}

func (c *acpClient) withinWorkspace(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("acp path must be absolute: %s", path)
	}
	rel, err := filepath.Rel(c.ws, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("acp path escapes workspace: %s", path)
	}
	return nil
}

func (c *acpClient) CreateTerminal(context.Context, acp.CreateTerminalRequest) (acp.CreateTerminalResponse, error) {
	return acp.CreateTerminalResponse{}, acp.NewMethodNotFound("terminal")
}
func (c *acpClient) TerminalOutput(context.Context, acp.TerminalOutputRequest) (acp.TerminalOutputResponse, error) {
	return acp.TerminalOutputResponse{}, acp.NewMethodNotFound("terminal")
}
func (c *acpClient) ReleaseTerminal(context.Context, acp.ReleaseTerminalRequest) (acp.ReleaseTerminalResponse, error) {
	return acp.ReleaseTerminalResponse{}, acp.NewMethodNotFound("terminal")
}
func (c *acpClient) WaitForTerminalExit(context.Context, acp.WaitForTerminalExitRequest) (acp.WaitForTerminalExitResponse, error) {
	return acp.WaitForTerminalExitResponse{}, acp.NewMethodNotFound("terminal")
}
func (c *acpClient) KillTerminal(context.Context, acp.KillTerminalRequest) (acp.KillTerminalResponse, error) {
	return acp.KillTerminalResponse{}, acp.NewMethodNotFound("terminal")
}
func (c *acpClient) CreateElicitation(context.Context, acp.CreateElicitationRequest) (acp.CreateElicitationResponse, error) {
	return acp.CreateElicitationResponse{Cancel: &acp.CreateElicitationCancel{Action: "cancel"}}, nil
}
func (c *acpClient) CompleteElicitation(context.Context, acp.CompleteElicitationNotification) error {
	return nil
}

func toolCallAttrs(name, id string, raw json.RawMessage) map[string]any {
	attrs := map[string]any{"gen_ai.operation.name": "execute_tool", "gen_ai.tool.name": name, "gen_ai.tool.call.id": id}
	if len(raw) > 0 {
		attrs["gen_ai.tool.call.arguments"] = decodeRaw(raw)
	}
	return attrs
}

func decodeRaw(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	return v
}

func acpStatus(status acp.ToolCallStatus) string {
	if status == acp.ToolCallStatusFailed {
		return "error"
	}
	return "ok"
}

var _ acp.Client = (*acpClient)(nil)
