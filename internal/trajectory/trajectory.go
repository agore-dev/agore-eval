// Package trajectory derives observable tool-call trajectories from events and
// matches them against a reference.
package trajectory

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
)

const (
	AttrToolName   = "gen_ai.tool.name"
	AttrToolCallID = "gen_ai.tool.call.id"
	AttrToolArgs   = "gen_ai.tool.call.arguments"
	AttrToolResult = "gen_ai.tool.call.result"
)

// Build turns raw events into a normalized trajectory view. The event slice is
// the source of truth; no separate trajectory is persisted.
func Build(records []session.Record) core.Trajectory {
	t := core.Trajectory{Steps: make([]core.Step, 0, len(records))}
	for _, rec := range records {
		kind := core.StepKind(rec.Type)
		if rec.Type == session.TypeMessage {
			kind = core.StepMessage
		}
		step := core.Step{
			Kind:   kind,
			Turn:   rec.Turn,
			Status: rec.Status,
			Seq:    rec.Seq,
		}
		if rec.Attrs != nil {
			step.Name = attrString(rec.Attrs, AttrToolName)
			step.CallID = attrString(rec.Attrs, AttrToolCallID)
			step.Args = attrMap(rec.Attrs, AttrToolArgs)
			step.Result = attrMap(rec.Attrs, AttrToolResult)
		}
		t.Steps = append(t.Steps, step)
	}
	return t
}

// ToolCalls returns tool.call steps paired with their tool.result steps.
// Pairing uses the call id first and falls back to the first unmatched result
// with the same tool name after the call. Result order may differ from call
// order when the agent runs tools in parallel.
func ToolCalls(t core.Trajectory) []core.ToolCall {
	calls := make([]core.ToolCall, 0)
	byID := map[string]int{}
	for _, step := range t.Steps {
		if step.Kind != core.StepToolCall {
			continue
		}
		idx := len(calls)
		calls = append(calls, core.ToolCall{
			ID:      step.CallID,
			Name:    step.Name,
			Args:    cloneMap(step.Args),
			Turn:    step.Turn,
			CallSeq: step.Seq,
		})
		if step.CallID != "" {
			byID[step.CallID] = idx
		}
	}

	paired := make([]bool, len(calls))
	for _, step := range t.Steps {
		if step.Kind != core.StepToolResult {
			continue
		}
		idx := -1
		if step.CallID != "" {
			if i, ok := byID[step.CallID]; ok && !paired[i] {
				idx = i
			}
		}
		if idx < 0 {
			// A result without an id should prefer a call that also has no id.
			for i, call := range calls {
				if !paired[i] && call.ID == "" && call.Name == step.Name {
					idx = i
					break
				}
			}
		}
		if idx < 0 {
			for i, call := range calls {
				if !paired[i] && call.Name == step.Name {
					idx = i
					break
				}
			}
		}
		if idx < 0 {
			continue
		}
		paired[idx] = true
		calls[idx].Result = cloneMap(step.Result)
		calls[idx].Status = step.Status
	}
	return calls
}

// MatchMode selects how a reference trajectory is compared to the actual one.
type MatchMode string

const (
	MatchExact    MatchMode = "exact"
	MatchInOrder  MatchMode = "in_order"
	MatchAnyOrder MatchMode = "any_order"
)

// Diff describes why a trajectory did not match.
type Diff struct {
	Missing    []core.ExpectedToolCall `json:"missing,omitempty"`
	Extra      []core.ToolCall         `json:"extra,omitempty"`
	Mismatched []Mismatch              `json:"mismatched,omitempty"`
}

// Mismatch is an expected/actual pair that differs in name or arguments.
type Mismatch struct {
	Index    int                   `json:"index"`
	Expected core.ExpectedToolCall `json:"expected"`
	Actual   core.ToolCall         `json:"actual"`
}

// Empty reports whether the diff has no entries.
func (d Diff) Empty() bool {
	return len(d.Missing) == 0 && len(d.Extra) == 0 && len(d.Mismatched) == 0
}

// Match compares expected tool calls with actual ones.
func Match(expected []core.ExpectedToolCall, actual []core.ToolCall, mode MatchMode, ignoreArgs bool) (bool, Diff) {
	switch mode {
	case MatchExact:
		return matchExact(expected, actual, ignoreArgs)
	case MatchInOrder:
		return matchInOrder(expected, actual, ignoreArgs)
	case MatchAnyOrder:
		return matchAnyOrder(expected, actual, ignoreArgs)
	default:
		return false, Diff{}
	}
}

func matchExact(expected []core.ExpectedToolCall, actual []core.ToolCall, ignoreArgs bool) (bool, Diff) {
	if len(expected) != len(actual) {
		diff := Diff{}
		for i, e := range expected {
			if i >= len(actual) {
				diff.Missing = append(diff.Missing, e)
				continue
			}
			if !callEqual(e, actual[i], ignoreArgs) {
				diff.Mismatched = append(diff.Mismatched, Mismatch{Index: i, Expected: e, Actual: actual[i]})
			}
		}
		if len(actual) > len(expected) {
			diff.Extra = append(diff.Extra, actual[len(expected):]...)
		}
		return false, diff
	}
	var diff Diff
	for i, e := range expected {
		if !callEqual(e, actual[i], ignoreArgs) {
			diff.Mismatched = append(diff.Mismatched, Mismatch{Index: i, Expected: e, Actual: actual[i]})
		}
	}
	return diff.Empty(), diff
}

func matchInOrder(expected []core.ExpectedToolCall, actual []core.ToolCall, ignoreArgs bool) (bool, Diff) {
	diff := Diff{}
	pos := 0
	for i, e := range expected {
		found := false
		for pos < len(actual) {
			a := actual[pos]
			pos++
			if callEqual(e, a, ignoreArgs) {
				found = true
				break
			}
		}
		if !found {
			diff.Missing = append(diff.Missing, e)
			if i < len(actual) {
				diff.Mismatched = append(diff.Mismatched, Mismatch{Index: i, Expected: e, Actual: actual[i]})
			}
		}
	}
	if pos < len(actual) {
		diff.Extra = append(diff.Extra, actual[pos:]...)
	}
	return len(diff.Missing) == 0 && len(diff.Mismatched) == 0, diff
}

func matchAnyOrder(expected []core.ExpectedToolCall, actual []core.ToolCall, ignoreArgs bool) (bool, Diff) {
	diff := Diff{}
	used := make([]bool, len(actual))
	for _, e := range expected {
		found := false
		for j, a := range actual {
			if used[j] || !callEqual(e, a, ignoreArgs) {
				continue
			}
			used[j] = true
			found = true
			break
		}
		if !found {
			diff.Missing = append(diff.Missing, e)
		}
	}
	for i, a := range actual {
		if !used[i] {
			diff.Extra = append(diff.Extra, a)
		}
	}
	return len(diff.Missing) == 0, diff
}

func callEqual(expected core.ExpectedToolCall, actual core.ToolCall, ignoreArgs bool) bool {
	if !ToolNameMatches(expected.Tool, actual.Name) {
		return false
	}
	if ignoreArgs {
		return true
	}
	return matchArgs(expected.Args, actual.Args)
}

// ToolNameMatches reports whether an expected tool name refers to the actual
// call. A bare name such as "query" matches both the bare tool and any MCP
// tool with the same leaf name ("mcp:<server>/query"). A qualified name such as
// "mcp:sqlite/query" only matches that MCP tool.
func ToolNameMatches(expected, actual string) bool {
	expected = strings.TrimSpace(expected)
	if expected == actual {
		return true
	}
	if expected == "" || strings.HasPrefix(expected, "mcp:") || strings.Contains(expected, "/") {
		return false
	}
	_, leaf, ok := splitMCPTool(actual)
	return ok && leaf == expected
}

func splitMCPTool(name string) (server, tool string, ok bool) {
	rest := strings.TrimPrefix(name, "mcp:")
	if rest == name {
		return "", "", false
	}
	parts := strings.SplitN(rest, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// matchArgs applies subset matching: every expected key must be present in the
// actual arguments and satisfy its matcher, while extra actual keys are
// ignored. An empty expectation matches any arguments.
func matchArgs(expected, actual map[string]any) bool {
	for key, want := range expected {
		got, ok := actual[key]
		if !ok || !matchArgValue(want, got) {
			return false
		}
	}
	return true
}

func matchArgValue(expected, actual any) bool {
	if op, ok := expected.(string); ok {
		switch {
		case strings.HasPrefix(op, "$contains:"):
			return strings.Contains(fmt.Sprint(actual), strings.TrimPrefix(op, "$contains:"))
		case strings.HasPrefix(op, "$regex:"):
			re, err := regexp.Compile(strings.TrimPrefix(op, "$regex:"))
			if err != nil {
				return false
			}
			return re.MatchString(fmt.Sprint(actual))
		}
	}
	ab, errA := canonicalJSON(expected)
	bb, errB := canonicalJSON(actual)
	if errA != nil || errB != nil {
		return false
	}
	return bytes.Equal(ab, bb)
}

func canonicalJSON(v any) ([]byte, error) {
	return json.Marshal(normalize(v))
}

func normalize(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, value := range t {
			out[k] = normalize(value)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, value := range t {
			out[i] = normalize(value)
		}
		return out
	case int:
		return float64(t)
	case int32:
		return float64(t)
	case int64:
		return float64(t)
	case uint:
		return float64(t)
	case uint32:
		return float64(t)
	case uint64:
		return float64(t)
	case float32:
		return float64(t)
	default:
		return v
	}
}

func attrString(attrs map[string]any, key string) string {
	if v, ok := attrs[key]; ok {
		return fmt.Sprint(v)
	}
	return ""
}

func attrMap(attrs map[string]any, key string) map[string]any {
	v, ok := attrs[key]
	if !ok || v == nil {
		return nil
	}
	switch t := v.(type) {
	case map[string]any:
		return cloneMap(t)
	case string:
		if strings.TrimSpace(t) == "" {
			return nil
		}
		var out map[string]any
		if json.Unmarshal([]byte(t), &out) == nil {
			return out
		}
	}
	return map[string]any{"value": v}
}

func cloneMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
