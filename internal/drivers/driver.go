package drivers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/planes/mcpgateway"
	"github.com/agore-dev/agore-eval/internal/session"
)

// ModelTarget is the resolved model the driver should call. It is only set
// when the evaluation uses a Model or when an Agent advertises a model.
type ModelTarget struct {
	Provider    string
	ID          string
	Ref         string
	Protocol    string
	BaseURL     string
	APIKey      string
	APIKeyEnv   string
	Headers     map[string]string
	Context     int
	Output      int
	Temperature *float64
	CostInput   float64
	CostOut     float64
}

func (m *ModelTarget) CostUSD(inputTokens, outputTokens int) float64 {
	if m == nil {
		return 0
	}
	return (float64(inputTokens)*m.CostInput + float64(outputTokens)*m.CostOut) / 1_000_000
}

// Context carries everything a driver needs for a single case.
type Context struct {
	RunID     string
	ResultID  string
	Case      core.CaseSpec
	Workspace string
	AgentCwd  string
	Command   []string
	Env       map[string]string
	Timeout   time.Duration
	Model     *ModelTarget
	Session   *session.Session
	Record    func(session.Record)
	Turn      func() int
	// Agent is the resolved agent definition. The cli driver uses it to render
	// driver.command and driver.env again for each turn.
	Agent *config.Agent
	// Template is the base template data for the current case. Drivers mutate
	// Turn and Input before rendering per-turn values.
	Template config.TemplateData
	// Mock scripts protocol=mock model responses for the transparent proxy.
	Mock      []config.MockStep
	SkillDir  string
	SkillName string
	// MCP is the loopback gateway for the active MCP axis, when any. Drivers
	// use it only to attribute recorded calls to the current turn.
	MCP *mcpgateway.Endpoint
}

type Driver interface {
	Name() string
	Run(ctx context.Context, rc *Context) (*core.Outcome, error)
}

// New returns the driver for a configured kind.
func New(kind string) (Driver, error) {
	switch kind {
	case "model":
		return Model{}, nil
	case "cli":
		return CLI{}, nil
	default:
		return nil, fmt.Errorf("unsupported driver %q (available: model, cli)", kind)
	}
}

func (rc *Context) record(rec session.Record) {
	if rc == nil {
		return
	}
	if rec.Turn == 0 && rc.Turn != nil {
		rec.Turn = rc.Turn()
	}
	if rc.Session != nil {
		_, _ = rc.Session.Append(rec)
		return
	}
	if rc.Record != nil {
		rc.Record(rec)
	}
}

func (rc *Context) recordPayload(rec session.Record, b []byte) {
	if rc == nil {
		return
	}
	if rec.Turn == 0 && rc.Turn != nil {
		rec.Turn = rc.Turn()
	}
	if rc.Session != nil {
		_, _ = rc.Session.EmitPayload(rec, b)
		return
	}
	if rc.Record != nil {
		rc.Record(rec)
	}
}

func statusFromErr(err error) string {
	if err != nil {
		return "error"
	}
	return "ok"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "...[truncated]"
}

// MergeEnv returns base with overrides applied.
func MergeEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		k := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			k = kv[:i]
		}
		if _, ok := overrides[k]; ok {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}
