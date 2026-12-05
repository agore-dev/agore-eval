// The Logs (grouped session records) and Files (snapshot tree, artifacts, changes) tabs of the case detail page.
package cli

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/ui"
)

// logTypeOrder sets the group order on the Logs page (what users care about first).
var logTypeOrder = []session.Type{
	session.TypeMessage,
	session.TypeToolCall,
	session.TypeToolResult,
	session.TypeModel,
	session.TypeUsage,
	session.TypeWorkspaceChange,
	session.TypeWorkspaceSnapshot,
	session.TypeError,
	session.TypeProtocol,
}

// logTypeLabels holds display names for record types.
var logTypeLabels = map[session.Type]string{
	session.TypeMessage:           "messages",
	session.TypeToolCall:          "tool calls",
	session.TypeToolResult:        "tool results",
	session.TypeModel:             "model",
	session.TypeUsage:             "usage",
	session.TypeWorkspaceChange:   "workspace changes",
	session.TypeWorkspaceSnapshot: "snapshots",
	session.TypeError:             "errors",
	session.TypeProtocol:          "protocol",
}

// cycleLogFilter cycles the Logs type filter (t key).
func (d *detailState) cycleLogFilter() {
	present := d.logTypesPresent()
	if len(present) == 0 {
		return
	}
	idx := -1
	for i, t := range present {
		if t == d.logF {
			idx = i
			break
		}
	}
	d.logF = present[(idx+1)%len(present)]
	d.refreshLogs()
}

// logTypesPresent returns the types present in the session in display order.
func (d *detailState) logTypesPresent() []session.Type {
	seen := map[session.Type]bool{}
	for _, rec := range d.records {
		seen[rec.Type] = true
	}
	var out []session.Type
	for _, t := range logTypeOrder {
		if seen[t] {
			out = append(out, t)
		}
	}
	return out
}

// refreshLogs rebuilds Logs content with the current type filter.
func (d *detailState) refreshLogs() {
	d.logsVp.SetContent(d.logsBody())
}

// logsBody renders records in type sections; when filtering, only that type shows and group headers are hidden.
func (d *detailState) logsBody() string {
	if len(d.records) == 0 {
		return ui.Render(ui.Dim, "no session records (result finished before session attach)")
	}
	groups := map[session.Type][]session.Record{}
	for _, rec := range d.records {
		groups[rec.Type] = append(groups[rec.Type], rec)
	}
	var b strings.Builder
	if d.logF != "" {
		fmt.Fprintf(&b, "%s\n", ui.Render(ui.Dim, "type: "+string(d.logF)+"  (t cycle)"))
		for _, rec := range groups[d.logF] {
			b.WriteString(d.logLine(rec) + "\n")
		}
		return b.String()
	}
	for _, t := range logTypeOrder {
		recs := groups[t]
		if len(recs) == 0 {
			continue
		}
		title := fmt.Sprintf("%s (%d)", logTypeLabels[t], len(recs))
		b.WriteString(ui.Header.Render(title) + "\n")
		for _, rec := range recs {
			b.WriteString(d.logLine(rec) + "\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// logLine renders one record: time/duration/turn/status plus a type summary.
func (d *detailState) logLine(rec session.Record) string {
	head := fmt.Sprintf("%4d · %s", rec.Seq, rec.Time.Format("15:04:05"))
	if rec.DurMS > 0 {
		head += fmt.Sprintf(" · %+dms", rec.DurMS)
	}
	if rec.Turn > 0 {
		head += fmt.Sprintf(" · turn %d", rec.Turn)
	}
	summary := d.logSummary(rec)
	line := fmt.Sprintf("%-40s %s", ui.Render(ui.Dim, head), summary)
	if rec.Type == session.TypeError || rec.Status == "error" {
		return ui.Render(ui.Red, line)
	}
	return line
}

// logSummary extracts summary text for a record by type.
func (d *detailState) logSummary(rec session.Record) string {
	a := rec.Attrs
	switch rec.Type {
	case session.TypeMessage:
		return fmt.Sprint(a[session.AttrMessageRole])
	case session.TypeToolCall, session.TypeToolResult:
		if name := fmt.Sprint(a["gen_ai.tool.name"]); name != "" && name != "<nil>" {
			return name
		}
	case session.TypeUsage:
		return "tokens/cost"
	case session.TypeModel:
		return fmt.Sprint(a["gen_ai.request.model"])
	case session.TypeWorkspaceChange:
		op := fmt.Sprint(a[session.AttrWorkspaceOp])
		path := fmt.Sprint(a[session.AttrWorkspacePath])
		if op == "rename" {
			path = fmt.Sprintf("%s → %s", a[session.AttrWorkspaceFrom], a[session.AttrWorkspaceTo])
		}
		return op + " " + path
	case session.TypeWorkspaceSnapshot:
		return "snapshot " + short(fmt.Sprint(a[session.AttrWorkspaceTree]), 16)
	case session.TypeError:
		if p := d.recPayload(rec); p != "" {
			return firstLogLine(p)
		}
	case session.TypeProtocol:
		return fmt.Sprint(a[session.AttrProtocolDirection])
	}
	if rec.Status != "" {
		return rec.Status
	}
	return string(rec.Type)
}

// recPayload reads a record's external payload text (error details and the like).
func (d *detailState) recPayload(rec session.Record) string {
	if rec.Payload == "" || d.sess == nil {
		return ""
	}
	b, err := d.sess.Payloads.Get(rec.Payload)
	if err != nil {
		return ""
	}
	return string(b)
}

// ---- Files ----

// filesBodyView shows the snapshot tree left, artifacts and changes right (right pane scrolls).
func (d *detailState) filesBodyView(w, h int) string {
	tree := d.workspaceTree()
	leftW := max(24, w*2/5)
	rightW := max(20, w-leftW-3)
	d.filesVp.SetWidth(rightW - 4)
	d.filesVp.SetHeight(max(3, h-3))
	right := panel("artifacts & changes", d.filesVp.View(), rightW, h)
	return lipgloss.JoinHorizontal(lipgloss.Top, tree, "   ", right)
}

// workspaceTree renders a FileTree from the latest workspace.snapshot tree.
func (d *detailState) workspaceTree() string {
	if d.sess == nil {
		return ui.Render(ui.Dim, "no workspace snapshot")
	}
	var ref string
	for i := len(d.records) - 1; i >= 0; i-- {
		if d.records[i].Type == session.TypeWorkspaceSnapshot {
			ref = fmt.Sprint(d.records[i].Attrs[session.AttrWorkspaceTree])
			break
		}
	}
	if ref == "" || ref == "<nil>" {
		return ui.Render(ui.Dim, "no workspace snapshot")
	}
	tree, err := d.sess.Workspace.LoadTree(ref)
	if err != nil {
		return ui.Render(ui.Dim, "snapshot unavailable: "+firstLogLine(err.Error()))
	}
	paths := make([]string, 0, len(tree.Entries))
	for p := range tree.Entries {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return ui.NewFileTree("workspace", paths...).Render()
}

// filesRight is the right pane: artifacts table plus workspace change log.
func (d *detailState) filesRight() string {
	var b strings.Builder
	if len(d.result.Artifacts) > 0 {
		t := ui.NewTable("PATH", "KIND")
		for _, a := range d.result.Artifacts {
			t.Row(a.Path, a.Kind)
		}
		b.WriteString(t.Render() + "\n\n")
	}
	changes := 0
	for _, rec := range d.records {
		if rec.Type != session.TypeWorkspaceChange {
			continue
		}
		if changes == 0 {
			b.WriteString(ui.Header.Render("changes") + "\n")
		}
		changes++
		b.WriteString(d.logSummary(rec) + "\n")
	}
	if changes == 0 && len(d.result.Artifacts) == 0 {
		return "no artifacts or workspace changes"
	}
	return b.String()
}
