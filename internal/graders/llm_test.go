package graders

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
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

	gc := &core.GradeContext{Case: core.CaseSpec{Turns: []core.TurnSpec{{Input: "do it"}}}, Final: "done"}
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
	gc := &core.GradeContext{Case: core.CaseSpec{Turns: []core.TurnSpec{{Input: "do it"}}}, Final: "done"}
	s, err := (Builtin{Ref: "llm_judge"}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != "skipped" {
		t.Fatalf("score = %+v", s)
	}
}
