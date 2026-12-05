// 全屏下钻详情页：case 结果（对话/轨迹/评分/日志/文件）与 cell 聚合
// （Summary/Scorers/Results）共用同一个页栈节点。由 appModel.detail 持有，
// 打开期间所有消息先路由到本页（esc/q 弹栈返回，报告屏光标保持）。
package cli

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/x/nerdfont"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/ui"
)

type detailKind int

const (
	detailCase detailKind = iota
	detailCell
)

var (
	caseDetailTabs = []struct {
		name     string
		icon     string
		fallback string
	}{
		{"Conversation", "\uf075", "✎"},
		{"Trajectory", "\uf4d7", "➔"},
		{"Scores", "\uf005", "★"},
		{"Logs", "\uf120", "≡"},
		{"Files", "\uf07b", "▤"},
	}

	cellDetailTabs = []struct {
		name     string
		icon     string
		fallback string
	}{
		{"Summary", "\uf080", "▦"},
		{"Scorers", "\uf005", "★"},
		{"Results", "\uf0c0", "☰"},
	}
)

type detailState struct {
	kind     detailKind
	evalName string
	width    int
	height   int
	done     bool // esc/q 已按下，app 弹栈

	// case 详情数据
	result  core.Result
	cse     *core.CaseSpec // 可能为 nil（旧 run 无 cases.json）
	records []session.Record
	sess    *session.Session
	turns   []report.Turn

	// cell 详情数据
	cell        *report.CellSummary
	cellResults []core.Result // 该 cell 的结果
	cellAll     []core.Result // 全部结果（全局对比基准）

	active int
	expand bool         // trajectory / scores 的下分栏显隐
	logF   session.Type // logs 类型过滤（"" 为全部）

	convVp       viewport.Model
	trajTbl      table.Model
	trajStep     []core.Step // 与 trajTbl 行对齐
	scoreTbl     table.Model
	logsVp       viewport.Model
	filesVp      viewport.Model
	cellScoreTbl table.Model
	cellTbl      table.Model
}

func newCaseDetail(evalName string, r core.Result, cse *core.CaseSpec, sess *session.Session, w, h int) *detailState {
	d := &detailState{kind: detailCase, evalName: evalName, result: r, cse: cse, sess: sess, expand: true}
	if sess != nil {
		d.records, _ = sess.Records()
	}
	d.turns = report.TurnsFromRecords(d.records, sess)
	d.resize(max(60, w), max(20, h))
	return d
}

func newCellDetail(evalName string, cs *report.CellSummary, results []core.Result, w, h int) *detailState {
	d := &detailState{kind: detailCell, evalName: evalName, cell: cs, cellAll: results, expand: true}
	for _, r := range results {
		if r.Cell.Label() == cs.CellLabel {
			d.cellResults = append(d.cellResults, r)
		}
	}
	d.resize(max(60, w), max(20, h))
	return d
}

func (d *detailState) tabs() []struct {
	name     string
	icon     string
	fallback string
} {
	if d.kind == detailCell {
		return cellDetailTabs
	}
	return caseDetailTabs
}

// resize 重建各子组件尺寸；conversation 内容随宽度重渲染（glamour 折行依赖宽度）。
// 所有内容区均按主栏宽度（总宽减侧栏）布局。
func (d *detailState) resize(w, h int) {
	d.width, d.height = w, h
	bw := mainW(max(10, w-4))
	bh := d.bodyH()
	pane := bh
	if d.expand && (d.active == 1 || d.active == 2) && d.kind == detailCase {
		pane = bh * 3 / 5
	}
	d.convVp = viewport.New(viewport.WithWidth(max(20, bw)), viewport.WithHeight(max(6, bh)))
	d.convVp.SetContent(d.renderConv(max(20, bw)))
	if d.kind == detailCase {
		d.trajTbl = newDetailTable(trajCols, d.trajRows(), max(40, bw), max(5, pane-3))
		d.scoreTbl = newDetailTable(scoreCols, d.scoreRows(), max(40, bw), max(5, pane-3))
		d.logsVp = viewport.New(viewport.WithWidth(max(20, bw)), viewport.WithHeight(max(6, bh)))
		d.refreshLogs()
		d.filesVp = viewport.New(viewport.WithWidth(max(20, bw*3/5-2)), viewport.WithHeight(max(6, bh)))
		d.filesVp.SetContent(d.filesRight())
	} else {
		d.cellScoreTbl = newDetailTable(cellScoreCols, d.cellScoreRows(), max(40, bw), max(5, pane-3))
		d.cellTbl = newDetailTable(explorerCols, d.cellResultRows(), max(40, bw), max(6, bh))
	}
}

func (d *detailState) bodyH() int {
	return max(6, d.height-2-1-1-1) // 外框2 + tabs1 + 分割线1 + 底栏1
}

func (d *detailState) Update(msg tea.Msg) (*detailState, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		d.resize(msg.Width-4, msg.Height)
		return d, nil
	case tea.KeyPressMsg:
		return d, d.handleKey(msg)
	}
	return d, nil
}

func (d *detailState) handleKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, keyBack):
		d.done = true
		return nil
	case key.Matches(msg, keyDetTab1):
		d.setTab(0)
	case key.Matches(msg, keyDetTab2):
		d.setTab(1)
	case key.Matches(msg, keyDetTab3):
		d.setTab(2)
	case key.Matches(msg, keyDetTab4):
		d.setTab(3)
	case key.Matches(msg, keyDetTab5):
		d.setTab(4)
	case key.Matches(msg, keyNextTab):
		d.setTab((d.active + 1) % len(d.tabs()))
	case key.Matches(msg, keyPrevTab):
		d.setTab((d.active - 1 + len(d.tabs())) % len(d.tabs()))
	case key.Matches(msg, keyExpand):
		if d.kind == detailCase && (d.active == 1 || d.active == 2) {
			d.expand = !d.expand
			d.resize(d.width, d.height)
			return nil
		}
	case key.Matches(msg, keyLogType):
		if d.kind == detailCase && d.active == 3 {
			d.cycleLogFilter()
			return nil
		}
	}
	// 其余按键交给当前激活的可滚动组件。
	var cmd tea.Cmd
	switch d.activePane() {
	case "conv":
		d.convVp, cmd = d.convVp.Update(msg)
	case "traj":
		d.trajTbl, cmd = d.trajTbl.Update(msg)
	case "scores":
		d.scoreTbl, cmd = d.scoreTbl.Update(msg)
	case "logs":
		d.logsVp, cmd = d.logsVp.Update(msg)
	case "files":
		d.filesVp, cmd = d.filesVp.Update(msg)
	case "cellScores":
		d.cellScoreTbl, cmd = d.cellScoreTbl.Update(msg)
	case "cellResults":
		d.cellTbl, cmd = d.cellTbl.Update(msg)
	}
	return cmd
}

// setTab 切页并重排（trajectory/scores 的分栏高度依赖 active）。
func (d *detailState) setTab(i int) {
	if i < 0 || i >= len(d.tabs()) {
		return
	}
	d.active = i
	d.resize(d.width, d.height)
}

// activePane 把 active tab 映射到可滚动组件，供按键路由。
func (d *detailState) activePane() string {
	if d.kind == detailCell {
		switch d.active {
		case 1:
			return "cellScores"
		case 2:
			return "cellResults"
		}
		return ""
	}
	switch d.active {
	case 0:
		return "conv"
	case 1:
		return "traj"
	case 2:
		return "scores"
	case 3:
		return "logs"
	case 4:
		return "files"
	}
	return ""
}

// View 渲染整屏（含外框）；由 app 直接作为全屏视图返回。
// crush 式三栏：Tabs 置顶、左侧主内容区、右侧 Logo + 信息面板（下钻上下文）。
func (d *detailState) View() string {
	w, h := d.width, d.height
	inner := max(10, w-4)
	mw, _, showSide := layoutWidths(inner)
	bodyH := d.bodyH()
	main := d.tabsRow(mw) + "\n"
	main += divider(mw) + "\n"
	main += padLines(d.bodyView(mw, bodyH), bodyH)
	content := main
	if showSide {
		content = sideBySide(main, d.sidePanel())
	}
	content += "\n" + ui.Render(ui.Dim, helpFooter(d.footerKeys()))
	return titledBorder("Agore Eval", content, w, h)
}

// sidePanel 是详情页右栏：cell 详情显示总量；case 详情显示下钻路径 + 状态 + facts。
func (d *detailState) sidePanel() string {
	if d.kind == detailCell {
		t := d.cell.Totals
		return sidebar(kvBlock([][2]string{
			{"cell", short(d.cell.CellLabel, sidebarW-12)},
			{"results", fmt.Sprint(t.Results)},
			{"passed", fmt.Sprint(t.Passed)},
			{"failed", fmt.Sprint(t.Failed)},
			{"errors", fmt.Sprint(t.Errors)},
			{"pass_rate", fmt.Sprintf("%.1f%%", t.PassRate*100)},
			{"mean_score", fmt.Sprintf("%.1f", t.MeanScore*100)},
			{"cost", fmt.Sprintf("$%.4f", t.CostUSD)},
		}))
	}
	r := d.result
	head := short(d.evalName+" › "+r.CaseID, sidebarW-4)
	if r.Trial > 0 {
		head += fmt.Sprintf(" · t%d", r.Trial)
	}
	return sidebar(head + "\n\n" + d.caseFacts())
}

// footerKeys 按页类型与当前 Tab 生成底栏键位：只显示此刻有意义的键。
func (d *detailState) footerKeys() []key.Binding {
	ks := []key.Binding{keyDetTabs}
	if d.kind == detailCase {
		switch d.active {
		case 1, 2: // trajectory / scores
			ks = append(ks, keyExpand, keyScroll)
		case 3: // logs
			ks = append(ks, keyLogType, keyScroll)
		case 4: // files
			ks = append(ks, keyScroll)
		default: // conversation
			ks = append(ks, keyScroll)
		}
	} else {
		switch d.active {
		case 1:
			ks = append(ks, keyExpand, keyScroll)
		case 2:
			ks = append(ks, keyScroll)
		}
	}
	return append(ks, keyBack, keyHelp)
}

// headerBlock 已移除：下钻上下文（面包屑、状态、facts）移入右侧信息面板（sidePanel）。

func (d *detailState) tabsRow(w int) string {
	tabs := d.tabs()
	parts := make([]string, len(tabs))
	for i, t := range tabs {
		label := fmt.Sprintf("%s %s", nerdfont.Glyph(t.icon, t.fallback), t.name)
		if i == d.active {
			parts[i] = ui.Header.Render("[" + label + "]")
		} else {
			parts[i] = ui.Render(ui.Dim, label)
		}
	}
	return tabsRow(strings.Join(parts, "  "), "", w)
}

func (d *detailState) bodyView(w, h int) string {
	if d.kind == detailCell {
		return d.cellBody(w, h)
	}
	switch d.active {
	case 0:
		return d.convBody(w, h)
	case 1:
		return d.trajBody(w, h)
	case 2:
		return d.scoresBody(w, h)
	case 3:
		return d.logsVp.View()
	case 4:
		return d.filesBodyView(w, h)
	}
	return ""
}

// ---- 小工具 ----

// helpFooter 把键位绑定渲染为底栏提示文本。
func helpFooter(bs []key.Binding) string {
	parts := make([]string, 0, len(bs))
	for _, b := range bs {
		parts = append(parts, b.Help().Key+" "+b.Help().Desc)
	}
	return strings.Join(parts, " · ")
}

// newDetailTable 构建详情页表格：样式与 Explorer 一致（表头底线 + 行选中反色）。
// 列宽按容器适配（列定义为包级共享变量，必须先拷贝再调整）。
func newDetailTable(cols []table.Column, rows []table.Row, w, h int) table.Model {
	fitted := make([]table.Column, len(cols))
	copy(fitted, cols)
	fitColumns(fitted, max(30, w)-2*len(fitted))
	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("8")).
		BorderBottom(true).
		Bold(true)
	s.Selected = s.Selected.
		Background(lipgloss.Color("62")).
		Foreground(lipgloss.Color("231"))
	return table.New(
		table.WithColumns(fitted),
		table.WithRows(rows),
		table.WithFocused(true),
		table.WithWidth(w),
		table.WithHeight(max(3, h)),
		table.WithStyles(s),
	)
}
