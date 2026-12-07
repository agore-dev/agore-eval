// Package ui provides a unified terminal style theme: status colors, headers, dim text and summary panels.
// Init wires up --no-color and TTY detection; outside an interactive terminal all styles degrade to plain text.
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

// Init configures global color output. noColor disables it explicitly; a non-TTY stdout also disables it.
// lipgloss v2 has no SetColorProfile: colorless output works by downgrading the package Writer profile;
// charm/log (v1 stack) and glamour (v1 stack) each use their own SetColorProfile.
func Init(noColor bool) {
	interactive = !noColor && isTTY(os.Stdout)
	if !interactive {
		lipgloss.Writer.Profile = colorprofile.Ascii
		log.SetColorProfile(termenv.Ascii)
	}
	log.SetReportTimestamp(false)
	// Warm up the markdown style (including the terminal background query): that query may block waiting for a terminal reply,
	// so it must finish before entering the TUI event loop (markdown rendering is triggered lazily in Update).
	markdownStyle()
}

// Interactive reports whether output is currently in color (a TTY without color disabled).
func Interactive() bool { return interactive }

// Width returns the terminal width, or a stable default when stdout is not a TTY.
func Width() int {
	width, _, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || width <= 0 {
		return 100
	}
	return width
}

// IsTTY reports whether the given file is a terminal.
func IsTTY(f *os.File) bool { return isTTY(f) }

func isTTY(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

var (
	// Header styles header lines.
	Header = lipgloss.NewStyle().Bold(true)
	// Dim styles de-emphasized text (labels, hints, secondary information).
	Dim = lipgloss.NewStyle().Faint(true)
	// Green / Red / Yellow are the status colors.
	Green  = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	Red    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	Yellow = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))

	// Panel styles summary panels.
	Panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("8")).
		Padding(0, 1)
)

// Render renders styled text. In v2 Style.Render always emits ANSI (profiles are handled at write time),
// and Ascii downgrading still leaves empty escape sequences, so non-interactive output (pipe / --no-color) returns the raw text
// for byte-exact CI and documentation output; interactive mode emits color through lipgloss.Writer.
func Render(style lipgloss.Style, s string) string {
	if !interactive {
		return s
	}
	return lipgloss.Sprint(style.Render(s))
}

// glamour renderers: interactive mode only (automatic dark/light styles), lazily initialized.
var (
	mdOnce     sync.Once
	mdRenderer *glamour.TermRenderer
	mdNLOnce   sync.Once
	mdNLRdr    *glamour.TermRenderer
	jsonOnce   sync.Once
	jsonRdr    *glamour.TermRenderer
)

// markdownStyle resolves once. The terminal theme considers only the GLAMOUR_STYLE env var,
// defaulting to Tokyo Night (dark). It never calls termenv.HasDarkBackground() or similar
// interactive terminal queries: those open /dev/tty and block on reads, which can swallow user keys
// and freeze the first keypress. The TUI is dark by design, so no probing is needed.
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
		// Drop document and code block backgrounds so content sits on the modal/terminal background
		// and no "text background" patches appear from inconsistent hex rendering across terminals.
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

// Markdown renders Markdown as terminal text; non-interactive output returns it as-is (byte-stable for CI).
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

// MarkdownNL renders "user authored" text: it preserves single newlines (user input is not a Markdown source,
// so lone newlines are intentional), with styles matching Markdown (crush's UserMarkdownRenderer).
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

// JSON returns syntax-highlighted JSON terminal text; it falls back to raw MarshalIndent output when non-interactive or on failure.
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
