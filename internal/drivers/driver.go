package drivers

import (
	"context"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/llm"
	"github.com/agore-dev/agore-eval/internal/planes/mcpgateway"
	"github.com/agore-dev/agore-eval/internal/session"
	"time"
)

type ModelTarget struct {
	Provider, ID, Ref, Protocol, BaseURL, APIKey, APIKeyEnv string
	Headers                                                 map[string]string
	Context, Output, MaxTokens                              int
	Temperature                                             *float64
	CostInput, CostOut                                      float64
	Timeout                                                 time.Duration
	Extra                                                   map[string]any
	Gate                                                    *llm.Gate
	Retry                                                   llm.RetryPolicy
}

// RetryPolicyFromConfig converts model-level retry settings into an llm policy.
func RetryPolicyFromConfig(c config.RetryConfig) llm.RetryPolicy {
	var p llm.RetryPolicy
	if c.MaxAttempts > 0 {
		p.MaxAttempts = c.MaxAttempts
		p.MaxRetries = c.MaxAttempts - 1
	}
	if c.BaseDelayMS > 0 { p.BaseDelay = time.Duration(c.BaseDelayMS) * time.Millisecond }
	if c.MaxDelayMS > 0 { p.MaxDelay = time.Duration(c.MaxDelayMS) * time.Millisecond }
	return p
}

func (m *ModelTarget) CostUSD(in, out int) float64 {
	if m == nil { return 0 }
	return (float64(in)*m.CostInput + float64(out)*m.CostOut) / 1_000_000
}

type Context struct {
	RunID, ResultID     string
	Case                core.CaseSpec
	Workspace, AgentCwd string
	Command             []string
	Env                 map[string]string
	Timeout             time.Duration
	Model               *ModelTarget
	Session             *session.Session
	Record              func(session.Record)
	Turn                func() int
	Agent               *config.Agent
	Template            config.TemplateData
	Mock                []config.MockStep
	SkillDir, SkillName string
	MCP                 *mcpgateway.Endpoint
	MCPURL, MCPName     string
	BenchmarkPrompt     string
	Client              *llm.Client
}
type Driver interface {
	Name() string
	Run(ctx context.Context, rc *Context) (*core.Outcome, error)
}

func New(kind string) (Driver, error) {
	switch kind {
	case "model":
		return Model{}, nil
	case "cli":
		return CLI{}, nil
	case "builtin":
		return Builtin{}, nil
	}
	return nil, fmt.Errorf("unsupported driver %q (available: builtin, model, cli)", kind)
}
func (rc *Context) record(rec session.Record) {
	if rc == nil { return }
	if rec.Turn == 0 && rc.Turn != nil { rec.Turn = rc.Turn() }
	if rc.Session != nil {
		_, _ = rc.Session.Append(rec)
		return
	}
	if rc.Record != nil { rc.Record(rec) }
}
func (rc *Context) recordPayload(rec session.Record, b []byte) {
	if rc == nil { return }
	if rec.Turn == 0 && rc.Turn != nil { rec.Turn = rc.Turn() }
	if rc.Session != nil {
		_, _ = rc.Session.EmitPayload(rec, b)
		return
	}
	if rc.Record != nil { rc.Record(rec) }
}
func truncate(s string, n int) string {
	if len(s) <= n { return s }
	return s[:n] + "...[truncated]"
}
