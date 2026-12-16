package ui

import (
	"charm.land/lipgloss/v2"
	litable "charm.land/lipgloss/v2/table"
	"charm.land/lipgloss/v2/tree"
	"strings"
)

type StatusKind int

const (
	StatusSuccess StatusKind = iota
	StatusWarning
	StatusFailure
	StatusError
	StatusSkipped
	StatusInfo
)

func StatusMark(kind StatusKind) string {
	mark, style := "·", Dim
	switch kind {
	case StatusSuccess:
		mark, style = "✓", Green
	case StatusWarning:
		mark, style = "!", Yellow
	case StatusFailure:
		mark, style = "✗", Red
	case StatusError:
		mark, style = "!", Red
	case StatusSkipped:
		mark, style = "-", Yellow
	}
	return Render(style, mark)
}
func StatusLine(kind StatusKind, text string) string { return StatusMark(kind) + " " + text }

type Table struct {
	headers []string
	rows    [][]string
	footer  []string
	right   map[int]bool
	width   int
}

func NewTable(headers ...string) *Table { return &Table{headers: headers, right: map[int]bool{}} }
func (t *Table) Right(cols ...int) *Table {
	for _, c := range cols {
		if c >= 0 { t.right[c] = true }
	}
	return t
}
func (t *Table) Width(w int) *Table            { t.width = w; return t }
func (t *Table) Row(cells ...string) *Table    { t.rows = append(t.rows, cells); return t }
func (t *Table) Footer(cells ...string) *Table { t.footer = cells; return t }
func (t *Table) Render() string {
	if len(t.headers) == 0 { return "" }
	cols := len(t.headers)
	norm := func(cells []string) []string { row := make([]string, cols); copy(row, cells); return row }
	body := litable.New().Headers(t.headers...).Wrap(false).BorderRow(false).BorderTop(false).BorderBottom(false).
		BorderLeft(false).BorderRight(false).BorderColumn(false).BorderHeader(true).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("8"))).
		StyleFunc(func(row, col int) lipgloss.Style {
			st := lipgloss.NewStyle().Padding(0, 1)
			if row == litable.HeaderRow { st = st.Bold(true).Foreground(lipgloss.Color("12")) }
			if t.footer != nil && row == len(t.rows) { st = st.Bold(true) }
			if t.right[col] { st = st.Align(lipgloss.Right) }
			return st
		})
	for _, r := range t.rows { body.Row(norm(r)...) }
	if t.footer != nil { body.Row(norm(t.footer)...) }
	if t.width > 0 { body.Width(t.width) }
	lines := strings.Split(stripANSI(body.String()), "\n")
	for i := range lines { lines[i] = strings.TrimRight(lines[i], " ") }
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
func Panel(title, body string, width int) string {
	inner := width - 4
	if inner < 8 { inner = 8 }
	content := body
	if title != "" { content = Header.Render(title) + "\n" + body }
	lines := strings.Split(content, "\n")
	for i := range lines { lines[i] = truncateWidth(lines[i], inner) }
	style := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("8")).Padding(0, 1)
	out := stripANSI(style.Render(strings.Join(lines, "\n")))
	if width > 0 {
		var clamped []string
		for _, l := range strings.Split(out, "\n") { clamped = append(clamped, truncateWidth(l, width)) }
		out = strings.Join(clamped, "\n")
	}
	return strings.TrimRight(out, "\n")
}
func Tree(root string, items ...string) string {
	tr := tree.New().Enumerator(tree.RoundedEnumerator).
		EnumeratorStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("8")).PaddingRight(1)).
		IndenterStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("8")).PaddingRight(1)).
		ItemStyle(lipgloss.NewStyle()).RootStyle(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12")))
	if root != "" { tr = tr.Root(root) }
	for _, item := range items { tr = tr.Child(tree.Root(item)) }
	lines := strings.Split(stripANSI(tr.String()), "\n")
	for i := range lines { lines[i] = strings.TrimRight(lines[i], " ") }
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}
func FileTree(root string, paths ...string) string { return Tree(root, paths...) }
