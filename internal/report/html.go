package report

import (
	_ "embed"
	"encoding/json"
	"github.com/agore-dev/agore-eval/internal/core"
	"github.com/agore-dev/agore-eval/internal/session"
	"github.com/agore-dev/agore-eval/internal/trajectory"
	"strings"
)

//go:embed template.html
var htmlTemplate string

type htmlPayload struct {
	Run     core.Run      `json:"run"`
	Metrics []string      `json:"metrics"`
	Total   Totals        `json:"total"`
	Cells   []CellSummary `json:"cells"`
	Results []htmlResult  `json:"results"`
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
	payload := htmlPayload{Run: s.Run, Metrics: s.Metrics, Total: s.Total, Cells: s.Cells}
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
	return []byte(strings.Replace(htmlTemplate, "__AGORE_REPORT_DATA__", safe, 1))
}
func workspaceDiff(sess *session.Session, records []session.Record) []htmlDiff {
	var first, last string
	snapshots := 0
	for _, rec := range records {
		if rec.Type != session.TypeWorkspaceSnapshot { continue }
		tree, _ := rec.Attrs[session.AttrWorkspaceTree].(string)
		if tree == "" { continue }
		if snapshots == 0 { first = tree }
		last = tree
		snapshots++
	}
	if snapshots > 0 {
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
	for _, rec := range records {
		if rec.Type != session.TypeWorkspaceChange { continue }
		path, _ := rec.Attrs[session.AttrWorkspacePath].(string)
		op, _ := rec.Attrs[session.AttrWorkspaceOp].(string)
		if path != "" { out = append(out, htmlDiff{Path: path, Op: op}) }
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
