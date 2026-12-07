// Cell detail page: Summary (totals), Scorers (per scorer), Results (all results for the cell).
package cli

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/bubbles/v2/table"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/ui"
)

var cellScoreCols = []table.Column{
	{Title: "SCORER", Width: 18},
	{Title: "COUNT", Width: 7},
	{Title: "MEAN", Width: 8},
	{Title: "PASS", Width: 8},
	{Title: "ERRORS", Width: 8},
}

func (d *detailState) cellBody(w, h int) string {
	switch d.active {
	case 0:
		return d.cellSummaryBody(w, h)
	case 1:
		bh := h
		if d.expand {
			bh = h * 3 / 5
		}
		d.cellScoreTbl.SetWidth(max(40, w))
		d.cellScoreTbl.SetHeight(max(4, bh-3))
		var b strings.Builder
		b.WriteString(d.cellScoreTbl.View())
		if d.expand {
			b.WriteString("\n" + d.cellScoreDetail(w, h-bh-1))
		} else {
			b.WriteString("\n" + ui.Render(ui.Dim, "enter expand failing cases"))
		}
		return b.String()
	case 2:
		d.cellTbl.SetWidth(max(40, w))
		d.cellTbl.SetHeight(max(5, h-1))
		return d.cellTbl.View()
	}
	return ""
}

// cellSummaryBody compares the cell with the global average (raw totals live in the side panel; only the comparison is shown here).
func (d *detailState) cellSummaryBody(w, h int) string {
	cs := d.cell
	t := cs.Totals
	gResults, gPassed := 0, 0
	gScoreSum, gScored := 0.0, 0
	gCost := 0.0
	var gLatency int64
	for _, r := range d.cellAll {
		gResults++
		gCost += r.Usage.CostUSD
		gLatency += r.Usage.LatencyMS
		if r.Status == core.StatusPassed {
			gPassed++
		}
		if v := resultMeanScore(r); v > 0 || len(r.Scores) > 0 {
			gScoreSum += v
			gScored++
		}
	}
	global := [][2]string{
		{"pass_rate", "0.0%"},
		{"mean_score", "-"},
		{"cost/result", fmt.Sprintf("$%.4f", 0.0)},
		{"latency", "0 ms"},
	}
	if gResults > 0 {
		global[0][1] = fmt.Sprintf("%.1f%%", float64(gPassed)/float64(gResults)*100)
		global[2][1] = fmt.Sprintf("$%.4f", gCost/float64(gResults))
		global[3][1] = fmt.Sprintf("%d ms", gLatency/int64(gResults))
	}
	if gScored > 0 {
		global[1][1] = fmt.Sprintf("%.1f", gScoreSum/float64(gScored)*100)
	}
	cell := [][2]string{
		{"pass_rate", fmt.Sprintf("%.1f%%", t.PassRate*100)},
		{"mean_score", fmt.Sprintf("%.1f", t.MeanScore*100)},
		{"cost/result", fmt.Sprintf("$%.4f", t.CostUSD/float64(max(1, t.Results)))},
		{"latency", fmt.Sprintf("%d ms", t.LatencyMS/int64(max(1, t.Results)))},
	}
	tbl := ui.NewTable("METRIC", "THIS CELL", "GLOBAL AVG")
	for i := range cell {
		tbl.Row(cell[i][0], cell[i][1], global[i][1])
	}
	return tbl.Render()
}

// cellScoreRows builds per-scorer table rows (sorted by scorer name for stable output).
func (d *detailState) cellScoreRows() []table.Row {
	names := make([]string, 0, len(d.cell.Scorers))
	for name := range d.cell.Scorers {
		names = append(names, name)
	}
	sort.Strings(names)
	rows := make([]table.Row, 0, len(names))
	for _, name := range names {
		ss := d.cell.Scorers[name]
		rows = append(rows, table.Row{
			name,
			fmt.Sprint(ss.Count),
			fmt.Sprintf("%.1f", ss.Mean*100),
			fmt.Sprintf("%.1f%%", ss.PassRate*100),
			fmt.Sprint(ss.Errors),
		})
	}
	return rows
}

// cellScoreDetail is the lower pane: failing cases for the selected scorer (first 20).
func (d *detailState) cellScoreDetail(w, h int) string {
	cur := d.cellScoreTbl.Cursor()
	names := make([]string, 0, len(d.cell.Scorers))
	for name := range d.cell.Scorers {
		names = append(names, name)
	}
	sort.Strings(names)
	if cur < 0 || cur >= len(names) {
		return ui.Render(ui.Dim, "no scorer selected")
	}
	name := names[cur]
	var fails []string
	for _, r := range d.cellResults {
		for _, sc := range r.Scores {
			if sc.GraderID != name || sc.Label == "pass" {
				continue
			}
			fails = append(fails, fmt.Sprintf("%s · trial %d · %.1f", r.CaseID, r.Trial, sc.Value*100))
		}
	}
	var b strings.Builder
	b.WriteString(ui.Header.Render(name) + "\n")
	if len(fails) == 0 {
		b.WriteString(ui.Render(ui.Green, "all cases passed"))
		return b.String()
	}
	limit := min(len(fails), 20)
	for _, f := range fails[:limit] {
		b.WriteString("✗ " + f + "\n")
	}
	if len(fails) > limit {
		fmt.Fprintf(&b, "%s\n", ui.Render(ui.Dim, fmt.Sprintf("… (%d more)", len(fails)-limit)))
	}
	return trimLines(b.String(), max(3, h-1))
}

// cellResultRows renders this cell's results with the Explorer row layout.
func (d *detailState) cellResultRows() []table.Row {
	rows := make([]table.Row, 0, len(d.cellResults))
	for _, r := range d.cellResults {
		rows = append(rows, explorerRow(r))
	}
	return rows
}
