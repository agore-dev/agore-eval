package graders

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestFileGrader(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "out.txt"), []byte("hello 42\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gc := &core.GradeContext{Workspace: dir}
	cases := []struct {
		name  string
		args  map[string]any
		value float64
	}{
		{"exists", map[string]any{"path": "out.txt"}, 1},
		{"contains", map[string]any{"path": "out.txt", "contains": "42"}, 1},
		{"contains fails", map[string]any{"path": "out.txt", "contains": "99"}, 0},
		{"equals", map[string]any{"path": "out.txt", "equals": "hello 42"}, 1},
		{"equals fails", map[string]any{"path": "out.txt", "equals": "nope"}, 0},
		{"regex", map[string]any{"path": "out.txt", "regex": `^hello \d+\s*$`}, 1},
		{"regex fails", map[string]any{"path": "out.txt", "regex": `^bye`}, 0},
		{"missing", map[string]any{"path": "missing.txt"}, 0},
	}
	for _, tc := range cases {
		s, err := (Builtin{Ref: "file", Args: tc.args}).Grade(context.Background(), gc)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if s.Value != tc.value {
			t.Fatalf("%s: score = %+v", tc.name, s)
		}
	}
}

func TestFileAliases(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "out.txt"), []byte("total 42"), 0o644); err != nil {
		t.Fatal(err)
	}
	gc := &core.GradeContext{Workspace: dir}
	for _, tc := range []struct {
		ref  string
		args map[string]any
	}{
		{"file_exists", map[string]any{"path": "out.txt"}},
		{"file_contains", map[string]any{"path": "out.txt", "text": "42"}},
		{"file_equals", map[string]any{"path": "out.txt", "text": "total 42"}},
	} {
		s, err := (Builtin{Ref: tc.ref, Args: tc.args}).Grade(context.Background(), gc)
		if err != nil {
			t.Fatalf("%s: %v", tc.ref, err)
		}
		if s.Value != 1 {
			t.Fatalf("%s: expected pass: %+v", tc.ref, s)
		}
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
		Trajectory: core.Trajectory{Steps: []core.Step{{
			Kind: core.StepToolCall,
			Seq:  7,
			Name: "read_file",
			Args: map[string]any{"path": "a.txt"},
		}}},
		Usage: core.Usage{InputTokens: 11, OutputTokens: 5, Steps: 2},
	}
	s, err := (Builtin{Ref: "command", Args: map[string]any{"command": []any{"./grader.sh"}}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 1 || s.Label != "pass" || s.Status != "scored" {
		t.Fatalf("unexpected score: %+v", s)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"final":"\\boxed{42}"`, `"answer":"42"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("request missing %q: %s", want, raw)
		}
	}
	var req struct {
		Trajectory []core.ToolCall `json:"trajectory"`
		Usage      core.Usage      `json:"usage"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	if len(req.Trajectory) != 1 || req.Trajectory[0].Name != "read_file" || req.Trajectory[0].Args["path"] != "a.txt" {
		t.Fatalf("trajectory = %+v", req.Trajectory)
	}
	if req.Usage.InputTokens != 11 || req.Usage.OutputTokens != 5 || req.Usage.Steps != 2 {
		t.Fatalf("usage = %+v", req.Usage)
	}
}

func TestCommandGraderExitCodes(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "grader.sh")
	gc := &core.GradeContext{Workspace: dir, BaseDir: dir, Result: &core.Result{}}
	run := func(body string) (core.Score, error) {
		if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		return (Builtin{Ref: "command", Args: map[string]any{"command": []any{"./grader.sh"}}}).Grade(context.Background(), gc)
	}

	s, err := run("#!/bin/sh\nexit 0\n")
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 1 || s.Label != "pass" || s.Rationale != "command exited with 0" {
		t.Fatalf("exit 0 score = %+v", s)
	}

	s, err = run("#!/bin/sh\nprintf 'done'\n")
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 1 || s.Label != "pass" {
		t.Fatalf("non-JSON stdout score = %+v", s)
	}

	s, err = run("#!/bin/sh\nprintf 'boom' >&2\nexit 3\n")
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 0 || s.Label != "fail" || s.Status != "scored" || !strings.Contains(s.Rationale, "boom") {
		t.Fatalf("exit 3 score = %+v", s)
	}

	if _, err = run("#!/bin/sh\nprintf '{\"value\":'\n"); err == nil {
		t.Fatal("expected invalid JSON error")
	}
	if _, err = (Builtin{Ref: "command", Args: map[string]any{"command": []any{"definitely-not-a-command-xyz"}}}).Grade(context.Background(), gc); err == nil {
		t.Fatal("expected start error")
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

func TestTrajectoryCrossTurnMCPCalls(t *testing.T) {
	gc := &core.GradeContext{
		Case: core.CaseSpec{Turns: []core.TurnSpec{
			{Input: "Store the value kept in memory.", Trajectory: []core.ExpectedToolCall{{
				Tool: "mcp:memory/set_value",
				Args: map[string]any{"value": "kept"},
			}}},
			{Input: "Read the value back.", Trajectory: []core.ExpectedToolCall{{
				Tool: "mcp:memory/get_value",
			}}},
		}},
		Records: []session.Record{
			{Type: session.TypeToolCall, Seq: 1, Turn: 1, Attrs: map[string]any{
				"gen_ai.tool.name": "mcp:memory/set_value", "gen_ai.tool.call.arguments": map[string]any{"value": "kept"},
			}},
			{Type: session.TypeToolCall, Seq: 2, Turn: 2, Attrs: map[string]any{
				"gen_ai.tool.name": "mcp:memory/get_value",
			}},
		},
	}
	s, err := (Builtin{Ref: "trajectory", Args: map[string]any{"match": "in_order"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 1 || s.Label != "pass" {
		t.Fatalf("score = %+v", s)
	}

	// A second turn that never calls get_value must fail the example's
	// per-turn expectation instead of passing on the first turn alone.
	gc.Records = gc.Records[:1]
	s, err = (Builtin{Ref: "trajectory", Args: map[string]any{"match": "in_order"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 0.5 || s.Label != "fail" || !strings.Contains(s.Rationale, "turn 2") {
		t.Fatalf("missing second-turn call score = %+v", s)
	}
}

func TestTrajectorySubsetAndMCPNames(t *testing.T) {
	gc := &core.GradeContext{
		Case: core.CaseSpec{Trajectory: []core.ExpectedToolCall{{
			Tool: "query",
			Args: map[string]any{
				"sql":   "$regex:^select .*",
				"table": "$contains:user",
			},
		}}},
		Records: []session.Record{
			{Type: session.TypeToolCall, Seq: 1, Attrs: map[string]any{
				"gen_ai.tool.name": "mcp:sqlite/query",
				"gen_ai.tool.call.arguments": map[string]any{
					"sql": "select * from t", "table": "users", "limit": float64(10),
				},
			}},
		},
	}
	s, err := (Builtin{Ref: "trajectory", Args: map[string]any{"match": "exact"}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 1 || s.Label != "pass" {
		t.Fatalf("subset/MCP score = %+v", s)
	}
}

func TestTrajectoryForbidden(t *testing.T) {
	gc := &core.GradeContext{
		Case: core.CaseSpec{Trajectory: []core.ExpectedToolCall{{Tool: "write_file"}}},
		Records: []session.Record{
			{Type: session.TypeToolCall, Seq: 1, Attrs: map[string]any{"gen_ai.tool.name": "write_file"}},
			{Type: session.TypeToolCall, Seq: 2, Attrs: map[string]any{"gen_ai.tool.name": "mcp:shell/run"}},
		},
	}
	s, err := (Builtin{Ref: "trajectory", Args: map[string]any{
		"match":     "any_order",
		"forbidden": []any{"run"},
	}}).Grade(context.Background(), gc)
	if err != nil {
		t.Fatal(err)
	}
	if s.Value != 0 || s.Label != "fail" || !strings.Contains(s.Rationale, "mcp:shell/run") {
		t.Fatalf("forbidden score = %+v", s)
	}
}

func TestValidateSpecRemovedScorers(t *testing.T) {
	for _, ref := range []string{"max_usd", "max_steps", "max_latency"} {
		err := ValidateSpec(core.GraderSpec{Ref: ref, Args: map[string]any{"value": 1}})
		if err == nil || !strings.Contains(err.Error(), "was removed") || !strings.Contains(err.Error(), "agent.limits") {
			t.Fatalf("%s: err = %v", ref, err)
		}
	}
	if err := ValidateSpec(core.GraderSpec{Ref: "file"}); err == nil || !strings.Contains(err.Error(), "args.path") {
		t.Fatalf("file without path: err = %v", err)
	}
	for _, ref := range []string{"exact", "regex", "file", "trajectory", "llm_judge", "command", "contains", "file_exists", "file_contains", "file_equals"} {
		if !Known(ref) {
			t.Fatalf("%s should be known", ref)
		}
	}
}

func TestRunSpecsUsesExplicitID(t *testing.T) {
	gc := &core.GradeContext{Case: core.CaseSpec{ID: "c"}, Final: "hello"}
	scores, err := RunSpecs(context.Background(), []core.GraderSpec{
		{ID: "unit_test", Ref: "contains", Args: map[string]any{"text": "hello"}},
	}, gc)
	if err != nil {
		t.Fatal(err)
	}
	if len(scores) != 1 || scores[0].GraderID != "unit_test" {
		t.Fatalf("scores = %+v", scores)
	}
}

// B10: missing expected values must fail clearly instead of comparing "<nil>".
func TestB10MissingExpectedDoesNotBecomeNilString(t *testing.T) {
	gc := &core.GradeContext{Case: core.CaseSpec{ID: "c"}, Final: "<nil>"}
	if _, err := (Builtin{Ref: "exact"}).Grade(context.Background(), gc); err == nil {
		t.Fatal("exact without value or expected.output should error")
	}
	if _, err := (Builtin{Ref: "contains"}).Grade(context.Background(), gc); err == nil {
		t.Fatal("contains without text or expected.contains should error")
	}
	scores, err := RunSpecs(context.Background(), []core.GraderSpec{{Ref: "exact"}}, gc)
	if err != nil || len(scores) != 1 || scores[0].Status != "error" || !strings.Contains(scores[0].Rationale, "missing") {
		t.Fatalf("scores = %+v err=%v", scores, err)
	}
}

// B12: canceled command graders are reported as canceled, not timed out.
func TestB12CommandGraderDistinguishesCanceledFromTimeout(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "grader.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nsleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	gc := &core.GradeContext{Workspace: dir, BaseDir: dir, Result: &core.Result{}}
	_, err := (Builtin{Ref: "command", Args: map[string]any{"command": []any{"./grader.sh"}}}).Grade(ctx, gc)
	if err == nil || !strings.Contains(err.Error(), "canceled") || strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err = %v, want canceled", err)
	}
}
