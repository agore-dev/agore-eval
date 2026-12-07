// Shared modal component with a uniform header / content / footer layout.
// Crush style: rounded border, themed stroke and a background distinct from the main view instead of box-drawing stitching.
package cli

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/ui"
)

// modal is the uniform popup: title, subtitle, content area and footer hint.
type modal struct {
	title    string
	subtitle string
	body     string
	footer   string
	width    int
}

func (m modal) View() string {
	inner := max(20, m.width-8) // border 2 + padding 4 + margin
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

// overlay centers the modal over the base view (centered left offset and vertically).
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
