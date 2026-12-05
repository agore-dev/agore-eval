// case 详情页的 Conversation / Trajectory / Scores 三个 Tab。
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

// renderConv 以 crush 式对话流渲染 Conversation：每条 assistant 消息带
// dim 信息头（模型图标 + 模型名 + 轮次），正文为 markdown；user 消息直接
// 渲染（保留单换行——用户输入不是 Markdown 源，与 crush 一致）。
func (d *detailState) renderConv(width int) string {
	turns := d.turns
	if len(turns) == 0 {
		// session 缺失：用 result 的 Input/Final 合成一轮。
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
			continue // 未获回复的轮次（如出错中断）只留用户输入
		}
		head := headStyle.Render(fmt.Sprintf("%s %s · turn %d/%d", icon, model, i+1, len(turns)))
		b.WriteString(head + "\n")
		if t.Final != "" {
			b.WriteString(ui.Markdown(t.Final) + "\n")
		}
	}
	// 错误排在对话末尾、沿用回答的头部与缩进，但整块用红色。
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

// resultFailureDetails 汇总对话详情中要展示的具体失败信息：
// 运行错误原文，以及失败/出错 scorer 的判分理由。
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

// convBody 对话流占满主内容区（facts 已移入右侧信息面板）。
func (d *detailState) convBody(w, h int) string {
	d.convVp.SetWidth(max(20, w))
	d.convVp.SetHeight(max(6, h))
	return d.convVp.View()
}

// caseFacts 是 case 详情右栏：状态 chips + 元信息 + 每 turn 得分。
// 不用 ui.Properties（其 PROPERTY/VALUE 表头在此是噪音），直接对齐渲染。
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

// stepKindShort 把步骤类型压缩为短标签（表格列宽容纳）。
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

// trajVisibleKinds 是 Trajectory Tab 展示的可观察执行路径：只有 agent 行为
// （消息、工具调用与结果、错误）属于"轨迹"；workspace.snapshot/change、
// usage、model、session.start、protocol 是会话 bookkeeping，归 Logs/Files。
var trajVisibleKinds = map[core.StepKind]bool{
	core.StepToolCall:   true,
	core.StepToolResult: true,
	core.StepMessage:    true,
	"error":             true,
}

// trajRows 把可观察执行路径归一化为步骤行（与 trajStep 对齐）。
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

// expectedCalls 汇总 case 的期望工具调用（turn 0 为 case 级，否则逐轮）。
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

// trajVerdict 顶部对比条：期望序列 vs 实际序列（按位置配对计数，
// 仅为展示；判分语义以 trajectory grader 为准）。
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

// trajBody 上对比条 + 步骤表 + enter 展开的下分栏（args/result JSON）。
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

// stepDetail 下分栏：选中步骤的 args / result 左右分栏（完整 JSON，不截断）。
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

// scoreRows 生成得分表行。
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

// scoresBody 得分表 + 下分栏（rationale 与 evidence 全文）。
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

// prettyJSON 把 map 渲染为缩进 JSON；空值返回空串。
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

// trimLines 截断到 n 行（用于受限高度面板，保住边框不溢出）。
func trimLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = append(lines[:n], ui.Render(ui.Dim, fmt.Sprintf("… (%d more lines)", len(lines)-n)))
	}
	return strings.Join(lines, "\n")
}
