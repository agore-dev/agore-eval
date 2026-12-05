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
