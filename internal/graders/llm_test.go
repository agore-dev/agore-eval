package graders

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/core"
)

type fakeJudgeClient struct {
	model  string
	prompt string
}

func (f *fakeJudgeClient) Judge(_ context.Context, req core.JudgeRequest) (core.JudgeResponse, error) {
	f.model = req.Model
	f.prompt = req.User
	return core.JudgeResponse{
		Text:  `{"score":0.8,"label":"pass","rationale":"good","evidence":["e1"]}`,
		Usage: core.Usage{InputTokens: 100, OutputTokens: 50},
	}, nil
}

type fakePricing struct{}

func (fakePricing) Cost(model string, inputTokens, outputTokens int) float64 {
	if model == "anthropic/claude-3-5-haiku-latest" {
		return 0.25
	}
	return 0
}

func TestLLMJudgeUsesInjectedClientAndModel(t *testing.T) {
	client := &fakeJudgeClient{}
	gc := &core.GradeContext{
		Case:    core.CaseSpec{Input: "injected client model selection"},
		Final:   "done",
		Judge:   client,
		Pricing: fakePricing{},
	}
	s, err := (Builtin{Ref: "llm_judge", Args: map[string]any{"model": "anthropic/claude-3-5-haiku-latest"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if client.model != "anthropic/claude-3-5-haiku-latest" || s.Status != "scored" || s.Value != 0.8 || s.CostUSD != 0.25 {
		t.Fatalf("model = %q score = %+v", client.model, s)
	}
}

func TestJudgeCacheKeyIncludesSamplingAndProvider(t *testing.T) {
	base := cacheKey("m", "http://a", "1", "prompt")
	if base == cacheKey("m", "http://a", "2", "prompt") || base == cacheKey("m", "http://b", "1", "prompt") {
		t.Fatal("cache key did not distinguish inputs")
	}
}

func TestLLMJudgeSkippedWhenUnconfigured(t *testing.T) {
	t.Setenv("AGORE_EVAL_JUDGE_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	gc := &core.GradeContext{Case: core.CaseSpec{Input: "do it"}, Final: "done"}
	s, err := (Builtin{Ref: "llm_judge"}).Grade(context.Background(), gc)
	if err != nil || s.Status != "skipped" {
		t.Fatalf("score = %+v err=%v", s, err)
	}

	missing := &core.GradeContext{
		Case: core.CaseSpec{Input: "unconfigured judge client"}, Final: "done",
		Judge: missingJudgeClient{},
	}
	s, err = (Builtin{Ref: "llm_judge"}).Grade(context.Background(), missing)
	if err != nil || s.Status != "skipped" || !strings.Contains(s.Rationale, "TEST_JUDGE_KEY") {
		t.Fatalf("score = %+v err=%v", s, err)
	}
}

type missingJudgeClient struct{}

func (missingJudgeClient) Judge(_ context.Context, _ core.JudgeRequest) (core.JudgeResponse, error) {
	return core.JudgeResponse{}, fmt.Errorf("%w: set TEST_JUDGE_KEY", core.ErrJudgeUnconfigured)
}

// B9: multi-turn cases must serialize every turn into TASK, not only Case.Input.
func TestB9JudgePromptIncludesAllTurns(t *testing.T) {
	client := &fakeJudgeClient{}
	gc := &core.GradeContext{
		Case: core.CaseSpec{Turns: []core.TurnSpec{
			{Input: "first turn question"},
			{Input: "second turn follow-up"},
		}},
		Final: "answer",
		Judge: client,
	}
	if _, err := (Builtin{Ref: "llm_judge"}).Grade(context.Background(), gc); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(client.prompt, "first turn question") || !strings.Contains(client.prompt, "second turn follow-up") {
		t.Fatalf("judge prompt missing turns:\n%s", client.prompt)
	}
}
