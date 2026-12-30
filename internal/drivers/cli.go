package drivers

import (
	"context"
	"errors"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/planes/llmproxy"
	"github.com/agore-dev/agore-eval/internal/procgroup"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/util"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

type CLI struct{}

func (CLI) Name() string { return "cli" }
func (CLI) Run(ctx context.Context, rc *Context) (*core.Outcome, error) {
	if rc == nil { return nil, fmt.Errorf("cli driver: nil context") }
	start := time.Now()
	var runCtx context.Context
	var cancel context.CancelFunc
	if rc.Timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, rc.Timeout)
	} else { runCtx, cancel = context.WithCancel(ctx) }
	defer cancel()
	out := &core.Outcome{}
	env := map[string]string{}
	for k, v := range rc.Env { env[k] = v }
	var turn atomic.Int64
	var proxy *llmproxy.Server
	var mcpTools []string
	if rc.MCP != nil && rc.Model != nil {
		if names, err := rc.MCP.ToolNames(runCtx); err == nil { mcpTools = names }
	}
	if rc.Model != nil {
		pcfg := llmproxy.Config{Target: cliTarget(rc), Session: rc.Session, Record: rc.Record, SessionID: rc.ResultID,
			Turn: func() int { return int(turn.Load()) }, MaxSteps: maxStepsFor(rc), MaxUSD: maxUSDFor(rc),
			SkillContent: skillContent(rc.SkillDir), SkillName: rc.SkillName, MCPTools: mcpTools, OnLimitExceeded: cancel, Gate: rc.Model.Gate, Retry: rc.Model.Retry}
		if rc.Client != nil { pcfg.Client = rc.Client.HTTP }
		p, err := llmproxy.Start(pcfg)
		if err != nil {
			out.Error = "cli driver: start llm proxy: " + err.Error()
			out.Usage.LatencyMS = time.Since(start).Milliseconds()
			return out, nil
		}
		proxy = p
		defer proxy.Close()
		injectProxyEnv(env, proxy, rc.Model.APIKeyEnv)
	}
	for i, ts := range rc.Case.CaseTurns() {
		turnNo := i + 1
		turn.Store(int64(turnNo))
		if rc.MCP != nil { rc.MCP.SetTurn(rc.ResultID, turnNo) }
		data := rc.Template
		data.Turn, data.Input = turnNo, ts.Input
		if data.SessionID == "" { data.SessionID = rc.ResultID }
		command, err := cliCommand(rc, data)
		if err != nil {
			out.Error = err.Error()
			break
		}
		turnEnv, err := cliTurnEnv(rc, data, env)
		if err != nil {
			out.Error = err.Error()
			break
		}
		rc.recordPayload(session.Record{Type: session.TypeMessage, Turn: turnNo, Attrs: map[string]any{session.AttrMessageRole: "user"}}, []byte(ts.Input))
		stdout, stderr, runErr := runAgentCommand(runCtx, command, rc.Workspace, turnEnv)
		if runErr != nil {
			switch {
			case proxy != nil && proxy.LimitReason() != "":
				out.Error = proxy.LimitReason()
			case errors.Is(runCtx.Err(), context.DeadlineExceeded):
				out.Error = fmt.Sprintf("agent timed out after %s", rc.Timeout)
			case errors.Is(runCtx.Err(), context.Canceled):
				out.Error = "agent canceled: " + runCtx.Err().Error()
			default:
				msg := strings.TrimSpace(stderr)
				if msg == "" { msg = strings.TrimSpace(stdout) }
				out.Error = fmt.Sprintf("agent command failed: %v: %s", runErr, truncate(msg, 2000))
			}
			break
		}
		final := strings.TrimSpace(stdout)
		out.Final = final
		if final != "" { rc.recordPayload(session.Record{Type: session.TypeMessage, Turn: turnNo, Attrs: map[string]any{session.AttrMessageRole: "assistant"}}, []byte(final)) }
		if rc.Session != nil {
			if tree, err := rc.Session.Workspace.Snapshot(rc.Workspace); err == nil && tree != "" { _, _ = rc.Session.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: turnNo, Attrs: map[string]any{session.AttrWorkspaceTree: tree}}) }
		}
	}
	if proxy != nil {
		if st := proxy.Stats(); st.Steps > 0 { out.Usage.InputTokens, out.Usage.OutputTokens, out.Usage.Steps, out.Usage.CostUSD = st.InputTokens, st.OutputTokens, st.Steps, st.CostUSD }
		if reason := proxy.LimitReason(); reason != "" && out.Error == "" { out.Error = reason }
	}
	out.Usage.LatencyMS = time.Since(start).Milliseconds()
	return out, nil
}
func injectProxyEnv(env map[string]string, p *llmproxy.Server, modelKeyEnv string) {
	env["OPENAI_BASE_URL"], env["ANTHROPIC_BASE_URL"] = p.OpenAIURL(), p.AnthropicURL()
	env["GOOGLE_GEMINI_BASE_URL"], env["GEMINI_NEXT_GEN_API_BASE_URL"] = p.GoogleURL(), p.GoogleURL()
	env["AGORE_EVAL_MODEL_BASE_URL"] = p.BaseURL()
	token := p.Token()
	for _, k := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GOOGLE_API_KEY", "GEMINI_API_KEY"} {
		if env[k] == "" { env[k] = token }
	}
	if k := strings.TrimSpace(modelKeyEnv); k != "" { env[k] = token }
}
func cliTarget(rc *Context) *llmproxy.Target {
	m := rc.Model
	if m == nil { return nil }
	var mock []llm.MockStep
	for _, s := range rc.Mock { mock = append(mock, llm.MockStep{Tool: s.Tool, Args: s.Args, Text: s.Text}) }
	return &llmproxy.Target{Protocol: m.Protocol, ID: m.ID, BaseURL: m.BaseURL, APIKey: m.APIKey, Headers: m.Headers,
		CostInput: m.CostInput, CostOutput: m.CostOut, Temperature: m.Temperature, MaxTokens: m.MaxTokens, OutputLimit: m.Output,
		Timeout: m.Timeout, Mock: mock, Extra: m.Extra}
}
func cliCommand(rc *Context, data config.TemplateData) ([]string, error) {
	if rc.Agent == nil {
		if len(rc.Command) == 0 { return nil, fmt.Errorf("cli driver: command is empty") }
		return append([]string(nil), rc.Command...), nil
	}
	if len(rc.Agent.Command) == 0 { return nil, fmt.Errorf("cli driver: agent %q has no command", rc.Agent.Name) }
	cmd, err := config.RenderSlice(rc.Agent.Command, data)
	if err != nil { return nil, fmt.Errorf("render command: %w", err) }
	return cmd, nil
}
func cliTurnEnv(rc *Context, data config.TemplateData, base map[string]string) (map[string]string, error) {
	env := map[string]string{}
	for k, v := range base { env[k] = v }
	if rc.Agent == nil { return env, nil }
	for k, v := range rc.Agent.Env {
		r, err := config.Render(v, data)
		if err != nil { return nil, fmt.Errorf("render env %s: %w", k, err) }
		env[k] = r
	}
	return env, nil
}
func runAgentCommand(ctx context.Context, command []string, dir string, env map[string]string) (string, string, error) {
	if len(command) == 0 { return "", "", fmt.Errorf("empty command") }
	home, tmp, cleanup, err := util.NewIsolatedTemp("agore-eval-cli-")
	if err != nil { return "", "", err }
	defer cleanup()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Dir, cmd.Env = dir, config.MergeEnv(util.BaseEnv(home, tmp), env)
	procgroup.Configure(cmd)
	stdout, stderr := procgroup.NewBuffer(4<<20), procgroup.NewBuffer(1<<20)
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Start(); err != nil { return "", "", err }
	err = cmd.Wait()
	procgroup.Cleanup(cmd)
	return stdout.String(), stderr.String(), err
}
func maxStepsFor(rc *Context) int {
	if rc.Agent == nil { return 0 }
	return rc.Agent.Limits.MaxSteps
}
func maxUSDFor(rc *Context) float64 {
	if rc.Agent == nil { return 0 }
	return rc.Agent.Limits.MaxUSD
}
func skillContent(dir string) string {
	if dir == "" { return "" }
	b, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil { return "" }
	if len(b) > 8<<10 { b = b[:8<<10] }
	return strings.TrimSpace(string(b))
}
