// TUI frame, logo, header, filter bar and key bar: a k9s-style application shell.
package cli

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/ui"
	"github.com/charmbracelet/x/ansi"
)

var logoArt = []string{
	" █████╗ ███████╗",
	"██╔══██╗██╔════╝",
	"███████║█████╗  ",
	"██╔══██║██╔══╝  ",
	"╚═╝  ╚═╝╚══════╝",
}

var (
	logoFrom = [3]int{0x7a, 0xa2, 0xf7} // #7aa2f7
	logoTo   = [3]int{0xbb, 0x9a, 0xf7} // #bb9af7
)

// renderLogo interpolates the "AE" ASCII art line by line (brand blue to purple).
func renderLogo() string {
	lines := make([]string, len(logoArt))
	n := float64(len(logoArt) - 1)
	for i, art := range logoArt {
		t := float64(i) / n
		r := int(float64(logoFrom[0]) + t*float64(logoTo[0]-logoFrom[0]))
		g := int(float64(logoFrom[1]) + t*float64(logoTo[1]-logoFrom[1]))
		b := int(float64(logoFrom[2]) + t*float64(logoTo[2]-logoFrom[2]))
		lines[i] = lipgloss.NewStyle().
			Foreground(lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", r, g, b))).
			Render(art)
	}
	return strings.Join(lines, "\n")
}

const logoHeight = 5

// sidebarW is the right column width (logo plus info panel); main content takes the rest.
const sidebarW = 30

// layoutWidths hides the side panel on narrow terminals so the logo and main content do not squeeze each other.
func layoutWidths(inner int) (main, side int, showSide bool) {
	if inner >= sidebarW+2+72 {
		return inner - sidebarW - 2, sidebarW, true
	}
	return max(20, inner), 0, false
}

// kvBlock renders aligned key/value rows (the info panel's general content unit).
func kvBlock(info [][2]string) string {
	lines := make([]string, 0, len(info))
	for _, kv := range info {
		lines = append(lines, ui.Render(ui.Dim, fmt.Sprintf("%-11s", kv[0]))+kv[1])
	}
	return strings.Join(lines, "\n")
}

// sidebar renders the right column: logo on top, caller-provided info panel content below.
// Overlong lines are truncated (ANSI-aware) so main width stays stable and the frame never shifts.
func sidebar(panel string) string {
	lines := strings.Split(panel, "\n")
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, sidebarW, "")
	}
	return renderLogo() + "\n\n" + strings.Join(lines, "\n")
}

// sideBySide joins main content and right column horizontally (the top level of the crush-style three-column layout).
func sideBySide(main, side string) string {
	return lipgloss.JoinHorizontal(lipgloss.Top, main, "  ", side)
}

// titledBorder draws the frame with lipgloss.Border (the top edge is assembled from styled segments with the title embedded),
// with horizontal padding inside the border.
func titledBorder(title, content string, w, h int) string {
	body := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("8")).
		BorderTop(false).
		Padding(0, 1).
		Width(max(10, w)).
		Height(max(2, h-2)).
		Render(content)
	edge := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	titleText := " " + title + " "
	top := edge.Render("╭─") +
		lipgloss.NewStyle().Foreground(lipgloss.Color("12")).Render(titleText) +
		edge.Render(strings.Repeat("─", max(0, w-3-lipgloss.Width(titleText)))+"╮")
	return top + "\n" + body
}

// panel is a dim-bordered content panel with a title (and padding).
func panel(title, content string, w, h int) string {
	body := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("8")).
		BorderTop(false).
		Padding(0, 1).
		Width(max(8, w)).
		Height(max(2, h-2)).
		Render(content)
	edge := lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	titleText := " " + title + " "
	top := edge.Render("╭─") +
		ui.Render(ui.Dim, titleText) +
		edge.Render(strings.Repeat("─", max(0, w-3-lipgloss.Width(titleText)))+"╮")
	return top + "\n" + body
}

// divider separates the hero from the content area.
func divider(w int) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render(strings.Repeat("─", max(1, w)))
}

// padLines pads content to n lines (empty lines when short, truncation when long) to pin the footer to the bottom.
func padLines(content string, n int) string {
	lines := strings.Split(content, "\n")
	for len(lines) < n {
		lines = append(lines, "")
	}
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}

// tabsRow puts tabs left and filter/status right, aligned on one row.
func tabsRow(tabs, right string, w int) string {
	gap := w - lipgloss.Width(tabs) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return tabs + strings.Repeat(" ", gap) + right
}

// ---- Keys and footer ----

// Shared key definitions: help display and key.Matches share one binding (Crush-style declaration).
var (
	keyQuit      = key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit"))
	keyHelp      = key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help"))
	keyTab1      = key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "overview"))
	keyTab2      = key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "explorer"))
	keyTab3      = key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "failures"))
	keyViews     = key.NewBinding(key.WithKeys("1", "2", "3"), key.WithHelp("1-3", "view"))
	keyNextTab   = key.NewBinding(key.WithKeys("tab", "right", "l"), key.WithHelp("tab", "next"))
	keyPrevTab   = key.NewBinding(key.WithKeys("shift+tab", "left", "h"), key.WithHelp("shift+tab", "prev"))
	keyDetail    = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "detail"))
	keyFilter    = key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "filter"))
	keyExport    = key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "export html"))
	keyEsc       = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back"))
	keyFormUp    = key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑↓", "field"))
	keyFormDown  = key.NewBinding(key.WithKeys("down", "j"))
	keyFormLeft  = key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("←→", "option"))
	keyFormRight = key.NewBinding(key.WithKeys("right", "l"))
	keyApply     = key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "apply"))
	keyFormEsc   = key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel"))
)

// Detail-page keys: outer bindings are unreachable while the page stack isolates, so keys like 1-5/q can be reused safely.
var (
	keyBack    = key.NewBinding(key.WithKeys("esc", "q"), key.WithHelp("esc", "back"))
	keyDetTab1 = key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "conversation"))
	keyDetTab2 = key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "trajectory"))
	keyDetTab3 = key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "scores"))
	keyDetTab4 = key.NewBinding(key.WithKeys("4"), key.WithHelp("4", "logs"))
	keyDetTab5 = key.NewBinding(key.WithKeys("5"), key.WithHelp("5", "files"))
	keyDetTabs = key.NewBinding(key.WithKeys("1", "2", "3", "4", "5"), key.WithHelp("1-5", "tab"))
	keyExpand  = key.NewBinding(key.WithKeys("enter", "o"), key.WithHelp("enter", "expand"))
	keyLogType = key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "log type"))
	keyScroll  = key.NewBinding(key.WithKeys("j", "k", "up", "down"), key.WithHelp("j/k", "scroll"))
)

// reportKeys supplies footer help keys from the shared definitions.
type reportKeys struct{}

func (reportKeys) ShortHelp() []key.Binding {
	return []key.Binding{keyDetail, keyFilter, keyViews, keyExport, keyQuit}
}

func (reportKeys) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{keyDetail, keyFilter, keyViews, keyExport, keyEsc, keyQuit},
		{keyNextTab, keyPrevTab, keyHelp},
	}
}

// detailKeys was removed: the detail footer is generated per active tab (detailState.footerKeys),
// showing only keys that matter now.
