package agentsession

import (
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
)

func TestOpenRejectsMultiTurnModel(t *testing.T) {
	_, err := Open(Input{
		Agent: &config.Agent{Driver: config.AgentDriver{Protocol: "model"}},
		Case: core.CaseSpec{Turns: []core.TurnSpec{
			{Input: "one"}, {Input: "two"},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "multi-turn") {
		t.Fatalf("err = %v", err)
	}
}

func TestDockerCommand(t *testing.T) {
	command, env := dockerCommand(Input{
		Workspace: "/tmp/ws",
		Image:     "agent:latest",
		Env:       map[string]string{"B": "2", "A": "1"},
		Command:   []string{"agent", "--acp"},
	})
	if env != nil {
		t.Fatalf("env = %v", env)
	}
	want := []string{"docker", "run", "--rm", "-i", "--network", "none", "-v", "/tmp/ws:/work", "-w", "/work", "-e", "A=1", "-e", "B=2", "agent:latest", "agent", "--acp"}
	if strings.Join(command, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("command = %v", command)
	}
}
