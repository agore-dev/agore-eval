// Package agentsession chooses how one Case × Cell × Trial is executed. It
// keeps the runner free of protocol-specific branches.
package agentsession

import (
	"context"
	"fmt"
	"time"

	"github.com/agore-dev/agore-eval/internal/agentruntime"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/drivers"
	"github.com/agore-dev/agore-eval/internal/models"
	"github.com/agore-dev/agore-eval/internal/planes/mcpgateway"
	"github.com/agore-dev/agore-eval/internal/session"
)

// Input carries everything a session needs for one result.
type Input struct {
	RunID       string
	ResultID    string
	Case        core.CaseSpec
	Workspace   string
	Agent       *config.Agent
	Driver      drivers.Driver
	Model       *models.Resolved
	ModelTarget *drivers.ModelTarget
	ModelName   string
	Mock        []config.MockStep
	SkillDir    string
	SkillName   string
	Cell        core.Cell
	Benchmark   string
	Timeout     time.Duration

	// MCP carries the loopback MCP gateway for the active MCP axis.
	MCP     *mcpgateway.Endpoint
	MCPURL  string
	MCPName string

	Command []string
	Env     map[string]string
	Session *session.Session
	Record  func(session.Record)
	// Template is the base template data for driver.command/driver.env. The
	// cli driver re-renders them per turn.
	Template config.TemplateData
}

// Session runs all turns of one result.
type Session interface {
	Run(ctx context.Context) (*core.Outcome, error)
}

// Open selects the session implementation for an input.
func Open(in Input) (Session, error) {
	kind := ""
	if in.Agent != nil {
		kind = in.Agent.Driver.Kind()
	}
	turns := in.Case.CaseTurns()
	if len(turns) > 1 && kind != "builtin" && kind != "cli" {
		return nil, fmt.Errorf("multi-turn cases require the builtin or cli driver")
	}
	if kind == "builtin" {
		return builtinSession{in: in}, nil
	}
	if in.Driver == nil {
		return nil, fmt.Errorf("agent %q: no driver for kind %q", in.Cell.Agent, kind)
	}
	return driverSession{in: in}, nil
}

type builtinSession struct {
	in Input
}

func (s builtinSession) Run(ctx context.Context) (*core.Outcome, error) {
	return agentruntime.Run(ctx, agentruntime.Input{
		RunID:      s.in.RunID,
		ResultID:   s.in.ResultID,
		Case:       s.in.Case,
		TurnInputs: turnInputs(s.in.Case),
		Workspace:  s.in.Workspace,
		Agent:      s.in.Agent,
		Model:      s.in.Model,
		ModelName:  s.in.ModelName,
		Mock:       s.in.Mock,
		SkillDir:   s.in.SkillDir,
		SkillName:  s.in.SkillName,
		Cell:       s.in.Cell,
		Benchmark:  s.in.Benchmark,
		Timeout:    s.in.Timeout,
		Session:    s.in.Session,
		Record:     s.in.Record,
		MCP:        s.in.MCP,
		MCPURL:     s.in.MCPURL,
		MCPName:    s.in.MCPName,
	})
}

type driverSession struct {
	in Input
}

func (s driverSession) Run(ctx context.Context) (*core.Outcome, error) {
	cse := s.in.Case
	turns := cse.CaseTurns()
	if len(turns) == 1 && cse.Input == "" {
		cse.Input = turns[0].Input
	}
	command, env, agentCwd := s.in.Command, s.in.Env, s.in.Workspace
	dc := &drivers.Context{
		Case:      cse,
		Workspace: s.in.Workspace,
		AgentCwd:  agentCwd,
		Command:   command,
		Env:       env,
		Timeout:   s.in.Timeout,
		Model:     s.in.ModelTarget,
		Session:   s.in.Session,
		Record:    s.in.Record,
		Agent:     s.in.Agent,
		Template:  s.in.Template,
		Mock:      s.in.Mock,
		SkillDir:  s.in.SkillDir,
		SkillName: s.in.SkillName,
		ResultID:  s.in.ResultID,
		MCP:       s.in.MCP,
	}
	return s.in.Driver.Run(ctx, dc)
}

func turnInputs(c core.CaseSpec) []string {
	turns := c.CaseTurns()
	out := make([]string, 0, len(turns))
	for _, turn := range turns {
		out = append(out, turn.Input)
	}
	return out
}
