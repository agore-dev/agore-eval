package drivers

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/planes/llmproxy"
	"github.com/agore-dev/agore-eval/internal/session"
)

// CLI runs an external command-line agent. When the case has a model, the
// driver starts a loopback LLM proxy, points the agent's provider base URLs at
// it, and records the traffic the agent sends.
type CLI struct{}

func (CLI) Name() string { return "cli" }

func (CLI) Run(ctx context.Context, rc *Context) (*core.Outcome, error) {
	if rc == nil {
		return nil, fmt.Errorf("cli driver: nil context")
	}
	start := time.Now()
	runCtx := ctx
	cancel := func() {}
	if rc.Timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, rc.Timeout)
	} else {
		runCtx, cancel = context.WithCancel(ctx)
	}
	defer cancel()

	out := &core.Outcome{}
	if err := runSetup(runCtx, rc); err != nil {
		out.Error = err.Error()
		out.Usage.LatencyMS = time.Since(start).Milliseconds()
		return out, nil
	}

	env := make(map[string]string, len(rc.Env))
	for k, v := range rc.Env {
		env[k] = v
	}

	var (
		turn        atomic.Int64
		proxy       *llmproxy.Server
		proxyErr    error
		passthrough = rc.Agent == nil
	)
	if rc.Model != nil {
		proxy, proxyErr = llmproxy.Start(llmproxy.Config{
			Target:          cliTarget(rc),
			Session:         rc.Session,
			Record:          rc.Record,
			SessionID:       rc.ResultID,
			Turn:            func() int { return int(turn.Load()) },
			MaxSteps:        maxStepsFor(rc),
			MaxUSD:          maxUSDFor(rc),
			SkillContent:    skillContent(rc.SkillDir),
			SkillName:       rc.SkillName,
			OnLimitExceeded: func() { cancel() },
		})
		if proxyErr != nil {
			out.Error = fmt.Sprintf("cli driver: start llm proxy: %v", proxyErr)
			out.Usage.LatencyMS = time.Since(start).Milliseconds()
			return out, nil
		}
		defer proxy.Close()
		injectProxyEnv(env, proxy)
	}

	turns := rc.Case.CaseTurns()
	for i, turnSpec := range turns {
		turnNo := i + 1
		turn.Store(int64(turnNo))
		if rc.MCP != nil {
			rc.MCP.SetTurn(turnNo)
		}
		data := rc.Template
		data.Turn = turnNo
		data.Input = turnSpec.Input
		if data.SessionID == "" {
			data.SessionID = rc.ResultID
		}
		command, renderErr := cliCommand(rc, data, passthrough)
		if renderErr != nil {
			out.Error = renderErr.Error()
			break
		}
		turnEnv, renderErr := cliTurnEnv(rc, data, env)
		if renderErr != nil {
			out.Error = renderErr.Error()
			break
		}
		rc.recordPayload(session.Record{Type: session.TypeMessage, Turn: turnNo, Attrs: map[string]any{
			session.AttrMessageRole: "user",
		}}, []byte(turnSpec.Input))

		stdout, stderr, runErr := runAgentCommand(runCtx, command, rc.Workspace, turnEnv)
		if runErr != nil {
			switch {
			case proxy != nil && proxy.LimitReason() != "":
				out.Error = proxy.LimitReason()
			case runCtx.Err() != nil && rc.Timeout > 0:
				out.Error = fmt.Sprintf("agent timed out after %s", rc.Timeout)
			case runCtx.Err() != nil:
				out.Error = "agent canceled: " + runCtx.Err().Error()
			default:
				msg := strings.TrimSpace(stderr)
				if msg == "" {
					msg = strings.TrimSpace(stdout)
				}
				out.Error = fmt.Sprintf("agent command failed: %v: %s", runErr, truncate(msg, 2000))
			}
			break
		}

		final := strings.TrimSpace(stdout)
		out.Final = final
		if final != "" {
			rc.recordPayload(session.Record{Type: session.TypeMessage, Turn: turnNo, Attrs: map[string]any{
				session.AttrMessageRole: "assistant",
			}}, []byte(final))
		}
		if rc.Session != nil {
			if tree, snapErr := rc.Session.Workspace.Snapshot(rc.Workspace); snapErr == nil {
				_, _ = rc.Session.Append(session.Record{Type: session.TypeWorkspaceSnapshot, Turn: turnNo, Attrs: map[string]any{
					session.AttrWorkspaceTree: tree,
				}})
			}
		}
	}

	if proxy != nil {
		if stats := proxy.Stats(); stats.Steps > 0 {
			out.Usage.InputTokens = stats.InputTokens
			out.Usage.OutputTokens = stats.OutputTokens
			out.Usage.Steps = stats.Steps
			out.Usage.CostUSD = stats.CostUSD
		}
		if reason := proxy.LimitReason(); reason != "" && out.Error == "" {
			out.Error = reason
		}
	}
	out.Usage.LatencyMS = time.Since(start).Milliseconds()
	return out, nil
}

func runSetup(ctx context.Context, rc *Context) error {
	for _, command := range rc.Case.Setup {
		cmd := exec.CommandContext(ctx, "sh", "-c", command)
		cmd.Dir = rc.Workspace
		cmd.Env = MergeEnv(os.Environ(), rc.Env)
		configureProcessGroup(cmd)
		output := newCapBuffer(4 << 20)
		cmd.Stdout = output
		cmd.Stderr = output
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("case setup %q: %w: %s", command, err, truncate(strings.TrimSpace(output.String()), 2000))
		}
	}
	return nil
}

func injectProxyEnv(env map[string]string, proxy *llmproxy.Server) {
	env["OPENAI_BASE_URL"] = proxy.OpenAIURL()
	env["ANTHROPIC_BASE_URL"] = proxy.AnthropicURL()
	env["GOOGLE_GEMINI_BASE_URL"] = proxy.GoogleURL()
	env["GEMINI_NEXT_GEN_API_BASE_URL"] = proxy.GoogleURL()
	env["AGORE_EVAL_MODEL_BASE_URL"] = proxy.BaseURL()
	for _, key := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "GOOGLE_API_KEY", "GEMINI_API_KEY"} {
		if env[key] == "" {
			env[key] = "agore-proxy"
		}
	}
}

func cliTarget(rc *Context) *llmproxy.Target {
	m := rc.Model
	if m == nil {
		return nil
	}
	mock := make([]llmproxy.MockStep, 0, len(rc.Mock))
	for _, step := range rc.Mock {
		mock = append(mock, llmproxy.MockStep{Tool: step.Tool, Args: step.Args, Final: step.Final})
	}
	return &llmproxy.Target{
		Protocol:    m.Protocol,
		ID:          m.ID,
		BaseURL:     m.BaseURL,
		APIKey:      m.APIKey,
		Headers:     m.Headers,
		CostInput:   m.CostInput,
		CostOutput:  m.CostOut,
		Temperature: m.Temperature,
		MaxTokens:   m.Output,
		Mock:        mock,
	}
}

func cliCommand(rc *Context, data config.TemplateData, passthrough bool) ([]string, error) {
	if passthrough {
		if len(rc.Command) == 0 {
			return nil, fmt.Errorf("cli driver: driver.command is empty")
		}
		return append([]string(nil), rc.Command...), nil
	}
	if len(rc.Agent.Driver.Command) == 0 {
		return nil, fmt.Errorf("cli driver: agent %q has no driver.command", rc.Agent.Metadata.Name)
	}
	command, err := config.RenderSlice(rc.Agent.Driver.Command, data)
	if err != nil {
		return nil, fmt.Errorf("render driver.command: %w", err)
	}
	return command, nil
}

func cliTurnEnv(rc *Context, data config.TemplateData, base map[string]string) (map[string]string, error) {
	env := make(map[string]string, len(base))
	for k, v := range base {
		env[k] = v
	}
	if rc.Agent == nil {
		return env, nil
	}
	for k, v := range rc.Agent.Driver.Env {
		rendered, err := config.Render(v, data)
		if err != nil {
			return nil, fmt.Errorf("render driver.env.%s: %w", k, err)
		}
		env[k] = rendered
	}
	return env, nil
}

func runAgentCommand(ctx context.Context, command []string, dir string, env map[string]string) (string, string, error) {
	if len(command) == 0 {
		return "", "", fmt.Errorf("empty command")
	}
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Dir = dir
	cmd.Env = MergeEnv(os.Environ(), env)
	configureProcessGroup(cmd)
	stdout := newCapBuffer(4 << 20)
	stderr := newCapBuffer(1 << 20)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return "", "", err
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = killProcessGroup(cmd)
		case <-done:
		}
	}()
	err := cmd.Wait()
	close(done)
	return stdout.String(), stderr.String(), err
}

func maxStepsFor(rc *Context) int {
	if rc.Agent == nil {
		return 0
	}
	return rc.Agent.Limits.MaxSteps
}

func maxUSDFor(rc *Context) float64 {
	if rc.Agent == nil {
		return 0
	}
	return rc.Agent.Limits.MaxUSD
}

func skillContent(dir string) string {
	if dir == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		return ""
	}
	if len(b) > 8<<10 {
		b = b[:8<<10]
	}
	return strings.TrimSpace(string(b))
}
