// 表格视图：bubbles/table 包装。整行选中来自 table 的 Selected 样式——
// 它应用于选中行的每个单元格，列宽固定时高亮覆盖整行（旧 Cells 表的机制）。
// 过滤通过手写表单模态框设置 filterCriteria。
package cli

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/ui"
)

// filterCriteria 是过滤表单的产物；空字符串表示不过滤。
type filterCriteria struct {
	keyword string
	status  string
	agent   string
	model   string
	skill   string
	mcp     string
}

func (c filterCriteria) active() bool {
	return c.keyword != "" || c.status != "" || c.agent != "" || c.model != "" || c.skill != "" || c.mcp != ""
}

type tableView struct {
	t          table.Model
	cols       []table.Column
	all        []table.Row
	allRefs    []int
	refs       []int
	crit       filterCriteria
	filterDims []int // status/agent/model/skill/mcp column indices; -1 disables
}

func newTableView(cols []table.Column, rows []table.Row, refs []int, w, h int) *tableView {
	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("8")).
		BorderBottom(true).
		Bold(true)
	s.Selected = s.Selected.
		Background(lipgloss.Color("62")).
		Foreground(lipgloss.Color("231"))
	tv := &tableView{cols: cols, all: rows, allRefs: refs, filterDims: []int{0, 2, 3, 4, 5}}
	tv.t = table.New(
		table.WithColumns(cols),
		table.WithRows(rows),
		table.WithFocused(true),
		table.WithWidth(w),
		table.WithHeight(h),
		table.WithStyles(s),
	)
	tv.applyCriteria(filterCriteria{})
	return tv
}

// setSize 调整尺寸：列宽精确填满容器（每列 padding(0,1) 占 2 列宽），
// 末列吃掉剩余空间；窄屏时压缩 CASE/MODEL，保证表头不换行、焦点行整行高亮。
func (tv *tableView) setSize(w, h int) {
	tv.t.SetWidth(max(20, w))
	tv.t.SetHeight(max(4, h))
	n := len(tv.cols)
	if n == 0 {
		return
	}
	cols := make([]table.Column, n)
	copy(cols, tv.cols)
	avail := w - 2*n // 每列 padding(0,1) 占 2
	fitColumns(cols, avail)
	tv.t.SetColumns(cols)
}

// fitColumns 让列宽总和恰好等于 avail（= 容器宽 - 每列 padding(0,1)）：
// 每轮从最宽的列削 1（下限 6），直到放得下；末列吃掉余量（下限 4），
// 保证整行恰好填满容器且不超出——超出的列会把 lipgloss 外层折行、挤碎侧栏。
func fitColumns(cols []table.Column, avail int) {
	sum := func() int {
		s := 0
		for _, c := range cols {
			s += c.Width
		}
		return s
	}
	for sum() > avail {
		widest := -1
		for i := range cols {
			if cols[i].Width > 6 && (widest < 0 || cols[i].Width > cols[widest].Width) {
				widest = i
			}
		}
		if widest < 0 {
			break // 全部压到下限仍放不下：极端窄屏，接受超出
		}
		cols[widest].Width--
	}
	n := len(cols)
	if n == 0 {
		return
	}
	rest := avail - (sum() - cols[n-1].Width)
	if rest < 4 {
		rest = 4
	}
	cols[n-1].Width = rest
}

// setRows 替换全部行并重新应用当前过滤条件。
func (tv *tableView) setRows(rows []table.Row, refs []int) {
	tv.all = rows
	tv.allRefs = refs
	tv.applyCriteria(tv.crit)
}

// appendRow 追加一行（运行中实时流入）。
func (tv *tableView) appendRow(r table.Row, ref int) {
	tv.all = append(tv.all, r)
	tv.allRefs = append(tv.allRefs, ref)
	tv.applyCriteria(tv.crit)
}

// applyCriteria 按过滤条件重建可见行（refs 同步重建）。
func (tv *tableView) applyCriteria(c filterCriteria) {
	tv.crit = c
	rows := make([]table.Row, 0, len(tv.all))
	refs := make([]int, 0, len(tv.allRefs))
	for i, r := range tv.all {
		if !c.match(r, tv.filterDims) {
			continue
		}
		rows = append(rows, r)
		if i < len(tv.allRefs) {
			refs = append(refs, tv.allRefs[i])
		} else {
			refs = append(refs, -1)
		}
	}
	tv.refs = refs
	tv.t.SetRows(rows)
	tv.t.SetCursor(0)
}

// match 判定一行是否满足全部过滤条件。
func (c filterCriteria) match(r table.Row, dims []int) bool {
	joined := strings.ToLower(strings.Join(r, " "))
	if c.keyword != "" && !strings.Contains(joined, strings.ToLower(c.keyword)) {
		return false
	}
	col := func(i int) string {
		if i < 0 || i >= len(dims) || dims[i] < 0 {
			return ""
		}
		return cellAt(r, dims[i])
	}
	if c.status != "" && !strings.Contains(strings.ToLower(col(0)), c.status) {
		return false
	}
	if c.agent != "" && !strings.EqualFold(col(1), c.agent) {
		return false
	}
	if c.model != "" && !strings.EqualFold(col(2), c.model) {
		return false
	}
	if c.skill != "" && !strings.EqualFold(col(3), c.skill) {
		return false
	}
	if c.mcp != "" && !strings.EqualFold(col(4), c.mcp) {
		return false
	}
	return true
}

// statusGlyph 返回无 ANSI 的状态符号（带颜色的符号会被 Selected 背景里的
// reset 截断，导致整行高亮失效）。
func statusGlyph(s core.Status) string {
	switch s {
	case core.StatusPassed:
		return "✓"
	case core.StatusFailed:
		return "✗"
	case core.StatusError:
		return "!"
	case core.StatusSkipped:
		return "-"
	}
	return "·"
}

func cellAt(r table.Row, i int) string {
	if i < len(r) {
		return r[i]
	}
	return ""
}

// selectedRef 返回选中行对应的结果索引；无选中或行无引用时为 -1。
func (tv *tableView) selectedRef() int {
	cur := tv.t.Cursor()
	if cur < 0 || cur >= len(tv.refs) {
		return -1
	}
	return tv.refs[cur]
}

// criteriaBarText 在标签行右侧显示当前生效的过滤条件与命中数。
func (tv *tableView) criteriaBarText() string {
	if !tv.crit.active() {
		return ""
	}
	parts := []string{}
	if tv.crit.keyword != "" {
		parts = append(parts, "/"+tv.crit.keyword)
	}
	if tv.crit.status != "" {
		parts = append(parts, "status="+tv.crit.status)
	}
	if tv.crit.agent != "" {
		parts = append(parts, "agent="+tv.crit.agent)
	}
	if tv.crit.model != "" {
		parts = append(parts, "model="+tv.crit.model)
	}
	if tv.crit.skill != "" {
		parts = append(parts, "skill="+tv.crit.skill)
	}
	if tv.crit.mcp != "" {
		parts = append(parts, "mcp="+tv.crit.mcp)
	}
	return ui.Render(ui.Dim, strings.Join(parts, " · ")+fmt.Sprintf("  %d/%d", len(tv.refs), len(tv.allRefs)))
}

func (tv *tableView) View() string { return tv.t.View() }
