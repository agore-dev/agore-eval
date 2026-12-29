package graders

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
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

type scriptedJudgeClient struct {
	responses []string
	prompts   []string
	models    []string
}

func (s *scriptedJudgeClient) Judge(_ context.Context, req core.JudgeRequest) (core.JudgeResponse, error) {
	idx := len(s.prompts)
	s.prompts = append(s.prompts, req.User)
	s.models = append(s.models, req.Model)
	text := s.responses[len(s.responses)-1]
	if idx < len(s.responses) {
		text = s.responses[idx]
	}
	return core.JudgeResponse{Text: text, Usage: core.Usage{InputTokens: 10, OutputTokens: 5}}, nil
}

func TestParseJudgeVerdictTolerantExtraction(t *testing.T) {
	content := "Here is my evaluation:\n```json\n{\"score\":0.7,\"label\":\"pass\",\"rationale\":\"handles {braces} inside } strings\",\"evidence\":[\"e1\"]}\n```\nThanks for reading."
	s, err := parseJudgeVerdict(content)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 0.7 || s.Label != "pass" || !strings.Contains(s.Rationale, "{braces}") || len(s.Evidence) != 1 {
		t.Fatalf("score = %+v", s)
	}
	onlyObj, err := parseJudgeVerdict(`{"score":1.5,"rationale":"clamped"}`)
	if err != nil || onlyObj.Value != 1 || onlyObj.Label != "pass" {
		t.Fatalf("clamped = %+v err=%v", onlyObj, err)
	}
}

func TestLLMJudgeFormatCorrectionRetry(t *testing.T) {
	client := &scriptedJudgeClient{responses: []string{
		"Sorry, I think it is good.",
		`{"score":0.9,"label":"pass","rationale":"valid after retry","evidence":["e2"]}`,
	}}
	gc := &core.GradeContext{
		Case:  core.CaseSpec{Input: "format-retry-" + t.Name()},
		Final: "done",
		Judge: client,
	}
	s, err := (Builtin{Ref: "llm_judge", Args: map[string]any{"model": "retry-model"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if len(client.prompts) != 2 || s.Value != 0.9 || s.Status != "scored" {
		t.Fatalf("calls=%d score=%+v prompts=%v", len(client.prompts), s, client.prompts)
	}
	if !strings.Contains(client.prompts[1], "PREVIOUS REPLY") {
		t.Fatalf("correction prompt missing previous reply: %s", client.prompts[1])
	}
}

func TestLLMJudgeIncludeDiffAndFiles(t *testing.T) {
	ws := t.TempDir()
	writeWS := func(rel, body string) {
		t.Helper()
		p := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeWS("docs/guide.md", "Old guide\n")
	writeWS("docs/remove.md", "removed content\n")
	writeWS("docs/keep.md", "unchanged guide\n")
	sess, err := session.Create(t.TempDir(), session.Manifest{SessionID: "ses_judge_diff"})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	turn0, err := sess.Workspace.Snapshot(ws)
	if err != nil {
		t.Fatal(err)
	}
	recs := []session.Record{{Type: session.TypeWorkspaceSnapshot, Turn: 0, Attrs: map[string]any{session.AttrWorkspaceTree: turn0}}}
	writeWS("docs/guide.md", "New guide\nline2\n")
	if err := os.Remove(filepath.Join(ws, "docs", "remove.md")); err != nil {
		t.Fatal(err)
	}
	writeWS("docs/new.md", "brand new\n")
	writeWS("other.txt", "other body\n")
	writeWS("docs/big.md", strings.Repeat("x", judgeFilePerFileBytes+500))
	turn1, err := sess.Workspace.Snapshot(ws)
	if err != nil {
		t.Fatal(err)
	}
	recs = append(recs, session.Record{Type: session.TypeWorkspaceSnapshot, Turn: 2, Attrs: map[string]any{session.AttrWorkspaceTree: turn1}})
	client := &scriptedJudgeClient{responses: []string{`{"score":0.8,"label":"pass","rationale":"reviewed workspace","evidence":["docs/guide.md"]}`}}
	gc := &core.GradeContext{
		Case:      core.CaseSpec{Input: "workspace-review-" + t.Name()},
		Final:     "done",
		Workspace: ws,
		Session:   sess,
		Records:   recs,
		Judge:     client,
	}
	_, err = (Builtin{Ref: "llm_judge", Args: map[string]any{
		"model":         "judge-model",
		"include_diff":  true,
		"include_files": []any{"docs/**/*.md", "other.txt"},
	}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if len(client.prompts) != 1 {
		t.Fatalf("judge calls = %d", len(client.prompts))
	}
	prompt := client.prompts[0]
	for _, want := range []string{
		"WORKSPACE DIFF:", "A docs/new.md", "M docs/guide.md", "D docs/remove.md",
		"-Old guide", "+New guide", "--- docs/guide.md ---", "New guide",
		"--- docs/keep.md ---", "unchanged guide", "--- other.txt ---", "other body",
		"--- docs/big.md ---", "...[truncated]",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q:\n%s", want, prompt)
		}
	}
	if !strings.Contains(prompt, "-removed content") {
		t.Fatalf("deleted file diff content missing:\n%s", prompt)
	}
	filesSection := prompt[strings.Index(prompt, "WORKSPACE FILES:"):]
	if strings.Contains(filesSection, "removed content") {
		t.Fatalf("deleted file must not appear in include_files section:\n%s", filesSection)
	}
}
