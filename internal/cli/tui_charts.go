// ntcharts 图表构建：运行屏的通过率趋势线，以及 Overview 的每 cell 条形图。
// 所有 ntcharts 调用收口在本文件，便于跟进其 v2 API 变动。
package cli

import (
	"math"
	"strings"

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
