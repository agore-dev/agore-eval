package inspect

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/agore-dev/agore-eval/internal/ui"
	"strings"
	"time"
)

type TextOptions struct {
	Width   int
	Verbose bool
}

func RenderText(r *Report, opts TextOptions) string {
	width := opts.Width
	if width <= 0 { width = 100 }
	var summary []string
	version := r.Environment.Runtime.Version
	if version == "" { version = "dev" }
	if c := r.Environment.Config; c != nil {
		name := c.Name
		if c.Version != "" { name += " " + c.Version }
		summary = append(summary, "evaluation: "+name)
	} else { summary = append(summary, "evaluation: not loaded") }
	rt := r.Environment.Runtime
	summary = append(summary, "version: "+version, fmt.Sprintf("runtime: %s · %s/%s", rt.Go, rt.OS, rt.Arch), "config: "+relativePath(r.Environment.Paths.Workspace, r.Environment.Paths.Config))
	if b := r.Environment.Benchmark; b != nil {
		v := b.Name
		if b.Cases > 0 { v += fmt.Sprintf(" · %d cases", b.Cases) }
		summary = append(summary, "benchmark: "+v)
	}
	if c := r.Environment.Config; c != nil {
		if m := matrixSummary(c); m != "" { summary = append(summary, "matrix: "+m) }
		summary = append(summary, fmt.Sprintf("cells: %d · trials %d", c.Cells, c.Trials))
	}
	lock := "none"
	if b := r.Environment.Benchmark; b != nil && b.Lock != "" { lock = b.Lock }
	cat := r.Environment.CatalogStatus
	if cat == "" { cat = "not required" }
	if r.Environment.CachePath != "" { cat += " · " + r.Environment.CachePath }
	summary = append(summary, "lock: "+lock, "models.dev: "+cat)
	for _, k := range r.Environment.APIKeys {
		st := "unset"
		if k.Set { st = "set" }
		summary = append(summary, fmt.Sprintf("api key %s (%s): %s", k.Env, k.Model, st))
	}
	res := ui.StatusLine(ui.StatusSuccess, "valid")
	if !r.Validation.Valid {
		res = ui.StatusLine(ui.StatusFailure, "invalid")
	} else if r.Validation.Summary.Warnings > 0 { res = ui.StatusLine(ui.StatusWarning, "valid with warnings") }
	summary = append(summary, "result: "+res)
	out := []string{ui.Panel("agore-eval inspect", strings.Join(summary, "\n"), width)}
	if c := r.Environment.Config; c != nil {
		var items []string
		if len(c.Agents) > 0 { items = append(items, "agent: "+strings.Join(c.Agents, ", ")) }
		if len(c.Models) > 0 { items = append(items, "model: "+strings.Join(c.Models, ", ")) }
		if len(c.Skills) > 0 { items = append(items, "skill: "+strings.Join(c.Skills, ", ")) }
		if len(c.MCPs) > 0 { items = append(items, "mcp: "+strings.Join(c.MCPs, ", ")) }
		if len(items) > 0 { out = append(out, ui.Panel("Matrix", ui.Tree("dimensions", items...), width)) }
	}
	table := ui.NewTable("STATUS", "CHECK", "LOCATION", "MESSAGE").Width(width)
	for _, c := range r.Validation.Checks {
		name := c.Name
		if opts.Verbose { name += " (" + c.ID + ")" }
		loc := ""
		if c.Location != nil {
			loc = relativePath(r.Environment.Paths.Workspace, c.Location.Path)
			if c.Location.StartLine > 0 { loc = fmt.Sprintf("%s:%d", loc, c.Location.StartLine) }
		}
		msg := c.Message
		if msg == "" { msg = string(c.Status) }
		table.Row(statusCell(c.Status), name, loc, msg)
	}
	out = append(out, ui.Panel("Validation", table.Render(), width), summaryLine(r))
	for i := range out {
		lines := strings.Split(out[i], "\n")
		for j := range lines { lines[j] = truncate(lines[j], width) }
		out[i] = strings.Join(lines, "\n")
	}
	return strings.Join(out, "\n") + "\n"
}
func matrixSummary(c *ConfigInfo) string {
	var p []string
	if len(c.Agents) > 0 { p = append(p, "agent="+strings.Join(c.Agents, ",")) }
	if len(c.Models) > 0 { p = append(p, "model="+strings.Join(c.Models, ",")) }
	if len(c.Skills) > 0 { p = append(p, "skill="+strings.Join(c.Skills, ",")) }
	if len(c.MCPs) > 0 { p = append(p, "mcp="+strings.Join(c.MCPs, ",")) }
	return strings.Join(p, " · ")
}
func statusCell(s Status) string {
	switch s {
	case StatusPassed:
		return ui.StatusMark(ui.StatusSuccess) + " pass"
	case StatusWarning:
		return ui.StatusMark(ui.StatusWarning) + " warn"
	case StatusFailed:
		return ui.StatusMark(ui.StatusFailure) + " fail"
	}
	return ui.StatusMark(ui.StatusSkipped) + " skip"
}
func summaryLine(r *Report) string {
	s := r.Validation.Summary
	line := fmt.Sprintf("%d checks · %d passed · %d warnings · %d failed · %d skipped", s.Total, s.Passed, s.Warnings, s.Failed, s.Skipped)
	if d := r.Command.FinishedAt.Sub(r.Command.StartedAt); d > 0 { line += " · " + d.Round(time.Millisecond).String() }
	switch {
	case s.Failed > 0:
		return ui.StatusLine(ui.StatusFailure, line)
	case s.Warnings > 0:
		return ui.StatusLine(ui.StatusWarning, line)
	}
	return ui.StatusLine(ui.StatusSuccess, line)
}
func truncate(s string, width int) string {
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
