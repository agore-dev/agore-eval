// Overview is the report's chart-only view: stat tiles, a cell results table and 100% case status bars.
// Text serves only as axis labels or legends; per-result detail belongs to Explorer / Failures.
package cli

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/ui"
)

type cellAxis struct {
	name  string
	value func(core.Cell) string
}

type caseState int

const (
	casePass caseState = iota
	caseFail
	caseMixed
	caseSkipped
	caseMissing
)

var costFill = lipgloss.NewStyle().Foreground(lipgloss.Color("12"))

func (s *reportState) overviewView(w, h int) string {
	if s.summary == nil || len(s.summary.Cells) == 0 {
		msg := "No summary yet"
		if s.errMsg != "" {
			msg = s.errMsg
		}
		trendH := min(10, max(5, h-1))
		return panel("eval", ui.Render(ui.Dim, msg), w, trendH)
	}
	cells := s.summary.Cells
	if s.selectedCell >= len(cells) {
		s.selectedCell = len(cells) - 1
	}
	if s.selectedCell < 0 {
		s.selectedCell = 0
	}

	cases, _ := s.caseOrder()
	rows := max(1, (h-13)/2)
	rows = min(rows, len(cells))
	start := 0
	if s.selectedCell >= rows {
		start = s.selectedCell - rows + 1
	}
	if start+rows > len(cells) {
		start = max(0, len(cells)-rows)
	}
	visible := cells[start : start+rows]

	stats := s.statTiles(s.summary, w)
	outcomes := s.outcomeTable(cells, visible, cases, start, rows, w)
	cost := s.costTable(cells, visible, start, rows, w)

	return strings.Join([]string{stats, outcomes, cost}, "\n\n")
}

func (s *reportState) statTiles(sum *report.Summary, w int) string {
	t := sum.Total
	p95 := latencyPercentile(s.results, "", 0.95)
	passStyle := ui.Green
	switch {
	case t.PassRate < 0.5:
		passStyle = ui.Red
	case t.PassRate < 0.9:
		passStyle = ui.Yellow
	}
	tiles := []struct {
		label string
		value string
		style lipgloss.Style
	}{
		{"PASS", formatPercent(t.PassRate, t.Results), passStyle},
		{"MEAN", formatScore(t.MeanScore), ui.Header},
		{"COST", formatCost(t.CostUSD), ui.Dim},
		{"P95", formatLatency(p95), ui.Dim},
	}
	const gap = 2
	avail := w - gap*(len(tiles)-1)
	base := avail / len(tiles)
	rem := avail % len(tiles)
	parts := make([]string, 0, len(tiles)*2-1)
	for i, tile := range tiles {
		if i > 0 {
			parts = append(parts, strings.Repeat(" ", gap))
		}
		width := base
		if i < rem {
			width++
		}
		parts = append(parts, statTile(tile.label, tile.value, tile.style, width))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func statTile(label, value string, style lipgloss.Style, width int) string {
	content := ui.Render(ui.Dim, label) + "\n" + ui.Render(style, value)
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("8")).
		Padding(0, 1).
		Width(max(4, width)).
		Render(content)
}

func (s *reportState) outcomeTable(all, visible []report.CellSummary, cases []string, start, rows, w int) string {
	legend := ui.Render(ui.Green, "█") + " pass  " +
		ui.Render(ui.Yellow, "▓") + " mixed/error  " +
		ui.Render(ui.Red, "▒") + " fail  " +
		ui.Render(ui.Dim, "░") + " skipped"
	title := fmt.Sprintf("cell outcomes · %d cases", len(cases))
	if rows < len(all) {
		title = fmt.Sprintf("cell outcomes · cells %d–%d/%d", start+1, start+rows, len(all))
	}
	return s.axisTable(all, visible, start, w, title, "CASES", func(cs report.CellSummary, barW int) string {
		return s.caseBar(cs.Cell.Label(), cases, barW)
	}, legend, rows)
}

func (s *reportState) costTable(all, visible []report.CellSummary, start, rows, w int) string {
	maxCost := 0.0
	for _, cs := range all {
		maxCost = max(maxCost, cs.Totals.CostUSD)
	}
	title := "cost_usd by cell"
	if rows < len(all) {
		title = fmt.Sprintf("cost_usd by cell · cells %d–%d/%d", start+1, start+rows, len(all))
	}
	return s.axisTable(all, visible, start, w, title, "COST", func(cs report.CellSummary, barW int) string {
		return costBar(cs.Totals.CostUSD, maxCost, barW)
	}, "", rows)
}

// axisTable is the shared skeleton for the case status and cost bars:
// non-base axes become leading columns and the last column draws a fixed-width chart with the given renderer.
func (s *reportState) axisTable(all, visible []report.CellSummary, start, w int, title, lastHeader string, bar func(report.CellSummary, int) string, footer string, rows int) string {
	contentW := max(20, w-4)
	axes := variableAxes(all)
	widths := axisWidths(axes, all, contentW)
	barW := contentW - 2 - sumWidths(widths) - len(widths)
	for barW < 8 {
		changed := false
		for i := range widths {
			if widths[i] > 4 {
				widths[i]--
				changed = true
				break
			}
		}
		if !changed {
			break
		}
		barW = contentW - 2 - sumWidths(widths) - len(widths)
	}
	if barW < 4 {
		barW = 4
	}

	var b strings.Builder
	b.WriteString("  ")
	for i, ax := range axes {
		b.WriteString(pad(ax.name, widths[i]) + " ")
	}
	b.WriteString(pad(short(lastHeader, barW), barW))
	b.WriteByte('\n')

	for i, cs := range visible {
		selected := start+i == s.selectedCell
		if selected {
			b.WriteString(ui.Header.Render("›") + " ")
		} else {
			b.WriteString("  ")
		}
		for j, ax := range axes {
			value := short(ax.value(cs.Cell), widths[j])
			if selected {
				value = ui.Header.Render(value)
			}
			b.WriteString(pad(value, widths[j]) + " ")
		}
		b.WriteString(bar(cs, barW))
		b.WriteByte('\n')
	}
	if footer != "" {
		b.WriteString(footer)
	}

	height := rows + 3
	if footer != "" {
		height++
	}
	return panel(title, strings.TrimRight(b.String(), "\n"), w, height)
}

func variableAxes(cells []report.CellSummary) []cellAxis {
	candidates := []cellAxis{
		{"AGENT", func(c core.Cell) string { return c.Agent }},
		{"MODEL", func(c core.Cell) string { return c.Model }},
		{"SKILL", func(c core.Cell) string {
			if c.Skill == "" || c.Skill == "none" {
				return "-"
			}
			return c.Skill
		}},
		{"MCP", func(c core.Cell) string {
			if c.MCP == "" || c.MCP == "none" {
				return "-"
			}
			return c.MCP
		}},
	}
	var out []cellAxis
	for _, ax := range candidates {
		seen := map[string]bool{}
		for _, c := range cells {
			seen[ax.value(c.Cell)] = true
		}
		if len(seen) > 1 {
			out = append(out, ax)
		}
	}
	return out
}

func axisWidths(axes []cellAxis, cells []report.CellSummary, contentW int) []int {
	widths := make([]int, len(axes))
	for i, ax := range axes {
		widths[i] = len(ax.name)
		for _, c := range cells {
			widths[i] = max(widths[i], len(ax.value(c.Cell)))
		}
		widths[i] = min(widths[i], max(6, contentW/3))
	}
	return widths
}

func sumWidths(widths []int) int {
	total := 0
	for _, w := range widths {
		total += w
	}
	return total
}

func (s *reportState) caseOrder() ([]string, map[string]int) {
	seen := map[string]bool{}
	var cases []string
	for _, r := range s.results {
		if !seen[r.CaseID] {
			seen[r.CaseID] = true
			cases = append(cases, r.CaseID)
		}
	}
	sort.Strings(cases)
	index := make(map[string]int, len(cases))
	for i, id := range cases {
		index[id] = i
	}
	return cases, index
}

func (s *reportState) caseBar(cellLabel string, cases []string, barW int) string {
	states := s.cellCaseStates(cellLabel, cases)
	if len(states) == 0 || barW <= 0 {
		return ui.Render(ui.Dim, strings.Repeat("·", max(1, barW)))
	}
	var b strings.Builder
	n := len(states)
	if n <= barW {
		for i, state := range states {
			from := int(math.Round(float64(i) * float64(barW) / float64(n)))
			to := int(math.Round(float64(i+1) * float64(barW) / float64(n)))
			if to <= from {
				to = from + 1
			}
			to = min(to, barW)
			glyph, style := stateGlyph(state)
			b.WriteString(ui.Render(style, strings.Repeat(glyph, to-from)))
		}
	} else {
		for i := 0; i < barW; i++ {
			from := int(math.Round(float64(i) * float64(n) / float64(barW)))
			to := int(math.Round(float64(i+1) * float64(n) / float64(barW)))
			if to <= from {
				to = from + 1
			}
			to = min(to, n)
			glyph, style := stateGlyph(aggregateStates(states[from:to]))
			b.WriteString(ui.Render(style, glyph))
		}
	}
	return b.String()
}

func costBar(cost, maxCost float64, barW int) string {
	if barW <= 0 {
		return ""
	}
	if maxCost <= 0 {
		return ui.Render(ui.Dim, strings.Repeat("░", barW))
	}
	filled := int(math.Round(cost / maxCost * float64(barW)))
	filled = min(max(0, filled), barW)
	return ui.Render(costFill, strings.Repeat("█", filled)) +
		ui.Render(ui.Dim, strings.Repeat("░", barW-filled))
}

func (s *reportState) cellCaseStates(cellLabel string, cases []string) []caseState {
	passed := make([]int, len(cases))
	failed := make([]int, len(cases))
	skipped := make([]int, len(cases))
	errors := make([]int, len(cases))
	index := make(map[string]int, len(cases))
	for i, id := range cases {
		index[id] = i
	}
	for _, r := range s.results {
		if r.Cell.Label() != cellLabel {
			continue
		}
		i, ok := index[r.CaseID]
		if !ok {
			continue
		}
		switch r.Status {
		case core.StatusPassed:
			passed[i]++
		case core.StatusFailed:
			failed[i]++
		case core.StatusSkipped:
			skipped[i]++
		case core.StatusError:
			errors[i]++
		}
	}
	out := make([]caseState, len(cases))
	for i := range cases {
		switch {
		case errors[i] > 0:
			out[i] = caseMixed
		case passed[i] > 0 && failed[i] == 0 && skipped[i] == 0:
			out[i] = casePass
		case failed[i] > 0 && passed[i] == 0 && skipped[i] == 0:
			out[i] = caseFail
		case passed[i] > 0 || failed[i] > 0:
			out[i] = caseMixed
		case skipped[i] > 0:
			out[i] = caseSkipped
		default:
			out[i] = caseMissing
		}
	}
	return out
}

func aggregateStates(states []caseState) caseState {
	if len(states) == 0 {
		return caseMissing
	}
	pass, fail, mixed, skipped := 0, 0, 0, 0
	for _, state := range states {
		switch state {
		case casePass:
			pass++
		case caseFail:
			fail++
		case caseMixed:
			mixed++
		case caseSkipped:
			skipped++
		}
	}
	switch {
	case mixed > 0:
		return caseMixed
	case pass == len(states):
		return casePass
	case fail == len(states):
		return caseFail
	case skipped == len(states):
		return caseSkipped
	default:
		return caseMixed
	}
}

func stateGlyph(state caseState) (string, lipgloss.Style) {
	switch state {
	case casePass:
		return "█", ui.Green
	case caseFail:
		return "▒", ui.Red
	case caseMixed:
		return "▓", ui.Yellow
	case caseSkipped:
		return "░", ui.Dim
	default:
		return "·", ui.Dim
	}
}

func pad(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

func latencyPercentile(results []core.Result, cellLabel string, p float64) int64 {
	var values []int64
	for _, r := range results {
		if cellLabel != "" && r.Cell.Label() != cellLabel {
			continue
		}
		if r.Usage.LatencyMS <= 0 {
			continue
		}
		values = append(values, r.Usage.LatencyMS)
	}
	if len(values) == 0 {
		return 0
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	idx := int(math.Ceil(float64(len(values))*p)) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(values) {
		idx = len(values) - 1
	}
	return values[idx]
}

func formatPercent(rate float64, results int) string {
	if results == 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", rate*100)
}

func formatScore(score float64) string {
	return fmt.Sprintf("%.1f", score*100)
}

func formatCost(cost float64) string {
	return fmt.Sprintf("$%.4f", cost)
}

func formatLatency(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	if ms >= 1000 {
		return fmt.Sprintf("%.1fs", float64(ms)/1000)
	}
	return fmt.Sprintf("%dms", ms)
}
