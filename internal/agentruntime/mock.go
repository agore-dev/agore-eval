package agentruntime

import (
	"context"
	"fmt"
	"iter"
	"sync"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"

	"github.com/agore-dev/agore-eval/internal/config"
)

// mockLLM is a deterministic, scripted model used by `init` and tests. It
// exercises the same agent loop, tool execution, usage, and event handling as
// a real model, but needs no credentials or network.
type mockLLM struct {
	mu    sync.Mutex
	steps []config.MockStep
	call  int
}

func newMockLLM(steps []config.MockStep) model.LLM {
	return &mockLLM{steps: append([]config.MockStep(nil), steps...)}
}

func (m *mockLLM) Name() string { return "mock" }

func (m *mockLLM) GenerateContent(_ context.Context, _ *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		m.mu.Lock()
		index := m.call
		m.call++
		m.mu.Unlock()

		step := config.MockStep{Final: "done"}
		if index < len(m.steps) {
			step = m.steps[index]
		}
		content := &genai.Content{Role: genai.RoleModel}
		if step.Tool != "" {
			args := step.Args
			if args == nil {
				args = map[string]any{}
			}
			content.Parts = []*genai.Part{{FunctionCall: &genai.FunctionCall{
				ID:   fmt.Sprintf("mock-call-%d", index+1),
				Name: step.Tool,
				Args: args,
			}}}
		} else {
			text := step.Final
			if text == "" {
				text = "done"
			}
			content.Parts = []*genai.Part{{Text: text}}
		}
		yield(&model.LLMResponse{
			Content: content,
			UsageMetadata: &genai.GenerateContentResponseUsageMetadata{
				PromptTokenCount:     1,
				CandidatesTokenCount: 1,
				TotalTokenCount:      2,
			},
			TurnComplete: true,
		}, nil)
	}
}
