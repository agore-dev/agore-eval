package report

import (
	_ "embed"
	"encoding/json"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/trajectory"
	"regexp"
	"strings"
)

//go:embed template.html
var htmlTemplate string

type htmlPayload struct {
	Run         core.Run      `json:"run"`
	Schema      string        `json:"schema,omitempty"`
	Metrics     []string      `json:"metrics"`
	Total       Totals        `json:"total"`
	Cells       []CellSummary `json:"cells"`
	Comparisons []Comparison  `json:"comparisons,omitempty"`
	Results     []htmlResult  `json:"results"`
}
type htmlResult struct {
	ID          string          `json:"id"`
	CaseID      string          `json:"case_id"`
	Trial       int             `json:"trial"`
	Status      string          `json:"status"`
	Cell        core.Cell       `json:"cell"`
	CellLabel   string          `json:"cell_label"`
	Tags        []string        `json:"tags,omitempty"`
	Input       string          `json:"input,omitempty"`
	Final       string          `json:"final,omitempty"`
	Answer      string          `json:"answer,omitempty"`
	Error       string          `json:"error,omitempty"`
	Usage       core.Usage      `json:"usage"`
	Scores      []core.Score    `json:"scores,omitempty"`
	Turns       []Turn          `json:"turns,omitempty"`
	Tools       []core.ToolCall `json:"tools,omitempty"`
	Diff        []htmlDiff      `json:"diff,omitempty"`
	SessionPath string          `json:"session_path,omitempty"`
}
type htmlDiff struct {
	Path   string `json:"path"`
	Op     string `json:"op"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

func HTML(s *Summary) []byte {
	return HTMLWithTemplate(s, htmlTemplate)
}

var reportDataScriptRE = regexp.MustCompile(`(?i)(<script[^>]*\bid=["']report-data["'][^>]*>)[\s\S]*?(</script>)`)

// HTMLWithTemplate renders s into a self-contained single-file HTML template.
// The template may contain __AGORE_REPORT_DATA__ or an existing <script id="report-data"> element.
func HTMLWithTemplate(s *Summary, templateHTML string) []byte {
	payload := htmlPayload{Run: s.Run, Schema: s.Schema, Metrics: s.Metrics, Total: s.Total, Cells: s.Cells, Comparisons: s.Comparisons}
	for _, r := range s.Results {
		hr := htmlResult{
			ID: r.ID, CaseID: r.CaseID, Trial: r.Trial, Status: string(r.Status), Cell: r.Cell,
			CellLabel: r.Cell.Label(), Tags: r.Tags, Input: r.Input, Final: r.Final, Answer: r.Answer,
			Error: r.Error, Usage: r.Usage, Scores: r.Scores, SessionPath: r.SessionPath,
		}
		if sess := s.Sessions[r.SessionID]; sess != nil {
			if records, err := sess.Records(); err == nil {
				hr.Turns = TurnsFromRecords(records, sess)
				calls := trajectory.ToolCalls(trajectory.Build(records))
				hr.Tools = append(hr.Tools, calls...)
				hr.Diff = workspaceDiff(sess, records)
			}
		}
		payload.Results = append(payload.Results, hr)
	}
	if payload.Results == nil { payload.Results = []htmlResult{} }
	raw, err := json.Marshal(payload)
	if err != nil { return []byte("<!doctype html><p>report error</p>") }
	safe := strings.ReplaceAll(string(raw), "</", "<\\/")
	// Prefer the dedicated <script id="report-data"> element first: bundled SPA
	// JavaScript may itself reference the "__AGORE_REPORT_DATA__" literal.
	if loc := reportDataScriptRE.FindStringSubmatchIndex(templateHTML); loc != nil {
		// Splice by byte offsets so '$' sequences inside JSON are never expanded.
		var b strings.Builder
		b.Grow(len(templateHTML) + len(safe))
		b.WriteString(templateHTML[:loc[0]])
		b.WriteString(templateHTML[loc[2]:loc[3]])
		b.WriteString(safe)
		b.WriteString(templateHTML[loc[4]:loc[5]])
		b.WriteString(templateHTML[loc[1]:])
		return []byte(b.String())
	}
	if strings.Contains(templateHTML, "__AGORE_REPORT_DATA__") { return []byte(strings.Replace(templateHTML, "__AGORE_REPORT_DATA__", safe, 1)) }
	return []byte(templateHTML)
}
func workspaceDiff(sess *session.Session, records []session.Record) []htmlDiff {
	var first, last string
	snapshots := 0
	initialOnly := false
	for _, rec := range records {
		if rec.Type != session.TypeWorkspaceSnapshot { continue }
		tree, _ := rec.Attrs[session.AttrWorkspaceTree].(string)
		if tree == "" { continue }
		if snapshots == 0 {
			first = tree
			initialOnly = rec.Turn <= 0
		}
		last = tree
		snapshots++
	}
	// A lone Turn 0 snapshot is only the pre-run state (e.g. the agent errored before
	// completing a turn). Diffing it against an empty tree would falsely mark untouched
	// initial files as added, so fall back to explicit workspace.change records.
	if snapshots > 0 && !(snapshots == 1 && initialOnly) {
		parent := first
		if snapshots == 1 { parent = "" }
		beforeTree, _ := sess.Workspace.LoadTree(parent)
		afterTree, _ := sess.Workspace.LoadTree(last)
		changes, err := sess.Workspace.Diff(parent, last)
		if err == nil && len(changes) > 0 {
			out := make([]htmlDiff, 0, len(changes))
			for _, change := range changes {
				d := htmlDiff{Path: change.Path, Op: change.Op}
				if change.Entry.Type == "file" { d.After = blobText(sess, change.Entry.Blob) }
				if prev, ok := beforeTree.Entries[change.Path]; ok && prev.Type == "file" { d.Before = blobText(sess, prev.Blob) }
				if next, ok := afterTree.Entries[change.Path]; ok && next.Type == "file" && d.After == "" { d.After = blobText(sess, next.Blob) }
				out = append(out, d)
			}
			return out
		}
	}
	var out []htmlDiff
	var lastTree session.Tree
	if last != "" { lastTree, _ = sess.Workspace.LoadTree(last) }
	for _, rec := range records {
		if rec.Type != session.TypeWorkspaceChange { continue }
		path, _ := rec.Attrs[session.AttrWorkspacePath].(string)
		op, _ := rec.Attrs[session.AttrWorkspaceOp].(string)
		if path == "" { continue }
		d := htmlDiff{Path: path, Op: op}
		if blob, _ := rec.Attrs[session.AttrWorkspaceBlob].(string); blob != "" {
			d.After = blobText(sess, blob)
		} else if entry, ok := lastTree.Entries[path]; ok && entry.Type == "file" {
			d.After = blobText(sess, entry.Blob)
		}
		out = append(out, d)
	}
	return out
}
func blobText(sess *session.Session, ref string) string {
	if ref == "" { return "" }
	b, err := sess.Workspace.ReadBlob(ref)
	if err != nil { return "" }
	s := string(b)
	if len(s) > 20000 { return s[:20000] + "\n...[truncated]" }
	return s
}
