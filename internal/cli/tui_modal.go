// 公共模态框组件：统一 header / content / footer 布局。
// crush 风格：圆角边框 + 主题色描边 + 与主背景区分的底色，替代线框拼接。
package cli

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/ui"
)

// modal 是统一的弹窗：标题、副标题、内容区、底部提示。
type modal struct {
	title    string
	subtitle string
	body     string
	footer   string
	width    int
}

func (m modal) View() string {
	inner := max(20, m.width-8) // border 2 + padding 4 + 余量
	header := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("231")).Render(m.title)
	if m.subtitle != "" {
		header += "\n" + ui.Render(ui.Dim, m.subtitle)
	}
	rule := lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render(strings.Repeat("─", max(1, inner-2)))
	footer := ui.Render(ui.Dim, m.footer)
	content := header + "\n" + rule + "\n" + m.body + "\n" + rule + "\n" + footer
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(0, 2).
		Width(inner + 4).
		Render(content)
}

// overlay 把模态框居中叠加在底层视图上（左边距居中 + 垂直居中）。
func overlay(base, box string, w, h int) string {
	boxLines := strings.Split(box, "\n")
	bw := 0
	for _, l := range boxLines {
		bw = max(bw, lipgloss.Width(l))
	}
	margin := max(0, (w-bw)/2)
	y := max(0, (h-len(boxLines))/2)
	baseLines := strings.Split(base, "\n")
	out := make([]string, 0, h)
	for i := 0; i < h; i++ {
		switch {
		case i >= y && i < y+len(boxLines):
			out = append(out, strings.Repeat(" ", margin)+boxLines[i-y])
		case i < len(baseLines):
			out = append(out, baseLines[i])
		default:
			out = append(out, "")
		}
	}
	return strings.Join(out, "\n")
}
