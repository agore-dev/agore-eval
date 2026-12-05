// TUI 外框、Logo、页眉、过滤器栏与键位栏：k9s 风格的应用框架。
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

// renderLogo 逐行插值渲染 "AE" 字符画（品牌蓝 → 紫）。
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

// sidebarW 是右侧栏宽度（Logo + 信息面板）；主内容区占剩余宽度。
const sidebarW = 30

// layoutWidths 在窄终端隐藏侧栏，避免 Logo 与主内容互相挤压。
func layoutWidths(inner int) (main, side int, showSide bool) {
	if inner >= sidebarW+2+72 {
		return inner - sidebarW - 2, sidebarW, true
	}
	return max(20, inner), 0, false
}

// kvBlock 渲染对齐的 key/value 行（信息面板的通用内容单元）。
func kvBlock(info [][2]string) string {
	lines := make([]string, 0, len(info))
	for _, kv := range info {
		lines = append(lines, ui.Render(ui.Dim, fmt.Sprintf("%-11s", kv[0]))+kv[1])
	}
	return strings.Join(lines, "\n")
}

// sidebar 渲染右栏：Logo 置顶，下面是调用方的信息面板内容。
// 各行超长部分截断（ANSI 感知），保证主内容区宽度稳定、外框不错位。
func sidebar(panel string) string {
	lines := strings.Split(panel, "\n")
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, sidebarW, "")
	}
	return renderLogo() + "\n\n" + strings.Join(lines, "\n")
}

// sideBySide 把主内容区与右栏横向拼接（crush 式三栏布局的顶层结构）。
func sideBySide(main, side string) string {
	return lipgloss.JoinHorizontal(lipgloss.Top, main, "  ", side)
}

// titledBorder 用 lipgloss.Border 绘制外框（顶边由样式化分段拼合，标题嵌入其中），
// 边框内含水平 padding。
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

// panel 是带标题的 dim 边框内容面板（含 padding）。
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

// divider 是 Hero 与内容区之间的分割线。
func divider(w int) string {
	return lipgloss.NewStyle().Foreground(lipgloss.Color("8")).Render(strings.Repeat("─", max(1, w)))
}

// padLines 把内容补齐到 n 行（不足补空行，超出截断），用于把页脚钉在屏幕底部。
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

// tabsRow 左侧标签、右侧过滤器/状态，整行对齐。
func tabsRow(tabs, right string, w int) string {
	gap := w - lipgloss.Width(tabs) - lipgloss.Width(right)
	if gap < 1 {
		gap = 1
	}
	return tabs + strings.Repeat(" ", gap) + right
}

// ---- 键位与底栏 ----

// 共享键位定义：help 显示与 key.Matches 匹配共用同一份绑定（Crush 式声明）。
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

// 详情页键位：页栈隔离生效期间外层绑定全部不可达，故可安全复用 1-5/q 等键。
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

// reportKeys 为底栏 help 提供键位（来自共享定义）。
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

// detailKeys 已移除：详情页底栏按当前 Tab 动态生成（detailState.footerKeys），
// 只显示此刻有意义的键位。
