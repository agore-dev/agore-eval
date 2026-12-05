// 报告屏：Overview（属性 + 条形图）、Explorer（按 cell 分组的全部结果）、
// Failures 三个视图；表格为自绘组件（tui_table.go），支持整行选中、
// 分组二级表头与 `/` 维度过滤。
package cli

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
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

// reportTabs 是报告屏的视图页；icon 为 Nerd Font 字形，fallback 为无 Nerd Font
// 终端的可移植符号（经 nerdfont.Glyph 自动选择）。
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
	{Title: "SCORE", Width: 7},
	{Title: "LATENCY", Width: 9},
	{Title: "COST", Width: 9},
	{Title: "TRIAL", Width: 5},
}

type reportState struct {
	run     *core.Run
	summary *report.Summary
	results []core.Result
	fullMD  string
	cases   map[string]core.CaseSpec

	active int

	explorer *tableView
	failures *tableView

	// selectedCell 是 Overview 的 cell 条形图光标（j/k 移动、enter 下钻）。
	selectedCell int

	passChart string
	costChart string
	trend     scoreTrend
}

func newReportState(run *core.Run, summary *report.Summary, results []core.Result, fullMD string, cases map[string]core.CaseSpec, w, h int) *reportState {
	s := &reportState{run: run, summary: summary, results: results, fullMD: fullMD, cases: cases}
	rows, refs := buildTableRows(results, false)
	failRows, failRefs := buildTableRows(results, true)
	s.explorer = newTableView(explorerCols, rows, refs, w, h)
	s.failures = newTableView(explorerCols, failRows, failRefs, w, h)
	s.trend = newScoreTrend(w, 7)
	for _, r := range results {
		s.trend.add(resultMeanScore(r), r.Status == core.StatusPassed)
	}
	s.resize(w, h)
	return s
}

// buildTableRows 生成扁平数据行与对应的结果索引。
func buildTableRows(results []core.Result, failuresOnly bool) ([]table.Row, []int) {
	rows := make([]table.Row, 0, len(results))
	refs := make([]int, 0, len(results))
	for i, r := range results {
		if failuresOnly && r.Status != core.StatusFailed && r.Status != core.StatusError && r.Status != core.StatusSkipped {
			continue
		}
		rows = append(rows, explorerRow(r))
		refs = append(refs, i)
	}
	return rows, refs
}

func explorerRow(r core.Result) table.Row {
	skill := r.Cell.Skill
	if skill == "" || skill == "none" {
		skill = "-"
	}
	return table.Row{
		statusGlyph(r.Status) + " " + string(r.Status),
		r.CaseID,
		r.Cell.Agent,
		r.Cell.Model,
		skill,
		fmt.Sprintf("%.3f", resultMeanScore(r)),
		fmt.Sprintf("%d ms", r.Usage.LatencyMS),
		fmt.Sprintf("$%.4f", r.Usage.CostUSD),
		fmt.Sprint(r.Trial),
	}
}

func (s *reportState) setActive(i int) {
	s.active = min(max(0, i), len(reportTabs)-1)
}

func (s *reportState) rebuildCharts() {
	if s.summary == nil {
		return
	}
	w := s.explorer.t.Width()
	chartW := w - 6
	if w >= 100 {
		chartW = (w-6)/2 - 4
	}
	s.passChart = cellBars(s.summary.Cells, "pass_rate", chartW, s.selectedCell)
	s.costChart = cellBars(s.summary.Cells, "cost_usd", chartW, s.selectedCell)
	s.trend.resize(w, 7)
}

func (s *reportState) resize(w, h int) {
	tw, th := max(40, w), max(6, h-1)
	s.explorer.setSize(tw, th)
	s.failures.setSize(tw, th)
	s.rebuildCharts()
}

// activeTable 返回活动表格（Overview 无表格）。
func (s *reportState) activeTable() *tableView {
	switch s.active {
	case tabExplorer:
		return s.explorer
	case tabFailures:
		return s.failures
	}
	return nil
}

// View 渲染当前视图主体；外框、页眉、标签行与键位栏由 app 组装。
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

// TabsRow 渲染标签行（右侧为过滤器或闪现状态）。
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

func (s *reportState) overviewView(w, h int) string {
	trendPanel := panel("score trend (live)", s.trend.View(), w, 10)
	if s.summary == nil {
		return trendPanel + "\n" + ui.Render(ui.Dim, "waiting for results…")
	}
	if w >= 100 {
		panelW := (w - 6) / 2
		chartH := min(8, max(4, (h-12)/2))
		passPanel := panel("pass_rate by cell (%)", s.passChart, panelW, chartH)
		costPanel := panel("cost_usd by cell", s.costChart, panelW, chartH)
		return trendPanel + "\n" + lipgloss.JoinHorizontal(lipgloss.Top, passPanel, "  ", costPanel)
	}
	panelW := w
	chartH := min(6, max(4, (h-14)/2))
	passPanel := panel("pass_rate by cell (%)", s.passChart, panelW, chartH)
	costPanel := panel("cost_usd by cell", s.costChart, panelW, chartH)
	return trendPanel + "\n" + passPanel + "\n" + costPanel
}

// selectedCellSummary 返回当前光标处的 cell 聚合（Overview 下钻入口）。
func (s *reportState) selectedCellSummary() (*report.CellSummary, bool) {
	if s.summary == nil || s.selectedCell < 0 || s.selectedCell >= len(s.summary.Cells) {
		return nil, false
	}
	cs := &s.summary.Cells[s.selectedCell]
	return cs, true
}

// moveCellCursor 上下移动 Overview 的 cell 光标（环形）。
func (s *reportState) moveCellCursor(delta int) {
	if s.summary == nil || len(s.summary.Cells) == 0 {
		return
	}
	n := len(s.summary.Cells)
	s.selectedCell = (s.selectedCell + delta%n + n) % n
	s.rebuildCharts()
}

// selectedResult 返回当前选中行对应的结果。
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

// distinct 返回结果中出现过的去重维度值（供过滤表单选项）。
func (s *reportState) distinct() (agents, models, skills []string) {
	seenA, seenM, seenS := map[string]bool{}, map[string]bool{}, map[string]bool{}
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
	}
	sort.Strings(agents)
	sort.Strings(models)
	sort.Strings(skills)
	return agents, models, skills
}

// exportReport 把当前 run 按格式写出到当前目录文件，返回状态行文本。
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

// resultSummary 生成 case 结果的一段可读文字描述。
func resultSummary(r core.Result) string {
	desc := fmt.Sprintf("状态 %s，得分 %.3f，耗时 %d ms，成本 $%.4f。",
		r.Status, resultMeanScore(r), r.Usage.LatencyMS, r.Usage.CostUSD)
	if r.Answer != "" {
		desc += fmt.Sprintf(" 抽取答案为 %q。", r.Answer)
	}
	if len(r.Scores) > 0 {
		pass := 0
		for _, sc := range r.Scores {
			if sc.Label == "pass" {
				pass++
			}
		}
		desc += fmt.Sprintf(" %d 个判分器通过 %d 个。", len(r.Scores), pass)
	}
	if r.Error != "" {
		desc += " 执行出错，详见 Error 段。"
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
