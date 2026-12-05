package cli

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
)

func TestOverviewChartsOnly(t *testing.T) {
	cells := []core.Cell{
		{Agent: "a", Model: "mock", Benchmark: "overview"},
		{Agent: "b", Model: "mock", Benchmark: "overview"},
	}
	var results []core.Result
	for _, cell := range cells {
		for i := 0; i < 3; i++ {
			status := core.StatusPassed
			score := core.Score{GraderID: "exact", Kind: "programmatic", Value: 1, Label: "pass", Status: "scored"}
			if i > 0 {
				status = core.StatusFailed
				score.Value = 0
				score.Label = "fail"
			}
			results = append(results, core.Result{
				ID:     cell.Label() + "-" + string(rune('a'+i)),
				CaseID: "case-" + string(rune('a'+i)),
				Cell:   cell,
				Trial:  1,
				Status: status,
				Usage:  core.Usage{LatencyMS: int64(50 + i*10)},
				Scores: []core.Score{score},
			})
		}
	}
	run := &core.Run{ID: "run_overview", Evaluation: "overview", Cells: cells, Trials: 1}
	summary := report.Build(run, results)

	for _, size := range [][2]int{{80, 19}, {120, 40}} {
		state := newReportState(run, summary, results, "", nil, size[0], size[1])
		view := state.overviewView(size[0], size[1])
		if lines := strings.Count(view, "\n") + 1; lines > size[1] {
			t.Fatalf("overview at %dx%d rendered %d lines:\n%s", size[0], size[1], lines, view)
		}
		if got := lipgloss.Width(state.statTiles(summary, size[0])); got != size[0] {
			t.Fatalf("stat tiles at %dx%d width %d, want %d", size[0], size[1], got, size[0])
		}
		for _, want := range []string{"PASS", "cell outcomes", "CASES"} {
			if !strings.Contains(view, want) {
				t.Fatalf("overview at %dx%d missing %q:\n%s", size[0], size[1], want, view)
			}
		}
		if strings.Contains(view, "SCORERS") || strings.Contains(view, "FAILURES") {
			t.Fatalf("overview at %dx%d contains a text table:\n%s", size[0], size[1], view)
		}
	}
}

func TestOverviewLargeCharts(t *testing.T) {
	var cells []core.Cell
	for _, agent := range []string{"a", "b", "c"} {
		cells = append(cells, core.Cell{Agent: agent, Model: "mock", Benchmark: "overview"})
	}
	var results []core.Result
	for _, cell := range cells {
		for i := 0; i < 8; i++ {
			status := core.StatusPassed
			score := core.Score{GraderID: "exact", Kind: "programmatic", Value: 1, Label: "pass", Status: "scored"}
			if i%3 == 0 {
				status = core.StatusFailed
				score.Value = 0
				score.Label = "fail"
			}
			results = append(results, core.Result{
				ID:     cell.Label() + "-" + string(rune('a'+i)),
				CaseID: "case-" + string(rune('a'+i)),
				Cell:   cell,
				Trial:  1,
				Status: status,
				Usage:  core.Usage{LatencyMS: int64(50 + i*10)},
				Scores: []core.Score{score},
			})
		}
	}
	run := &core.Run{ID: "run_large", Evaluation: "overview", Cells: cells, Trials: 1}
	summary := report.Build(run, results)
	state := newReportState(run, summary, results, "", nil, 120, 40)
	view := state.overviewView(120, 40)
	for _, want := range []string{"AGENT", "cell outcomes", "cost_usd by cell"} {
		if !strings.Contains(view, want) {
			t.Fatalf("large overview missing %q:\n%s", want, view)
		}
	}
}

func TestOverviewWithoutVariableAxis(t *testing.T) {
	cell := core.Cell{Agent: "a", Model: "mock", Benchmark: "overview"}
	results := []core.Result{{CaseID: "case-1", Cell: cell, Trial: 1, Status: core.StatusPassed}}
	run := &core.Run{ID: "run_one", Evaluation: "overview", Cells: []core.Cell{cell}, Trials: 1}
	summary := report.Build(run, results)
	state := newReportState(run, summary, results, "", nil, 80, 19)
	view := state.overviewView(80, 19)
	if strings.Contains(view, "CELL") {
		t.Fatalf("Overview fell back to a CELL column:\n%s", view)
	}
	if !strings.Contains(view, "CASES") {
		t.Fatalf("Overview missing CASES bar:\n%s", view)
	}
}

func TestCaseBarWidth(t *testing.T) {
	state := &reportState{results: []core.Result{{CaseID: "a", Cell: core.Cell{Agent: "a"}, Status: core.StatusPassed}}}
	for _, n := range []int{1, 3, 40} {
		cases := make([]string, n)
		for i := range cases {
			cases[i] = "case-" + string(rune('a'+i))
		}
		for _, width := range []int{1, 7, 37} {
			if got := lipgloss.Width(state.caseBar("agent=a", cases, width)); got != width {
				t.Fatalf("caseBar n=%d width=%d rendered width %d", n, width, got)
			}
		}
	}
}

func TestFormatScoreUsesDisplayScale(t *testing.T) {
	if got := formatScore(0.656); got != "65.6" {
		t.Fatalf("formatScore(0.656) = %q, want 65.6", got)
	}
}

func TestVariableAxesIncludesMCP(t *testing.T) {
	cells := []report.CellSummary{
		{Cell: core.Cell{Agent: "a", MCP: "none"}},
		{Cell: core.Cell{Agent: "a", MCP: "sqlite"}},
	}
	axes := variableAxes(cells)
	var names []string
	for _, ax := range axes {
		names = append(names, ax.name)
	}
	got := strings.Join(names, ",")
	if !strings.Contains(got, "MCP") {
		t.Fatalf("axes = %v, want MCP", names)
	}
	if axes[len(axes)-1].value(core.Cell{MCP: "none"}) != "-" {
		t.Fatal("mcp none should render as -")
	}
}
