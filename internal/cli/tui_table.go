// Table view: a bubbles/table wrapper. Full-row selection comes from table's Selected style:
// it applies to every cell of the selected row and covers the full row at fixed column widths (the old Cells table mechanism).
// Filtering is set through a hand-written form modal into filterCriteria.
package cli

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/ui"
)

// filterCriteria is the filter form's output; empty strings mean no filtering.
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

// setSize resizes so columns exactly fill the container (each column's padding(0,1) takes 2 cells),
// the last column absorbs the rest; narrow screens shrink CASE/MODEL so headers never wrap and the focused row stays fully highlighted.
func (tv *tableView) setSize(w, h int) {
	tv.t.SetWidth(max(20, w))
	tv.t.SetHeight(max(4, h))
	n := len(tv.cols)
	if n == 0 {
		return
	}
	cols := make([]table.Column, n)
	copy(cols, tv.cols)
	avail := w - 2*n // each column's padding(0,1) takes 2
	fitColumns(cols, avail)
	tv.t.SetColumns(cols)
}

// fitColumns makes total column width exactly avail (= container width - each column's padding(0,1)):
// each round shaves 1 from the widest column (minimum 6) until it fits; the last column absorbs the rest (minimum 4)
// so the row exactly fills the container without overflow: an overflowing column would make lipgloss wrap and break the side panel.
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
			break // Even at the minimum it does not fit: extreme narrow screen, accept overflow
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

// setRows replaces all rows and reapplies the current filter.
func (tv *tableView) setRows(rows []table.Row, refs []int) {
	tv.all = rows
	tv.allRefs = refs
	tv.applyCriteria(tv.crit)
}

// appendRow appends one row (streaming in during a run).
func (tv *tableView) appendRow(r table.Row, ref int) {
	tv.all = append(tv.all, r)
	tv.allRefs = append(tv.allRefs, ref)
	tv.applyCriteria(tv.crit)
}

// applyCriteria rebuilds visible rows from the criteria (refs rebuilt in step).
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

// match reports whether a row satisfies every filter condition.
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

// statusGlyph returns an ANSI-free status glyph (a colored glyph would be truncated by the reset
// inside the Selected background, breaking full-row highlighting).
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

// selectedRef returns the result index for the selected row; -1 when nothing is selected or the row has no ref.
func (tv *tableView) selectedRef() int {
	cur := tv.t.Cursor()
	if cur < 0 || cur >= len(tv.refs) {
		return -1
	}
	return tv.refs[cur]
}

// criteriaBarText shows the active filter and match count at the right of the tab row.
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
