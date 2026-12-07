// The Conversation / Trajectory / Scores tabs of the case detail page.
package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
	"charm.land/x/nerdfont"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/trajectory"
	"github.com/agore-dev/agore-eval/internal/ui"
)

var (
	trajCols = []table.Column{
		{Title: "SEQ", Width: 5},
		{Title: "TURN", Width: 6},
		{Title: "KIND", Width: 14},
		{Title: "NAME", Width: 24},
		{Title: "STATUS", Width: 10},
	}

	scoreCols = []table.Column{
		{Title: "GRADER", Width: 16},
		{Title: "KIND", Width: 13},
		{Title: "TURN", Width: 6},
		{Title: "DIMENSION", Width: 12},
		{Title: "VALUE", Width: 7},
		{Title: "LABEL", Width: 7},
		{Title: "CONF", Width: 6},
		{Title: "COST", Width: 9},
	}
)

// renderConv renders Conversation as a crush-style dialogue: each assistant message has
// a dim info header (model icon, model name, turn) and a markdown body; user messages render
// directly (preserving single newlines: user input is not a Markdown source, as in crush).
func (d *detailState) renderConv(width int) string {
	turns := d.turns
	if len(turns) == 0 {
		// No session: synthesize one turn from the result's Input/Final.
		turns = []report.Turn{{Index: 1, Input: d.result.Input, Final: d.result.Final}}
	}
	model := d.result.Cell.Model
	if model == "" {
		model = "model"
	}
	icon := nerdfont.Glyph("\uf2db", "◇")
	headStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	var b strings.Builder
	for i, t := range turns {
		if t.Input != "" {
			b.WriteString(ui.MarkdownNL(t.Input) + "\n")
		}
		if t.Final == "" && t.Input != "" {
			continue // Turns without a reply (e.g. interrupted by an error) keep only the user input
		}
		head := headStyle.Render(fmt.Sprintf("%s %s · turn %d/%d", icon, model, i+1, len(turns)))
		b.WriteString(head + "\n")
		if t.Final != "" {
			b.WriteString(ui.Markdown(t.Final) + "\n")
		}
	}
	// Errors come last in the conversation, reusing the answer header and indent but in red.
	if details := resultFailureDetails(d.result); len(details) > 0 {
		turn := max(1, len(turns))
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(ui.Render(ui.Red, fmt.Sprintf("%s %s · turn %d/%d", icon, model, turn, turn)) + "\n")
		for _, detail := range details {
			for _, line := range strings.Split(strings.TrimRight(detail, "\n"), "\n") {
				for _, wrapped := range strings.Split(lipgloss.Wrap(line, max(20, width-2), ""), "\n") {
					b.WriteString("  " + ui.Render(ui.Red, wrapped) + "\n")
				}
			}
		}
	}
	return b.String()
}

// resultFailureDetails collects the concrete failure details shown in conversation view:
// the raw run error plus rationales from failed/errored scorers.
func resultFailureDetails(r core.Result) []string {
	var out []string
	if r.Error != "" {
		out = append(out, strings.TrimRight(r.Error, "\n"))
	}
	for _, sc := range r.Scores {
		if sc.Status != "error" && sc.Label != "fail" {
			continue
		}
		body := strings.TrimSpace(sc.Rationale)
		if sc.GraderID != "" {
			if body == "" {
				body = sc.GraderID
			} else {
				body = sc.GraderID + ": " + body
			}
		}
		if body != "" {
			out = append(out, body)
		}
	}
	return out
}

// convBody fills the main content area (facts moved to the side panel).
func (d *detailState) convBody(w, h int) string {
	d.convVp.SetWidth(max(20, w))
	d.convVp.SetHeight(max(6, h))
	return d.convVp.View()
}

// caseFacts is the case detail side panel: status chips, metadata and per-turn scores.
// It avoids ui.Properties (its PROPERTY/VALUE headers are noise here) and renders aligned text directly.
func (d *detailState) caseFacts() string {
	r := d.result
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s · %.1f\n", statusGlyph(r.Status), r.Status, resultMeanScore(r)*100)
	fmt.Fprintf(&b, "%d ms · $%.4f · steps %d\n", r.Usage.LatencyMS, r.Usage.CostUSD, r.Usage.Steps)
	var rows [][2]string
	if r.Cell.Agent != "" {
		rows = append(rows, [2]string{"agent", r.Cell.Agent})
	}
	if r.Cell.Model != "" {
		rows = append(rows, [2]string{"model", r.Cell.Model})
	}
	if r.Trial > 0 {
		rows = append(rows, [2]string{"trial", fmt.Sprint(r.Trial)})
	}
	if r.Answer != "" {
		rows = append(rows, [2]string{"answer", r.Answer})
	}
	rows = append(rows,
		[2]string{"tokens", fmt.Sprintf("%d / %d", r.Usage.InputTokens, r.Usage.OutputTokens)},
	)
	keyW := 0
	for _, kv := range rows {
		keyW = max(keyW, len(kv[0]))
	}
	b.WriteString("\n")
	for _, kv := range rows {
		fmt.Fprintf(&b, "%s %s\n", ui.Render(ui.Dim, fmt.Sprintf("%-*s", keyW, kv[0])), kv[1])
	}
	if len(r.Scores) > 0 {
		b.WriteString("\n" + ui.Render(ui.Dim, "scores by turn") + "\n")
		for _, sc := range r.Scores {
			turn := fmt.Sprint(sc.Turn)
			if sc.Turn == 0 {
				turn = "all"
			}
			mark := statusGlyph(core.Status(sc.Label))
			fmt.Fprintf(&b, "%s turn %s · %s\n", mark, turn, sc.GraderID)
		}
	}
	if r.Error != "" {
		b.WriteString("\n" + ui.Render(ui.Red, firstLogLine(r.Error)))
	}
	return b.String()
}

// stepKindShort compresses step kinds into short labels that fit the table column.
func stepKindShort(k core.StepKind) string {
	switch k {
	case core.StepToolCall:
		return "tool.call"
	case core.StepToolResult:
		return "tool.result"
	case core.StepMessage:
		return "message"
	case "error":
		return "error"
	}
	return short(string(k), 12)
}

// trajVisibleKinds is the observable execution path shown in Trajectory: only agent behavior
// (messages, tool calls and results, errors) counts as trajectory; workspace.snapshot/change,
// usage, model, session.start and protocol are session bookkeeping and belong to Logs/Files.
var trajVisibleKinds = map[core.StepKind]bool{
	core.StepToolCall:   true,
	core.StepToolResult: true,
	core.StepMessage:    true,
	"error":             true,
}

// trajRows normalizes the observable path into step rows (aligned with trajStep).
func (d *detailState) trajRows() []table.Row {
	var steps []core.Step
	for _, s := range trajectory.Build(d.records).Steps {
		if trajVisibleKinds[s.Kind] {
			steps = append(steps, s)
		}
	}
	d.trajStep = steps
	rows := make([]table.Row, 0, len(steps))
	for _, s := range steps {
		name := s.Name
		if name == "" {
			name = "-"
		}
		rows = append(rows, table.Row{
			fmt.Sprint(s.Seq),
			fmt.Sprint(s.Turn),
			stepKindShort(s.Kind),
			short(name, 40),
			s.Status,
		})
	}
	return rows
}

// expectedCalls collects expected tool calls (turn 0 is case-level, otherwise per turn).
func expectedCalls(cse *core.CaseSpec) []core.ExpectedToolCall {
	if cse == nil {
		return nil
	}
	if len(cse.Turns) == 0 {
		return cse.Trajectory
	}
	var out []core.ExpectedToolCall
	for _, t := range cse.Turns {
		out = append(out, t.Trajectory...)
	}
	return out
}

// trajVerdict is the top comparison bar: expected vs actual sequence (paired by position,
// display only; grading semantics come from the trajectory grader).
func (d *detailState) trajVerdict() string {
	expected := expectedCalls(d.cse)
	actual := trajectory.ToolCalls(trajectory.Build(d.records))
	if len(expected) == 0 && len(actual) == 0 {
		if len(d.trajStep) > 0 {
			return ui.Render(ui.Dim, "no tool calls observed")
		}
		return ui.Render(ui.Dim, "no trajectory data")
	}
	parts := make([]string, 0, len(expected))
	for _, e := range expected {
		parts = append(parts, e.Tool)
	}
	matched := 0
	for i, e := range expected {
		if i < len(actual) && e.Tool == actual[i].Name {
			matched++
		}
	}
	line := fmt.Sprintf("expected: %s", strings.Join(parts, " → "))
	if len(expected) == 0 {
		line = "expected: (none)"
	}
	style := ui.Green
	if matched < len(expected) {
		style = ui.Red
	}
	line += "  " + style.Render(fmt.Sprintf("%d/%d matched", matched, len(expected)))
	for _, sc := range d.result.Scores {
		if sc.Dimension == "trajectory" || sc.GraderID == "trajectory" {
			line += ui.Render(ui.Dim, fmt.Sprintf(" · score %.1f %s", sc.Value*100, sc.Label))
		}
	}
	if d.cse == nil {
		line = ui.Render(ui.Dim, "(cases.json missing — expected hidden)") + "  " + line
	}
	return line
}

// trajBody is the comparison bar, step table and an enter-expanded lower pane (args/result JSON).
func (d *detailState) trajBody(w, h int) string {
	bh := h
	if d.expand {
		bh = h * 3 / 5
	}
	d.trajTbl.SetWidth(max(40, w))
	d.trajTbl.SetHeight(max(4, bh-3))
	var b strings.Builder
	b.WriteString(d.trajVerdict() + "\n")
	b.WriteString(d.trajTbl.View())
	if d.expand {
		b.WriteString("\n" + d.stepDetail(w, h-bh-1))
	} else {
		b.WriteString("\n" + ui.Render(ui.Dim, "enter expand step detail"))
	}
	return b.String()
}

// stepDetail is the lower pane: selected step's args / result side by side (full JSON, no truncation).
func (d *detailState) stepDetail(w, h int) string {
	cur := d.trajTbl.Cursor()
	if cur < 0 || cur >= len(d.trajStep) {
		return ui.Render(ui.Dim, "no step selected")
	}
	s := d.trajStep[cur]
	args, _ := prettyJSON(s.Args)
	res, _ := prettyJSON(s.Result)
	if args == "" && res == "" {
		return ui.Render(ui.Dim, fmt.Sprintf("step %d · %s · no args/result", s.Seq, s.Kind))
	}
	half := max(16, (w-3)/2)
	left := panel("args", trimLines(args, max(3, h-2)), half, h)
	right := panel("result", trimLines(res, max(3, h-2)), half, h)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, "   ", right)
}

// scoreRows builds score table rows.
func (d *detailState) scoreRows() []table.Row {
	rows := make([]table.Row, 0, len(d.result.Scores))
	for _, sc := range d.result.Scores {
		turn := fmt.Sprint(sc.Turn)
		if sc.Turn == 0 {
			turn = "-"
		}
		dim := sc.Dimension
		if dim == "" {
			dim = "-"
		}
		conf := "-"
		if sc.Confidence > 0 {
			conf = fmt.Sprintf("%.2f", sc.Confidence)
		}
		cost := "-"
		if sc.CostUSD > 0 {
			cost = fmt.Sprintf("$%.4f", sc.CostUSD)
		}
		rows = append(rows, table.Row{
			short(sc.GraderID, 20), sc.Kind, turn, dim,
			fmt.Sprintf("%.1f", sc.Value*100), sc.Label, conf, cost,
		})
	}
	return rows
}

// scoresBody is the score table plus a lower pane with full rationale and evidence.
func (d *detailState) scoresBody(w, h int) string {
	bh := h
	if d.expand {
		bh = h * 3 / 5
	}
	d.scoreTbl.SetWidth(max(40, w))
	d.scoreTbl.SetHeight(max(4, bh-3))
	var b strings.Builder
	b.WriteString(d.scoreTbl.View())
	if d.expand {
		b.WriteString("\n" + d.scoreDetail(w, h-bh-1))
	} else {
		b.WriteString("\n" + ui.Render(ui.Dim, "enter expand rationale"))
	}
	return b.String()
}

func (d *detailState) scoreDetail(w, h int) string {
	cur := d.scoreTbl.Cursor()
	if cur < 0 || cur >= len(d.result.Scores) {
		return ui.Render(ui.Dim, "no score selected")
	}
	sc := d.result.Scores[cur]
	var b strings.Builder
	head := fmt.Sprintf("%s · turn %d · %s · %.1f %s", sc.GraderID, sc.Turn, sc.Dimension, sc.Value*100, sc.Label)
	b.WriteString(ui.Header.Render(head) + "\n")
	if sc.Rationale != "" {
		b.WriteString(sc.Rationale + "\n")
	}
	for _, ev := range sc.Evidence {
		b.WriteString(ui.Render(ui.Dim, "> "+ev) + "\n")
	}
	return trimLines(b.String(), max(3, h-1))
}

// prettyJSON renders a map as indented JSON; empty values return an empty string.
func prettyJSON(v map[string]any) (string, bool) {
	if len(v) == 0 {
		return "", false
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprint(v), true
	}
	return string(b), true
}

// trimLines truncates to n lines (for height-limited panels so the border never overflows).
func trimLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = append(lines[:n], ui.Render(ui.Dim, fmt.Sprintf("… (%d more lines)", len(lines)-n)))
	}
	return strings.Join(lines, "\n")
}
