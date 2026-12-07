package trajectory

import (
	"testing"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
)

func call(name string, args map[string]any) core.ExpectedToolCall {
	return core.ExpectedToolCall{Tool: name, Args: args}
}

func actual(name string, args map[string]any) core.ToolCall {
	return core.ToolCall{Name: name, Args: args}
}

func TestMatchModes(t *testing.T) {
	exp := []core.ExpectedToolCall{call("read_file", nil), call("write_file", nil)}
	act := []core.ToolCall{actual("read_file", nil), actual("list_dir", nil), actual("write_file", nil)}

	if ok, _ := Match(exp, act, MatchExact, false); ok {
		t.Fatal("exact should reject an extra call")
	}
	if ok, diff := Match(exp, act, MatchInOrder, false); !ok {
		t.Fatalf("in_order should allow extra calls: %+v", diff)
	}
	if ok, diff := Match(exp, act, MatchAnyOrder, false); !ok {
		t.Fatalf("any_order should allow extra calls: %+v", diff)
	}

	reordered := []core.ToolCall{actual("write_file", nil), actual("read_file", nil)}
	if ok, _ := Match(exp, reordered, MatchInOrder, false); ok {
		t.Fatal("in_order should reject reordered calls")
	}
	if ok, diff := Match(exp, reordered, MatchAnyOrder, false); !ok {
		t.Fatalf("any_order should accept reordered calls: %+v", diff)
	}
}

func TestMatchArgs(t *testing.T) {
	exp := []core.ExpectedToolCall{call("read_file", map[string]any{"path": "a.txt", "line": 1})}
	act := []core.ToolCall{actual("read_file", map[string]any{"path": "a.txt", "line": float64(1)})}
	if ok, diff := Match(exp, act, MatchExact, false); !ok {
		t.Fatalf("numeric args should normalize: %+v", diff)
	}
	act[0].Args["path"] = "b.txt"
	if ok, _ := Match(exp, act, MatchExact, false); ok {
		t.Fatal("different args should not match")
	}
	if ok, _ := Match(exp, act, MatchExact, true); !ok {
		t.Fatal("ignore_args should ignore different args")
	}
}

func TestSubsetArgsAndOperators(t *testing.T) {
	exp := []core.ExpectedToolCall{call("query", map[string]any{
		"path": "$contains:txt",
		"sql":  "$regex:^select .*",
		"line": 1,
	})}
	act := []core.ToolCall{actual("query", map[string]any{
		"path": "a.txt",
		"sql":  "select * from t",
		"line": float64(1),
		"mode": "read",
	})}
	if ok, diff := Match(exp, act, MatchExact, false); !ok {
		t.Fatalf("subset args should match: %+v", diff)
	}
	delete(act[0].Args, "mode")
	if ok, _ := Match(exp, act, MatchExact, false); !ok {
		t.Fatal("extra actual args must be ignored")
	}
	act[0].Args["sql"] = "delete from t"
	if ok, _ := Match(exp, act, MatchExact, false); ok {
		t.Fatal("regex operator should reject a non-matching value")
	}
	act[0].Args["sql"] = "select 1"
	act[0].Args["path"] = "a.md"
	if ok, _ := Match(exp, act, MatchExact, false); ok {
		t.Fatal("contains operator should reject a non-matching value")
	}
	if ok, _ := Match([]core.ExpectedToolCall{call("query", map[string]any{"sql": "$regex:("})}, act, MatchExact, false); ok {
		t.Fatal("invalid regex must not match")
	}
}

func TestMCPToolNameMatching(t *testing.T) {
	cases := []struct {
		expected string
		actual   string
		want     bool
	}{
		{"query", "query", true},
		{"query", "mcp:sqlite/query", true},
		{"query", "mcp:pg/query", true},
		{"query", "mcp:sqlite/exec", false},
		{"mcp:sqlite/query", "mcp:sqlite/query", true},
		{"mcp:sqlite/query", "mcp:pg/query", false},
		{"mcp:sqlite/query", "query", false},
	}
	for _, tc := range cases {
		if got := ToolNameMatches(tc.expected, tc.actual); got != tc.want {
			t.Fatalf("ToolNameMatches(%q, %q) = %v, want %v", tc.expected, tc.actual, got, tc.want)
		}
	}
}

func TestToolCallsPairByIDAndName(t *testing.T) {
	events := []session.Record{
		{Type: session.TypeToolCall, Seq: 1, Turn: 1, Attrs: map[string]any{
			"gen_ai.tool.name": "read_file", "gen_ai.tool.call.id": "c1",
			"gen_ai.tool.call.arguments": map[string]any{"path": "a"},
		}},
		{Type: session.TypeToolCall, Seq: 2, Turn: 1, Attrs: map[string]any{
			"gen_ai.tool.name": "read_file",
		}},
		{Type: session.TypeToolResult, Seq: 3, Turn: 1, Attrs: map[string]any{
			"gen_ai.tool.name": "read_file", "gen_ai.tool.call.result": map[string]any{"output": "b"},
		}},
		{Type: session.TypeToolResult, Seq: 4, Turn: 1, Attrs: map[string]any{
			"gen_ai.tool.name": "read_file", "gen_ai.tool.call.id": "c1",
			"gen_ai.tool.call.result": map[string]any{"output": "a"},
		}},
	}
	calls := ToolCalls(Build(events))
	if len(calls) != 2 {
		t.Fatalf("calls = %+v", calls)
	}
	if calls[0].Result["output"] != "a" || calls[1].Result["output"] != "b" {
		t.Fatalf("pairing = %+v", calls)
	}
}

func TestInvalidMode(t *testing.T) {
	if ok, _ := Match(nil, nil, MatchMode("nope"), false); ok {
		t.Fatal("unknown mode should not match")
	}
}
