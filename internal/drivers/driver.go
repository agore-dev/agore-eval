package drivers

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
)

// ModelTarget is the resolved model the driver should call. It is only set
// when the evaluation uses a Model or when an Agent advertises a model.
type ModelTarget struct {
	Provider  string
	ID        string
	Ref       string
	Protocol  string
	BaseURL   string
	APIKey    string
	APIKeyEnv string
	Headers   map[string]string
	Context   int
	Output    int
	CostInput float64
	CostOut   float64
}

func (m *ModelTarget) CostUSD(inputTokens, outputTokens int) float64 {
	if m == nil {
		return 0
	}
	return (float64(inputTokens)*m.CostInput + float64(outputTokens)*m.CostOut) / 1_000_000
}

// Context carries everything a driver needs for a single case.
type Context struct {
	RunID          string
	ResultID       string
	Case           core.CaseSpec
	Workspace      string
	AgentCwd       string
	Command        []string
	Env            map[string]string
	AuthMethod     string
	Permissions    string
	SessionID      string
	Timeout        time.Duration
	Model          *ModelTarget
	Session        *session.Session
	Record         func(session.Record)
	Turn           func() int
	ProtocolReplay bool
}

type Driver interface {
	Name() string
	Run(ctx context.Context, rc *Context) (*core.Outcome, error)
}

// New returns the driver for a configured type.
func New(kind string) (Driver, error) {
	switch kind {
	case "acp":
		return ACP{}, nil
	case "model":
		return Model{}, nil
	default:
		return nil, fmt.Errorf("unsupported driver %q (available: acp, model)", kind)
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
