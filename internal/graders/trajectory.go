package graders

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/trajectory"
)

type trajectoryGroup struct {
	turn     int
	expected []core.ExpectedToolCall
}

// gradeTrajectory matches the case reference trajectory against observable
// tool calls. Multi-turn cases with per-turn expectations are scored per turn
// and aggregated with the configured threshold.
func gradeTrajectory(gc *core.GradeContext, args map[string]any) (core.Score, error) {
	score := core.Score{
		GraderID:   "trajectory",
		Kind:       string(core.GraderProgrammatic),
		Dimension:  "trajectory",
		Status:     "scored",
		Confidence: 1,
	}
	mode := trajectory.MatchMode(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(argString(args, "match"))), "-", "_"))
	if mode == "" {
		return score, fmt.Errorf("trajectory requires args.match (exact, in_order, any_order)")
	}
	ignoreArgs, _ := args["ignore_args"].(bool)
	threshold, err := thresholdArg(args)
	if err != nil {
		return score, err
	}

	tr := gc.Trajectory
	if len(tr.Steps) == 0 {
		tr = trajectory.Build(gc.Records)
	}
	actual := trajectory.ToolCalls(tr)

	// Forbidden tools are checked against the whole observable trajectory,
	// even when the case defines no expected calls.
	if forbidden := argStrings(args, "forbidden"); len(forbidden) > 0 {
		var violations []string
		for _, call := range actual {
			for _, name := range forbidden {
				if trajectory.ToolNameMatches(name, call.Name) {
					violations = append(violations, call.Name)
					break
				}
			}
		}
		if len(violations) > 0 {
			score.Value = 0
			score.Label = "fail"
			score.Rationale = "forbidden tool called: " + strings.Join(violations, ", ")
			return score, nil
		}
	}

	groups := expectedGroups(gc.Case)
	if len(groups) == 0 {
		score.Status = "skipped"
		score.Label = "skipped"
		score.Rationale = "case has no trajectory expectation"
		return score, nil
	}

	matched := 0
	var failures []string
	for _, group := range groups {
		calls := actual
		if group.turn > 0 {
			calls = filterTurn(actual, group.turn)
		}
		ok, diff := trajectory.Match(group.expected, calls, mode, ignoreArgs)
		if ok {
			matched++
			continue
		}
		label := fmt.Sprintf("turn %d", group.turn)
		if group.turn == 0 {
			label = "trajectory"
		}
		failures = append(failures, label+": "+diffText(group.expected, calls, diff))
	}

	score.Value = float64(matched) / float64(len(groups))
	score.Label = "pass"
	if score.Value < threshold {
		score.Label = "fail"
	}
	score.Rationale = fmt.Sprintf("%s matched %d/%d turn expectations", mode, matched, len(groups))
	if len(failures) > 0 {
		score.Rationale += "; " + strings.Join(failures, "; ")
	}
	for _, call := range actual {
		if call.CallSeq != 0 {
			score.Evidence = append(score.Evidence, fmt.Sprintf("seq:%d", call.CallSeq))
		}
	}
	return score, nil
}

func thresholdArg(args map[string]any) (float64, error) {
	v, ok := args["threshold"]
	if !ok || v == nil || fmt.Sprint(v) == "" {
		return 1, nil
	}
	f, err := strconv.ParseFloat(fmt.Sprint(v), 64)
	if err != nil || f < 0 || f > 1 {
		return 0, fmt.Errorf("trajectory: args.threshold must be between 0 and 1")
	}
	return f, nil
}

func expectedGroups(c core.CaseSpec) []trajectoryGroup {
	if len(c.Trajectory) > 0 {
		return []trajectoryGroup{{expected: c.Trajectory}}
	}
	var out []trajectoryGroup
	for i, turn := range c.CaseTurns() {
		if len(turn.Trajectory) == 0 {
			continue
		}
		out = append(out, trajectoryGroup{turn: i + 1, expected: turn.Trajectory})
	}
	return out
}

func filterTurn(calls []core.ToolCall, turn int) []core.ToolCall {
	out := make([]core.ToolCall, 0, len(calls))
	for _, call := range calls {
		if call.Turn == turn {
			out = append(out, call)
		}
	}
	return out
}

func diffText(expected []core.ExpectedToolCall, actual []core.ToolCall, diff trajectory.Diff) string {
	parts := []string{fmt.Sprintf("matched %d/%d", len(expected)-len(diff.Missing), len(expected))}
	if len(diff.Missing) > 0 {
		parts = append(parts, "missing: "+expectedNames(diff.Missing))
	}
	if len(diff.Mismatched) > 0 {
		m := diff.Mismatched[0]
		parts = append(parts, fmt.Sprintf("expected %s, got %s", m.Expected.Tool, m.Actual.Name))
	}
	if len(diff.Extra) > 0 {
		parts = append(parts, "extra: "+actualNames(diff.Extra))
	}
	return strings.Join(parts, ", ")
}

func expectedNames(calls []core.ExpectedToolCall) string {
	names := make([]string, 0, len(calls))
	for _, call := range calls {
		names = append(names, call.Tool)
	}
	return strings.Join(names, ", ")
}

func actualNames(calls []core.ToolCall) string {
	names := make([]string, 0, len(calls))
	for _, call := range calls {
		names = append(names, call.Name)
	}
	return strings.Join(names, ", ")
}
