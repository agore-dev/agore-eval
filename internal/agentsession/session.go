// Package agentsession chooses how one Case × Cell × Trial is executed. It
// keeps the runner free of protocol-specific branches.
package agentsession

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/agore-dev/agore-eval/internal/agentruntime"
	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/drivers"
	"github.com/agore-dev/agore-eval/internal/models"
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

	Command        []string
	Env            map[string]string
	Image          string
	Network        string
	Sandbox        string
	AuthMethod     string
	Permissions    string
	SessionID      string
	Session        *session.Session
	Record         func(session.Record)
	ProtocolReplay bool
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
	if len(turns) > 1 && kind != "builtin" && kind != "acp" {
		return nil, fmt.Errorf("multi-turn cases require the builtin or acp driver")
	}
	if kind == "builtin" {
		return builtinSession{in: in}, nil
	}
	if in.Driver == nil {
		return nil, fmt.Errorf("agent %q: no driver for protocol %q", in.Cell.Agent, kind)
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
	if s.in.Sandbox == "docker" {
		command, env = dockerCommand(s.in)
		agentCwd = "/work"
	}
	dc := &drivers.Context{
		Case:           cse,
		Workspace:      s.in.Workspace,
		AgentCwd:       agentCwd,
		Command:        command,
		Env:            env,
		AuthMethod:     s.in.AuthMethod,
		Permissions:    s.in.Permissions,
		SessionID:      s.in.SessionID,
		Timeout:        s.in.Timeout,
		Model:          s.in.ModelTarget,
		Session:        s.in.Session,
		Record:         s.in.Record,
		ProtocolReplay: s.in.ProtocolReplay,
	}
	return s.in.Driver.Run(ctx, dc)
}

func dockerCommand(in Input) ([]string, map[string]string) {
	network := in.Network
	if network == "" {
		network = "none"
	}
	args := []string{
		"docker", "run", "--rm", "-i",
		"--network", network,
		"-v", in.Workspace + ":/work",
		"-w", "/work",
	}
	keys := make([]string, 0, len(in.Env))
	for key := range in.Env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if key == "AGORE_EVAL_MODEL_API_KEY" || key == "AGORE_EVAL_MODEL_API_KEY_ENV" {
			continue
		}
		args = append(args, "-e", key+"="+in.Env[key])
	}
	args = append(args, in.Image)
	args = append(args, in.Command...)
	return args, nil
}

func turnInputs(c core.CaseSpec) []string {
	turns := c.CaseTurns()
	out := make([]string, 0, len(turns))
	for _, turn := range turns {
		out = append(out, turn.Input)
	}
	return out
}
