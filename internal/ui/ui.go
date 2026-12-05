// Package ui 提供统一的终端样式主题：状态色系、标题、弱化文本与摘要面板。
// 通过 Init 接通 --no-color 与 TTY 检测；非交互环境下所有样式自动退化为纯文本。
package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/ansi"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/log"
	"github.com/muesli/termenv"
	"golang.org/x/term"
)

var interactive bool

// Init 配置全局颜色输出。noColor 为显式禁用；stdout 非 TTY 时同样禁用。
// lipgloss v2 没有 SetColorProfile：无色输出通过包级 Writer 的 profile 降采样实现；
// charm/log（v1 栈）与 glamour（v1 栈）分别用各自的 SetColorProfile 接口。
func Init(noColor bool) {
	interactive = !noColor && isTTY(os.Stdout)
	if !interactive {
		lipgloss.Writer.Profile = colorprofile.Ascii
		log.SetColorProfile(termenv.Ascii)
	}
	log.SetReportTimestamp(false)
	// 预热 markdown 样式（含终端背景查询）：该查询可能阻塞等待终端应答，
	// 必须在进入 TUI 事件循环前完成（markdown 渲染会在 Update 中惰性触发）。
	markdownStyle()
}

// Interactive 报告当前是否以彩色模式输出（TTY 且未禁用颜色）。
func Interactive() bool { return interactive }

// Width returns the terminal width, or a stable default when stdout is not a TTY.
func Width() int {
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 {
		return 100
	}
	return width
}

// IsTTY 报告给定文件是否为终端。
func IsTTY(f *os.File) bool { return isTTY(f) }

func isTTY(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

var (
	// Header 用于标题行。
	Header = lipgloss.NewStyle().Bold(true)
	// Dim 用于弱化文本（标签、提示、次要信息）。
	Dim = lipgloss.NewStyle().Faint(true)
	// Green / Red / Yellow 为状态色。
	Green  = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	Red    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	Yellow = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))

	// Panel 用于摘要面板。
	Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("8")).
		Padding(0, 1)
)

// Render 渲染样式文本。v2 中 Style.Render 恒输出 ANSI（profile 处理在写入层），
// 而 Ascii 降采样仍会残留空转义序列——因此非交互（管道 / --no-color）直接返回原文，
// 保证 CI 与文档引用的输出逐字节纯净；交互模式下经 lipgloss.Writer 输出彩色文本。
func Render(style lipgloss.Style, s string) string {
	if !interactive {
		return s
	}
	return lipgloss.Sprint(style.Render(s))
}

// glamour 渲染器：仅在交互模式下使用（自动暗/亮样式），惰性初始化。
var (
	mdOnce     sync.Once
	mdRenderer *glamour.TermRenderer
	mdNLOnce   sync.Once
	mdNLRdr    *glamour.TermRenderer
	jsonOnce   sync.Once
	jsonRdr    *glamour.TermRenderer
)

// markdownStyle 的解析只做一次。终端主题只看 GLAMOUR_STYLE 环境变量，
// 默认 Tokyo Night（暗色）——不调用 termenv.HasDarkBackground() 之类
// 的交互式终端查询：那些查询会打开 /dev/tty 阻塞读，可能吞掉用户按键
// 并把首键卡死；TUI 外观本身即暗色，无需探测。
var (
	mdStyleOnce sync.Once
	mdStyle     ansi.StyleConfig
)

func markdownStyle() ansi.StyleConfig {
	mdStyleOnce.Do(func() {
		style := styles.TokyoNightStyleConfig
		switch strings.ToLower(os.Getenv("GLAMOUR_STYLE")) {
		case "light":
			style = styles.LightStyleConfig
		case "dark":
			style = styles.DarkStyleConfig
		}
		// 去掉文档与代码块的背景色：内容直接落在模态框/终端背景上，
		// 避免不同终端对 hex 背景渲染不一致产生的"文字背景"色块。
		style.Document.BackgroundColor = nil
		style.CodeBlock.BackgroundColor = nil
		// Glamour's standard styles prefix H2-H6 with literal Markdown markers.
		// The terminal report reads better without them.
		style.H2.Prefix = " "
		style.H3.Prefix = " "
		style.H4.Prefix = " "
		style.H5.Prefix = " "
		style.H6.Prefix = " "
		mdStyle = style
	})
	return mdStyle
}

func renderWidth(preferred int) int {
	width := Width()
	if width >= preferred {
		return preferred
	}
	if width < 40 {
		return 40
	}
	return width - 2
}

func markdownRenderer() (*glamour.TermRenderer, error) {
	var err error
	mdOnce.Do(func() {
		mdRenderer, err = glamour.NewTermRenderer(
			glamour.WithStyles(markdownStyle()),
			glamour.WithWordWrap(renderWidth(100)),
			glamour.WithTableWrap(true),
		)
	})
	return mdRenderer, err
}

func jsonDetailRenderer() (*glamour.TermRenderer, error) {
	var err error
	jsonOnce.Do(func() {
		jsonRdr, err = glamour.NewTermRenderer(
			glamour.WithStyles(markdownStyle()),
			glamour.WithWordWrap(renderWidth(200)),
		)
	})
	return jsonRdr, err
}

// Markdown 将 Markdown 渲染为终端文本；非交互环境原样返回（CI 输出逐字节稳定）。
func Markdown(body string) string {
	if !interactive {
		return body
	}
	r, err := markdownRenderer()
	if err != nil {
		return body
	}
	out, err := r.Render(body)
	if err != nil {
		return body
	}
	return strings.TrimRight(out, "\n") + "\n"
}

// MarkdownNL 渲染"用户 authored"文本：保留单换行（用户输入不是 Markdown 源，
// 孤换行是有意的行），其余样式与 Markdown 一致（crush 的 UserMarkdownRenderer）。
func MarkdownNL(body string) string {
	if !interactive {
		return body
	}
	var err error
	mdNLOnce.Do(func() {
		mdNLRdr, err = glamour.NewTermRenderer(
			glamour.WithStyles(markdownStyle()),
			glamour.WithWordWrap(renderWidth(100)),
			glamour.WithPreservedNewLines(),
		)
	})
	if err != nil || mdNLRdr == nil {
		return body
	}
	out, err := mdNLRdr.Render(body)
	if err != nil {
		return body
	}
	return strings.TrimRight(out, "\n") + "\n"
}

// JSON 返回带语法高亮的 JSON 终端文本；非交互或渲染失败时回退为 MarshalIndent 原文。
func JSON(v any) string {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprint(v)
	}
	src := string(b)
	if !interactive {
		return src
	}
	r, err := jsonDetailRenderer()
	if err != nil {
		return src
	}
	out, err := r.Render("```json\n" + src + "\n```")
	if err != nil {
		return src
	}
	return strings.TrimSpace(out)
}
