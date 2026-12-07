// Report screen: Overview (properties and bar charts), Explorer (all results grouped by cell),
// and Failures. Tables are custom components (tui_table.go) with full-row selection,
// grouped second-level headers and `/` dimension filtering.
package cli

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/x/nerdfont"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/ui"
)

const (
	tabOverview = iota
	tabExplorer
	tabFailures
)

// reportTabs are the report views; icon is a Nerd Font glyph and fallback is for terminals without Nerd Font
// (selected automatically through nerdfont.Glyph).
var reportTabs = []struct {
	name     string
	icon     string
	fallback string
}{
	{"Overview", "\uf080", "▦"},
	{"Explorer", "\uf0c0", "☰"},
	{"Failures", "\uf071", "⚠"},
}

var explorerCols = []table.Column{
	{Title: "STATUS", Width: 9},
	{Title: "CASE", Width: 22},
	{Title: "AGENT", Width: 14},
	{Title: "MODEL", Width: 16},
	{Title: "SKILL", Width: 7},
	{Title: "MCP", Width: 12},
	{Title: "SCORE", Width: 7},
	{Title: "LATENCY", Width: 9},
	{Title: "COST", Width: 9},
	{Title: "TRIAL", Width: 5},
}

var failureCols = []table.Column{
	{Title: "STATUS", Width: 9},
	{Title: "CASE", Width: 26},
	{Title: "REASON", Width: 60},
}

type reportState struct {
	run     *core.Run
	summary *report.Summary
	results []core.Result
	fullMD  string
	cases   map[string]core.CaseSpec
	errMsg  string

	active int

	explorer *tableView
	failures *tableView

	// selectedCell is the Overview cell bar cursor (j/k move, enter drills down).
	selectedCell int
}

func newReportState(run *core.Run, summary *report.Summary, results []core.Result, fullMD string, cases map[string]core.CaseSpec, w, h int) *reportState {
	s := &reportState{run: run, summary: summary, results: results, fullMD: fullMD, cases: cases}
	rows, refs := buildTableRows(results)
	failRows, failRefs := buildFailureRows(results)
	s.explorer = newTableView(explorerCols, rows, refs, w, h)
	s.failures = newTableView(failureCols, failRows, failRefs, w, h)
	s.failures.filterDims = []int{0, -1, -1, -1}
	s.resize(w, h)
	return s
}

// buildTableRows builds flat data rows and matching result indexes.
func buildTableRows(results []core.Result) ([]table.Row, []int) {
	rows := make([]table.Row, 0, len(results))
	refs := make([]int, 0, len(results))
	for i, r := range results {
		rows = append(rows, explorerRow(r))
		refs = append(refs, i)
	}
	return rows, refs
}

func buildFailureRows(results []core.Result) ([]table.Row, []int) {
	rows := make([]table.Row, 0, len(results))
	refs := make([]int, 0, len(results))
	for i, r := range results {
		if r.Status != core.StatusFailed && r.Status != core.StatusError && r.Status != core.StatusSkipped {
			continue
		}
		rows = append(rows, failureRow(r))
		refs = append(refs, i)
	}
	return rows, refs
}

func failureRow(r core.Result) table.Row {
	return table.Row{
		statusGlyph(r.Status) + " " + string(r.Status),
		r.CaseID,
		resultFailureReason(r),
	}
}

func resultFailureReason(r core.Result) string {
	if r.Error != "" {
		return firstLogLine(r.Error)
	}
	for _, sc := range r.Scores {
		if sc.Status == "error" || sc.Label == "fail" {
			if sc.Rationale != "" {
				return firstLogLine(sc.Rationale)
			}
			return sc.GraderID
		}
	}
	return string(r.Status)
}

func explorerRow(r core.Result) table.Row {
	skill := r.Cell.Skill
	if skill == "" || skill == "none" {
		skill = "-"
	}
	mcp := r.Cell.MCP
	if mcp == "" || mcp == "none" {
		mcp = "-"
	}
	return table.Row{
		statusGlyph(r.Status) + " " + string(r.Status),
		r.CaseID,
		r.Cell.Agent,
		r.Cell.Model,
		skill,
		mcp,
		fmt.Sprintf("%.1f", resultMeanScore(r)*100),
		fmt.Sprintf("%d ms", r.Usage.LatencyMS),
		fmt.Sprintf("$%.4f", r.Usage.CostUSD),
		fmt.Sprint(r.Trial),
	}
}

func (s *reportState) setActive(i int) {
	s.active = min(max(0, i), len(reportTabs)-1)
}

func (s *reportState) resize(w, h int) {
	tw, th := max(40, w), max(6, h-1)
	s.explorer.setSize(tw, th)
	s.failures.setSize(tw, th)
}

// activeTable returns the active table (Overview has none).
func (s *reportState) activeTable() *tableView {
	switch s.active {
	case tabExplorer:
		return s.explorer
	case tabFailures:
		return s.failures
	}
	return nil
}

// View renders the current view body; the app assembles the frame, header, tab row and key bar.
func (s *reportState) View(w, h int) string {
	switch s.active {
	case tabOverview:
		return s.overviewView(w, h)
	case tabExplorer:
		return s.explorer.View()
	case tabFailures:
		return s.failures.View()
	}
	return ""
}

// TabsRow renders the tab row (filter or flash status on the right).
func (s *reportState) TabsRow(w int, status string) string {
	tabs := make([]string, len(reportTabs))
	for i, tab := range reportTabs {
		label := fmt.Sprintf("%s %s", nerdfont.Glyph(tab.icon, tab.fallback), tab.name)
		if i == s.active {
			tabs[i] = ui.Header.Render("[" + label + "]")
		} else {
			tabs[i] = ui.Render(ui.Dim, label)
		}
	}
	right := status
	if right == "" {
		if at := s.activeTable(); at != nil {
			right = at.criteriaBarText()
		}
	}
	return tabsRow(strings.Join(tabs, "  "), right, w)
}

// selectedCellSummary returns the cell summary at the cursor (Overview drill-down entry).
func (s *reportState) selectedCellSummary() (*report.CellSummary, bool) {
	if s.summary == nil || s.selectedCell < 0 || s.selectedCell >= len(s.summary.Cells) {
		return nil, false
	}
	cs := &s.summary.Cells[s.selectedCell]
	return cs, true
}

// moveCellCursor moves the Overview cell cursor up/down (wrapping).
func (s *reportState) moveCellCursor(delta int) {
	if s.summary == nil || len(s.summary.Cells) == 0 {
		return
	}
	n := len(s.summary.Cells)
	s.selectedCell = (s.selectedCell + delta%n + n) % n
}

// selectedResult returns the result for the selected row.
func (s *reportState) selectedResult() (core.Result, bool) {
	at := s.activeTable()
	if at == nil {
		return core.Result{}, false
	}
	ref := at.selectedRef()
	if ref < 0 || ref >= len(s.results) {
		return core.Result{}, false
	}
	return s.results[ref], true
}

// distinct returns deduplicated dimension values seen in results (for filter form options).
func (s *reportState) distinct() (agents, models, skills, mcps []string) {
	seenA, seenM, seenS, seenC := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, r := range s.results {
		if v := r.Cell.Agent; v != "" && !seenA[v] {
			seenA[v] = true
			agents = append(agents, v)
		}
		if v := r.Cell.Model; v != "" && !seenM[v] {
			seenM[v] = true
			models = append(models, v)
		}
		if v := r.Cell.Skill; v != "" && v != "none" && !seenS[v] {
			seenS[v] = true
			skills = append(skills, v)
		}
		if v := r.Cell.MCP; v != "" && v != "none" && !seenC[v] {
			seenC[v] = true
			mcps = append(mcps, v)
		}
	}
	sort.Strings(agents)
	sort.Strings(models)
	sort.Strings(skills)
	sort.Strings(mcps)
	return agents, models, skills, mcps
}

// exportReport writes the current run to a file in the current directory and returns a status line.
func exportReport(format string, run *core.Run, summary *report.Summary, results []core.Result) string {
	var b []byte
	var err error
	name := "report." + format
	switch format {
	case "md":
		b = report.Markdown(summary)
	case "html":
		b = report.HTML(summary)
	case "json":
		b, err = report.JSON(summary)
	case "junit":
		b = report.JUnit(run, results)
		name = "report.xml"
	}
	if err != nil {
		return "export failed: " + err.Error()
	}
	if werr := os.WriteFile(name, b, 0o644); werr != nil {
		return "export failed: " + werr.Error()
	}
	return "wrote " + name
}

// resultSummary builds a readable one-line description of a case result.
func resultSummary(r core.Result) string {
	desc := fmt.Sprintf("status %s, score %.1f, latency %d ms, cost $%.4f.",
		r.Status, resultMeanScore(r)*100, r.Usage.LatencyMS, r.Usage.CostUSD)
	if r.Answer != "" {
		desc += fmt.Sprintf(" answer %q.", r.Answer)
	}
	if len(r.Scores) > 0 {
		pass := 0
		for _, sc := range r.Scores {
			if sc.Label == "pass" {
				pass++
			}
		}
		desc += fmt.Sprintf(" %d of %d scorers passed.", pass, len(r.Scores))
	}
	if r.Error != "" {
		desc += " run error; see the Error section."
	}
	return desc
}

func resultMeanScore(r core.Result) float64 {
	sum, n := 0.0, 0
	for _, s := range r.Scores {
		if s.Status == "skipped" || s.Status == "pending" {
			continue
		}
		sum += s.Value
		n++
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}
