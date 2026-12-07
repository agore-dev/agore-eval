package inspect

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/ui"
)

type TextOptions struct {
	Width   int
	Verbose bool
}

// RenderText renders the neofetch-style report: brand and environment above,
// validation checks below.
func RenderText(r *Report, opts TextOptions) string {
	width := opts.Width
	if width <= 0 {
		width = 100
	}
	logo := ui.Logo(false)
	logoW := lipgloss.Width(logo)
	envLines := environmentLines(r)
	for i := range envLines {
		envLines[i] = truncate(envLines[i], max(20, width-logoW-3))
	}
	env := strings.Join(envLines, "\n")
	envW := lipgloss.Width(env)
	var head string
	if width < 80 || logoW+3+envW > width {
		for i := range envLines {
			envLines[i] = truncate(envLines[i], width)
		}
		head = logo + "\n\n" + strings.Join(envLines, "\n")
	} else {
		head = lipgloss.JoinHorizontal(lipgloss.Top, logo, "   ", env)
	}
	ruleW := min(max(width, 40), 110)
	divider := ui.Render(ui.Dim, strings.Repeat("─", ruleW))
	table := validationTable(r, width, opts.Verbose)
	summary := truncate(summaryLine(r), width)
	return strings.Join([]string{head, "", divider, table, divider, summary}, "\n") + "\n"
}

func environmentLines(r *Report) []string {
	rt := r.Environment.Runtime
	version := rt.Version
	if version == "" {
		version = "dev"
	}
	if rt.Commit != "" && rt.Commit != "none" && !strings.HasPrefix(version, rt.Commit) {
		version += " (" + shortCommit(rt.Commit) + ")"
	}
	lines := []string{
		envLine("version", version),
		envLine("runtime", fmt.Sprintf("%s · %s/%s", rt.Go, rt.OS, rt.Arch)),
	}
	configPath := r.Environment.Paths.Config
	if c := r.Environment.Config; c != nil {
		configPath = c.Path
		name := c.Name
		if c.Version != "" {
			name += " " + c.Version
		}
		lines = append(lines, envLine("evaluation", name))
	} else if configPath != "" {
		lines = append(lines, envLine("evaluation", "not loaded"))
	}
	if configPath != "" {
		lines = append(lines, envLine("config", relativePath(r.Environment.Paths.Workspace, configPath)))
	}
	if b := r.Environment.Benchmark; b != nil {
		value := b.Name
		if b.Version != "" {
			value += " " + b.Version
		}
		if b.Cases > 0 {
			if b.Cases == 1 {
				value += " · 1 case"
			} else if b.Cases > 1 {
				value += fmt.Sprintf(" · %d cases", b.Cases)
			}
		}
		lines = append(lines, envLine("benchmark", value))
	}
	if c := r.Environment.Config; c != nil {
		matrix := matrixSummary(c)
		if matrix != "" {
			lines = append(lines, envLine("matrix", truncate(matrix, 48)))
		}
		lines = append(lines, envLine("cells", fmt.Sprintf("%d · trials %d", c.Cells, c.Trials)))
	}
	if b := r.Environment.Benchmark; b != nil && b.Lock != "" {
		lines = append(lines, envLine("lock", b.Lock))
	}
	result := ui.StatusLine(ui.StatusSuccess, "valid")
	if !r.Validation.Valid {
		result = ui.StatusLine(ui.StatusFailure, "invalid")
	} else if r.Validation.Summary.Warnings > 0 {
		result = ui.StatusLine(ui.StatusWarning, "valid with warnings")
	}
	lines = append(lines, envLine("result", result))
	return lines
}

func envLine(label, value string) string {
	return ui.Render(ui.Dim, fmt.Sprintf("%-12s", label+":")) + value
}

func matrixSummary(c *ConfigInfo) string {
	parts := make([]string, 0, 3)
	if len(c.Agents) > 0 {
		parts = append(parts, "agent="+strings.Join(c.Agents, ","))
	}
	if len(c.Models) > 0 {
		parts = append(parts, "model="+strings.Join(c.Models, ","))
	}
	if len(c.Skills) > 0 {
		parts = append(parts, "skill="+strings.Join(c.Skills, ","))
	}
	if len(c.MCPs) > 0 {
		parts = append(parts, "mcp="+strings.Join(c.MCPs, ","))
	}
	return strings.Join(parts, " · ")
}

func validationTable(r *Report, width int, verbose bool) string {
	statusW := 6
	checkW := 22
	if width >= 88 {
		checkW = 28
	}
	locW := 22
	showLocation := width >= 96
	if width < 72 {
		checkW = 18
	}
	msgW := width - statusW - checkW - 4
	if showLocation {
		msgW -= locW + 2
	}
	if msgW < 12 {
		msgW = 12
	}
	var b strings.Builder
	header := []string{"STATUS", "CHECK"}
	if showLocation {
		header = append(header, "LOCATION")
	}
	header = append(header, "MESSAGE")
	cells := []string{
		padCell(ui.Render(ui.Header, header[0]), statusW),
		padCell(ui.Render(ui.Header, header[1]), checkW),
	}
	if showLocation {
		cells = append(cells, padCell(ui.Render(ui.Header, header[2]), locW))
	}
	cells = append(cells, ui.Render(ui.Header, header[len(header)-1]))
	b.WriteString(strings.Join(cells, "  "))
	b.WriteString("\n")
	for _, c := range r.Validation.Checks {
		name := c.Name
		if verbose {
			name += " (" + c.ID + ")"
		}
		loc := ""
		if c.Location != nil {
			loc = relativePath(r.Environment.Paths.Workspace, c.Location.Path)
			if c.Location.StartLine > 0 {
				loc += fmt.Sprintf(":%d", c.Location.StartLine)
			}
		}
		msg := c.Message
		if msg == "" {
			msg = string(c.Status)
		}
		if !showLocation && loc != "" {
			msg = "[" + loc + "] " + msg
		}
		cells = []string{
			padCell(statusCell(c.Status), statusW),
			padCell(truncate(name, checkW), checkW),
		}
		if showLocation {
			cells = append(cells, padCell(truncate(loc, locW), locW))
		}
		cells = append(cells, truncate(msg, msgW))
		b.WriteString(strings.Join(cells, "  "))
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func padCell(s string, width int) string {
	s = truncate(s, width)
	return s + strings.Repeat(" ", max(0, width-lipgloss.Width(s)))
}

func statusCell(status Status) string {
	switch status {
	case StatusPassed:
		return ui.StatusMark(ui.StatusSuccess) + " pass"
	case StatusWarning:
		return ui.StatusMark(ui.StatusWarning) + " warn"
	case StatusFailed:
		return ui.StatusMark(ui.StatusFailure) + " fail"
	default:
		return ui.StatusMark(ui.StatusSkipped) + " skip"
	}
}

func summaryLine(r *Report) string {
	s := r.Validation.Summary
	line := fmt.Sprintf("%d checks · %d passed · %d warnings · %d failed · %d skipped",
		s.Total, s.Passed, s.Warnings, s.Failed, s.Skipped)
	if d := r.Command.FinishedAt.Sub(r.Command.StartedAt); d > 0 {
		line += " · " + d.Round(time.Millisecond).String()
	}
	switch {
	case s.Failed > 0:
		return ui.StatusLine(ui.StatusFailure, line)
	case s.Warnings > 0:
		return ui.StatusLine(ui.StatusWarning, line)
	default:
		return ui.StatusLine(ui.StatusSuccess, line)
	}
}
