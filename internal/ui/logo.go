package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

var logoArt = []string{
	" █████╗ ███████╗",
	"██╔══██╗██╔════╝",
	"███████║█████╗  ",
	"██╔══██║██╔══╝  ",
	"╚═╝  ╚═╝╚══════╝",
}

var compactLogoArt = []string{
	" █████╗ ███████╗",
	" ██╔══██╗██╔════╝",
	" ╚═╝  ╚═╝╚══════╝",
}

var (
	logoFrom = [3]int{0x7a, 0xa2, 0xf7} // #7aa2f7
	logoTo   = [3]int{0xbb, 0x9a, 0xf7} // #bb9af7
)

// Logo renders the AE wordmark with the brand gradient. compact keeps the
// mark but reduces it to three lines for short terminals.
func Logo(compact bool) string {
	art := logoArt
	if compact {
		art = compactLogoArt
	}
	lines := make([]string, len(art))
	n := float64(len(art) - 1)
	for i, line := range art {
		line = strings.TrimRight(line, " ")
		t := float64(i) / n
		r := int(float64(logoFrom[0]) + t*float64(logoTo[0]-logoFrom[0]))
		g := int(float64(logoFrom[1]) + t*float64(logoTo[1]-logoFrom[1]))
		b := int(float64(logoFrom[2]) + t*float64(logoTo[2]-logoFrom[2]))
		lines[i] = Render(lipgloss.NewStyle().
			Foreground(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", r, g, b))), line)
	}
	return strings.Join(lines, "\n")
}
