// ntcharts 图表构建：运行屏的通过率趋势线，以及 Overview 的每 cell 条形图。
// 所有 ntcharts 调用收口在本文件，便于跟进其 v2 API 变动。
package cli

import (
	"fmt"
	"math"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/report"
	"github.com/agore-dev/agore-eval/internal/ui"
)

// scoreTrend 是逐结果的得分条形图（窗口 50 条）：每条结果一根竖条，
// 高度为得分（0–1），绿色通过、红色失败，实时追加。
type scoreTrend struct {
	scores []float64
	passed []bool
	w, h   int
}

func newScoreTrend(w, h int) scoreTrend {
	return scoreTrend{w: max(20, w), h: max(5, h)}
}

func (t *scoreTrend) resize(w, h int) {
	t.w, t.h = max(20, w), max(5, h)
}

func (t *scoreTrend) add(score float64, passed bool) {
	t.scores = append(t.scores, score)
	t.passed = append(t.passed, passed)
	if len(t.scores) > 50 {
		t.scores = t.scores[len(t.scores)-50:]
		t.passed = t.passed[len(t.passed)-50:]
	}
}

func (t scoreTrend) View() string {
	if len(t.scores) == 0 {
		return ui.Render(ui.Dim, "trend: waiting for results…")
	}
	n := min(len(t.scores), t.w)
	scores := t.scores[len(t.scores)-n:]
	passed := t.passed[len(t.passed)-n:]
	plotH := t.h - 1
	var b strings.Builder
	for row := plotH - 1; row >= 0; row-- {
		for i := range scores {
			barH := int(math.Round(scores[i] * float64(plotH)))
			if barH > row {
				style := ui.Green
				if !passed[i] {
					style = ui.Red
				}
				b.WriteString(style.Render("█"))
			} else {
				b.WriteString(" ")
			}
		}
		b.WriteString("\n")
	}
	b.WriteString(ui.Render(ui.Dim, strings.Repeat("─", n)))
	return b.String()
}

// cellBars 渲染每 cell 的单指标水平条形（label + 比例条 + 数值）。
// selected 为当前光标行：整行反色高亮（与表格整行选中同机制——整行套一个样式）。
// 说明：ntcharts barchart 在单 cell 场景下标签与条宽表现不可用（自动宽度
// 会把唯一的条拉满整行、水平模式不绘制标签），因此条形图手工渲染；
// 趋势线仍使用 ntcharts linechart。
func cellBars(cells []report.CellSummary, metric string, w int, selected int) string {
	if len(cells) == 0 {
		return ""
	}
	labelW := 0
	maxV := 0.0
	for _, c := range cells {
		labelW = max(labelW, len(c.CellLabel))
		if metric == "pass_rate" {
			maxV = 100
		} else if c.Totals.CostUSD > maxV {
			maxV = c.Totals.CostUSD
		}
	}
	labelW = min(labelW, max(12, w-24))
	barW := max(10, w-labelW-12)
	if maxV <= 0 {
		maxV = 1
	}
	var b strings.Builder
	for i, c := range cells {
		v := c.Totals.CostUSD
		valText := fmt.Sprintf("$%.4f", v)
		if metric == "pass_rate" {
			v = c.Totals.PassRate * 100
			valText = fmt.Sprintf("%.1f%%", v)
		}
		filled := int(math.Round(v / maxV * float64(barW)))
		filled = min(max(0, filled), barW)
		line := fmt.Sprintf("%-*s %s%s %s",
			labelW, short(c.CellLabel, labelW),
			ui.Render(ui.Green, strings.Repeat("█", filled)),
			ui.Render(ui.Dim, strings.Repeat("░", barW-filled)),
			valText)
		if i == selected {
			line = lipgloss.NewStyle().
				Background(lipgloss.Color("62")).
				Foreground(lipgloss.Color("231")).
				Render(" " + line + " ")
		}
		b.WriteString(line + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func chartTitle(s string) string {
	return ui.Render(ui.Dim, fmt.Sprintf(" %s", s))
}
