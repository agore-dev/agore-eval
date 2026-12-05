package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
	litable "charm.land/lipgloss/v2/table"
	"github.com/charmbracelet/x/ansi"
)

// Table is the shared terminal table style used by every CLI command. It keeps
// the same header rule, emphasis, and numeric alignment as reports.
type Table struct {
	headers []string
	rows    [][]string
	footer  []string
	right   map[int]bool
}

func NewTable(headers ...string) *Table {
	return &Table{headers: headers, right: map[int]bool{}}
}

// Right marks columns as right-aligned (numbers, rates, costs).
func (t *Table) Right(cols ...int) *Table {
	for _, col := range cols {
		if col >= 0 {
			t.right[col] = true
		}
	}
	return t
}

func (t *Table) Row(cells ...string) *Table {
	t.rows = append(t.rows, cells)
	return t
}

func (t *Table) Footer(cells ...string) *Table {
	t.footer = cells
	return t
}

func (t *Table) Render() string {
	if len(t.headers) == 0 {
		return ""
	}
	columns := len(t.headers)
	normalize := func(cells []string) []string {
		row := make([]string, columns)
		copy(row, cells)
		return row
	}

	body := litable.New().
		Headers(t.headers...).
		Wrap(false).
		BorderRow(false).
		BorderTop(false).
		BorderBottom(false).
		BorderLeft(false).
		BorderRight(false).
		BorderColumn(false).
		BorderHeader(true).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("8"))).
		StyleFunc(func(row, col int) lipgloss.Style {
			style := lipgloss.NewStyle().Padding(0, 1)
			if row == litable.HeaderRow {
				style = style.Bold(true).Foreground(lipgloss.Color("12"))
			}
			if t.footer != nil && row == len(t.rows) {
				style = style.Bold(true)
			}
			if t.right[col] {
				style = style.Align(lipgloss.Right)
			}
			return style
		})

	for _, row := range t.rows {
		body.Row(normalize(row)...)
	}
	if t.footer != nil {
		body.Row(normalize(t.footer)...)
	}
	render := func() string {
		out := body.String()
		if !interactive {
			out = ansi.Strip(out)
		}
		lines := strings.Split(out, "\n")
		for i := range lines {
			lines[i] = strings.TrimRight(lines[i], " ")
		}
		return strings.TrimRight(strings.Join(lines, "\n"), "\n")
	}
	out := render()
	if interactive {
		width := Width()
		if width > 20 {
			max := 0
			for _, line := range strings.Split(out, "\n") {
				if w := lipgloss.Width(line); w > max {
					max = w
				}
			}
			if max > width {
				body.Width(width)
				out = render()
			}
		}
	}
	return out
}
