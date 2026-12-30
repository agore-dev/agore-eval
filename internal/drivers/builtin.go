package drivers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/procgroup"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/util"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	maxReadBytes  = 1 << 20
	maxWriteBytes = 1 << 20
	shellOutLimit = 1 << 20
	defaultInstr  = "You are an evaluation agent. Work only in the workspace. Use the available tools when they help. When finished, output the final answer only."
)

type Builtin struct{}

func (Builtin) Name() string { return "builtin" }

type builtinTool struct {
	def llm.ToolDef
	run func(context.Context, map[string]any) (map[string]any, error)
}

func (Builtin) Run(ctx context.Context, rc *Context) (*core.Outcome, error) {
	if rc == nil { return nil, fmt.Errorf("builtin driver: nil context") }
	if rc.Agent == nil { return nil, fmt.Errorf("builtin agent requires an agent definition") }
	if rc.Model == nil { return nil, fmt.Errorf("agent %q: builtin driver requires a model", rc.Agent.Name) }
	if rc.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, rc.Timeout)
		defer cancel()
	}
	start := time.Now()
	out := &core.Outcome{}
	maxSteps := rc.Agent.Limits.MaxSteps
	if maxSteps <= 0 { maxSteps = config.DefaultBuiltinMaxSteps }
	lim := &llm.Limiter{MaxSteps: maxSteps, MaxUSD: rc.Agent.Limits.MaxUSD}
	var mock *llm.Mock
	if llm.NormalizeProtocol(rc.Model.Protocol) == "mock" {
		steps := make([]llm.MockStep, 0, len(rc.Mock))
		for _, s := range rc.Mock { steps = append(steps, llm.MockStep{Tool: s.Tool, Args: s.Args, Text: s.Text}) }
		mock = llm.NewMock(rc.Model.ID, steps)
	}
	tools, mcpTools, err := rc.buildTools(ctx)
	if err != nil { return nil, err }
	defs := make([]llm.ToolDef, 0, len(tools))
	for _, t := range tools { defs = append(defs, t.def) }
	client := rc.Client
	if client == nil { client = llm.NewClient() }
	system := strings.TrimSpace(rc.Agent.Instruction)
	if system == "" { system = defaultInstr }
	if s := strings.TrimSpace(rc.Case.System); s != "" { system += "\n\n" + s }
	if rc.SkillDir != "" {
		name, description := readSkillMeta(rc.SkillDir)
		if name == "" { name = filepath.Base(rc.SkillDir) }
		system += "\n\n" + skillDisclosurePrompt(name, description)
	}
	if rc.Agent.WorkspaceTreeEnabled() {
		if tree := workspaceTreePrompt(rc.Workspace, rc.SkillDir, rc.Agent.WorkspaceTreeLimit()); tree != "" {
			system += "\n\n" + tree
		}
	}
	var messages []llm.Message
	for i, turn := range rc.Case.CaseTurns() {
		turnNo := i + 1
		rc.Template.Turn, rc.Template.Input = turnNo, turn.Input
		if rc.MCP != nil { rc.MCP.SetTurn(rc.ResultID, turnNo) }
		rc.recordPayload(session.Record{Type: session.TypeMessage, Turn: turnNo, Attrs: map[string]any{session.AttrMessageRole: "user"}}, []byte(turn.Input))
		messages = append(messages, llm.Message{Role: "user", Content: turn.Input})
		final := ""
		for {
			if err := lim.Check(); err != nil {
				out.Error = err.Error()
				attrs := map[string]any{"eval.error.kind": "limit_exceeded", "eval.error.message": err.Error()}
				if lim.MaxSteps > 0 && lim.Steps >= lim.MaxSteps {
					lastTool := strings.TrimSpace(lim.LastTool)
					if lastTool == "" { lastTool = "none" }
					attrs["eval.limit.max_steps"] = lim.MaxSteps
					attrs["eval.usage.steps"] = lim.Steps
					attrs["eval.last_tool.name"] = lastTool
				}
				rc.record(session.Record{Type: session.TypeError, Turn: turnNo, Status: "error", Attrs: attrs})
				break
			}
			req := llm.Request{Protocol: rc.Model.Protocol, Model: rc.Model.ID, BaseURL: rc.Model.BaseURL, APIKey: rc.Model.APIKey,
				Headers: rc.Model.Headers, System: system, Messages: messages, Tools: defs, MaxTokens: rc.Model.MaxTokens, OutputLimit: rc.Model.Output, Temperature: rc.Model.Temperature,
				Extra: rc.Model.Extra, Timeout: rc.Model.Timeout, Gate: rc.Model.Gate, Retry: rc.Model.Retry}
			req.OnRequest = func(url string, body []byte) {
				rc.recordPayload(session.Record{Type: session.TypeModel, Turn: turnNo, Attrs: map[string]any{"eval.model.phase": "request", "gen_ai.operation.name": "chat",
					"gen_ai.request.model": rc.Model.Ref, "gen_ai.provider.name": rc.Model.Provider, "http.request.method": "POST", "url.full": url}}, body)
			}
			req.OnResponse = func(status int, body []byte) {
				st := "ok"
				if status >= 300 { st = "error" }
				rc.recordPayload(session.Record{Type: session.TypeModel, Turn: turnNo, Status: st, Attrs: map[string]any{"eval.model.phase": "response",
					"gen_ai.operation.name": "chat", "gen_ai.request.model": rc.Model.Ref}}, body)
			}
			var resp llm.Response
			if mock != nil {
				body, _ := json.Marshal(map[string]any{"protocol": rc.Model.Protocol, "model": rc.Model.ID, "messages": messages})
				req.OnRequest("mock://"+rc.Model.ID, body)
				resp, err = mock.Chat(ctx, req)
				if err == nil { req.OnResponse(200, llm.EncodeMockResponse(rc.Model.Protocol, rc.Model.ID, resp)) }
			} else { resp, err = client.Chat(ctx, req) }
			if err != nil {
				out.Error = err.Error()
				break
			}
			if resp.Reasoning != "" {
				rc.recordPayload(session.Record{Type: session.TypeModel, Turn: turnNo, Attrs: map[string]any{"eval.model.phase": "reasoning",
					"gen_ai.operation.name": "chat", "gen_ai.request.model": rc.Model.Ref, "eval.model.reasoning_chars": len(resp.Reasoning)}}, []byte(resp.Reasoning))
			}
			cost := rc.Model.CostUSD(resp.Usage.InputTokens, resp.Usage.OutputTokens)
			lim.Add(resp.Usage.InputTokens, resp.Usage.OutputTokens, cost)
			out.Usage = core.Usage{InputTokens: lim.InputTokens, OutputTokens: lim.OutputTokens, CostUSD: lim.CostUSD, Steps: lim.Steps}
			rc.record(session.Record{Type: session.TypeUsage, Turn: turnNo, Attrs: map[string]any{
				"gen_ai.usage.input_tokens": resp.Usage.InputTokens, "gen_ai.usage.output_tokens": resp.Usage.OutputTokens,
				"eval.usage.input_tokens": lim.InputTokens, "eval.usage.output_tokens": lim.OutputTokens, "eval.usage.cost_usd": lim.CostUSD, "eval.usage.steps": lim.Steps}})
			if len(resp.ToolCalls) == 0 {
				final = resp.Text
				messages = append(messages, llm.Message{Role: "assistant", Content: final})
				if final != "" { rc.recordPayload(session.Record{Type: session.TypeMessage, Turn: turnNo, Attrs: map[string]any{session.AttrMessageRole: "assistant"}}, []byte(final)) }
				break
			}
			messages = append(messages, llm.Message{Role: "assistant", Content: resp.Text, ToolCalls: resp.ToolCalls})
			for _, call := range resp.ToolCalls {
				lim.SetLastTool(call.Name)
				_, content, toolErr := rc.executeTool(ctx, tools, mcpTools, call, turnNo)
				if toolErr != nil { content = "error: " + toolErr.Error() }
				messages = append(messages, llm.Message{Role: "tool", ToolCallID: call.ID, Name: call.Name, Content: content})
				if ctx.Err() != nil {
					if errors.Is(ctx.Err(), context.DeadlineExceeded) {
						out.Error = fmt.Sprintf("agent timed out after %s", rc.Timeout)
					} else { out.Error = "agent canceled: " + ctx.Err().Error() }
					break
				}
			}
			if out.Error != "" || ctx.Err() != nil {
				if out.Error == "" { out.Error = "agent canceled: " + ctx.Err().Error() }
				break
			}
		}
		if out.Error != "" { break }
		out.Final = final
		if rc.Session != nil {
			if tree, err := rc.Session.Workspace.Snapshot(rc.Workspace); err == nil && tree != "" { _, _ = rc.Session.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: turnNo, Attrs: map[string]any{session.AttrWorkspaceTree: tree}}) }
		}
	}
	out.Usage.LatencyMS = time.Since(start).Milliseconds()
	return out, nil
}
func (rc *Context) executeTool(ctx context.Context, tools []builtinTool, mcpTools map[string]bool, call llm.ToolCall, turn int) (map[string]any, string, error) {
	args := call.Arguments
	if args == nil { args = map[string]any{} }
	if mcpTools[call.Name] {
		res, err := mcpCall(ctx, rc.mcpURL(), call.Name, args)
		if err != nil { return nil, "", err }
		return res, toolContentText(res), nil
	}
	attrs := map[string]any{"gen_ai.operation.name": "execute_tool", "gen_ai.tool.name": call.Name, "gen_ai.tool.call.arguments": args}
	if call.ID != "" { attrs["gen_ai.tool.call.id"] = call.ID }
	if call.Name == "load_skill" {
		if n, ok := args["name"].(string); ok && n != "" {
			attrs["gen_ai.skill.name"] = n
		} else if rc.SkillName != "" { attrs["gen_ai.skill.name"] = rc.SkillName }
	}
	rc.record(session.Record{Type: session.TypeToolCall, Turn: turn, Span: call.ID, Status: "ok", Attrs: attrs})
	var res map[string]any
	var err error
	found := false
	for _, t := range tools {
		if t.def.Name == call.Name {
			res, err = t.run(ctx, args)
			found = true
			break
		}
	}
	if !found && err == nil { err = fmt.Errorf("unknown tool %q", call.Name) }
	status := "ok"
	rAttrs := map[string]any{"gen_ai.operation.name": "execute_tool", "gen_ai.tool.name": call.Name}
	if call.ID != "" { rAttrs["gen_ai.tool.call.id"] = call.ID }
	if err != nil { status, res = "error", map[string]any{"error": err.Error()} }
	rAttrs["gen_ai.tool.call.result"] = res
	rc.record(session.Record{Type: session.TypeToolResult, Turn: turn, Span: call.ID, Status: status, Attrs: rAttrs})
	return res, toolContentText(res), err
}
func (rc *Context) mcpURL() string {
	if rc.MCPURL != "" { return rc.MCPURL }
	if rc.MCP != nil { return rc.MCP.URL() }
	return ""
}
func toolContentText(r map[string]any) string {
	if r == nil { return "" }
	if e, ok := r["error"].(string); ok && e != "" { return e }
	if b, err := json.Marshal(r); err == nil { return string(b) }
	return fmt.Sprint(r)
}
func (rc *Context) buildTools(ctx context.Context) ([]builtinTool, map[string]bool, error) {
	names := rc.Agent.Tools
	if len(names) == 0 { names = []string{"read_file", "write_file", "list_dir"} }
	if len(names) == 1 && names[0] == "none" { names = nil }
	seen := map[string]bool{}
	var tools []builtinTool
	add := func(t builtinTool) {
		if !seen[t.def.Name] {
			seen[t.def.Name] = true
			tools = append(tools, t)
		}
	}
	ws := rc.Workspace
	schema := func(props map[string]any, req ...string) map[string]any {
		if props == nil { props = map[string]any{} }
		s := map[string]any{"type": "object", "properties": props}
		if len(req) > 0 { s["required"] = req }
		return s
	}
	for _, name := range names {
		switch name {
		case "read_file":
			add(builtinTool{def: llm.ToolDef{Name: name, Description: "Read a UTF-8 file from the workspace.", Parameters: schema(map[string]any{"path": map[string]any{"type": "string"}}, "path")},
				run: func(_ context.Context, a map[string]any) (map[string]any, error) {
					relRaw := strArg(a, "path")
					rel, err := workspaceRel(ws, relRaw)
					if err != nil { return nil, err }
					root, err := os.OpenRoot(ws)
					if err != nil { return nil, err }
					defer root.Close()
					info, err := root.Lstat(rel)
					if err != nil { return nil, err }
					if info.IsDir() { return nil, fmt.Errorf("%s is a directory", relRaw) }
					if !info.Mode().IsRegular() { return nil, fmt.Errorf("%s is not a regular file", relRaw) }
					if info.Size() > maxReadBytes { return nil, fmt.Errorf("%s exceeds %d bytes", relRaw, maxReadBytes) }
					f, err := root.Open(rel)
					if err != nil { return nil, err }
					defer f.Close()
					b, err := io.ReadAll(io.LimitReader(f, maxReadBytes+1))
					if err != nil { return nil, err }
					if len(b) > maxReadBytes { return nil, fmt.Errorf("%s exceeds %d bytes", relRaw, maxReadBytes) }
					return map[string]any{"content": string(b)}, nil
				}})
		case "write_file":
			add(builtinTool{def: llm.ToolDef{Name: name, Description: "Write a file inside the workspace.", Parameters: schema(map[string]any{"path": map[string]any{"type": "string"}, "content": map[string]any{"type": "string"}}, "path", "content")},
				run: func(_ context.Context, a map[string]any) (map[string]any, error) {
					relRaw := strArg(a, "path")
					rel, err := workspaceRel(ws, relRaw)
					if err != nil { return nil, err }
					content := strArg(a, "content")
					if len(content) > maxWriteBytes { return nil, fmt.Errorf("%s exceeds %d bytes write limit", relRaw, maxWriteBytes) }
					root, err := os.OpenRoot(ws)
					if err != nil { return nil, err }
					defer root.Close()
					if dir := filepath.ToSlash(filepath.Dir(rel)); dir != "." {
						if err := root.MkdirAll(dir, 0o755); err != nil { return nil, err }
					}
					if info, err := root.Lstat(rel); err == nil {
						if !info.Mode().IsRegular() { return nil, fmt.Errorf("%s is not a regular file", relRaw) }
					}
					f, err := root.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
					if err != nil { return nil, err }
					if _, err := f.Write([]byte(content)); err != nil { _ = f.Close(); return nil, err }
					if err := f.Close(); err != nil { return nil, err }
					return map[string]any{"path": relRaw, "bytes": len(content)}, nil
				}})
		case "list_dir":
			add(builtinTool{def: llm.ToolDef{Name: name, Description: "List files and directories inside the workspace.", Parameters: schema(map[string]any{"path": map[string]any{"type": "string"}})},
				run: func(_ context.Context, a map[string]any) (map[string]any, error) {
					relRaw := strArg(a, "path")
					rel, err := workspaceRel(ws, relRaw)
					if err != nil { return nil, err }
					root, err := os.OpenRoot(ws)
					if err != nil { return nil, err }
					defer root.Close()
					info, err := root.Lstat(rel)
					if err != nil { return nil, err }
					if !info.IsDir() { return nil, fmt.Errorf("%s is not a directory", relRaw) }
					f, err := root.Open(rel)
					if err != nil { return nil, err }
					defer f.Close()
					entries, err := f.ReadDir(-1)
					if err != nil { return nil, err }
					out := make([]string, 0, len(entries))
					for _, e := range entries {
						n := e.Name()
						if e.IsDir() { n += "/" }
						out = append(out, n)
					}
					return map[string]any{"entries": out}, nil
				}})
		case "shell":
			add(builtinTool{def: llm.ToolDef{Name: name, Description: "Run a shell command in the workspace.", Parameters: schema(map[string]any{"command": map[string]any{"type": "string"}, "timeout_s": map[string]any{"type": "integer"}}, "command")},
				run: func(ctx context.Context, a map[string]any) (map[string]any, error) {
					cmd := strings.TrimSpace(strArg(a, "command"))
					if cmd == "" { return nil, fmt.Errorf("command is required") }
					timeout := 30
					if v, ok := a["timeout_s"].(float64); ok && v > 0 { timeout = int(v) }
					c, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
					defer cancel()
					return runShell(c, ws, cmd)
				}})
		default:
			return nil, nil, fmt.Errorf("agent %q: unsupported builtin tool %q", rc.Agent.Name, name)
		}
	}
	if rc.SkillDir != "" {
		skillName, _ := readSkillMeta(rc.SkillDir)
		if skillName == "" { skillName = filepath.Base(rc.SkillDir) }
		add(builtinTool{def: llm.ToolDef{Name: "load_skill", Description: fmt.Sprintf("Load the full instructions and reference file list for the %q skill.", skillName), Parameters: schema(nil)},
			run: func(_ context.Context, a map[string]any) (map[string]any, error) {
				b, err := readSkillContent(rc.SkillDir)
				if err != nil { return nil, err }
				name := strArg(a, "name")
				if name == "" { name = skillName }
				res := map[string]any{"name": name, "content": string(b)}
				if refs := listSkillReferences(rc.SkillDir, rc.Workspace); len(refs) > 0 {
					res["references"] = refs
					res["hint"] = "Use read_file on these workspace-relative L3 reference paths when the skill instructions point to them."
				}
				return res, nil
			}})
	}
	mcpTools := map[string]bool{}
	if rc.MCP != nil {
		list, err := rc.MCP.ListTools(ctx)
		if err != nil { return nil, nil, err }
		for _, info := range list {
			if strings.TrimSpace(info.Name) == "" { continue }
			if seen[info.Name] { return nil, nil, fmt.Errorf("agent %q: builtin tool %q collides with an MCP tool", rc.Agent.Name, info.Name) }
			seen[info.Name] = true
			mcpTools[info.Name] = true
			params, ok := info.InputSchema.(map[string]any)
			if !ok { params = map[string]any{"type": "object", "properties": map[string]any{}} }
			tools = append(tools, builtinTool{def: llm.ToolDef{Name: info.Name, Description: info.Description, Parameters: params}})
		}
	}
	return tools, mcpTools, nil
}
func strArg(a map[string]any, k string) string { s, _ := a[k].(string); return s }

type skillMeta struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

func skillDisclosurePrompt(name, description string) string {
	description = strings.TrimSpace(description)
	if description == "" { description = "(no description provided)" }
	return fmt.Sprintf("## Available Skill (AAIF L1 progressive disclosure)\n\n- **name:** %s\n- **description:** %s\n\nWhen the user's task matches this skill's description above, you MUST call `load_skill` first to load the full instructions, and follow them before creating or modifying any files. When the task is clearly unrelated to this skill (for example, a pure code bugfix), do NOT call `load_skill`; complete the user's request directly with the available tools.", name, description)
}

func findSkillFile(dir string) (string, error) {
	for _, name := range []string{"SKILL.md", "skill.md"} {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() { return p, nil }
	}
	return "", fmt.Errorf("skill file SKILL.md not found in %s", dir)
}

func readSkillContent(dir string) ([]byte, error) {
	p, err := findSkillFile(dir)
	if err != nil { return nil, err }
	return os.ReadFile(p)
}

func readSkillMeta(dir string) (string, string) {
	b, err := readSkillContent(dir)
	if err != nil { return "", "" }
	fm, ok := skillFrontmatter(string(b))
	if !ok { return "", "" }
	var meta skillMeta
	if err := yaml.Unmarshal([]byte(fm), &meta); err != nil { return "", "" }
	return strings.TrimSpace(meta.Name), strings.TrimSpace(meta.Description)
}

func skillFrontmatter(content string) (string, bool) {
	content = strings.TrimPrefix(content, "\ufeff")
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(content, "---\n") { return "", false }
	rest := content[len("---\n"):]
	lines := strings.Split(rest, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "---" || trimmed == "..." {
			return strings.Join(lines[:i], "\n"), true
		}
	}
	return "", false
}

func listSkillReferences(skillDir, workspace string) []string {
	refDir := filepath.Join(skillDir, "references")
	info, err := os.Stat(refDir)
	if err != nil || !info.IsDir() { return nil }
	var refs []string
	_ = filepath.WalkDir(refDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() { return nil }
		rel := path
		if workspace != "" {
			if r, relErr := filepath.Rel(workspace, path); relErr == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) {
				rel = r
			} else if r, relErr := filepath.Rel(skillDir, path); relErr == nil {
				rel = r
			}
		} else if r, relErr := filepath.Rel(skillDir, path); relErr == nil {
			rel = r
		}
		refs = append(refs, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(refs)
	return refs
}
func runShell(ctx context.Context, workspace, command string) (map[string]any, error) {
	home, tmp, cleanup, err := util.NewIsolatedTemp("agore-eval-shell-")
	if err != nil { return nil, err }
	defer cleanup()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else { cmd = exec.CommandContext(ctx, "sh", "-c", command) }
	cmd.Dir = workspace
	cmd.Env = util.BaseEnv(home, tmp)
	procgroup.Configure(cmd)
	out := procgroup.NewBuffer(shellOutLimit)
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil { return nil, err }
	err = cmd.Wait()
	procgroup.Cleanup(cmd)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) { return nil, fmt.Errorf("shell command timed out") }
	if errors.Is(ctx.Err(), context.Canceled) { return nil, fmt.Errorf("shell command canceled") }
	code := 0
	if err != nil {
		code = -1
		var ee *exec.ExitError
		if errors.As(err, &ee) { code = ee.ExitCode() }
	}
	return map[string]any{"output": out.String(), "exit_code": code}, nil
}
func workspaceRel(ws, rel string) (string, error) {
	if strings.TrimSpace(rel) == "" { rel = "." }
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) { return "", fmt.Errorf("path %q must be relative to the workspace", rel) }
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) { return "", fmt.Errorf("path %q escapes the workspace", rel) }
	full := filepath.Join(ws, clean)
	within, err := filepath.Rel(ws, full)
	if err != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) { return "", fmt.Errorf("path %q escapes the workspace", rel) }
	if within == "." { return ".", nil }
	return filepath.ToSlash(within), nil
}
func workspacePath(ws, rel string) (string, error) {
	within, err := workspaceRel(ws, rel)
	if err != nil { return "", err }
	if within == "." { return ws, nil }
	return filepath.Join(ws, filepath.FromSlash(within)), nil
}
func mcpCall(ctx context.Context, endpoint, name string, args map[string]any) (map[string]any, error) {
	if endpoint == "" { return nil, fmt.Errorf("mcp endpoint is empty") }
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil { return nil, err }
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
	if err != nil { return nil, err }
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil { return nil, err }
	if resp.StatusCode >= 300 { return nil, fmt.Errorf("mcp gateway status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw))) }
	var rpc struct {
		Result map[string]any `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &rpc); err != nil { return nil, err }
	if rpc.Error != nil { return nil, fmt.Errorf("%s (%d)", rpc.Error.Message, rpc.Error.Code) }
	if isErr, _ := rpc.Result["isError"].(bool); isErr {
		var parts []string
		for _, b := range asSliceLoose(rpc.Result["content"]) {
			if m, ok := b.(map[string]any); ok {
				if t, ok := m["text"].(string); ok { parts = append(parts, t) }
			}
		}
		msg := strings.Join(parts, "\n")
		if msg == "" { msg = "tool execution failed" }
		return nil, errors.New(msg)
	}
	return rpc.Result, nil
}
func asSliceLoose(v any) []any { s, _ := v.([]any); return s }
