package agentruntime

import (
	"context"
	"testing"

	"github.com/agore-dev/agore-eval/internal/config"
	"github.com/agore-dev/agore-eval/internal/core"
)

func TestBuildToolsNone(t *testing.T) {
	agent := &config.Agent{Metadata: core.Metadata{Name: "agore-eval"}}
	agent.Driver.Tools = []string{"none"}
	tools, err := buildTools(context.Background(), Input{Agent: agent, Workspace: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 0 {
		t.Fatalf("tools = %d, want 0", len(tools))
	}
}
