package graders

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
)

func TestExactContains(t *testing.T) {
	gc := &core.GradeContext{Case: core.CaseSpec{ID: "c"}, Final: "hello world"}
	s, err := (Builtin{Ref: "contains", Args: map[string]any{"text": "world"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 1 || s.Label != "pass" {
		t.Fatalf("unexpected score: %+v", s)
	}
	s, _ = (Builtin{Ref: "exact", Args: map[string]any{"value": "nope"}}).Grade(context.Background(), gc)
	if s.Value != 0 || s.Label != "fail" {
		t.Fatalf("unexpected score: %+v", s)
	}
}

func TestFileContains(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "out.txt"), []byte("total 42"), 0o644); err != nil {
		t.Fatal(err)
	}
	gc := &core.GradeContext{Workspace: dir}
	s, err := (Builtin{Ref: "file_contains", Args: map[string]any{"path": "out.txt", "text": "42"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 1 {
		t.Fatalf("expected pass: %+v", s)
	}
}

func TestCommandGrader(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "grader.sh")
	body := "#!/bin/sh\ncat > request.json\nprintf '%s' '{\"value\":1,\"label\":\"pass\",\"status\":\"scored\",\"rationale\":\"ok\"}'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	gc := &core.GradeContext{
		Case:      core.CaseSpec{ID: "c", Expected: map[string]any{"answer": "42"}},
		Final:     `\boxed{42}`,
		Result:    &core.Result{Answer: "42"},
		Workspace: dir,
		BaseDir:   dir,
	}
	s, err := (Builtin{Ref: "command", Args: map[string]any{"command": []any{"./grader.sh"}}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 1 || s.Label != "pass" || s.Status != "scored" {
		t.Fatalf("unexpected score: %+v", s)
	}
	req, err := os.ReadFile(filepath.Join(dir, "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"final":"\\boxed{42}"`, `"answer":"42"`, `"answer":"42"`} {
		if !strings.Contains(string(req), want) {
			t.Fatalf("request missing %q: %s", want, req)
		}
	}
}

func TestCommandGraderErrors(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "grader.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gc := &core.GradeContext{Workspace: dir, BaseDir: dir, Result: &core.Result{}}
	_, err := (Builtin{Ref: "command", Args: map[string]any{"command": []any{"./grader.sh"}}}).Grade(context.Background(), gc)
	if err == nil {
		t.Fatal("expected exit error")
	}
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'not json'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = (Builtin{Ref: "command", Args: map[string]any{"command": []any{"./grader.sh"}}}).Grade(context.Background(), gc)
	if err == nil {
		t.Fatal("expected JSON error")
	}
}

func TestTrajectory(t *testing.T) {
	gc := &core.GradeContext{
		Case: core.CaseSpec{Trajectory: []core.ExpectedToolCall{
			{Tool: "read_file", Args: map[string]any{"path": "a.txt"}},
			{Tool: "write_file"},
		}},
		Records: []session.Record{
			{Type: session.TypeToolCall, Seq: 1, Attrs: map[string]any{
				"gen_ai.tool.name": "read_file", "gen_ai.tool.call.arguments": map[string]any{"path": "a.txt"},
			}},
			{Type: session.TypeToolCall, Seq: 2, Attrs: map[string]any{"gen_ai.tool.name": "list_dir"}},
			{Type: session.TypeToolCall, Seq: 3, Attrs: map[string]any{"gen_ai.tool.name": "write_file"}},
		},
	}
	s, err := (Builtin{Ref: "trajectory", Args: map[string]any{"match": "in_order"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 1 || s.Label != "pass" {
		t.Fatalf("score = %+v", s)
	}

	s, err = (Builtin{Ref: "trajectory", Args: map[string]any{"match": "exact"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 0 || s.Label != "fail" {
		t.Fatalf("exact score = %+v", s)
	}
}

func TestTrajectoryPerTurnThreshold(t *testing.T) {
	gc := &core.GradeContext{
		Case: core.CaseSpec{Turns: []core.TurnSpec{
			{Input: "one", Trajectory: []core.ExpectedToolCall{{Tool: "read_file"}}},
			{Input: "two", Trajectory: []core.ExpectedToolCall{{Tool: "write_file"}}},
		}},
		Records: []session.Record{
			{Type: session.TypeToolCall, Seq: 1, Turn: 1, Attrs: map[string]any{"gen_ai.tool.name": "read_file"}},
			{Type: session.TypeToolCall, Seq: 2, Turn: 2, Attrs: map[string]any{"gen_ai.tool.name": "list_dir"}},
		},
	}
	s, err := (Builtin{Ref: "trajectory", Args: map[string]any{"match": "exact"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 0.5 || s.Label != "fail" {
		t.Fatalf("score = %+v", s)
	}
	s, err = (Builtin{Ref: "trajectory", Args: map[string]any{"match": "exact", "threshold": 0.5}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 0.5 || s.Label != "pass" {
		t.Fatalf("threshold score = %+v", s)
	}
}
