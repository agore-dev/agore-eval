package ui

import (
	"charm.land/lipgloss/v2"
	"golang.org/x/term"
	"os"
	"regexp"
	"strings"
)

var interactive bool
var (
	Header  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	Dim     = lipgloss.NewStyle().Faint(true)
	Green   = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	Red     = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	Yellow  = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	Magenta = lipgloss.NewStyle().Foreground(lipgloss.Color("13"))
)

func Init(noColor bool) { interactive = !noColor && os.Getenv("NO_COLOR") == "" && isTTY(os.Stdout) }
func Interactive() bool { return interactive }
func Width() int {
	w, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 { return 100 }
	return w
}
func IsTTY(f *os.File) bool { return isTTY(f) }
func isTTY(f *os.File) bool {
	if f == nil { return false }
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

func stripANSI(s string) string {
	if interactive { return s }
	return ansiRE.ReplaceAllString(s, "")
}
func Render(style lipgloss.Style, s string) string {
	if !interactive { return s }
	return style.Render(s)
}
func truncateWidth(s string, width int) string {
	if width <= 0 || lipgloss.Width(s) <= width { return s }
	var b strings.Builder
	w := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if w+rw > width-1 { break }
		b.WriteRune(r)
		w += rw
	}
	return b.String() + "…"
}
