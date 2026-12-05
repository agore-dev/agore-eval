package cli

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
)

func TestFailureRowIncludesReason(t *testing.T) {
	r := core.Result{
		CaseID: "case-1",
		Status: core.StatusError,
		Error:  "openai: call failed: OpenAI API error: 402 Payment Required",
	}
	row := failureRow(r)
	if len(row) != len(failureCols) {
		t.Fatalf("row has %d cells, want %d", len(row), len(failureCols))
	}
	if row[len(row)-1] != r.Error {
		t.Fatalf("reason = %q, want %q", row[len(row)-1], r.Error)
	}
}

func TestFailureTableFillsWidth(t *testing.T) {
	rows := []table.Row{{"! error", "case-1", "openai: call failed: 402 Payment Required"}}
	tv := newTableView(failureCols, rows, []int{0}, 80, 20)
	tv.setSize(80, 20)
	got := 0
	for _, line := range strings.Split(tv.View(), "\n") {
		got = max(got, lipgloss.Width(line))
	}
	if got != 80 {
		t.Fatalf("table width = %d, want 80", got)
	}
}

func TestConversationShowsFailureReason(t *testing.T) {
	const reason = "openai: call failed: OpenAI API error: 402 Payment Required"
	d := &detailState{
		turns:  []report.Turn{{Index: 1, Input: "the question"}},
		result: core.Result{Status: core.StatusError, Error: reason},
	}
	view := d.renderConv(80)
	if !strings.Contains(view, reason) {
		t.Fatalf("conversation missing error reason:\n%s", view)
	}
	if !strings.Contains(view, "  "+reason) {
		t.Fatalf("error reason not indented like an answer:\n%s", view)
	}
	if strings.Index(view, reason) < strings.Index(view, "the question") {
		t.Fatalf("error reason should sit at the bottom:\n%s", view)
	}
}

func TestExplorerRowIncludesMCP(t *testing.T) {
	r := core.Result{
		CaseID: "case-1",
		Status: core.StatusPassed,
		Cell:   core.Cell{Agent: "a", Model: "m", Skill: "none", MCP: "sqlite"},
	}
	row := explorerRow(r)
	if row[4] != "-" {
		t.Fatalf("skill = %q, want -", row[4])
	}
	if row[5] != "sqlite" {
		t.Fatalf("mcp = %q, want sqlite", row[5])
	}
}

func TestExplorerFilterByMCP(t *testing.T) {
	results := []core.Result{
		{CaseID: "case-1", Cell: core.Cell{Agent: "a", Model: "m", MCP: "sqlite"}},
		{CaseID: "case-2", Cell: core.Cell{Agent: "a", Model: "m", MCP: "none"}},
	}
	rows := []table.Row{explorerRow(results[0]), explorerRow(results[1])}
	tv := newTableView(explorerCols, rows, []int{0, 1}, 100, 20)
	tv.applyCriteria(filterCriteria{mcp: "sqlite"})
	if len(tv.refs) != 1 || tv.refs[0] != 0 {
		t.Fatalf("filtered refs = %v, want [0]", tv.refs)
	}
	if !strings.Contains(tv.criteriaBarText(), "mcp=sqlite") {
		t.Fatalf("criteria bar missing mcp: %q", tv.criteriaBarText())
	}
}

func TestFilterFormIncludesMCP(t *testing.T) {
	f := newFilterForm(filterCriteria{}, nil, nil, nil, []string{"sqlite"})
	if len(f.selects) != 5 {
		t.Fatalf("selects = %d, want 5", len(f.selects))
	}
	if f.selects[4].label != "MCP" || len(f.selects[4].options) != 2 {
		t.Fatalf("mcp select = %+v", f.selects[4])
	}
	f.selects[4].choice = 1
	if got := f.criteria().mcp; got != "sqlite" {
		t.Fatalf("criteria mcp = %q, want sqlite", got)
	}
}

func TestReportAppDoesNotAutoOpenFailures(t *testing.T) {
	cell := core.Cell{Agent: "a", Model: "m", Benchmark: "b"}
	results := []core.Result{{
		CaseID: "case-1",
		Cell:   cell,
		Trial:  1,
		Status: core.StatusError,
		Error:  "openai: call failed: 402 Payment Required",
	}}
	run := &core.Run{ID: "run_x", Evaluation: "b", Cells: []core.Cell{cell}, Trials: 1}
	m := newReportApp(run, report.Build(run, results), results, "", nil)
	if m.report.active != tabExplorer {
		t.Fatalf("active tab = %v, want explorer", m.report.active)
	}
}

func TestLayoutWidthsHidesSidebarWhenNarrow(t *testing.T) {
	main, side, show := layoutWidths(56)
	if show || side != 0 || main != 56 {
		t.Fatalf("narrow layout = %d/%d/%v", main, side, show)
	}
	main, side, show = layoutWidths(120)
	if !show || side != sidebarW || main != 120-sidebarW-2 {
		t.Fatalf("wide layout = %d/%d/%v", main, side, show)
	}
}

func TestResultDisplayScale(t *testing.T) {
	r := core.Result{
		CaseID: "case-1",
		Status: core.StatusPassed,
		Scores: []core.Score{{GraderID: "exact", Value: 0.656, Label: "pass", Status: "scored"}},
	}
	row := explorerRow(r)
	if row[6] != "65.6" {
		t.Fatalf("explorer mean = %q, want 65.6", row[6])
	}
	if summary := resultSummary(r); !strings.Contains(summary, "score 65.6") {
		t.Fatalf("result summary = %q", summary)
	}
}
