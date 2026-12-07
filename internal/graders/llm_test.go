package graders

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/core"
)

func TestLLMJudge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{\"score\":0.9,\"label\":\"pass\",\"rationale\":\"good\",\"evidence\":[\"e1\"]}"}}]}`)
	}))
	defer srv.Close()
	t.Setenv("AGORE_EVAL_JUDGE_BASE_URL", srv.URL)
	t.Setenv("AGORE_EVAL_JUDGE_MODEL", "judge-test")
	t.Setenv("AGORE_EVAL_JUDGE_API_KEY", "test-key")

	gc := &core.GradeContext{Case: core.CaseSpec{Input: "do it"}, Final: "done"}
	s, err := (Builtin{Ref: "llm_judge", Args: map[string]any{"rubric": "Be correct."}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "scored" || s.Value != 0.9 || s.Label != "pass" {
		t.Fatalf("score = %+v", s)
	}
}

func TestJudgeCacheKeyIncludesSamplingAndProvider(t *testing.T) {
	base := cacheKey("m", "http://a", "1", "prompt")
	if base == cacheKey("m", "http://a", "2", "prompt") {
		t.Fatal("samples must change the cache key")
	}
	if base == cacheKey("m", "http://b", "1", "prompt") {
		t.Fatal("provider base URL must change the cache key")
	}
	if base != cacheKey("m", "http://a", "1", "prompt") {
		t.Fatal("identical inputs should produce the same key")
	}
}

func TestLLMJudgeSkippedWithoutKey(t *testing.T) {
	t.Setenv("AGORE_EVAL_JUDGE_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	gc := &core.GradeContext{Case: core.CaseSpec{Input: "do it"}, Final: "done"}
	s, err := (Builtin{Ref: "llm_judge"}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "skipped" {
		t.Fatalf("score = %+v", s)
	}
}

type fakeJudgeClient struct {
	model string
}

func (f *fakeJudgeClient) Judge(_ context.Context, req core.JudgeRequest) (core.JudgeResponse, error) {
	f.model = req.Model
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
	s, err := (Builtin{Ref: "llm_judge", Args: map[string]any{
		"model": "anthropic/claude-3-5-haiku-latest",
	}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if client.model != "anthropic/claude-3-5-haiku-latest" {
		t.Fatalf("judge model = %q", client.model)
	}
	if s.Status != "scored" || s.Value != 0.8 || s.Label != "pass" || s.CostUSD != 0.25 {
		t.Fatalf("score = %+v", s)
	}
}

type missingJudgeClient struct{}

func (missingJudgeClient) Judge(_ context.Context, _ core.JudgeRequest) (core.JudgeResponse, error) {
	return core.JudgeResponse{}, fmt.Errorf("%w: set TEST_JUDGE_KEY", core.ErrJudgeUnconfigured)
}

func TestLLMJudgeSkippedWhenClientUnconfigured(t *testing.T) {
	gc := &core.GradeContext{
		Case:  core.CaseSpec{Input: "unconfigured judge client"},
		Final: "done",
		Judge: missingJudgeClient{},
	}
	s, err := (Builtin{Ref: "llm_judge"}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "skipped" || !strings.Contains(s.Rationale, "TEST_JUDGE_KEY") {
		t.Fatalf("score = %+v", s)
	}
}
