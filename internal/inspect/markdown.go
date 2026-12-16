package inspect

import (
	"fmt"
	"strings"
)

func RenderMarkdown(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Inspection: %s\n\n", relativePath(r.Environment.Paths.Workspace, r.Environment.Paths.Config))
	if c := r.Environment.Config; c != nil {
		fmt.Fprintf(&b, "**%s**", c.Name)
		if c.Version != "" { fmt.Fprintf(&b, " %s", c.Version) }
		b.WriteString("\n\n")
	}
	b.WriteString("## Environment\n\n| Field | Value |\n|---|---|\n")
	rt := r.Environment.Runtime
	fmt.Fprintf(&b, "| Version | `%s` |\n| Runtime | `%s · %s/%s` |\n", rt.Version, rt.Go, rt.OS, rt.Arch)
	fmt.Fprintf(&b, "| Config | `%s` |\n", relativePath(r.Environment.Paths.Workspace, r.Environment.Paths.Config))
	if c := r.Environment.Config; c != nil { fmt.Fprintf(&b, "| Evaluation | `%s` |\n| Cells | %d |\n| Trials | %d |\n", c.Name, c.Cells, c.Trials) }
	if bm := r.Environment.Benchmark; bm != nil {
		fmt.Fprintf(&b, "| Benchmark | `%s` · %d cases |\n", bm.Name, bm.Cases)
		if bm.Lock != "" { fmt.Fprintf(&b, "| Lock | `%s` |\n", bm.Lock) }
	}
	if r.Environment.CatalogStatus != "" { fmt.Fprintf(&b, "| models.dev | %s |\n", r.Environment.CatalogStatus) }
	for _, k := range r.Environment.APIKeys {
		status := "unset"
		if k.Set { status = "set" }
		fmt.Fprintf(&b, "| API key `%s` | %s |\n", k.Env, status)
	}
	b.WriteString("\n## Validation\n\n| Status | Check | Location | Message |\n|---|---|---|---|\n")
	for _, c := range r.Validation.Checks {
		loc := ""
		if c.Location != nil {
			loc = relativePath(r.Environment.Paths.Workspace, c.Location.Path)
			if c.Location.StartLine > 0 { loc = fmt.Sprintf("%s:%d", loc, c.Location.StartLine) }
		}
		fmt.Fprintf(&b, "| %s | %s | `%s` | %s |\n", markdownStatus(c.Status), escapePipe(c.Name), loc, escapePipe(c.Message))
	}
	s := r.Validation.Summary
	fmt.Fprintf(&b, "\n%d checks · %d passed · %d warnings · %d failed · %d skipped\n", s.Total, s.Passed, s.Warnings, s.Failed, s.Skipped)
	return b.String()
}
func markdownStatus(s Status) string {
	switch s {
	case StatusPassed:
		return "✓ pass"
	case StatusWarning:
		return "! warn"
	case StatusFailed:
		return "✗ fail"
	default:
		return "- skip"
	}
}
func escapePipe(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	return strings.ReplaceAll(s, "\n", " ")
}
